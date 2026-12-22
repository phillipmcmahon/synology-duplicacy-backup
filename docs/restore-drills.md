# Restore Drills

`duplicacy-backup` can now take a restore from planning through execution into
a safe drill workspace. It still does not copy data back to the live source.
That final copy-back remains an operator decision after inspection.

If you are connecting a replacement NAS to existing backup storage for the
first time, start with [new-nas-restore.md](new-nas-restore.md). This guide
assumes the tool is already installed and the selected repository can be read.

The safe pattern is simple:

- restore into a separate drill workspace
- inspect the restored data there
- copy only the intended files back to the live source path

Do not run a first restore directly over `/volume1/homes`, `/volume1/music`,
or any other live source path. A restore drill should prove that the backup can
be read without putting production data at risk.

## Workspace Ownership

Restore commands are designed to run as the operator user when that user can
read the selected repository, config/secrets, and write to the drill
workspace. Object repositories and remote mounted filesystem repositories
normally meet that model through the operator-owned profile plus storage
credentials or mount permissions.

Local filesystem repositories, such as directly attached USB filesystem
storage, are root-protected by design. Use `sudo` for `restore select`,
`restore list-revisions`, and `restore run` against those storage. When the
command is invoked through `sudo` from the operator account, the tool repairs
the drill workspace ownership back to the operator so restored data remains
inspectable.

## Synology permissions in the drill workspace

A directory can show `d---------+` on DSM and still grant access through
an inherited Synology ACL. Applying the numeric mode alone in a Linux
workspace can prevent even the owner from opening the next directory.

Use `restore run` or `restore select` for an inspectable copy. After you
confirm the operation the wrapper reads the revision manifest once with
`duplicacy -no-script cat -r N`. It creates the selected directories,
including empty ones, and any required parents. Duplicacy restores file
data and symbolic links with `-ignore-owner` and `-hash`. Listing, manifest
reads and restores use `-no-script` to disable Duplicacy hooks. The wrapper
excludes directory metadata from this step, then applies the recorded
modification times to selected directories and checks file access.

- Restored directories use `0700`. Ordinary files use `0600`, or `0700`
  if the archive records the owner execute bit. Files and directories in
  the drill are for inspection. These permissions do not recreate DSM ACLs.
- The operator-managed parent of the job keeps its existing permissions.
  The job folder and its reserved `.duplicacy` directory use `0700`.
  The `.duplicacy/preferences` file uses `0600`. A confirmed retry checks
  the repository and storage first, then reapplies those three modes.
  It leaves credential bytes unchanged. A dry run does not repair modes.
- Use a fresh job for each drill. To retry, use a workspace prepared for
  the same storage and repository. Use a new job if a revision number has
  been reused after pruning, since an old job may contain cached metadata.
  A conflicting file, an unsafe link in
  a parent path, or a failed download stops the restore. The wrapper never
  requests `-overwrite` or `-delete`.
- `--path` accepts a relative path or a glob. The wildcard `*` spans
  subdirectories and `?` matches one character. Quote patterns such as
  `'music/2Band/*'`. Filter directives and external filter files are
  not interpreted. An unmatched selection fails before data transfer.
  Dry runs show the command without checking for matches.

For a DSM check, select a known revision and an artist directory with at
least one album. Use your normal account for object storage. In the
reported workspace check the artist, the album and a file. Compare a
restored track with a known good copy of the same revision. An interrupted
or failed run may leave partial data, so check the final result too.

Create the parent `--workspace-root` yourself first, preferably as a Synology
shared folder when DSM visibility matters. The tool preserves that parent
folder and creates the derived restore-job child underneath it with mode
`0700`. Avoid using `sudo` only to work around a bad workspace root; fix the
workspace root ownership or permissions instead.

## UX Model

There are two restore paths:

- `restore select` is the primary operator path. It is revision-first: choose
  a restore point, inspect it or restore from it, review the generated
  commands, then confirm the drill-workspace restore.
- `restore plan`, `restore list-revisions`, and `restore run` are
  the expert and scriptable primitives. Use them when you want step-by-step
  control, automation, or a runbook-friendly recovery procedure.

The picker sits on top of the explicit commands rather than replacing them.
That keeps emergency procedures copyable and avoids hidden live-data actions.

`restore list-revisions` uses a temporary workspace by default.
If you pass `--workspace`, the job must already contain
`.duplicacy/preferences`. Before reading revisions from an existing job,
the wrapper checks the repository path, storage, preference name and
snapshot ID. Listing leaves credential bytes and permissions unchanged.

`restore select` reads the manifest for inspection and selection so
symbolic links and empty directories appear alongside files. Selecting
every visible entry keeps the scope of the visible tree. To restore the
whole revision, use action 2 without `--path-prefix`. The picker shows
paths until you leave it. The final review shows the actual workspace
and replayable commands before you confirm.

The wrapper removes duplicate and nested selections, checks them against
one manifest after confirmation and runs each distinct path separately.
If a transfer fails or you interrupt it, the report identifies the
incomplete path. The wrapper tries to make new regular files readable and
to preserve permissions on existing files. It skips unsafe links and
replacements and reports any repair failure. Avoid concurrent changes to a
job. Inspect the result before retrying or copying anything back.

Use `q` to cancel at restore-select text prompts or inside the tree picker.
Answering no at the final confirmation exits without restoring. `Ctrl-C`
remains an emergency interrupt if a process is already running; it is not the
normal exit path. If `Ctrl-C` is used during an active restore, the wrapper
cancels the running Duplicacy process, leaves the drill workspace in place,
does not delete partially restored data, and reports completed paths plus the
active path so the operator knows what remains to inspect or rerun.

## Start Here

Pick the storage entry whose copy you want to test. The examples below
use an existing NAS with a configured source. On a replacement NAS
without a source, start with [revision listing](new-nas-restore.md).

### S3 API restore

Run these commands without `sudo` from the account that owns the profile.
Use `onsite-garage` for the local Garage example or substitute
`offsite-storj` for the remote S3 gateway. Check that the operator can
write to the existing `/volume1/restore-drills` share outside the source.

```bash
duplicacy-backup config explain --storage onsite-garage homes
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup restore list-revisions --storage onsite-garage homes
```

For a guided drill, choose a revision, inspect the contents and select
a known file. Review the destination before confirming.

```bash
duplicacy-backup restore select --storage onsite-garage --workspace-root /volume1/restore-drills homes
```

For a command-line drill, replace `2403` and `docs/readme.md` with a
revision and a path from that repository. Preview the command, then
run it interactively. The preview does not check whether the file exists.

```bash
duplicacy-backup restore plan --storage onsite-garage homes
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path docs/readme.md --workspace-root /volume1/restore-drills --dry-run homes
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path docs/readme.md --workspace-root /volume1/restore-drills homes
```

Open the restored file in the reported job folder and compare it with a
known good copy from that revision. When testing the offsite copy, list
its own revisions first. The same number can refer to different backups.

```bash
duplicacy-backup restore list-revisions --storage offsite-storj homes
duplicacy-backup restore select --storage offsite-storj homes
```

### Protected local filesystem restore

Use `sudo` for commands that read the protected USB repository. You can
explain the configuration and plan a restore as the operator.

```bash
duplicacy-backup config explain --storage onsite-usb homes
sudo duplicacy-backup config validate --storage onsite-usb homes
sudo duplicacy-backup health status --storage onsite-usb homes
sudo duplicacy-backup restore select --storage onsite-usb homes
```

For a command-line drill, substitute your revision and file path.

```bash
duplicacy-backup restore plan --storage onsite-usb homes
sudo duplicacy-backup restore list-revisions --storage onsite-usb homes
sudo duplicacy-backup restore run --storage onsite-usb --revision 2403 --path docs/readme.md homes
```

### Review the restore plan

`restore plan` shows the resolved storage, suggested job folder and commands
for listing and restoring. Check the revision, path and destination before
using a generated command. The examples in the plan include `--yes`,
which skips confirmation.

For a new workspace, `restore run` writes `.duplicacy/preferences` using
snapshot ID `data` and, where needed, keys from the label secrets file.
For a prepared workspace, it checks the existing preferences. Use a fresh
workspace if you changed credentials or moved the job folder. Keep the
preferences private and exclude them from any copy back to the live share.

For a fully manual Duplicacy drill, use Duplicacy's normal password and key
handling. The same key names used in `[storage.<name>.keys]`, such as `s3_id`
and `s3_secret`, are the keys Duplicacy expects.

Primary Duplicacy references:

- [restore to a different folder or computer](https://github.com/gilbertchen/duplicacy/wiki/Restore-to-a-different-folder-or-computer)
- [restore command](https://github.com/gilbertchen/duplicacy/wiki/restore)
- [init command](https://github.com/gilbertchen/duplicacy/wiki/init)
- [managing passwords](https://github.com/gilbertchen/duplicacy/wiki/Managing-Passwords)

## Drill Workspace

For restore execution, the wrapper prepares the drill workspace for you. When
`--workspace` is omitted, it derives a predictable path from the restore job:

```text
/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>
```

For example:

```text
/volume1/restore-drills/homes-onsite-usb-20260424-070000-rev3
```

This default does not depend on `source_path`. `source_path` is only used as
live-source and copy-back context when it is configured.

Use `--workspace-root` when you want the tool to keep the predictable
restore-job folder name but place it under a root you choose. Create the
parent first, ideally as a shared folder in DSM. Grant the operator write
access for API restores. This example uses the protected USB repository.

```bash
sudo duplicacy-backup restore run \
  --storage onsite-usb \
  --revision 2403 \
  --workspace-root /volume1/restore-drills \
  --path 'phillipmcmahon/code/*' \
  --yes homes
```

That command derives a workspace such as:

```text
/volume1/restore-drills/homes-onsite-usb-20260424-070000-rev2403
```

Use `--workspace-template` when you want the derived child folder to include a
different set of restore metadata. The template controls only one folder name
below the root; it cannot contain `/` or `\`. Supported variables are:

- `{label}`
- `{storage}`
- `{snapshot_timestamp}`
- `{revision}`
- `{run_timestamp}`

Variable values are sanitised before they become folder names. Spaces,
punctuation outside `.`, `_`, and `-`, and non-ASCII characters are replaced
with `_` so restore workspaces stay portable and path-safe.

For example, this lets you recover the same snapshot id from multiple storage entries
without clobbering prior drills:

```bash
sudo duplicacy-backup restore run \
  --storage onsite-usb \
  --revision 2403 \
  --workspace-root /volume1/restore-drills \
  --workspace-template '{label}-rev{revision}-{storage}-{run_timestamp}' \
  --path 'phillipmcmahon/code/*' \
  --yes homes
```

You can also make those naming defaults part of the label config:

```toml
[restore]
workspace_root = "/volume1/restore-drills"
workspace_template = "{label}-rev{revision}-{storage}-{run_timestamp}"
```

Command-line flags win over config defaults. Use `--workspace` only when you
want one exact path rather than a derived child name.

Use `--workspace` only when you want to provide the exact workspace path
yourself. `--workspace` cannot be combined with `--workspace-root` or
`--workspace-template`.

When you use `--workspace-root`, the tool preserves the existing root folder
permissions and creates or permissions only the derived restore-job child
folder. This lets `/volume1/restore-drills` remain a DSM-visible shared-folder
root while each job stays isolated below it. If you use `--workspace` and point
it directly at `/volume1/restore-drills`, that path is the workspace itself and
the tool may prepare or permission that exact folder.

Create a new, empty folder outside the live source tree only if you want to pin
the exact workspace name yourself with `--workspace`:

```bash
sudo mkdir -p /volume1/restore-drills/homes-onsite-usb
sudo chown "$(id -un):users" /volume1/restore-drills/homes-onsite-usb
cd /volume1/restore-drills/homes-onsite-usb
```

Restore execution creates the job workspace as the user running the command.
When the command is invoked through `sudo` from the operator account, ownership
of the job workspace is repaired back to the operator after preparation and
after restore execution. Keep restore inspection under that operator account
unless you deliberately change ownership for a manual drill. The parent
`--workspace-root` remains operator-managed.

If you are preparing the workspace manually instead, initialise this folder as
a temporary Duplicacy repository that points at the same storage used by the
backup storage:

```bash
duplicacy init data "/volumeUSB2/usbshare/duplicacy/homes"
```

For S3-compatible storage, use the full `storage` value from the label config:

```bash
duplicacy init data "s3://EU@gateway.storjshare.io/bucket-id/homes"
```

This prepares the drill workspace for manual Duplicacy use. If Duplicacy
reports that the storage is not initialised, stop and re-check the selected
storage name and storage value before continuing. `restore run` refuses to use the
live source path, refuses workspaces inside the live source tree, and refuses
non-empty unprepared workspaces.
During execution, `restore run` prints coloured status/progress to stderr,
including workspace preparation and the active restore operation. The final
restore report remains on stdout so it is still easy to save or paste into an
incident record. On success, the report keeps Duplicacy totals and suppresses
per-chunk and per-file download lines. On failure, it keeps Duplicacy
diagnostic lines when they are emitted; if Duplicacy fails without useful
detail, the report says so explicitly instead of showing unrelated tail output.
If an active restore is interrupted with `Ctrl-C`, the drill workspace is
retained. No automatic cleanup is performed because deleting partially restored
data could remove useful evidence during a recovery. Inspect the workspace, then
rerun the restore or remove the workspace manually when it is no longer useful.

## Choose A Restore Point

List available backup revisions with the wrapper:

```bash
sudo duplicacy-backup restore list-revisions --storage onsite-usb homes
```

Choose a revision that matches the recovery point you want to prove. Health
status also shows the latest known revision and age, which is useful for
confirming that the repository is current before a drill.

If you prefer the guided operator flow, use the picker:

```bash
sudo duplicacy-backup restore select --storage onsite-usb homes
```

The picker prints the exact primitive command or commands that will be used for
restore actions. It still asks for confirmation before any restore is
performed. At the restore-point prompt, enter the displayed choice number, or
type a revision ID with an `r` prefix such as `r21`. In the tree picker:

- use the arrow keys to move through the snapshot tree
- use `Right` to expand directories
- use `Left` to collapse directories or move back up
- use `Space` to select or clear the current file or subtree
- use `Tab` to switch between the tree and the primitive detail pane
- use `g` to continue with the current selection and generate the restore commands
- use `q` to cancel selection or quit inspection

The text prompts before the picker also accept `q` to cancel cleanly before
workspace preparation or restore execution. The guided flow prints progress
while loading restore points and revision contents. Once you confirm a restore
action, restore progress is printed to stderr while the final restore report
remains on stdout.

By default, restore actions use a workspace named from the selected restore
point, for example
`/volume1/restore-drills/homes-onsite-usb-20260424-070000-rev3`. That gives
the drill workspace an obvious link back to the restore point the operator
chose. Pass `--workspace-root` when you want that derived folder under a
specific shared-folder root. Pass `--workspace-template` when you want the
derived folder to use a different mix of label, storage, revision, snapshot, and
run timestamp metadata. Pass `--workspace` explicitly only when you want to pin
the flow to one exact drill directory.

The common restore shapes are:

- inspect only: choose `Inspect revision contents only`, browse, then press `q`
- full restore: choose `Restore the full revision into the drill workspace`
- one file: move to the file, toggle it with `Space`, then press `g`
- one directory subtree: move to the directory, toggle it with `Space`, then press `g`; the picker generates a pattern such as `phillipmcmahon/code/*`
- several files or subtrees: keep moving and toggling items, then press `g`
- known subtree: start from `--path-prefix <path>` when you already know a useful branch

For large repositories, start from a useful subtree:

```bash
sudo duplicacy-backup restore select --storage onsite-usb --path-prefix phillipmcmahon/code homes
```

## NAS Permission Smoke Check

If `/volume1/restore-drills` is a Synology shared folder, validate the
shared-folder root before and after a small restore drill:

```bash
stat -c '%a %U:%G %n' /volume1/restore-drills
sudo duplicacy-backup restore run \
  --storage onsite-usb \
  --revision <revision> \
  --workspace-root /volume1/restore-drills \
  --path "relative/file/or/pattern" \
  --yes \
  homes
stat -c '%a %U:%G %n' /volume1/restore-drills
find /volume1/restore-drills -maxdepth 1 -type d -name '<label>-<storage>-*' -print
# Example for homes/onsite-usb:
find /volume1/restore-drills -maxdepth 1 -type d -name 'homes-onsite-usb-*' -print
```

The two `stat` lines for `/volume1/restore-drills` should match. The derived
job folder beneath it is expected to be prepared for restore use and may have
stricter permissions owned by the user that ran the restore.

## Full Restore Drill

Check free space and choose one command. Replace `2403` with a revision
from that repository. Omitting `--path` restores the whole revision after
you confirm the destination.

```bash
# S3 API
duplicacy-backup restore run --storage onsite-garage --revision 2403 homes
```

```bash
# Protected local filesystem
sudo duplicacy-backup restore run --storage onsite-usb --revision 2403 homes
```

Because the drill workspace starts empty, avoid `-overwrite` and `-delete`.
Those flags are useful in some Duplicacy workflows, but they are not needed
for a safe first restore drill. The wrapper uses Duplicacy's `-ignore-owner`
flag automatically so non-root drills do not fail while replaying archived
UID/GID metadata into the workspace.

After the restore completes, change into the reported job folder and inspect the tree.

```bash
find . -maxdepth 3 -type f | head
du -sh .
```

Open a few representative files, confirm accessibility and modes where they
matter, and record the revision that was successfully restored.

## Selective Restore Drill

Pass a quoted file name or glob relative to the snapshot root. For a
single file or an entire subtree, respectively, use commands like these.

```bash
# S3 API
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path 'phillipmcmahon/Documents/tax.pdf' homes
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path 'phillipmcmahon/Music/*' homes

# Protected local filesystem
sudo duplicacy-backup restore run --storage onsite-usb --revision 2403 --path 'phillipmcmahon/Documents/tax.pdf' homes
sudo duplicacy-backup restore run --storage onsite-usb --revision 2403 --path 'phillipmcmahon/Music/*' homes
```

The glob matches the entire path. Both `*` and `?` can match a slash.
Leave off the live NAS prefix such as `/volume1/homes/`. Omit `--path`
only when you want the full revision. Blank `--path` or `--path-prefix`
values are rejected. In a single-quoted `--path`, use `\*`, `\?` and
`\\` to match a literal asterisk, question mark or backslash. For example,
`--path 'Band\?/*'` selects only the directory named `Band?`.
Use the name directly with `--path-prefix 'Band?'` or the picker.

If a filename or a symbolic link target contains the replacement
character U+FFFD, the manifest cannot distinguish it from an invalid byte
sequence. Select an unaffected subtree. A matching ambiguous name stops
the drill before transfer. For future revisions, correct the source name
and take another backup.

If a script previously passed Duplicacy filters to `--path`, replace them
with relative paths or globs. For example, replace `'i:^docs/.*$'` with
`'docs/*'`. The wrapper treats prefixes such as `i:`, `e:`, `+`, `-` and
`@` as path text. To choose several subtrees, press `Space` on each in
the picker and press `g` to review the commands before confirmation.

## Copy Back Deliberately

The wrapper stops at the drill workspace. Check the restore result and
open representative files before copying anything. Choose the specific
file or subtree. Never copy the whole job, which contains storage
credentials. Run the preview and any subsequent copy as the same account.

```bash
src='/volume1/restore-drills/homes-onsite-usb-20260424-070000-rev3/phillipmcmahon/Documents/tax.pdf'
dst='/volume1/homes/phillipmcmahon/Documents/tax.pdf'
rsync -rt --dry-run --checksum --itemize-changes -- "$src" "$dst"
```

Review each proposed change. The checksum comparison reads matching-size
files and detects differences even if their timestamps are identical. To
copy only after review, repeat the same command without `--dry-run`.
For a directory, a trailing slash on the source selects its contents.

- **Symbolic links** are skipped by `-rt`. Review links and targets in the
  selected tree first. If the destination needs the links, add
  `--links --safe-links` to the preview and review it again. This copies
  links as links and skips absolute targets and targets outside the
  transfer tree. Avoid `--copy-links`, which follows the link targets.
- **Permissions** need a separate check. These options do not request
  preservation of owner, group, ACLs or permission bits. Existing files
  normally keep their permissions. A new file or directory can still
  receive the restrictive drill mode, subject to the receiving account's
  umask and the destination's default ACL. The preview cannot prove DSM
  inheritance.
- **After copying**, check the owner and effective ACL in DSM File Station.
  Verify that the intended account can open the result, including the
  media service account when applicable. Use the destination share's ACL
  policy for corrections. Avoid recursive permission changes on the live
  share.

See the [rsync manual](https://download.samba.org/pub/rsync/rsync.1)
for `--checksum`, `--perms`, `--links` and `--safe-links`.

## Drill Checklist

- Confirm the label and storage with `config explain`.
- On an existing NAS, confirm `config validate` and `health status` before
  restoring.
- On a replacement NAS where `source_path` is not configured yet, confirm
  repository access with `restore list-revisions` before restoring.
- Use `restore run` for wrapper-managed drill execution. Use Duplicacy `init`
  only when you are deliberately running a fully manual Duplicacy drill.
- Use snapshot ID `data` for backups made through the wrapper. The label
  selects the configuration and does not change the snapshot ID.
- Use `restore list-revisions` to choose a revision.
- Restore only into the drill workspace.
- Inspect restored data before copying anything back.
- Use `rsync --dry-run` before any live copy-back step.
- Record the label, storage, revision, restored paths, and outcome.

## Current Boundary

`duplicacy-backup restore run` prepares or reuses a drill workspace and
runs the filtered restore only inside that workspace. It
refuses to use the live source path, refuses source-child workspaces, and does
not copy restored data back. That keeps the wrapper useful for actual restore
drills without turning it into an unreviewed live-data mutation tool.

`duplicacy-backup restore select` is intentionally one step more conservative:
it keeps inspect-only read-only, and for restore actions it still shows the
explicit restore commands and requires confirmation before `restore run`
prepares the drill workspace. Any future command that automates
copy-back into live data should be designed as a separate capability with its
own safety review.
