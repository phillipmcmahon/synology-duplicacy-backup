# Troubleshooting

Use this guide when a scheduled task, health check, update, or notification
does something surprising and you need the next useful diagnostic step.

The entries are intentionally short. They explain the likely meaning, suggest
the safest next action, and link back to the source-of-truth docs rather than
repeating the full operating model here.

## First Checks

Start with the exact label and storage from the failed output. Most commands are
storage-scoped, so checking the wrong storage can make a real problem look
inconsistent.

For an S3 API failure, check the endpoint and profile as the operator.
Substitute the affected storage name, such as `offsite-storj`, if needed.

```bash
duplicacy-backup config explain --storage onsite-garage homes
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup diagnostics --storage onsite-garage homes
```

Check the URL, bucket, prefix and the keys for that storage name. If a
read succeeds but prune fails, check the API permissions for the changes
prune requests. Running the same check under `sudo` cannot grant additional
bucket permissions. For a [protected local path](#repository-access-requires-sudo),
use `sudo` for validation and health checks.

If the problem came from Synology Task Scheduler, also read the task's captured
standard output/error. Scheduler status tells you whether the command exited
successfully; the command output tells you why.

## Scheduled Task Failed but Health Is Healthy

`health status` reports visible revisions, freshness and local state for the
selected label and storage. A scheduler can report a failed job while the
last completed revision is still recent. Compare the command, target and
timestamps in the task output with the matching runtime log.

Read the failed job's `--json-summary` output if available. An incomplete
backup can create a revision while omitting inaccessible files. Check
`skipped_files` and `skipped_directories`, inspect the source permissions
and run a fresh backup before resuming retention. Files excluded by the
configured filters do not count as access failures. A maintenance job can
also fail with `failed_deletions` even if a subsequent health check passes.

When chaining separate backup and prune jobs, require the backup to exit
successfully before starting prune.

See also:

- [Workflow and scheduling](workflow-scheduling.md)
- [Operator cheat sheet](cheatsheet.md#health-checks)
- [Operations](operations.md#synology-task-scheduler)

## Repository Access Is Not Initialized

`Repository Access : Not initialized` means the selected storage value was
reachable, but the repository does not yet exist there for that label and
storage entry. An `Invalid` result can also indicate a failed connection or
unreadable storage.

Confirm the storage name and full `storage` value before initialising any
repository. `config validate` only reads the repository. If an existing
backup was expected, check the endpoint, bucket and prefix first.

See also:

- [Configuration and secrets](configuration.md#output-model)
- [Operator cheat sheet](cheatsheet.md#config-commands)

## Repository Access Requires Sudo

`Repository Access : Requires sudo` means the selected storage uses path-based
local repository storage. Backups write local repository chunk and snapshot
metadata as root so ordinary users cannot inspect or mutate backup internals
outside the tool's policy boundary.

Run the same validation, health diagnostic, or integrity check through `sudo`
from the operator account:

```bash
sudo duplicacy-backup config validate --storage <storage> <label>
sudo duplicacy-backup health status --storage <storage> <label>
sudo duplicacy-backup health doctor --storage <storage> <label>
sudo duplicacy-backup health verify --storage <storage> <label>
```

A repository configured as `location = "local"` may still be an S3 service.
Use the object store's credentials and endpoint for that case. For a remote
filesystem mount, check the operator's mount access. An access error from
either backend does not by itself require `sudo`.

See also:

- [Privilege model](privilege-model.md#repository-mutation-boundary)
- [Configuration and secrets](configuration.md#output-model)

## Health Verify Is Degraded or Unhealthy

Health commands return `0` for healthy, `1` for degraded and `2` for
unhealthy. Inspect the overall result and `verification_passed` separately.
The previous check may be overdue even when the current data check succeeds.

For an object repository, substitute the storage name and label below.
Use `sudo` from the operator account for a protected local filesystem.

```bash
duplicacy-backup health verify --json-summary --storage onsite-minio homes
duplicacy-backup health verify --chunks --json-summary --storage onsite-minio homes
```

The first command checks references. A listed chunk can still fail when
read. The second downloads and verifies chunk contents using a fresh cache.
It can transfer a large volume of data, so schedule it when bandwidth and
storage capacity allow.

Check `verification_depth`, `verification_passed`, `failure_codes` and
`recommended_action_codes`. Passing revision rows show which references
were found. A non-zero native result or incomplete check still fails
verification. Check `last_successful_chunk_verify_at` to see when a content
check last succeeded.

If a restore repeatedly stops on the same chunk, compare its ID and the
request time with the proxy and storage logs. A successful HEAD or an HTTP
200 response can precede an interrupted download. If the backend reports
corrupt or missing blocks, preserve the source, other copies and logs.
Pause retention and exclusive cleanup while investigating. Confirm recovery
with a fresh content check and a restore drill into a separate workspace.

See also:

- [Configuration and secrets](configuration.md#health-state)
- [Operator cheat sheet](cheatsheet.md#health-checks)

## Storage Credentials Fail During Validation Or Backup

Storage keys are passed through to Duplicacy using the names under
`[storage.<name>.keys]` in the secrets file. The wrapper checks that required
keys are present for known backends such as S3-compatible storage, but it does
not enforce provider-specific credential lengths. If a credential value is the
wrong length, expired, or belongs to the wrong backend, use Duplicacy's own
error output as the source of truth.

For S3-compatible storage, including Storj gateway and Duplicacy's `s3c://`,
`minio://`, and `minios://` schemes, use generic Duplicacy key names:

```toml
[storage.offsite-storj.keys]
s3_id = "..."
s3_secret = "..."
```

For native Duplicacy `storj://` storage, use:

```toml
[storage.offsite-storj.keys]
storj_key = "..."
storj_passphrase = "..."
```

See also:

- [Configuration and secrets](configuration.md#secrets)
- [Duplicacy storage backends](https://github.com/gilbertchen/duplicacy/wiki/Storage-Backends)

## Prune Preview Fails or Shows Unexpected Counts

Use the same label, storage and operator profile as the scheduled job.
For example, inspect a local S3 repository with these commands.

```bash
duplicacy-backup config validate --storage onsite-minio homes
duplicacy-backup prune --dry-run --verbose --storage onsite-minio homes
```

The preview reads storage and runs the native policy with `-dry-run`. Review
`Preview Deletes` and `Preview Total Revs` together. With `-all`, revision 5
under two snapshot IDs counts twice. A malformed inventory or a deletion
absent from the inventory stops the operation. Check the storage scope and
native output before considering a threshold override.

A policy needs at least one `-keep <interval>:<age>` pair with a positive
age. Put older age bands first. Keep wrapper options outside the policy.
In particular, put `--dry-run` on the command line. For a separate
`cleanup-storage --dry-run`, the wrapper only displays the planned commands.

## Prune Removed Revisions but Space Has Not Returned

Ordinary prune can mark chunks as fossils for a later run. A later backup
may be needed before Duplicacy can safely reclaim them. Check that the jobs
use the same profile and configured storage string. The collection records
live under `state/fossils-<digest>/` in the profile. Preserve those files.
The wrapper cannot reconstruct records lost by older disposable workspaces
from the current job alone.

Avoid substituting exclusive cleanup for routine retention. Exclusive
maintenance requires a period with no other writers, including jobs on
other machines or profiles.

## A Job Reports a Lock or Snapshot Cleanup Failure

Check for an active job and its diagnostic PID. A persistent `.guard` file
is normal even after a clean exit. Do not delete it. The wrapper refuses
to take over a PID directory when ownership is uncertain. Verify the
process identity and review the operator profile's lock permissions before
attempting recovery.

If snapshot deletion fails, record the path in the error. Check that
another source operation has finished and confirm the path and subvolume
identity in DSM. A changed path or a failed subvolume deletion is left
in place. Avoid recursive removal of the reported path.

## I Need To Restore Data

The wrapper restores only into a separate drill workspace. It does not copy
restored data back to the live source path.

If this is a replacement NAS and you have not connected it to the existing
backup repository yet, start with [Restore onto a new NAS](new-nas-restore.md).

For most operator restores, start with the guided flow:

```bash
duplicacy-backup restore select --storage <storage> <label>
```

That path is revision-first: choose a restore point, inspect it read-only or
restore from it, review the generated commands, then confirm the drill restore.
For local filesystem repositories, prefix repository-reading restore commands
with `sudo` so the protected snapshot and chunk metadata can be read. Object
repository restores normally run as the operator user and are governed by their
configured credentials. Remote mounted filesystem restores also normally run as
the operator user because access is governed by the mount permissions.

Use `restore plan` for the full and selective `duplicacy-backup restore run`
commands. Each command includes the workspace and runs the permission checks.

```bash
duplicacy-backup restore plan --storage <storage> <label>
```

If `restore select` fails before the picker appears, check that the command is
running in an interactive terminal. The tree picker needs a TTY and a usable
terminal type. When connecting over SSH, use `ssh -t ...`; avoid `TERM=dumb`.
If an interactive terminal is not available, use the scriptable primitives:
`restore list-revisions` to choose a revision and `restore run` with explicit
`--revision`, `--path`, and workspace options.

List revisions before restoring:

```bash
# Use sudo for local filesystem repositories.
duplicacy-backup restore list-revisions --storage <storage> <label>
```

For large repositories, start browsing under a known subtree:

```bash
# Use sudo for local filesystem repositories.
duplicacy-backup restore select --storage <storage> --path-prefix <relative-path> <label>
```

Restore into the drill workspace only:

```bash
# Use sudo for local filesystem repositories.
duplicacy-backup restore run --storage offsite-storj --revision 2403 --path 'phillipmcmahon/code/*' homes
```

Substitute your storage, revision, path and label. In `restore select`, use the
arrow keys to move through the tree, `Right` and `Left` to expand and collapse
directories, `Space` to toggle the current file or subtree, and `g` to
generate the matching primitive `restore run` commands. Use `q` at prompts or
inside the picker to cancel before execution. During an active restore,
`Ctrl-C` cancels Duplicacy, keeps the drill workspace, does not delete restored
files, and reports progress.

Do not restore directly over the live source path as the first step. Restore
elsewhere, inspect the result, and copy back only the intended files or
directories.

### Restore reports “no entries matched”

Inspect the selected revision with `restore select`. Use the exact spelling
and case shown in the tree, starting at the snapshot root. Leave out the NAS
volume and source folder. Quote the path or glob to prevent shell expansion.
Use `--path 'docs/readme.md'` for a file or `--path 'docs/*'` for a subtree.

The wrapper matches the entire path. `*` matches zero or more characters
and `?` matches one. Both can match `/`. For a literal `*`, `?` or `\`,
use `\*`, `\?` or `\\` in a single-quoted argument. Picker selections
and `--path-prefix` use literal names. Duplicacy filter directives and
`@file` count as literal text. The wrapper checks for matches after
confirmation and stops before file transfer if any selection is unmatched.
A successful `--dry-run` only confirms the command preview. Omitting `--path`
selects the full revision. A blank path is rejected.

### Restore reports “permission denied” inside a workspace

Check that the operator can write to the workspace parent and traverse all
its ancestors. Choose a fresh workspace for a new drill. To retry a partial
restore, use a workspace prepared for the same repository and storage.
Avoid recursive permission changes on the live source or shared folder.

Use the wrapper command from `restore plan`. It reads the manifest with
`duplicacy -no-script cat` and runs `duplicacy -no-script restore` with
`-ignore-owner` and `-hash`. The wrapper creates directories with mode
`0700` and keeps regular files at `0600` or `0700` for owner-executable
files. These private modes allow inspection without relying on inherited
DSM ACLs. The shared parent retains its permissions.

See also:

- [Restore onto a new NAS](new-nas-restore.md)
- [Restore drills](restore-drills.md)
- [Operator cheat sheet](cheatsheet.md#restore-drills)

## Update Attestation Fails on an Expected Release

Check the account and `PATH` used by the scheduled update, including any
changes made by `sudo`. In that environment, run `command -v gh` and
`gh auth status`. Check that the installed GitHub CLI supports
`gh release verify-asset`.

If the updater cannot find `gh`, `--attestations auto` continues after the
checksum check and `--attestations required` stops. If it finds `gh` but
authentication or verification fails, both modes stop before extraction.
Resolve the reported error before retrying. If the asset itself fails
verification, keep the current version installed while investigating.

See also:

- [Update trust model](update-trust-model.md)
- [Operations](operations.md#upgrade-and-rollback)

## Notification Test Works but Scheduled Events Do Not Notify

`notify test` proves provider resolution, optional provider authentication,
and delivery to the configured destination. It does not prove that a real
backup, prune, health, or update event matched your notification policy.

Check the configured scope:

- label runtime and health notifications use `[health.notify]`
- update notifications use the global `[update.notify]` file
- runtime notifications require the operation in `send_for`
- notifications from interactive TTY runs need `interactive = true`
- success events are quiet unless explicitly enabled where supported

Check that the webhook or `ntfy` URL accepts a direct POST with an HTTP 2xx
response. The client rejects redirects. A URL that opens a login page or
forwards to HTTPS in a browser needs the final delivery URL and any required
token in the correct profile.

If the scheduled command failed before notification config could be read, rely
on Synology scheduled-task output or email as the fallback signal.

See also:

- [Configuration and secrets](configuration.md#notifications)
- [Operator cheat sheet](cheatsheet.md#notifications)

## Config Validation Shows Not Checked

`Not checked` means the validation step is conditional or could not be run with
the selected inputs. It is not the same as a failed check.

For `config validate`, a configured `source_path` that can be stat-ed always
receives the Btrfs source check. If that path is not on Btrfs or is not a
subvolume root, validation fails because backups require snapshot consistency.

Non-root validation is the default. In the v9 profile model, Btrfs source
validation checks path shape and does not require the operator account to read
protected source contents. Path-based local repository readiness is the
exception: that probe requires `sudo` because repository metadata is
root-protected by design.

See also:

- [Configuration and secrets](configuration.md#conditional-validation)
- [Operator cheat sheet](cheatsheet.md#config-commands)

## Log File Permission Is Denied

Look for `duplicacy-backup.<label>.<storage>-YYYYMMDD.log` under
`$HOME/.local/state/duplicacy-backup/logs` by default. Check `XDG_STATE_HOME`
if the scheduler uses another profile location. Each job's retention applies
to its label and storage. Older shared daily files remain separate.

A log permission error usually means the current user cannot write to their own state directory or an
explicit log path has been configured with restrictive permissions.

Use `sudo` only for commands that need root-level OS operations. Scheduled
backup jobs run with `sudo` from the operator account; health, restore,
diagnostics, object-storage prune, and notification checks can run as the
operator user when their config, secrets, state, log, lock, storage, and
workspace paths are accessible.

## Direct Root Execution Is Ambiguous

If a command fails with `direct root execution is ambiguous`, it was started as
root without complete sudo metadata. Run the command as the operator user, or
for root-required operations run it with `sudo` from that operator account.

For rare expert direct-root use, pass the intended profile roots explicitly:

```bash
XDG_STATE_HOME=/var/services/homes/<user>/.local/state \
  duplicacy-backup <command> \
    --config-dir /var/services/homes/<user>/.config/duplicacy-backup \
    --secrets-dir /var/services/homes/<user>/.config/duplicacy-backup/secrets \
    ...
```

This keeps logs, state, locks, config, and secrets from silently resolving under
`/root`.

See also:

- [Operator cheat sheet](cheatsheet.md)
- [Privilege model](privilege-model.md#ambiguous-direct-root-guard)
- [Workflow and scheduling](workflow-scheduling.md#synology-task-scheduler-setup)

## Update Reinstall or Rollback Looks Wrong

`update` keeps the newly activated binary and one previous binary by default.
Use `--keep <count>` when you want a different local rollback window, and use
`--force` when you need to reinstall the current version.

Start with the non-mutating rollback inspection:

```bash
/usr/local/bin/duplicacy-backup rollback --check-only
```

Check the selected version. It can be a release candidate. To select a
specific stable build, follow the [rollback procedure](operations.md#upgrade-and-rollback).
If the default selection is correct, activate it with this command.

```bash
sudo /usr/local/bin/duplicacy-backup rollback --yes
```

Scheduled tasks should call the stable command path:

```text
/usr/local/bin/duplicacy-backup
```

If an update reports path or layout errors, confirm that the command is being
invoked through the installed symlink rather than from an extracted test
package or a deleted working directory.

If rollback finds no eligible older binary, check the retained versions,
architecture and executable permissions. If the required version is missing,
install its release package manually. Increase future retention with
`update --keep` if needed.

See also:

- [Operations](operations.md#upgrade-and-rollback)
- [Update trust model](update-trust-model.md)
