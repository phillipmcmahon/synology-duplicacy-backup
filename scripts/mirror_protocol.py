"""Shared local and NAS-side checks. Sent as source to Python over SSH."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import sys
import tarfile
import tempfile

TAG = re.compile(r'v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)')
SOURCES = {'Source code (zip)', 'Source code (tar.gz)'}


def check(condition, message):
    if not condition:
        raise ValueError(message)


def package_names(tag):
    check(TAG.fullmatch(tag), 'Expected a stable tag vX.Y.Z')
    return {'duplicacy-backup_{}_linux_{}.tar.gz'.format(tag[1:], cpu)
            for cpu in ('amd64', 'arm64', 'armv7')}


def names(tag):
    packages = package_names(tag)
    return packages | {p + '.sha256' for p in packages} | {'SHA256SUMS.txt'}


def real_dir(path):
    check(not path.is_symlink() and path.is_dir(), 'Expected a real directory: ' + str(path))


def digest(stream):
    value = hashlib.sha256()
    for block in iter(lambda: stream.read(1024 * 1024), b''):
        value.update(block)
    return value.hexdigest()


def inspect(directory, tag, sources=True):
    real_dir(directory)
    required = names(tag)
    if sources:
        required.update(SOURCES)
    found = {item.name for item in directory.iterdir()}
    check(found == required, 'Unexpected release inventory: ' + repr(sorted(required ^ found)))
    result = {}
    for name in sorted(required):
        path = directory / name
        info = path.lstat()
        check(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_size > 0, 'Invalid release file: ' + name)
        with path.open('rb') as stream:
            result[name] = digest(stream)
    for file in ['SHA256SUMS.txt'] + [p + '.sha256' for p in package_names(tag)]:
        expected = package_names(tag) if file == 'SHA256SUMS.txt' else {file[:-7]}
        check((directory / file).stat().st_size < 8192, 'Unexpected checksum file size')
        lines = (directory / file).read_text(encoding='ascii').splitlines()
        check(sorted(lines) == sorted(result[p] + '  ' + p for p in expected),
              'Checksum mismatch in ' + file)
    return result


def inventory(root):
    """Record published paths and digests. Retain legacy top-level tags."""
    result = {}
    for base in [root, root / 'latest']:
        if base.exists() or base.is_symlink():
            real_dir(base)
            for entry in sorted(base.iterdir()):
                if not entry.name.startswith('v') and base == root:
                    continue
                result[str(entry.relative_to(root))] = inspect(entry, entry.name)
    return result


def transfer(incoming, expected, stream):
    # Explicitly copy only the expected flat regular files. No extractall.
    remaining = set(expected)
    with tarfile.open(fileobj=stream, mode='r|') as archive:
        for member in archive:
            check(member.name in remaining and member.isreg() and member.size > 0,
                  'Invalid or repeated archive member')
            remaining.remove(member.name)
            with archive.extractfile(member) as src, (incoming / member.name).open('xb') as dst:
                shutil.copyfileobj(src, dst)
                dst.flush()
                os.fsync(dst.fileno())
    check(not remaining, 'Incomplete transfer')


def promote(root, tag, expected, previous, stream, required_bytes=0):
    """Only called after local attestation, tag and source checks."""
    check(set(expected) == names(tag) | SOURCES, 'Unexpected receipt inventory')
    os.umask(0o077)
    root.mkdir(parents=True, exist_ok=True)
    real_dir(root)
    # A directory fd is stable across promotions and releases on disconnect.
    fd = os.open(str(root), os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        latest, archive = root / 'latest', root / 'archive'
        for path in (latest, archive):
            path.mkdir(exist_ok=True)
            real_dir(path)
            check(path.stat().st_dev == root.stat().st_dev, 'Mirror crosses filesystems')
        check(previous == inventory(root), 'Mirror changed since preflight')
        dest = latest / tag
        check(not os.path.lexists(archive / tag), 'Requested tag already archived')
        older = {}
        for key, hashes in previous.items():
            path = root / key
            if path == dest:
                check(hashes == expected, 'Existing tag differs from trusted receipt')
                continue
            check(path.name != tag and path.name not in older, 'Duplicate or legacy target')
            check(not os.path.lexists(archive / path.name), 'Archive collision for ' + path.name)
            check(path.stat().st_dev == root.stat().st_dev, 'Archive crosses filesystems')
            older[path.name] = path
        if not dest.exists():
            check(shutil.disk_usage(root).free >= required_bytes, 'Insufficient NAS space')
            with tempfile.TemporaryDirectory(prefix='.incoming-' + tag + '-', dir=str(root)) as tmp:
                incoming = Path(tmp) / tag
                incoming.mkdir()
                transfer(incoming, expected, stream)
                check(inspect(incoming, tag) == expected, 'Incoming digest mismatch')
                check(not os.path.lexists(dest), 'Destination changed')
                incoming.rename(dest)
        check(inspect(dest, tag) == expected, 'Published digest mismatch')
        for name, old in older.items():
            check(not os.path.lexists(archive / name), 'Archive already exists')
            old.rename(archive / name)
            check(inspect(archive / name, name) == previous[str(old.relative_to(root))],
                  'Archived digest mismatch')
        check(inventory(root) == {'latest/' + tag: expected}, 'Final inventory mismatch')
    finally:
        os.close(fd)


if __name__ == '__main__':
    folder = Path(sys.argv[1])
    plan = json.loads(sys.argv[2])
    if plan:
        promote(folder, plan['tag'], plan['expected'], plan['previous'], sys.stdin.buffer, plan.get('required_bytes', 0))
    else:
        print(json.dumps(inventory(folder)))
