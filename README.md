# synology-duplicacy-backup

[![Build Synology Binaries](https://github.com/phillipmcmahon/synology-duplicacy-backup/actions/workflows/build.yml/badge.svg)](https://github.com/phillipmcmahon/synology-duplicacy-backup/actions/workflows/build.yml)

A Synology DSM operations wrapper around [Duplicacy](https://duplicacy.com/).
The name is historical: backup is still the core scheduled workload, but the
application now also owns restore drills, health checks, diagnostics, managed
updates, and rollback workflows.

It runs Duplicacy backups on Synology NAS using btrfs snapshots, with support
for named per-label storage entries, threshold-guarded prune, and directory-based
locking. The same command surface also gives
operators safe restore workflows, read-only repository health checks, redacted
support bundles, and managed install maintenance.

This project is written and tested for Synology DSM only. Linux containers and
non-NAS binaries are used for validation and packaging; they are not a supported
production runtime.

## Production Requirements

This tool is production-scoped to Synology DSM with Btrfs-backed `/volume*`
storage. Backups require the configured `source_path` to be a Btrfs volume or
subvolume root because snapshot consistency is a correctness requirement, not
an optional optimisation.

Operational commands refuse to run on non-Synology systems. The Linux container
workflow in [`docs/linux-environment.md`](docs/linux-environment.md) is for
development, validation, and packaging only; it is not a generic-Linux
production support statement.

The selected Duplicacy storage must already be initialized with the Duplicacy
CLI. This tool validates, backs up to, prunes, checks, and restores from
existing Duplicacy repositories; creating the repository is currently outside
its scope.

## Storage Model

Each named storage entry describes two things:

- `storage`: the complete Duplicacy storage value
- `location`: where that storage lives operationally

Supported locations are:

- `location = "local"`
- `location = "remote"`

This lets the tool pass every storage backend directly to Duplicacy, including
local disk paths, S3-compatible services such as Storj gateway, and local
S3-compatible services such as RustFS or MinIO. `location` remains useful for
operator scheduling and reporting.

In practice:

- storage entries use `storage = "..."` containing the complete Duplicacy backend path
- runtime keys live under `[storage.<name>.keys]` in the secrets file and are
  loaded for known Duplicacy backends that require them; S3-compatible
  Duplicacy schemes `s3://`, `s3c://`, `minio://`, and `minios://` use
  `s3_id` and `s3_secret`, while native `storj://` uses `storj_key` and
  `storj_passphrase`
- path-based filesystem repositories are protected OS resources; run prune,
  prune dry-run, or actual cleanup mutation for those storage entries as root
- `cleanup-storage --dry-run` is simulation-only and does not scan repository
  chunks
- object and remote repository mutation is governed by storage credentials
- runtime, health, `config explain`, and `config paths` surface storage location in operator-facing output

## Highlights

- Read-only btrfs snapshots for consistent backups
- Named storage entries for onsite and offsite backups
- Guided full and selective restore drills into safe workspaces
- Health and doctor checks for automation. `health verify` checks revision
  references by default. `health verify --chunks` reads chunk contents for all
  visible revisions using a fresh cache and can download the entire history.
  Follow up with a restore drill and compare the bytes of a known file.
- Redacted diagnostics bundles for operator support
- Managed update and rollback commands for installed NAS deployments
- Threshold-guarded prune with a repository preview. `prune --dry-run`
  reads the native deletion plan. `cleanup-storage --dry-run` only simulates
  the command. Keep other clients idle during exclusive maintenance.
- Dry-run support for previewing actions
- Structured logging with rotation
- TOML-based per-label configuration with named storage entries

## Quick Start

For the shortest copyable path from one TOML file to one validated backup, use
[`docs/quickstart.md`](docs/quickstart.md). The steps below give the broader
project setup context.

### 1. Download a Synology release

Download the package for your NAS architecture from
[GitHub Releases](https://github.com/phillipmcmahon/synology-duplicacy-backup/releases/latest).

GitHub Actions checks the archive contents, checksum, binary architecture
and installer `--help` for all three Linux packages. The amd64 runner also
executes the amd64 binary with `--version` and `--help`. It checks the arm64
and armv7 packages without running their binaries.

Release preparation should follow [`docs/release-playbook.md`](docs/release-playbook.md).
The standard Linux validation and packaging environment is documented in
[`docs/linux-environment.md`](docs/linux-environment.md).

### 2. Install on Synology

```bash
# After extracting a release tarball on the NAS
sudo ./install.sh
```

See [`docs/operations.md`](docs/operations.md) for the recommended install
layout and upgrade workflow. See [`docs/privilege-model.md`](docs/privilege-model.md)
for the non-root default model and the commands that still require root.

### 3. Create config

The operator owns the config and secrets. The copy commands below assume
a source checkout. If you installed a release archive, download the
[example config](https://github.com/phillipmcmahon/synology-duplicacy-backup/blob/main/examples/homes-backup.toml)
and [example secrets](https://github.com/phillipmcmahon/synology-duplicacy-backup/blob/main/examples/homes-secrets.toml)
or follow the [quickstart](docs/quickstart.md) to create them by hand.
Keep only the entries you use and replace the example values.

The default config path is
`$HOME/.config/duplicacy-backup/<label>-backup.toml`.
For a new `homes` profile, copy the template from the source checkout.

```bash
mkdir -p "$HOME/.config/duplicacy-backup"
cp examples/homes-backup.toml "$HOME/.config/duplicacy-backup/homes-backup.toml"
chmod 700 "$HOME/.config/duplicacy-backup"
chmod 600 "$HOME/.config/duplicacy-backup/homes-backup.toml"
```

The installer manages the binary only. Runtime config and secrets are
operator-owned files under the user profile.

For labels with Duplicacy storage entries, or for any storage entry that needs
authenticated notification delivery, create a matching label secrets file under
`$HOME/.config/duplicacy-backup/secrets` and add storage-specific entries inside
it:

```bash
mkdir -p "$HOME/.config/duplicacy-backup/secrets"
cp examples/homes-secrets.toml "$HOME/.config/duplicacy-backup/secrets/homes-secrets.toml"
chmod 700 "$HOME/.config/duplicacy-backup/secrets"
chmod 600 "$HOME/.config/duplicacy-backup/secrets/homes-secrets.toml"
```

Duplicacy storage keys live under `[storage.<name>.keys]` and are written to
the generated Duplicacy preferences file using the exact key names Duplicacy
expects, such as `s3_id` and `s3_secret` for S3-compatible storage.

The matching backup TOML models storage entries explicitly with `location` and
`storage`. For example:

```toml
[storage.onsite-usb]
location = "local"
storage = "/volumeUSB1/usbshare/duplicacy/homes"

[storage.offsite-usb]
location = "remote"
storage = "/volume1/duplicacy/duplicacy/homes"

[storage.onsite-garage]
location = "local"
storage = "minios://garage@storage.example.test/garage/homes"

[storage.offsite-storj]
location = "remote"
storage = "s3://gateway.storjshare.io/my-backup-bucket/homes"

[storage.onsite-rustfs]
location = "local"
storage = "s3://rustfs.local/my-backup-bucket/homes"
```

### 4. Validate and run

The `homes` label selects the profile. Choose one of its storage entries
with `--storage`. For a new repository, follow the [quickstart](docs/quickstart.md)
using the exact storage URL or path and snapshot ID `data`. Give each source
its own directory or bucket prefix. For an existing repository, skip
initialisation and check the revisions first. For an empty repository,
validate the config and [take the first backup](#backup-to-any-destination)
before checking health or restoring files.

#### S3 API access without sudo

Run these commands as the operator. The local Garage service
(`onsite-garage`) and the remote Storj S3 gateway (`offsite-storj`) both
use `s3_id` and `s3_secret` from their own `[storage.<name>.keys]` section
in `homes-secrets.toml`. Use the name you configured throughout.

```bash
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup health doctor --storage onsite-garage homes
duplicacy-backup health verify --storage onsite-garage homes
duplicacy-backup restore list-revisions --storage onsite-garage homes
```

For a recovery drill, choose a revision and a file. The operator needs
write access to the drill folder outside the live source.

```bash
duplicacy-backup restore select --storage onsite-garage homes
```

The same checks work offsite. For example, check the references and
preview retention on the Storj gateway as the operator.

```bash
duplicacy-backup health verify --storage offsite-storj homes
duplicacy-backup prune --dry-run --storage offsite-storj homes
```

#### Protected local filesystem

For `onsite-usb`, reading repository metadata needs `sudo`. You can still
collect diagnostics and plan a restore as the operator.

```bash
sudo duplicacy-backup config validate --storage onsite-usb homes
sudo duplicacy-backup health status --storage onsite-usb homes
sudo duplicacy-backup health verify --storage onsite-usb homes
duplicacy-backup diagnostics --storage onsite-usb homes
duplicacy-backup restore plan --storage onsite-usb homes
sudo duplicacy-backup restore list-revisions --storage onsite-usb homes
sudo duplicacy-backup restore select --storage onsite-usb homes
sudo duplicacy-backup prune --dry-run --storage onsite-usb homes
```

#### Backup to any destination

Both `backup` and `backup --dry-run` require `sudo` for every destination.
The wrapper checks source privileges even for a preview. A real backup
takes a Btrfs snapshot and reads the full source tree. Preview the backup
first and check the result before running it.

```bash
sudo duplicacy-backup backup --dry-run --storage onsite-garage homes
```

```bash
sudo duplicacy-backup backup --storage onsite-garage homes
```

For USB, use `sudo duplicacy-backup backup --storage onsite-usb homes`.
Afterwards, run `health status` for the destination you used. Keep retention
separate from the backup. See the [operator cheat sheet](docs/cheatsheet.md)
for prune, manual cleanup, verification and selective restores.

When a root-required command is invoked with normal `sudo` metadata from the
operator account, default config, secrets, log, state, and lock paths still
resolve to the operator profile. Profile-using commands started from a direct
root shell, or from a stripped environment without complete sudo metadata, are
rejected unless explicit config, secrets, and state roots are supplied. This
prevents accidental fallback to `/root`.

For the full documentation map, start with the [docs index](docs/README.md).
For day-to-day commands, use the [operator cheat sheet](docs/cheatsheet.md).
For complete syntax, use the [CLI reference](docs/cli.md). For recurring
Synology Task Scheduler jobs, prefer separate scheduled tasks for backup,
prune, health, and diagnostics; see
[Workflow and scheduling](docs/workflow-scheduling.md).

## Operator Map

Use the documentation by task:

| Task | Start here |
|---|---|
| Create the smallest useful first config and backup | [Quickstart](docs/quickstart.md) |
| Install or upgrade the binary | [Operations](docs/operations.md) |
| Confirm platform and storage requirements | [Requirements](docs/requirements.md) |
| Access Garage or the Storj S3 gateway without sudo | [S3 API commands](docs/cheatsheet.md#s3-api-storage) |
| Run common commands | [Operator cheat sheet](docs/cheatsheet.md) |
| Diagnose failed runs or confusing status output | [Troubleshooting](docs/troubleshooting.md) |
| Check exact CLI syntax | [CLI reference](docs/cli.md) |
| Configure labels, storage names, health, notifications, and secrets | [Configuration and secrets](docs/configuration.md) |
| Plan Synology Task Scheduler jobs | [Workflow and scheduling](docs/workflow-scheduling.md) |
| Restore onto a replacement NAS | [Restore onto a new NAS](docs/new-nas-restore.md) |
| Practise full or selective restores safely | [Restore drills](docs/restore-drills.md) |
| Understand update trust and attestations | [Update trust model](docs/update-trust-model.md) |
| Prepare or verify a release | [Release playbook](docs/release-playbook.md) |

Core operating rules:

- `backup`, `prune`, `cleanup-storage`, `config`,
  `diagnostics`, `health`, restore commands, and label-scoped `notify test`
  commands require an explicit `--storage <name>`.
- Runtime operations are first-class commands. Use `backup`, `prune`,
  or `cleanup-storage`.
- Storage keys are loaded for known Duplicacy backends that require them.
- `--json-summary` writes machine-readable output to stdout while human logs
  stay on stderr.
- `health status`, `health doctor`, and `health verify` use storage-specific
  state under `$HOME/.local/state/duplicacy-backup/state/<label>.<storage>.json`
  by default.
- Use `sudo` for `health status`, `health doctor`, and `health verify` against
  path-based local repositories because their Duplicacy metadata is
  root-protected. Object and remote repository checks remain operator-user and
  credential-governed.
- `diagnostics` prints a redacted label-storage support bundle with resolved
  paths, storage scheme, state freshness, and permission summaries.
- `restore select` is the primary operator restore path. It presents restore
  points first, then supports inspect-only, full restore, or tree-based
  selective restore. It previews the exact commands, asks for confirmation,
  and delegates to `restore run`, which prepares the drill workspace when
  needed. At the restore-point prompt, enter the displayed choice number, or
  type a revision ID with `r<id>` or `rev <id>`.
- `restore plan` is read-only. It shows workspace and listing instructions,
  wrapper commands for full and selective restores and a copy-back preview.
- `restore list-revisions` is read-only. It lists visible backup revisions
  without restoring data.
- `restore run` prepares or reuses a drill workspace, restores only there, and
  never copies data back to the live source. Use `--path` for one file or a
  quoted glob such as `'docs/*'` for a subtree. Filter directives and
  `@file` are treated as path text. The manifest and restore commands skip
  Duplicacy hooks. A confirmed retry also checks the existing job and
  restricts its preferences file to the owner. The wrapper keeps directories
  traversable and files readable by the operator even when DSM recorded
  mode `000`. The drill uses private permissions. Check the destination
  ACL separately before returning restored data to service. See
  [Synology drill permissions](docs/restore-drills.md#synology-permissions-in-the-drill-workspace).
  The `rsync -rt` preview skips symbolic links and new files can retain
  restrictive modes. Review the [copy-back guidance](docs/restore-drills.md#copy-back-deliberately).
- Use `sudo` for `restore select`, `restore list-revisions`, and `restore run`
  against path-based local repositories because their snapshot and chunk
  metadata is root-protected. Object and remote restore remains operator-user
  and credential-governed.
- Restore workspaces default to
  `/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>`.
  `source_path` is only live-source and copy-back context. Use
  `--workspace-root` to place derived job folders under an existing
  operator-managed shared-folder root. Use `--workspace-template` or
  `[restore].workspace_template` to choose the derived child folder name from
  `{label}`, `{storage}`, `{snapshot_timestamp}`, `{revision}`, and
  `{run_timestamp}`.
- `restore select` uses a tree picker with arrow-key navigation, `Space` to
  toggle files or subtrees, `Tab` to inspect the primitive detail pane, `g`
  to continue with the current selection and generate the restore commands,
  and `q` to cancel. Restore-select text prompts also accept `q` before
  execution. During an active restore, `Ctrl-C` cancels the running Duplicacy
  process, keeps the drill workspace, does not delete restored files, and
  reports completed paths plus the active path.
- `restore run` prints coloured status/progress to stderr during execution and
  leaves the final restore report on stdout. Successful reports keep Duplicacy
  totals and suppress per-chunk or per-file download noise; failures keep
  Duplicacy diagnostic lines when they are emitted, otherwise they state that
  Duplicacy did not provide diagnostics.
- `restore plan`, `restore list-revisions`, and `restore run`
  remain the expert and scriptable restore primitives.
- Health and selected runtime notifications are configured under
  `[health.notify]` in the label config.
- `update --check-only` is safe for routine inspection of published updates.
- `update` keeps the newly activated binary and one previous binary by default;
  use `--keep <count>` if you want a different local rollback window.
- `rollback --check-only` inspects retained managed-install versions;
  `rollback --yes` activates the newest previous retained version.

## Documentation

Start with the [documentation index](docs/README.md), or jump directly by task:

Operator and recovery docs:

- [Documentation index](docs/README.md)
- [Operator cheat sheet](docs/cheatsheet.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Operations](docs/operations.md)
- [Requirements](docs/requirements.md)
- [Configuration and secrets](docs/configuration.md)
- [Workflow and scheduling](docs/workflow-scheduling.md)
- [Restore onto a new NAS](docs/new-nas-restore.md)
- [Restore drills](docs/restore-drills.md)
- [CLI reference](docs/cli.md)
- [Update trust model](docs/update-trust-model.md)

Maintainer and release docs:

- [Linux validation and packaging environment](docs/linux-environment.md)
- [Release playbook](docs/release-playbook.md)
- [Release mirror](docs/release-mirror.md)
- [Architecture](docs/architecture.md)
- [How it works internally](docs/how-it-works.md)
- [Contributing](CONTRIBUTING.md)
- [Testing](TESTING.md)

## Prerequisites

### Synology NAS

- Btrfs filesystem
- Duplicacy CLI installed and in `PATH`
- Operator account with targeted sudo rights for root-required scheduled jobs

### Build machine

- Go 1.26.x
- `make`

## License

MIT
