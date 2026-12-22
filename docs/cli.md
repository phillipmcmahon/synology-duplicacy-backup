# CLI Reference

Use this document when you need the exact command surface and option meaning.
The command name is historical: `duplicacy-backup` still runs scheduled
backups, but it also provides first-class restore, health, diagnostics, update,
and rollback workflows. For routine copyable commands, start with the
[operator cheat sheet](cheatsheet.md).

Production use is Synology DSM only. Operational commands intentionally refuse
non-Synology hosts. The selected storage must already be initialized with the
Duplicacy CLI; this tool does not create new Duplicacy repositories.

## Usage

```text
duplicacy-backup backup [OPTIONS] <label>
duplicacy-backup prune [OPTIONS] <label>
duplicacy-backup cleanup-storage [OPTIONS] <label>
duplicacy-backup config <validate|explain|paths> [OPTIONS] <label>
duplicacy-backup diagnostics [OPTIONS] <label>
duplicacy-backup notify <test> [OPTIONS] <label|update>
duplicacy-backup rollback [OPTIONS]
duplicacy-backup restore <plan|list-revisions|run|select> [OPTIONS] <label>
duplicacy-backup update [OPTIONS]
duplicacy-backup health <status|doctor|verify> [OPTIONS] <label>
```

Backup is one workflow among several. `backup`, `prune`, `cleanup-storage`,
`config`, `diagnostics`, `health`, restore commands, and label-scoped
`notify test` commands need an explicit `--storage <name>`.
`notify test update`, `update`, and `rollback` are global application commands
and do not use a label-scoped storage selection.

Storage entries describe both storage and deployment location:

- `location = "local"` or `location = "remote"`
- `storage = "..."` is passed directly to Duplicacy

Supported locations are:

- local
- remote

Runtime operations are first-class commands with their own command names.

## Runtime Commands

| Command | Description |
|---|---|
| `backup --storage <storage> <label>` | Run a backup. Every destination requires `sudo`, including for `--dry-run`, because the wrapper checks source snapshot privileges. |
| `prune --storage <storage> [--force] <label>` | Run threshold-guarded prune, or forced prune with `--force`; root is required for root-protected local filesystem repositories, including `--dry-run` previews |
| `cleanup-storage --storage <storage> <label>` | Run exhaustive exclusive storage cleanup; root is required for root-protected local filesystem repositories except `--dry-run` simulation |

## Modifiers

| Flag | Description |
|---|---|
| `--force` | Override safe prune thresholds for `prune` |
| `--storage <name>` | Use the named storage config; required for `backup`, `prune`, `cleanup-storage`, `config`, `diagnostics`, `health`, restore commands, and label-scoped `notify test` commands |
| `--dry-run` | Simulate actions without making changes |
| `--verbose` | Show detailed operational logging and command details |
| `--json-summary` | Write a machine-readable run summary to stdout |
| `--config-dir <path>` | Override the config directory |
| `--secrets-dir <path>` | Override the secrets directory |
| `--version`, `-v` | Show version and build information |
| `--help` | Show help |
| `--help-full` | Show the detailed help reference |

## Config Commands

| Command | Description |
|---|---|
| `config validate --storage <storage> <label>` | Validate backup-readiness for the selected storage, including source path shape, storage, repository, and any required storage secrets. Use `sudo` for local filesystem repository readiness checks. |
| `config explain --storage <storage> <label>` | Show resolved config values for the selected storage from that label config |
| `config paths --storage <storage> <label>` | Show resolved stable config, source, log, and any applicable secrets paths |

## Diagnostics Command

| Command | Description |
|---|---|
| `diagnostics --storage <storage> <label>` | Print a redacted support bundle with resolved config, storage, secrets, state, and path-permission context |
| `diagnostics --storage <storage> --json-summary <label>` | Write the diagnostics report as JSON |

## Notify Commands

| Command | Description |
|---|---|
| `notify test --storage <storage> <label>` | Send a simulated notification through the configured destinations for the selected storage |
| `notify test update` | Send a simulated update notification through the global update notification config |

Native `ntfy` alerts use an operator-facing body with `What`, `Affected`,
`Why`, optional `Action`, and `Context` lines. The context timestamp is rendered
in the NAS system timezone from `/etc/localtime` when available. Webhook
delivery keeps the generic JSON payload for external receivers to render.

## Restore Commands

| Command | Description |
|---|---|
| `restore select --storage <storage> [--workspace-root <path>] [--workspace-template <template>] [--path-prefix <path>] <label>` | Primary operator restore flow: choose a restore point, inspect it read-only, or browse revision paths in an interactive tree and confirm guided restore execution |
| `restore plan --storage <storage> <label>` | Show a read-only drill plan with full and selective `duplicacy-backup restore run` commands |
| `restore list-revisions --storage <storage> [--limit <count>] <label>` | List visible revisions without executing a restore |
| `restore run --storage <storage> --revision <id> [--path <relative-path-or-glob>] [--workspace-root <path>] [--workspace-template <template>] [--workspace <path>] [--dry-run] [--yes] <label>` | Prepare or reuse a drill workspace, restore only there, and never copy back to the live source |

### Choosing files with --path

Omit `--path` to restore the full revision. For a selective restore, pass
one snapshot-relative path or glob. Quote it so the shell passes spaces
and wildcards unchanged. Matching covers the entire path and respects case.

| Selection | What it restores |
|---|---|
| `--path 'docs/My Notes.pdf'` | One file at that exact path |
| `--path 'docs/*'` | The directory and its contents, including nested files and empty directories |
| `--path 'music/*/track-?.flac'` | Files such as `music/Artist/Album/track-1.flac` and `music/Artist/track-A.flac` |

`*` matches zero or more characters. `?` matches one character. Both can
match `/`. The wrapper treats Duplicacy filter directives such as `i:`,
`e:`, `+` and `-` as literal text. `@file` names a path and never loads
rules from a file. Use `restore select` to choose several paths.

`--dry-run` previews the command without checking for matching entries.
After confirmation, an unmatched selection fails before file transfer.
The workspace's top-level `.duplicacy` directory is reserved for the wrapper.

## Update Command

| Command | Description |
|---|---|
| `update [--check-only]` | Check GitHub for the latest published release and, when requested, install it through the packaged installer |

## Rollback Command

| Command | Description |
|---|---|
| `rollback --check-only` | Inspect retained managed-install versions and the selected rollback version |
| `rollback [--version <tag>] --yes` | Activate the selected retained binary for the installed architecture |

The default is the highest retained semantic version below the active version.
This can be a release candidate. Inspect the selection with `rollback --check-only`
and use `--version` to choose a specific retained build, including a newer
staged build. See [Upgrade and rollback](operations.md#upgrade-and-rollback).

## Health Commands

| Command | Description |
|---|---|
| `health status --storage <storage> <label>` | Fast read-only health summary for operators and schedulers. Use sudo for local filesystem repositories |
| `health doctor --storage <storage> <label>` | Read-only environment and storage diagnostic pass. Use sudo for local filesystem repositories |
| `health verify --storage <storage> <label>` | Check that visible revisions reference existing chunks. Use sudo for protected local filesystem repositories |
| `health verify --chunks --storage <storage> <label>` | Read and verify referenced chunk contents with a fresh cache for this run. This can read the entire retained history |

Check `verification_depth` (`references` or `chunks`), `verification_scope`
and `verification_passed` in `--json-summary`. A preflight failure retains the
requested depth with `verification_started=false` and no cache claim. A non-zero native check exit
fails verification even if every revision reference passed. `verified_chunks`
and `verification_cache` apply to deep checks. A failed attempt leaves the
last successful verification times intact. `last_successful_chunk_verify_at`
records the last successful deep check. `last_verify_run_at` is the previously
recorded attempt. Overall health can still be degraded for a separate issue
such as backup age. A real restore tests the download and filesystem path.

## Environment Variables

| Variable | Description |
|---|---|
| `DUPLICACY_BACKUP_CONFIG_DIR` | Override config directory unless `--config-dir` is provided |
| `DUPLICACY_BACKUP_SECRETS_DIR` | Override secrets directory unless `--secrets-dir` is provided |
| `DUPLICACY_BACKUP_FORCE_COLOUR` | Force ANSI colour output when set to `1`, even when output is captured by a non-interactive runner. This is mainly useful for UI smoke capture and support diagnostics; normal operator runs should leave colour auto-detection in control. |

## Exit Codes

| Code | Meaning |
|---|---|
| `0` | Success. Health commands use `0` for healthy. Restore selection cancellation before execution also exits `0`. |
| `1` | General command failure. Health commands use `1` for degraded. |
| `2` | Health unhealthy, or a health pre-run failure before a health result can be produced. |

## Examples

These examples show representative syntax. For a fuller operator command list,
use the [operator cheat sheet](cheatsheet.md). For recurring Synology scheduling
patterns, use [workflow-scheduling.md](workflow-scheduling.md).

### Local and remote S3 APIs

Run repository operations as the operator with the configured storage keys.
The examples use local Garage. Substitute `offsite-storj` for the Storj S3
gateway. Choose the command for the task. For restores, use a revision and
path from the selected storage and a writable workspace outside the source.

```bash
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup health doctor --storage onsite-garage homes
duplicacy-backup health verify --json-summary --storage onsite-garage homes
duplicacy-backup diagnostics --storage onsite-garage homes
duplicacy-backup notify test --dry-run --storage onsite-garage homes
duplicacy-backup restore plan --storage onsite-garage homes
duplicacy-backup restore list-revisions --storage onsite-garage homes
duplicacy-backup restore select --storage onsite-garage homes
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path docs/readme.md homes
duplicacy-backup prune --dry-run --storage onsite-garage homes
duplicacy-backup cleanup-storage --dry-run --storage onsite-garage homes
```

For a content check, allow for reading the full retained history.

```bash
duplicacy-backup health verify --chunks --storage offsite-storj homes
```

The backup preview and the backup itself require source snapshot privileges.

```bash
sudo duplicacy-backup backup --dry-run --storage onsite-garage homes
sudo duplicacy-backup backup --storage onsite-garage homes
```

### Protected local filesystem

The cleanup preview only prints commands. Actual cleanup and prune
require `sudo` on this path. See [maintenance examples](cheatsheet.md#prune).

```bash
# Backup and maintenance previews
sudo duplicacy-backup backup --storage onsite-usb --json-summary --dry-run homes
sudo duplicacy-backup prune --dry-run --storage onsite-usb homes
duplicacy-backup cleanup-storage --dry-run --storage onsite-usb homes

# Config command
sudo duplicacy-backup config validate --storage onsite-usb homes

# Health command
sudo duplicacy-backup health status --storage onsite-usb homes

# Redacted support bundle
duplicacy-backup diagnostics --storage onsite-usb homes

# Label-scoped notification test
duplicacy-backup notify test --storage onsite-usb homes

# Guided operator restore
sudo duplicacy-backup restore select --storage onsite-usb homes

# Start the picker from a useful subtree in a large backup
sudo duplicacy-backup restore select --storage onsite-usb --path-prefix phillipmcmahon/code homes

# Expert restore primitives
duplicacy-backup restore plan --storage onsite-usb homes
sudo duplicacy-backup restore list-revisions --storage onsite-usb homes
sudo duplicacy-backup restore run --storage onsite-usb --revision 2403 --path docs/readme.md homes
```

### Global commands

```bash
# Global update command
/usr/local/bin/duplicacy-backup update --check-only

# Managed rollback inspection
/usr/local/bin/duplicacy-backup rollback --check-only

# Global update notification test
duplicacy-backup notify test update --provider ntfy --dry-run
```

## Behaviour Notes

- `--help` is intentionally concise; use `--help-full` for detailed command help.
- Every `backup`, `prune`, `cleanup-storage`, `config`,
  `diagnostics`, `health`, restore commands, and label-scoped `notify test`
  command needs `--storage <name>`.
- Runtime operations are first-class commands with their own command names.
- `backup` always requires root, including `--dry-run`. For repository
  operations, use [privileges by storage type](privilege-model.md#privileges-by-storage-type).
  API access depends on credentials, including for prune and actual cleanup.
  Remote mounts use the operator's mount permissions.
- `prune --dry-run` reads a native dry-run plan and matches proposed
  deletions to the revision inventory by snapshot ID and revision. Missing or
  inconsistent evidence blocks the run. An explicit `--force` overrides the
  configured deletion thresholds. Do not run exclusive maintenance with
  another client active.
- `cleanup-storage --dry-run` is simulation-only and does not scan repository
  chunks.
- Root-required commands should normally be invoked with `sudo` from the
  operator account. Profile-using commands started from a direct root shell are
  rejected unless explicit profile roots are supplied with `--config-dir`,
  `--secrets-dir` for label/storage commands, and `XDG_STATE_HOME`.
- `restore plan` is read-only. It shows workspace setup and listing commands.
  The **Full Restore** and **Selective Restore** examples use the wrapper
  so that each drill includes the directory and permission checks. Replace the
  placeholders and check the destination before running either command.
  Both include `--yes` and skip the confirmation prompt.
- `restore list-revisions` is a read-only discovery command. It creates a
  temporary Duplicacy workspace unless `--workspace` is supplied. Reused
  preferences must identify the requested storage, snapshot and workspace.
- Omitting `--path` deliberately requests a full revision in `restore run`.
  Supplying an empty or whitespace-only value fails. `--path` accepts a
  quoted pattern and `--path-prefix` in the picker selects a literal subtree.
  The manifest includes empty directories and symbolic links. See the
  [restore guide](restore-drills.md) for escaping literal wildcards.
- `restore run` and confirmed `restore select` jobs read the revision manifest
  once with `duplicacy -no-script cat -r N`. The wrapper prepares the selected
  directories and their parents. It runs `duplicacy -no-script restore` with
  `-ignore-owner` and `-hash` inside the workspace. Duplicacy compares existing
  files by content and skips archived ownership. The wrapper keeps restored
  directories at `0700` and regular files at `0600`, or `0700` if the archived
  owner execute bit was set. The drill preserves access for inspection without
  recreating DSM ACLs. Confirmed retries secure the job and its
  `.duplicacy` folder at `0700` and the validated preferences file at
  `0600` without rewriting the credentials. The wrapper disables native
  hooks for the manifest and restore steps. Copy-back is manual. Review
  [link handling and destination permissions](restore-drills.md#copy-back-deliberately).
  If `--workspace` is omitted, the workspace is derived from the restore job:
  `/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>`.
  Use `--workspace-root` to choose the parent folder while keeping a derived
  restore-job folder name. Use `--workspace-template` to choose that child
  folder name from `{label}`, `{storage}`, `{snapshot_timestamp}`,
  `{revision}`, and `{run_timestamp}`. The root must already exist and remains
  operator-managed, which is the recommended pattern for Synology shared-folder
  visibility. Use `--workspace` only when you want an exact workspace path; it
  cannot be combined with `--workspace-root` or `--workspace-template`.
  During execution, restore progress is printed to stderr while the
  final report remains on stdout. Successful restores show a compact Duplicacy
  summary instead of every downloaded chunk or file; failed restores keep
  Duplicacy diagnostic lines when emitted, or an explicit no-diagnostics
  message when Duplicacy fails without useful detail.
- Restore-only disaster recovery access does not require `source_path`.
  `source_path` is only live-source and copy-back context.
- `restore select` is the primary operator restore path. It first presents
  restore points, then offers inspect-only, full restore, or tree-based
  selective restore. At the restore-point prompt, enter the displayed choice
  number, or type a revision ID with `r<id>` or `rev <id>`. For restore
  actions, it previews the explicit commands, asks for confirmation, and
  delegates each selected path or glob to `restore run`. The picker uses an
  interactive tree: use the arrow keys to move, `Right` to expand, `Left` to
  collapse, `Space` to select or clear the current file or subtree, `Tab` to
  inspect the primitive detail pane, `g` to continue, and `q` to cancel. The
  text prompts also accept `q` to cancel before execution.
- `restore plan`, `restore list-revisions`, and `restore run`
  remain the expert and scriptable restore primitives.
- `prune --force` overrides prune threshold enforcement.
- `cleanup-storage` runs exhaustive exclusive storage cleanup and should be
  treated as operator-directed maintenance.
- `--json-summary` writes machine-readable output to stdout while human logs
  stay on stderr.
- `diagnostics` is non-mutating. It gathers resolved label-storage context,
  redacts secret values, and is intended for support bundles.
- Health command exit codes are `0` healthy, `1` degraded, `2` unhealthy.
- Storage keys live under `[storage.<name>.keys]` in the label secrets file
  when the selected backend requires them. For S3-compatible storage this
  means `s3_id` and `s3_secret`, including `s3://`, `s3c://`,
  `minio://`, and `minios://` storage values. Native `storj://` storage uses
  `storj_key` and `storj_passphrase`. See
  [configuration.md](configuration.md) for ownership, permissions, and
  notification-token details.
- `update` uses the managed install layout under
  `/usr/local/lib/duplicacy-backup` with `/usr/local/bin/duplicacy-backup` as
  the stable command path.
- `update` defaults to `--keep 2`, so the newly activated version and one
  previous version are retained unless you override that policy.
- `rollback --check-only` is non-mutating. Actual rollback activation requires
  root and changes only the managed `current` symlink.

Source-of-truth guides:

- Config files, storage model, health policy, notification TOML, and secrets:
  [configuration.md](configuration.md)
- Install, update, rollback, and release verification procedures:
  [operations.md](operations.md)
- Routine Synology scheduling patterns:
  [workflow-scheduling.md](workflow-scheduling.md)
- Safe restore planning, selection, and workspace execution:
  [restore-drills.md](restore-drills.md)
- Update checksum and attestation trust model:
  [update-trust-model.md](update-trust-model.md)
