"""Exercise Duplicacy's real check exit codes in a completely disposable store."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


def require(condition, evidence):
    if not condition:
        raise SystemExit("FAIL | " + str(evidence))


def smoke(root, wrapper):
    repo, store, config = root / 'repo', root / 'store', root / 'config/duplicacy-backup'
    for folder in (repo, store, config, root / 'home', root / 'state'):
        folder.mkdir(parents=True)
    env = dict(PATH=str(Path(shutil.which('duplicacy')).resolve().parent) + ':/usr/bin:/bin',
               HOME=str(root / 'home'), XDG_CONFIG_HOME=str(config.parent),
               XDG_STATE_HOME=str(root / 'state'), TMPDIR=str(root), TZ='UTC')
    (config / 'music-backup.toml').write_text(f'''label = "music"
source_path = "{repo}"
[storage.test]
location = "remote"
storage = "{store}"
''')
    (repo / 'music').write_bytes(os.urandom(1024000))
    for command in [['init', 'data', str(store)], ['backup']]:
        subprocess.run(['duplicacy', '-no-script', *command], cwd=repo, env=env,
                       check=True, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, timeout=90)
    chunk = max((p for p in (store / 'chunks').rglob('*') if p.is_file()),
                key=lambda p: p.stat().st_size)
    original = chunk.read_bytes()
    require(len(original) > 16384, "No synthetic data chunk found")

    def check(depth, success):
        cmd = [wrapper, 'health', 'verify', '--storage', 'test', '--json-summary']
        if depth == 'chunks':
            cmd.append('--chunks')
        result = subprocess.run(cmd + ['music'], cwd=repo, env=env,
                                stdin=subprocess.DEVNULL, capture_output=True, timeout=90, text=True)
        require(result.stdout.startswith('{'), result)
        report = json.loads(result.stdout)
        require(report['verification_depth'] == depth and report['verification_passed'] == success, report)
        if success:
            require(result.returncode in (0, 1) and report['passed_revision_count'] == 1, report)
            if depth == 'chunks':
                require(report['verified_chunks'] > 0 and report['verification_cache'] == 'fresh', report)
        else:
            require(result.returncode == 2 and report['status'] == 'unhealthy' and report['failure_codes'], report)
            require(('reported corrupt' if depth == 'chunks' else 'Zero-byte chunks')
                    in result.stdout, report)
        print(f"PASS | {chunk.stat().st_size} bytes | {depth} | passed={success}, exit={result.returncode}")
        return report

    def restore(name, success):
        dest = root / name
        cmd = [wrapper, 'restore', 'run', '--storage', 'test', '--workspace', str(dest),
               '--revision', '1', '--path', 'music', '--yes', 'music']
        result = subprocess.run(cmd, cwd=repo, env=env, stdin=subprocess.DEVNULL,
                                capture_output=True, timeout=90, text=True)
        if success:
            require(result.returncode == 0 and
                    (dest / 'music').read_bytes() == (repo / 'music').read_bytes(), result)
        else:
            require(result.returncode == 1 and 'chunk' in (result.stdout + result.stderr).lower(), result)
        print(f"PASS | {name} | restore exit={result.returncode}")

    check('references', True)
    previous = check('chunks', True)['last_successful_chunk_verify_at']
    chunk.write_bytes(original[:128])
    check('references', True)
    require(check('chunks', False)['last_successful_chunk_verify_at'] == previous,
            'Failure advanced last successful deep check')
    restore('truncated', False)
    chunk.write_bytes(b'')
    check('references', False)
    chunk.write_bytes(original)
    check('chunks', True)
    restore('recovered', True)


if __name__ == '__main__':
    require(os.getuid() and len(sys.argv) == 2, "Supply a Linux test binary as a non-root user")
    with tempfile.TemporaryDirectory() as work:
        smoke(Path(work), Path(sys.argv[1]).resolve(strict=True))
