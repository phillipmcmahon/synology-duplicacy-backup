"""Release checks and staged NAS promotion for the shell entry points."""
import argparse
import json
from pathlib import Path
import os
import shlex
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import zipfile

from mirror_protocol import SOURCES, TAG, check, digest, inspect, names, real_dir

DEFAULT_ROOT = '/volume1/homes/phillipmcmahon/code/duplicacy-backup'


def run(*args):
    return subprocess.check_output(args, text=True).strip()


def tree(path, is_zip=False):
    """Compare paths, regular-file contents and executable bits without extracting."""
    result = {}
    roots = set()

    def add(name, mode, stream):
        with stream:
            parts = name.split('/')
            check(len(parts) > 1 and all(p not in ('', '.', '..') for p in parts), 'Bad source path')
            roots.add(parts[0])
            name = '/'.join(parts[1:])
            check(name not in result, 'Duplicate source entry')
            result[name] = (bool(mode & 0o111), digest(stream))

    if is_zip:
        with zipfile.ZipFile(path) as source:
            for entry in source.infolist():
                if not entry.is_dir():
                    mode = entry.external_attr >> 16
                    check(mode & 0o170000 in (0, 0o100000), 'Unexpected ZIP member')
                    add(entry.filename, mode, source.open(entry))
    else:
        with tarfile.open(path, 'r:*') as source:
            for entry in source:
                if not entry.isdir():
                    check(entry.isfile(), 'Unexpected tar member')
                    add(entry.name, entry.mode, source.extractfile(entry))
    check(len(roots) == 1 and result, 'Invalid source layout')
    return result


def validate_release(tag, release):
    check(release['tagName'] == release['name'] == tag, 'Release tag/name mismatch')
    check(release['isDraft'] is False and release['isPrerelease'] is False,
          'Release is draft or prerelease')
    headers = ['Highlights', 'Validation', 'Coverage']
    if tuple(map(int, tag[1:].split('.'))) >= (10, 0, 4):
        headers.append('Operator impact')
    for heading in headers:
        check('## ' + heading in release['body'].splitlines(),
              'release notes missing ' + heading + ' section')
    check(sorted(a['name'] for a in release['assets']) == sorted(names(tag)),
          'Release does not have exactly seven expected assets')


def trusted_files(tag, stage, opts, receipts):
    """Authenticate these exact files before transfer. Never sign the NAS copy."""
    repo = opts.repo
    flags = ['--repo', repo]
    data = json.loads(run('gh', 'release', 'view', tag, *flags, '--json',
                          'tagName,name,body,isDraft,isPrerelease,assets,url'))
    validate_release(tag, data)
    commit = run('git', 'rev-list', '-n', '1', 'refs/tags/' + tag)
    refs = run('git', 'ls-remote', 'https://github.com/' + repo + '.git',
               'refs/tags/' + tag + '^{}').split()
    check(refs and refs[0] == commit, 'Local and remote annotated tag commits differ')
    if not opts.skip_attestations:
        run('gh', 'release', 'verify', tag, *flags)
    real_dir(stage)
    supplied = any(stage.iterdir())
    if not supplied:
        run('gh', 'release', 'download', tag, *flags, '--dir', str(stage))
        for kind in ['zip', 'tar.gz']:
            run('gh', 'release', 'download', tag, *flags, '--archive', kind, '--output',
                str(stage / ('Source code (' + kind + ')')))
    hashes = inspect(stage, tag)
    if not opts.skip_attestations:
        for name in sorted(names(tag)):
            run('gh', 'release', 'verify-asset', tag, str(stage / name), *flags)
    elif supplied:
        # A self-consistent stage is not independent evidence of publication.
        with tempfile.TemporaryDirectory() as tmp:
            run('gh', 'release', 'download', tag, *flags, '--dir', tmp)
            original = inspect(Path(tmp), tag, sources=False)
            check(all(hashes[n] == original[n] for n in names(tag)),
                  'Staged assets differ from GitHub downloads')
    with tempfile.TemporaryDirectory() as tmp:
        reference = Path(tmp) / 'tag.tar'
        run('git', 'archive', '--format=tar', '--prefix=source/', '--output=' + str(reference), commit)
        expected = tree(reference)
        check(tree(stage / 'Source code (tar.gz)') == expected and
              tree(stage / 'Source code (zip)', True) == expected, 'Source files differ from tag')
    check(hashes == inspect(stage, tag), 'Stage changed during verification')
    folder = receipts / tag
    if folder.exists() or folder.is_symlink():
        real_dir(receipts)
        real_dir(folder)
        receipt = folder / 'receipt.json'
        check(receipt.is_file() and not receipt.is_symlink(), 'Missing or linked receipt')
        saved = json.loads(receipt.read_text())
        check(saved['repo'] == repo and saved['tag'] == tag and saved['commit'] == commit,
              'Stored receipt belongs to another tag or commit')
        original = saved['sha256']
        check(set(original) == set(hashes) and all(original[n] == hashes[n] for n in names(tag)),
              'Published assets differ from trusted receipt')
        # Compressed GitHub sources may be regenerated. Keep the exact bytes
        # selected for the first transfer, including a pending transfer.
        hashes = original
    return dict(repo=repo, tag=tag, commit=commit, sha256=hashes,
                attested=not opts.skip_attestations, url=data['url'])


def write_receipt(directory, receipt, phase):
    destination = directory / 'receipt.json'
    with tempfile.NamedTemporaryFile('w', dir=directory, delete=False) as out:
        json.dump(dict(receipt, phase=phase), out, sort_keys=True, indent=2)
        out.flush()
        os.fsync(out.fileno())
    os.replace(out.name, destination)


def reserve_receipt(receipts, receipt, stage):
    """Atomically publish all local retry material before sending bytes."""
    receipts.mkdir(mode=0o700, parents=True, exist_ok=True)
    real_dir(receipts)
    folder = receipts / receipt['tag']
    if not folder.exists():
        with tempfile.TemporaryDirectory(dir=receipts) as tmp:
            pending = Path(tmp) / 'pending'
            pending.mkdir(mode=0o700)
            for name in SOURCES:
                with (stage / name).open('rb') as src, (pending / name).open('xb') as dst:
                    shutil.copyfileobj(src, dst)
                    dst.flush()
                    os.fsync(dst.fileno())
            verify_sources(pending, receipt)
            write_receipt(pending, receipt, 'pending')
            pending.rename(folder)
    real_dir(folder)
    recorded = json.loads((folder / 'receipt.json').read_text())
    check(all(recorded[k] == receipt[k] for k in ('repo', 'tag', 'commit', 'sha256')),
          'Concurrent release receipt change')
    return folder


def verify_sources(folder, receipt):
    for name in SOURCES:
        source = folder / name
        info = source.lstat()
        check(stat.S_ISREG(info.st_mode) and info.st_nlink == 1, 'Invalid retained archive')
        with source.open('rb') as stream:
            check(digest(stream) == receipt['sha256'][name],
                  'Retained source archive differs from receipt')


def remote(opts, plan=None, stream=None):
    source = Path(__file__).with_name('mirror_protocol.py').read_text()
    command = 'python3 -c ' + ' '.join(shlex.quote(p) for p in
                                      (source, opts.remote_root, json.dumps(plan)))
    output = subprocess.check_output(['ssh', '--', opts.host, command],
                                     stdin=stream or subprocess.DEVNULL)
    if not plan:
        return json.loads(output)


def handle(opts):
    tag = opts.tag
    check(TAG.fullmatch(tag), 'Expected a stable release tag vX.Y.Z')
    if opts.action == 'check-build':
        inspect(opts.stage_dir or Path.cwd(), tag, sources=False)
        return
    check(Path(opts.remote_root).is_absolute() and opts.remote_root != '/', 'Expected a mirror root')
    check(opts.host and not opts.host.startswith('-'), 'Invalid SSH host')
    receipts = Path(run('git', 'rev-parse', '--git-common-dir')) / 'release-receipts'
    published = 'latest/' + tag
    with tempfile.TemporaryDirectory() as tmp:
        stage = opts.stage_dir or Path(tmp)
        receipt = trusted_files(tag, stage, opts, receipts)
        hashes = receipt['sha256']
        existing = remote(opts)
        if opts.action == 'mirror':
            for key, actual in existing.items():
                prior = Path(key).name
                check(TAG.fullmatch(prior) and key in (prior, 'latest/' + prior), 'Unknown prior tag path')
                if key == published:
                    check(actual == hashes, 'Existing target differs from trusted release')
                    continue
                check(tuple(map(int, prior[1:].split('.'))) < tuple(map(int, tag[1:].split('.'))),
                      'Refusing to replace a newer release or duplicate tag')
                with tempfile.TemporaryDirectory() as old:
                    trusted = trusted_files(prior, Path(old), opts, receipts)
                    check(actual == trusted['sha256'], 'Previous mirror differs from trusted release')
            folder = reserve_receipt(receipts, receipt, stage)
            plan = dict(tag=tag, expected=hashes, previous=existing)
            if published in existing:
                # Also reconciles an interrupted promotion with two complete tags.
                remote(opts, plan)
            else:
                verify_sources(folder, receipt)
                current = inspect(stage, tag)
                check(all(hashes[n] == current[n] for n in names(tag)), 'Stage changed')
                files = {name: (folder if name in SOURCES else stage) / name for name in hashes}
                plan['required_bytes'] = sum(path.stat().st_size for path in files.values())
                with tempfile.TemporaryFile() as transfer:
                    with tarfile.open(fileobj=transfer, mode='w', format=tarfile.USTAR_FORMAT) as archive:
                        for name in sorted(hashes):
                            archive.add(files[name], arcname=name, recursive=False)
                    transfer.seek(0)
                    remote(opts, plan, transfer)
            existing = remote(opts)
        check(existing == {published: hashes}, 'Mirrored file names or SHA-256 values differ')
        if opts.action == 'mirror':
            destination = folder / 'receipt.json'
            write_receipt(folder, receipt, 'verified')
            print('Mirrored', tag, 'to', opts.host + ':' + opts.remote_root + '/' + published)
            print('Receipt', destination)
        print('Verified', tag)
        print('Release URL:', receipt['url'])
        print('Remote mirror:', opts.host + ':' + opts.remote_root + '/' + published)
        print('Release attestations:', 'verified' if receipt['attested'] else 'skipped')
        print('All nine files match the trusted SHA-256 values.')


def main():
    parser = argparse.ArgumentParser(description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter, epilog=(
            "Default repository  phillipmcmahon/synology-duplicacy-backup\n"
            "Default NAS         homestorage  " + DEFAULT_ROOT + "\n"
            "Verify Highlights, Operator impact, Validation and Coverage.\n"
            "Check all seven assets, Source code (zip) and Source code (tar.gz).\n"
            "Mirror stages new files and verifies them before archiving prior releases."))
    parser.add_argument('action', choices=['mirror', 'verify', 'check-build'])
    parser.add_argument('--tag', required=True)
    parser.add_argument('--repo', default='phillipmcmahon/synology-duplicacy-backup')
    parser.add_argument('--host', default='homestorage')
    parser.add_argument('--remote-root', default=DEFAULT_ROOT)
    parser.add_argument('--stage-dir', type=Path, help='Empty directory or a complete staged release')
    parser.add_argument('--skip-attestations', action='store_true', help='Historical releases only')
    handle(parser.parse_args())


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError,
            tarfile.TarError, zipfile.BadZipFile) as exc:
        print('Error:', exc if not isinstance(exc, subprocess.CalledProcessError)
              else 'Release command failed: ' + str(exc.cmd[0]), file=sys.stderr)
        sys.exit(1)
