#!/bin/sh
# Run on Linux as an ordinary user with Duplicacy 3.3.1 and Python 3 on PATH.
# Supply a compiled test wrapper, or omit it for a temporary Go overlay build.
# The overlay replaces only the DSM probe in this disposable test binary.
set -eu
[ "$(uname -s)" = Linux ] && [ "$(id -u)" != 0 ] && [ "$#" -le 1 ] || {
    echo "Run unprivileged on Linux: $0 [path-to-test-wrapper]" >&2
    exit 2
}
umask 077
work=$(mktemp -d /tmp/duplicacy-permissions.XXXXXXXX)
trap 'chmod -R u+rwX "$work" && rm -rf -- "$work"' EXIT
trap 'exit 130' HUP INT TERM

if [ "$#" -eq 1 ]; then
    wrapper=$(realpath -- "$1")
else
    project=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
    wrapper="$work/duplicacy-backup"
    cat >"$work/probe.go" <<'GO'
package main

func init() { isSynologyDSM = func() bool { return true } }
GO
    python3 - "$project" "$work" <<'PY'
import json, sys
from pathlib import Path
project, work = map(Path, sys.argv[1:])
extra = project / "cmd/duplicacy-backup/smoke_platform.go"
(work / "overlay.json").write_text(json.dumps({"Replace": {str(extra): str(work / "probe.go")}}))
PY
    (cd "$project" && GOPROXY=off go build -mod=readonly -overlay="$work/overlay.json" \
        -o "$wrapper" ./cmd/duplicacy-backup)
fi

python3 -B "$(dirname -- "$0")/smoke-integrity.py" "$wrapper"
python3 - "$work" "$wrapper" <<'PY'
import datetime
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys

root, wrapper = map(Path, sys.argv[1:])
binary = shutil.which("duplicacy")
if not binary:
    sys.exit("Put the released Duplicacy executable on PATH.")
source, store = root / "source", root / "store"
config = root / "config/duplicacy-backup"
for folder in (source, store, config, root / "home", root / "state"):
    folder.mkdir(parents=True)
env = dict(PATH=str(Path(binary).absolute().parent) + ":/usr/bin:/bin", HOME=str(root / "home"),
           XDG_CONFIG_HOME=str(config.parent), XDG_STATE_HOME=str(root / "state"),
           TMPDIR=str(root), TZ="UTC")
# Exercise the mounted storage policy using a local temporary directory.
(config / "music-backup.toml").write_text(f'''label = "music"
source_path = "{source}"

[storage.test]
location = "remote"
storage = "{store}"
''')


def check(ok, message):
    if not ok:
        sys.exit("FAIL | " + message)


def run(*args, stdin=subprocess.DEVNULL, expect_conflict=False, failure=None):
    result = subprocess.run(args, cwd=source, env=env, stdin=stdin, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, text=True, timeout=90)
    if failure is not None:
        check(result.returncode != 0 and failure in result.stdout, result.stdout)
    elif expect_conflict:
        check(result.returncode == 1 and "Failed" in result.stdout,
              "Expected Duplicacy to reject the changed file. Output follows\n" + result.stdout)
        check(any(track.name in line and "already exists" in line for line in result.stdout.splitlines()),
              "Missing the file-specific conflict diagnostic\n" + result.stdout)
    else:
        check(result.returncode == 0, result.stdout)
    return result.stdout


check("3.3.1" in run("duplicacy", "-h"), "Expected Duplicacy CLI 3.3.1")
album = Path("2Band/Greatest Hits")
disc = album / "Disc 1"
track = disc / "01 - Sample.dsf"
empty = album / "Empty"
link = disc / "Shortcut"
sibling = Path("2Band/Other album/02.flac")
outside = Path("Other artist/03.flac")
stamp = int(datetime.datetime(1977, 11, 4, 4, 12, 17, tzinfo=datetime.timezone.utc).timestamp())
early, late = Path("first"), Path("second")
literal = Path("Band?/A Band With Spaces/Ålbum*/song?.flac")
nearby = Path("BandX/A Band With Spaces/Ålbum*/songX.flac")
for relative in (track, sibling, outside, early, late, literal, nearby):
    path = source / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(str(relative).encode())
(source / empty).mkdir()
(source / link).symlink_to(track.name)
for path in source.rglob("*"):
    os.utime(path, (stamp, stamp), follow_symlinks=False)

run("duplicacy", "-no-script", "init", "data", str(store))
run("duplicacy", "-no-script", "backup")
# Quick backup reuses the unchanged file content and records the new modes.
# An inaccessible empty directory has no descendants to miss. Verify that
# both zero modes really reached the archive before testing the wrapper.
(source / track).chmod(0)
(source / early).chmod(0)
(source / empty).chmod(0)
(source / album).chmod(0o500)
run("duplicacy", "-no-script", "backup")
doc = json.loads(run("duplicacy", "-no-script", "cat", "-r", "2"))
entries = {entry["path"]: entry for entry in doc["files"]}
for name in (str(early), str(track), str(empty) + "/"):
    check(entries[name]["mode"] & 0o777 == 0, "Missing archived mode 000 for " + name)
(source / track).chmod(0o600)
(source / early).chmod(0o600)
(source / empty).chmod(0o700)


def fingerprint():
    result = {}
    for path in source.rglob("*"):
        info = path.lstat()
        payload = os.readlink(path) if path.is_symlink() else path.read_bytes() if path.is_file() else None
        result[path] = info.st_mode, info.st_mtime_ns, payload
    return result


def check_metadata(path, mode):
    info = path.lstat()
    check(stat.S_IMODE(info.st_mode) == mode, f"Expected mode {mode:04o} on {path}")
    check(info.st_mtime == stamp, f"Expected the original timestamp on {path}")


def check_reused_workspace(dest, command):
    admin = dest / ".duplicacy"
    prefs = admin / "preferences"
    paths = (dest, admin, prefs)
    old_modes = (0o755, 0o770, 0o660)
    private_modes = (0o700, 0o700, 0o600)
    # Synthetic keys and different formatting expose even a silent rewrite.
    data = json.loads(prefs.read_bytes())
    data[0]["keys"] = {"smoke_test": "synthetic-only"}
    original = json.dumps(data, indent=3).encode()
    prefs.write_bytes(original)
    for path, mode in zip(paths, old_modes):
        path.chmod(mode)

    def verify(expected):
        for path, mode in zip(paths, expected):
            check(stat.S_IMODE(path.lstat().st_mode) == mode, f"Expected mode {mode:04o} on {path}")
        check(prefs.read_bytes() == original, "Reused workspace preferences changed")

    verify(old_modes)
    preview = run(*command[:-1], "--dry-run", command[-1])
    check("workspace preparation and restore command were not executed" in preview,
          "Expected a dry-run preview")
    verify(old_modes)
    run(*command)
    verify(private_modes)
    print("PASS | dry-run preserved legacy modes, confirmed restore tightened them without changing preferences")


before = fingerprint()
for kind in ("full", "album", "scoped", "empty-only"):
    dest = root / kind
    options = ["--storage", "test", "--workspace", str(dest)]
    if kind == "scoped":
        # Use the real terminal-only selection path. Choose the entire artist.
        master, slave = os.openpty()
        try:
            os.write(master, b"r2\n2\ny\n")
            run(wrapper, "restore", "select", *options, "--path-prefix", "2Band", "music", stdin=slave)
        finally:
            os.close(master)
            os.close(slave)
    else:
        if kind != "full":
            selected = empty if kind == "empty-only" else album
            options.extend(["--path", str(selected) + "/*"])
        command = [wrapper, "restore", "run", *options, "--revision", "2", "--yes", "music"]
        run(*command)
    check(fingerprint() == before, "The source changed")
    check_metadata(dest / empty, 0o700)
    check((dest / empty).is_dir() and not list((dest / empty).iterdir()), "Expected an empty directory")
    if kind == "empty-only":
        check(list((dest / album).iterdir()) == [dest / empty], "Unselected album entries restored")
        check(not any(os.path.lexists(dest / p) for p in (sibling.parent, outside.parent)),
              "Empty directory selection included siblings")
        print("PASS | empty directory alone, mode 0700 and original timestamp")
        continue
    check_metadata(dest / album, 0o700)
    check_metadata(dest / track, 0o600)
    check(os.access(dest / track, os.R_OK), f"{kind} left the track missing or unreadable")
    check((dest / track).read_bytes() == (source / track).read_bytes(), "Track content differs")
    check(os.readlink(dest / link) == track.name, "Symbolic link changed")
    for other, included in ((sibling, kind != "album"), (outside, kind == "full")):
        if included:
            check((dest / other).read_bytes() == (source / other).read_bytes(), f"Missing content for {other}")
            check((dest / other).stat().st_mtime == stamp, f"Changed timestamp for {other}")
        else:
            check(not os.path.lexists(dest / other.parent), f"{kind} restored an unselected sibling")
    print("PASS |", kind, "| readable data, original file time, empty directory, link, scope and unchanged source")
    if kind == "album":
        check_reused_workspace(dest, command)
        check_metadata(dest / album, 0o700)
        check_metadata(dest / track, 0o600)
        original = (source / track).read_bytes()
        check((dest / track).read_bytes() == original, "Repeat restore changed the file")
        changed = b"!" + original[1:]
        (dest / track).write_bytes(changed)
        os.utime(dest / track, (stamp, stamp))
        run(*command, expect_conflict=True)
        check((dest / track).read_bytes() == changed, "Conflicting file overwritten")
        check(fingerprint() == before, "The repeat restore changed the source")
        print("PASS | file-specific 'already exists' error, same size and time, conflicting bytes preserved")

def drill(name, *args, revision="2", failure=None):
    return run(wrapper, "restore", "run", "--storage", "test", "--workspace", str(root / name),
               "--revision", revision, "--yes", *args, "music", failure=failure)


drill("blank", "--path", "", failure="--path requires a value")
check(not (root / "blank").exists(), "An empty path created a workspace")
drill("missing", revision="39", failure="snapshot does not exist")
print("PASS | blank option refused, missing revision correctly identified")

master, slave = os.openpty()
try:
    os.write(master, b"r2\n2\ny\n")
    result = run(wrapper, "restore", "select", "--storage", "test", "--workspace", str(root / "literal"),
                 "--path-prefix", "Band?", "music", stdin=slave)
finally:
    os.close(master)
    os.close(slave)
check(r"Band\?/*" in result, "Scoped replay command is missing escaped question mark")
drill("replay", "--path", r"Band\?/*")
drill("exact", "--path", r"Band\?/A Band With Spaces/Ålbum\*/song\?.flac")
for name in ("literal", "replay", "exact"):
    dest = root / name
    check((dest / literal).read_bytes() == (source / literal).read_bytes(), "Missing literal artist")
    check({p.name for p in dest.iterdir()} == {".duplicacy", "Band?"}, "Unselected artist restored")
drill("wild", "--path", "Band?/*")
check(all((root / "wild" / item).is_file() for item in (literal, nearby)), "Explicit glob missed artist")
print("PASS | literal wildcard names, scoped replay, Unicode and intentional glob")

drill("partial", "--path", "second")
conflict = root / "partial" / late
conflict.write_bytes(b"xxxxxx")
conflict.chmod(0o400)
drill("partial", failure="already exists")
check_metadata(root / "partial" / early, 0o600)
check((root / "partial" / early).read_bytes() == (source / early).read_bytes(), "Unreadable partial file")
check(conflict.read_bytes() == b"xxxxxx" and stat.S_IMODE(conflict.stat().st_mode) == 0o400,
      "The failed job changed an existing conflict")
print("PASS | failure left a new mode 000 file accessible and preserved the existing conflict")

other = root / "other-store"
other.mkdir()
(config / "photos-backup.toml").write_text((config / "music-backup.toml").read_text()
                                          .replace('label = "music"', 'label = "photos"')
                                          .replace(str(store), str(other)))
run(wrapper, "restore", "list-revisions", "--storage", "test", "--workspace", str(root / "partial"),
    "photos", failure="preferences do not match")
check(before == fingerprint(), "The additional drills changed the source")
print("PASS | wrong storage rejected during listing before reading any revisions")

# Create a separate revision with an ambiguous name for the scope test.
(source / "Bad�").mkdir()
(source / "Bad�" / "file").write_bytes(b"test")
run("duplicacy", "-no-script", "backup")
before = fingerprint()
drill("good", "--path", "2Band/*", revision="3")
check((root / "good" / track).is_file(), "Ambiguous sibling blocked a valid subtree")
drill("ambiguous", revision="3", failure="ambiguous filename")
check(before == fingerprint(), "The encoding drills changed the source")
print("PASS | ambiguous names isolated to the matching scope")
PY
