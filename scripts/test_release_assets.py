"""Offline acceptance tests for both real release shell entry points."""
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import unittest
import zipfile

from mirror_protocol import inspect, inventory, names, package_names, promote
from release_assets import validate_release

SCRIPTS = Path(__file__).resolve().parent


class Fixture(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.tag = 'v11.0.7'
        self.mirror = self.root / "NAS with spaces"
        self.env = dict(os.environ, PATH=str(self.root)+os.pathsep+os.environ['PATH'],
                        FIXTURE=str(self.root), PYTHONDONTWRITEBYTECODE='1')
        self.make_release(self.tag)
        self.write_script('ssh', '''[ "$1" = -- ] && [ "$2" = fake ]
if [ -n "${FAIL_TRANSFER:-}" ]; then
    if echo "$3" | tail -1 | grep -q '"expected":'; then
        printf truncated | sh -c "$3"
        exit 7
    fi
fi
if [ -n "${FAIL_AFTER_PROMOTE:-}" ] && echo "$3" | tail -1 | grep -q '"expected":'; then
    sh -c "$3"
    exit 8
fi
exec sh -c "$3"''')
        self.write_script('git', '''case "$1" in
    rev-parse) echo "$FIXTURE" ;;
    rev-list) echo MOCK ;;
    ls-remote) echo "MOCK $3" ;;
    archive) cp "$FIXTURE/tag.tar" "${4#--output=}" ;;
    *) exit 23 ;;
esac''')
        self.write_script('gh', '''[ "$1" = release ]
src="$FIXTURE/$3"
case "$2" in
    view) cat "$src.json" ;;
    verify) test -z "${DENY_ATTEST:-}" ;;
    verify-asset) cmp "$4" "$src/${4##*/}" && echo "$4" >> "$FIXTURE/attested" ;;
    download)
        if [ "$6" = "--dir" ]; then
            cp "$src"/duplicacy* "$src/SHA256SUMS.txt" "$7/"
        else
            cp "$src/Source code ($7)" "$9"
        fi ;;
    *) exit 25 ;;
esac''')

    def write_script(self, name, body):
        f = self.root / name
        f.write_text('#!/bin/sh\nset -eu\n'+body+'\n')
        f.chmod(0o700)

    def make_release(self, tag):
        folder = self.root / tag
        folder.mkdir()
        lines = []
        for name in sorted(package_names(tag)):
            data = name.encode()
            (folder / name).write_bytes(data)
            line = hashlib.sha256(data).hexdigest()+'  '+name+'\n'
            (folder / (name+'.sha256')).write_text(line)
            lines.append(line)
        (folder/'SHA256SUMS.txt').write_text(''.join(lines))
        for dest, mode in [(folder/'Source code (tar.gz)', 'w:gz'), (self.root/'tag.tar', 'w')]:
            with tarfile.open(dest, mode) as tf:
                entry = tarfile.TarInfo('tag/README')
                entry.size = 3
                tf.addfile(entry, io.BytesIO(b'tag'))
        with zipfile.ZipFile(folder/'Source code (zip)', 'w') as z:
            z.writestr('alternate-root/README', b'tag')
        release = dict(tagName=tag, name=tag, isDraft=False, isPrerelease=False, url='test',
                       body='## Highlights\n## Validation\n## Coverage\n## Operator impact\n',
                       assets=[dict(name=n) for n in names(tag)])
        (self.root/(tag+'.json')).write_text(json.dumps(release))
        return folder

    def invoke(self, action='mirror', ok=True, args=(), **env):
        script = 'mirror-release-assets.sh' if action == 'mirror' else 'verify-release.sh'
        cmd = ['sh',str(SCRIPTS/script),'--tag',self.tag,'--repo','example/repo',
               '--host','fake','--remote-root', str(self.mirror),*args]
        proc = subprocess.run(cmd, env=dict(self.env, **env), capture_output=True, text=True,timeout=30)
        self.assertEqual(proc.returncode == 0, ok, proc.stdout+proc.stderr)
        return proc.stdout+proc.stderr


class Mirror(Fixture):
    def test_transfer_and_idempotent_retry(self):
        for key in ['v9.8.0','latest/v11.0.6']:
            shutil.copytree(self.make_release(Path(key).name), self.mirror/key)
        existing = self.mirror/'latest/v11.0.6'
        old = inspect(existing,'v11.0.6')
        self.invoke(ok=False, FAIL_TRANSFER='1')
        self.assertEqual(inspect(existing,'v11.0.6'),old)
        self.assertFalse((self.mirror/'latest'/self.tag).exists())
        self.assertFalse(list(self.mirror.glob('.incoming-*')))
        self.invoke()
        self.assertEqual(inspect(self.mirror/'archive/v11.0.6','v11.0.6'),old)
        self.assertTrue((self.mirror/'archive/v9.8.0').is_dir())
        self.assertFalse(existing.exists())
        current = self.mirror/'latest'/self.tag
        inode = current.stat().st_ino
        self.invoke()
        self.assertEqual(current.stat().st_ino,inode)
        self.assertIn('Verified v11.0.7',self.invoke('verify'))
        self.assertTrue((self.root/'release-receipts/v11.0.7/receipt.json').is_file())
        (self.mirror/'archive/v11.0.6').rename(existing)
        self.invoke()
        self.assertFalse(existing.exists())

    def test_collision_and_attestation(self):
        self.invoke(ok=False, DENY_ATTEST='1')
        self.assertFalse(self.mirror.exists())
        stage = self.root/self.tag
        shutil.copytree(self.make_release('v11.0.6'), self.mirror/'latest/v11.0.6')
        (self.mirror/'archive/v11.0.6').mkdir(parents=True)
        self.invoke(ok=False,args=['--stage-dir',str(stage)])
        self.assertFalse((self.mirror/'latest'/self.tag).exists())
        self.assertTrue((self.mirror/'latest/v11.0.6').exists())

    def test_unrelated_stage(self):
        (self.root/self.tag/'extra').write_text('unrelated')
        self.invoke(ok=False,args=['--stage-dir',str(self.root/self.tag)])
        self.assertFalse(self.mirror.exists())


    def test_disconnect_after_rename_and_regenerated_source(self):
        original = inspect(self.root / self.tag, self.tag)
        self.invoke(ok=False, FAIL_AFTER_PROMOTE='1')
        saved = self.root / 'release-receipts' / self.tag / 'receipt.json'
        self.assertEqual(json.loads(saved.read_text())['phase'], 'pending')
        self.assertEqual(json.loads(saved.read_text())['sha256'], original)
        target = self.mirror / 'latest' / self.tag
        inode = target.stat().st_ino
        with zipfile.ZipFile(self.root / self.tag / 'Source code (zip)', 'a') as z:
            z.comment = b'regenerated'
        self.invoke()
        self.assertEqual(json.loads(saved.read_text())['phase'], 'verified')
        self.assertEqual(target.stat().st_ino, inode)
        self.assertEqual(inspect(target, self.tag), original)
        self.invoke('verify')

    def test_transfer_retry_uses_original_compression(self):
        original = inspect(self.root / self.tag, self.tag)
        self.invoke(ok=False, FAIL_TRANSFER='1')
        with zipfile.ZipFile(self.root / self.tag / 'Source code (zip)', 'a') as z:
            z.comment = b'regenerated'
        self.invoke()
        self.assertEqual(inspect(self.mirror / 'latest' / self.tag, self.tag), original)

    def test_space_shortage_and_duplicate_leave_last_release_intact(self):
        old = 'v11.0.6'
        shutil.copytree(self.make_release(old), self.mirror / 'latest' / old)
        before = inventory(self.mirror)
        expected = inspect(self.root / self.tag, self.tag)
        old_umask = os.umask(0o077)
        try:
            with self.assertRaisesRegex(ValueError, 'Insufficient NAS space'):
                promote(self.mirror, self.tag, expected, before, io.BytesIO(), 2**63)
        finally:
            os.umask(old_umask)
        self.assertEqual(inventory(self.mirror), before)
        shutil.copytree(self.root / old, self.mirror / old)
        self.invoke(ok=False)
        self.assertFalse((self.mirror / 'latest' / self.tag).exists())
        shutil.rmtree(self.mirror / old)
        self.invoke()
        self.assertEqual(inspect(self.mirror / 'archive' / old, old), before['latest/' + old])

    def test_unattested_substitutions_and_source_mismatch(self):
        stage = self.root / 'external'
        shutil.copytree(self.root / self.tag, stage)
        name = next(iter(package_names(self.tag)))
        data = b'X' * len(name)
        (stage / name).write_bytes(data)
        new_sum = hashlib.sha256(data).hexdigest() + '  ' + name + '\n'
        sidecar = stage / (name + '.sha256')
        sums = stage / 'SHA256SUMS.txt'
        sums.write_text(sums.read_text().replace(sidecar.read_text(), new_sum))
        sidecar.write_text(new_sum)
        inspect(stage, self.tag)
        args = ['--stage-dir', str(stage)]
        self.invoke(ok=False, args=args)
        self.invoke(ok=False, args=args + ['--skip-attestations'])
        self.assertFalse(self.mirror.exists())
        shutil.rmtree(stage)
        shutil.copytree(self.root / self.tag, stage)
        with zipfile.ZipFile(stage / 'Source code (zip)', 'w') as z:
            z.writestr('source/README', b'bad')
        self.invoke(ok=False, args=args)
        self.assertFalse(self.mirror.exists())

    def test_hardlink_rejected(self):
        self.invoke()
        source = self.mirror / 'latest' / self.tag / 'Source code (zip)'
        os.link(source, self.root / 'alias')
        self.invoke('verify', ok=False)
        (self.root / 'alias').unlink()
        self.invoke('verify')


class Verify(Fixture):
    def test_corruption_and_unexpected_entries(self):
        self.invoke()
        folder = self.mirror/'latest'/self.tag
        self.assertEqual(len((self.root/'attested').read_text().splitlines()),7)
        name = next(iter(package_names(self.tag)))
        for data in [b'', b'X'*len(name)]:
            (folder/name).write_bytes(data)
            self.invoke('verify',ok=False)
        shutil.copyfile(self.root/self.tag/name,folder/name)
        source = folder/'Source code (zip)'
        source.write_bytes(b'other')
        self.invoke('verify',ok=False)
        source.unlink()
        source.symlink_to(self.root/self.tag/'Source code (zip)')
        self.invoke('verify',ok=False)
        source.unlink()
        self.invoke('verify',ok=False)
        shutil.copyfile(self.root/self.tag/'Source code (zip)',source)
        (folder/'extra').mkdir()
        self.invoke('verify',ok=False)

    def test_prepublication(self):
        data = json.loads((self.root/(self.tag+'.json')).read_text())
        for tag in ['v10.0.3','v10.0.4']:
            data.update(name=tag,tagName=tag,assets=[dict(name=n) for n in names(tag)],
                        body='## Highlights\n## Validation\n## Coverage')
            if tag=='v10.0.3':
                validate_release(tag,data)
            else:
                with self.assertRaisesRegex(ValueError,'Operator impact'):
                    validate_release(tag,data)
        for tag in ['v11.0.7-rc.3','v11.0','v11x0x7']:
            with self.assertRaises(ValueError):
                names(tag)
        stage = self.root/self.tag
        for n in ['Source code (zip)','Source code (tar.gz)']:
            (stage/n).unlink()
        inspect(stage, self.tag, sources=False)
        (stage/'SHA256SUMS.txt').write_text('bad')
        with self.assertRaises(ValueError):
            inspect(stage,self.tag,sources=False)

    def test_doctor_checks_closed_issue_and_any_comment(self):
        script = (SCRIPTS/'release-doctor.sh').read_text()
        predicate = script.split("jq -e --arg tag \"$TAG\" '")[1].split("'")[0]
        note = self.tag+' release closure complete. NAS mirror: ok Full release verification: passed'
        for state,comments,ok in [('OPEN',[note],False),('CLOSED',[note,'later comment'],True),
                                  ('CLOSED',[],False),('CLOSED',['missing'],False)]:
            data = dict(state=state,comments=[dict(body=c) for c in comments])
            proc = subprocess.run(['jq','-e','--arg','tag',self.tag,predicate],input=json.dumps(data),
                                  capture_output=True,text=True)
            self.assertEqual(proc.returncode==0,ok)


if __name__ == '__main__':
    unittest.main()
