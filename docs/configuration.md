# Configuration and Secrets

Use this reference when you are creating or reviewing label config files,
storage definitions, health policy, notifications, and secrets. For copyable
daily commands, use the [operator cheat sheet](cheatsheet.md); for restore
procedure, use [restore-drills.md](restore-drills.md).

## Config File Location

By default, the binary resolves config files under the user profile:

```text
$HOME/.config/duplicacy-backup/<label>-backup.toml
```

When `XDG_CONFIG_HOME` is set, the default becomes:

```text
$XDG_CONFIG_HOME/duplicacy-backup/<label>-backup.toml
```

Overrides:

- `--config-dir <path>`
- `DUPLICACY_BACKUP_CONFIG_DIR`

Recommended permissions:

- config directory: owned by the operator user with mode `0700`
- config files: owned by the operator user with mode `0600`

The installer manages the binary only. Runtime config and secrets are
operator-owned files under the user profile.

## Runtime Environment Overrides

The command line is the preferred place for operator choices. Environment
variables are still useful for schedulers, smoke captures, and support runs:

| Variable | Purpose |
|---|---|
| `DUPLICACY_BACKUP_CONFIG_DIR` | Override the config directory unless `--config-dir` is provided |
| `DUPLICACY_BACKUP_SECRETS_DIR` | Override the secrets directory unless `--secrets-dir` is provided |
| `DUPLICACY_BACKUP_FORCE_COLOUR` | Force ANSI colour output when set to `1`, even for captured non-interactive output. Use this for UI smoke captures or diagnostics, not routine scheduled tasks. |

## Config File Format

Each config file defines one source label and one or more named storage.
The expected layout is:

- top-level `label`
- top-level `source_path`
- optional `[common]`
- optional `[restore]`
- optional `[health]`
- optional `[health.notify]`
- one or more `[storage.<name>]`
- optional `[storage.<name>.health]`
- optional `[storage.<name>.health.notify]`

## Storage Model

Storage entries use two explicit fields:

- `storage` is the complete Duplicacy storage value
- `location` describes where the storage lives operationally

Supported locations:

- `location = "local"`
- `location = "remote"`

This means local disk paths, remote S3-compatible storage, native Duplicacy
backends, and local S3-compatible services such as RustFS or MinIO all use the
same `storage = "..."` shape. `location` is still important because it tells
operators where the storage lives for scheduling, reporting, and permission
management decisions.

Operational rules:

- every storage entry passes `storage` directly to Duplicacy
- include the complete backend path in `storage`
- runtime keys live under `[storage.<name>.keys]` in the secrets file and are loaded for known Duplicacy backends that require them
- local filesystem repositories are protected OS resources; manage custom
  ownership or permissions with DSM/Linux tools outside this application

## Config Keys

| Key | Required | Description |
|---|---|---|
| `label` | Yes | Source label used on the CLI |
| `source_path` | Required for backup and full `config validate`; optional for restore-only DR access | Btrfs source root for this label; must be a snapshot-safe volume or subvolume when configured |
| `common.filter` | No | Default Duplicacy filter pattern |
| `common.threads` | Yes for backup unless set on the storage entry | Duplicacy threads; power of 2, max 16 |
| `common.prune` | Yes for prune unless set on the storage entry | Duplicacy prune policy |
| `common.log_retention_days` | No | Days to retain runtime logs for each label and storage, default `30`. Set `0` to disable automatic removal. |
| `common.safe_prune_max_delete_percent` | No | Default `10` |
| `common.safe_prune_max_delete_count` | No | Default `25` |
| `common.safe_prune_min_total_for_percent` | No | Default `20` |
| `storage.<name>.location` | Yes | Deployment location: `local` or `remote` |
| `storage.<name>.storage` | Yes | Complete Duplicacy storage value, including the repository/path component you want Duplicacy to use |
| `storage.<name>.filter` | No | Storage-specific filter override |
| `storage.<name>.threads` | No | Storage-specific thread override |
| `storage.<name>.prune` | No | Storage-specific prune override |

## Health Policy

The optional `[health]` table controls read-only health checks:

| Key | Required | Description |
|---|---|---|
| `freshness_warn_hours` | No | Warn when the latest known successful backup is older than this |
| `freshness_fail_hours` | No | Fail when the latest known successful backup is older than this |
| `doctor_warn_after_hours` | No | Warn when `health doctor` has not been run recently |
| `verify_warn_after_hours` | No | Warn when `health verify` has not been run recently |

The default `health verify` checks whether visible revisions reference
existing chunks. Add `--chunks` to download and verify chunk contents using
a fresh verification cache. Budget for network traffic and storage reads.
A restore drill also checks that the selected data can be written to and
read from the recovery workspace.

## Notifications

The optional `[health.notify]` table controls notifications for
non-interactive health runs and selected runtime failures. It can deliver to a
generic webhook destination, native `ntfy`, or both. Storage entries can override
these values under `[storage.<name>.health]` and
`[storage.<name>.health.notify]`:

| Key | Required | Description |
|---|---|---|
| `webhook_url` | No | Webhook destination URL |
| `[ntfy]` | No | Native `ntfy` delivery block |
| `notify_on` | No | Statuses that should notify; defaults to `["degraded", "unhealthy"]` |
| `send_for` | No | Commands or operations that may notify. Allowed values are `status`, `doctor`, `verify`, `backup`, `prune`, and `cleanup-storage`. Defaults to `["doctor", "verify"]` |
| `interactive` | No | Allow notifications from interactive TTY runs; defaults to `false` |

Runtime operations stay opt-in. Adding `backup`, `prune`, or
`cleanup-storage` to `send_for` enables notifications for those failure
events while preserving the default health-only behaviour for existing
configs.

Configure the final POST endpoint for webhooks and the direct server URL
for `ntfy`. Both require a direct HTTP 2xx response within the 10-second
client timeout. The client rejects redirects, including redirects to a login
page or from HTTP to HTTPS.

Initial destination patterns:

- Synology scheduled-task email only:
  Good baseline for raw scheduled job failure with no extra services.
- Synology scheduled-task email plus native `ntfy`:
  Recommended low-cost setup for near-time operator alerts.
- Generic webhook destination:
  Suitable for future providers such as Slack, Discord, Node-RED, `n8n`, or a
  custom receiver.

Optional `[health.notify.ntfy]` keys:

| Key | Required | Description |
|---|---|---|
| `url` | No | Base `ntfy` URL; defaults to `https://ntfy.sh` |
| `topic` | Yes | `ntfy` topic name |

Notification authentication is storage-scoped. If a webhook or `ntfy`
destination requires authentication, store `health_webhook_bearer_token` and/or
`health_ntfy_token` under the matching `[storage.<name>]` section in the
secrets file. If several storage entries notify to the same authenticated destination,
repeat the token in each storage section that needs to send notifications.

Notification payloads are generic JSON, not vendor-specific message formats.
Every payload includes shared fields such as:
- `version`
- `event_id`
- `timestamp`
- `host`
- `severity`
- `category`
- `event`
- `summary`
- `label`
- `storage`
- `location`
- `status`

Health payloads also include `check` where relevant, runtime payloads include
`operation`, and event-specific structured context is carried under `details`.
That keeps the built-in generic output suitable for future providers such as
Discord, Slack, Node-RED, or `n8n` without hard-coding each one up front,
while native `ntfy` support covers the low-cost Synology path directly.

Native `ntfy` renders the same event as an operator-facing text alert rather
than dumping every payload field. The message body uses a small, predictable
shape:

```text
What: <summary>
Affected: <label> / <storage> (<location>)
Why: <operator reason>
Action: <next step, when available>
Context: <host>, <check or operation>, <local timestamp>
```

`ntfy` tags stay intentionally small: `duplicacy`, the broad category, and one
routing tag such as `needs-sudo`, `update-failed`, or `prune-blocked`.
Severity is carried by the `ntfy` title and priority instead of duplicated as a
tag. The context timestamp is rendered in the NAS system timezone from
`/etc/localtime` when available, so alerts from sudo/root health checks match
operator-user alerts on the same device.

### Update Notifications

Self-update notifications are global application settings, not label or storage
settings. Put them in:

```text
<config-dir>/duplicacy-backup.toml
```

Example:

```toml
[update.notify]
notify_on = ["failed"]
interactive = false

[update.notify.ntfy]
url = "https://ntfy.sh"
topic = "duplicacy-updates"
```

`notify_on` defaults to `["failed"]`. You can also opt into `succeeded`,
`current`, and `reinstall-requested` outcomes. Update notifications do not
read label storage secrets. Public `ntfy` topics and unauthenticated webhooks
therefore work without a `<label>-secrets.toml` file.

### Notification Signal Expectations

The notification model keeps signal tight by default:

- `notify_on` defaults to `["degraded", "unhealthy"]`
- `send_for` defaults to `["doctor", "verify"]`
- runtime failures are opt-in
- update failures are opt-in through the global `[update.notify]` config
- interactive TTY runs do not notify unless `interactive = true`
- success events do not notify unless an update outcome such as `succeeded` is
  explicitly listed in `[update.notify].notify_on`

There is currently no built-in deduplication, reminder cadence, or escalation
policy. If a scheduled run fails repeatedly and still matches your notification
policy, it will notify on each matching run. Keep scheduler frequency sensible
and use the receiving system's own suppression or grouping features if you
need more noise control.

### Simulated Notification Sends

`notify test` uses the configured label and storage exactly as a real runtime or
health notification would, but it sends a clearly marked synthetic event with
`category = test`. `notify test update` uses the global update notification
config and simulates an update event without running the updater.

This is useful for validating:

- destination resolution for the selected storage
- storage-scoped notification auth
- provider reachability and acceptance
- global update notification routing, when using `notify test update`

It does not prove that:

- a real backup, prune, or health event has occurred
- a real self-update has occurred
- DSM scheduled-task email is working
- your normal `notify_on` and `send_for` policy would emit for a real event

Provider-specific expectations:

- native `ntfy` sends a real message to the configured topic using the same
  storage-scoped token handling as live notifications; public topics can be
  tested without reading the label secrets file, but token-protected topics
  still need readable token access. The delivered alert uses the compact
  `What` / `Affected` / `Why` / `Action` / `Context` body described above.
- generic webhook sends the same generic JSON payload shape used by live
  notifications, leaving rendering and translation to the receiver

Recommended operator flow:

1. Confirm the selected storage has the provider configured.
2. Start with `notify test --dry-run` if you want to inspect the resolved
   destinations and synthetic payload details without sending anything.
3. Run `notify test` without `--dry-run` to send the real synthetic message.
4. Confirm the message arrives in the receiving system.

## Example Config

```toml
label = "homes"
source_path = "/volume1/homes"

[common]
threads = 4
filter = "e:^(.*/)?(@eaDir|#recycle|tmp|exclude)/$|^(.*/)?(\\.DS_Store|\\._.*|Thumbs\\.db)$"
prune = "-keep 1:728 -keep 91:364 -keep 28:182 -keep 7:28"
log_retention_days = 30
safe_prune_max_delete_percent = 10
safe_prune_max_delete_count = 25
safe_prune_min_total_for_percent = 20

[health]
freshness_warn_hours = 30
freshness_fail_hours = 48
doctor_warn_after_hours = 48
verify_warn_after_hours = 168

[health.notify]
webhook_url = "https://example.invalid/hooks/duplicacy-backup"
notify_on = ["degraded", "unhealthy"]
send_for = ["doctor", "verify", "backup", "prune", "cleanup-storage"]
interactive = false

[health.notify.ntfy]
url = "https://ntfy.sh"
topic = "duplicacy-backup-alerts"

[storage.onsite-usb]
location = "local"
storage = "/volume2/backups/homes"

[storage.offsite-usb]
location = "remote"
storage = "/volume1/duplicacy/duplicacy/homes"

[storage.offsite-storj]
location = "remote"
storage = "s3://gateway.storjshare.io/my-backup-bucket/homes"

[storage.offsite-storj.health]
verify_warn_after_hours = 336

[storage.onsite-rustfs]
location = "local"
storage = "s3://rustfs.local/my-backup-bucket/homes"

[storage.onsite-garage]
location = "local"
storage = "minios://garage@storage.example.test/garage/homes"

[storage.onsite-minio]
location = "local"
storage = "minio://garage@192.168.202.24:3900/garage/homes"
```

## Restore Workspace Naming

Restore commands derive a drill workspace when `--workspace` is omitted.
The default root is `/volume1/restore-drills` and the default execution
template is:

```text
{label}-{storage}-{snapshot_timestamp}-rev{revision}
```

You can set operator defaults in the label config:

```toml
[restore]
workspace_root = "/volume1/restore-drills"
workspace_template = "{label}-{revision}-{storage}-{run_timestamp}"
```

`workspace_root` must already exist when restore execution runs. Use it for the
parent shared-folder location. `workspace_template` controls only the child
folder name; it cannot contain path separators. Supported variables are
`{label}`, `{storage}`, `{snapshot_timestamp}`, `{revision}`, and
`{run_timestamp}`. Runtime flags override config defaults:
`--workspace-root`, `--workspace-template`, or exact `--workspace`.

Template values are sanitised for path safety and portability. Characters
outside ASCII letters, digits, `.`, `_`, and `-` are replaced with `_`, so labels
or storage names containing spaces, punctuation, or non-ASCII characters produce safe
workspace folder names rather than literal copies of the original text.

## Source Path Rule

`source_path` is the snapshot root for the label when the NAS is expected to
run backups. It must be a Btrfs volume or subvolume that can be used directly
as the source of a read-only snapshot.

This is a hard production requirement on Synology DSM. Backups refuse non-Btrfs
source paths by design because live-tree reads would remove the snapshot
consistency guarantee.

`config validate` checks that `source_path` is present, absolute, a directory,
and a Btrfs subvolume root. It does not require the operator account to read
protected source contents; `backup` still runs through `sudo` when root is
needed for complete source access and snapshot creation.

Good examples:

- `/volume1/source-homes`
- `/volume1/source-media-audio`

Bad example:

- `/volume1/source-homes/private-user-data`

That nested path may exist on Btrfs storage, but if it is not itself a Btrfs
volume or subvolume it cannot be used as the backup snapshot source.

When you need to include or exclude directories beneath the snapshot root, keep
`source_path` pointed at the real Btrfs root location and use Duplicacy
filters under `common.filter` or `storage.<name>.filter` to shape what is
actually backed up.

Restore-only disaster recovery access can omit `source_path`. Restore commands
only need the label, storage name, storage value, and any storage secrets to read
existing Duplicacy data. Restore workspaces are derived from the restore job:
`/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>`.
Use `[restore].workspace_root`, `--workspace-root`, and optionally
`workspace_template` / `--workspace-template` to place and name those derived
job folders under an existing operator-managed root, such as a Synology shared
folder.
When `source_path` is omitted, restore output marks the live source as
unavailable and copy-back previews are disabled. Add `source_path` later when
the live source root has been rebuilt and the NAS is ready for backup
validation.

## Secrets

Before invoking a backend that requires storage credentials, the wrapper
checks both required keys for non-blank values. This applies to validation,
backup, retention, health and restore operations that read those credentials.
A path-based repository uses filesystem access. Its notification settings can
still require a secrets file.

Known Duplicacy backends that require runtime storage keys load them from, and
authenticated notification delivery can optionally read storage-scoped tokens
from:

```text
$HOME/.config/duplicacy-backup/secrets/<label>-secrets.toml
```

Overrides:

- `--secrets-dir <path>`
- `DUPLICACY_BACKUP_SECRETS_DIR`

Example:

```toml
[storage.offsite-storj]
health_webhook_bearer_token = "optional-webhook-bearer-token"
health_ntfy_token = "optional-ntfy-bearer-token"

[storage.offsite-storj.keys]
s3_id = "your-access-key-id"
s3_secret = "your-secret-access-key"

[storage.onsite-usb]
health_ntfy_token = "optional-ntfy-bearer-token"
```

Requirements:

- owned by the operator account for normal non-root use
- accepted when running root-required commands through `sudo` from that same operator account
- secrets directory permissions `0700`
- permissions `0600`
- storage keys live under `[storage.<name>.keys]` and are loaded for known Duplicacy backends that require them
- notification auth tokens may be present for any storage entry
- a `[storage.<name>]` section may contain only `health_webhook_bearer_token` and/or `health_ntfy_token` when no storage credentials are needed for that storage entry
- notification auth tokens are storage-scoped; repeat them under each notifying storage entry that needs authenticated delivery

Storage keys under `[storage.<name>.keys]` are passed through to Duplicacy as
runtime preference keys. Use the key names Duplicacy expects for the selected
storage value. S3-compatible Duplicacy schemes `s3://`, `s3c://`,
`minio://`, and `minios://` use `s3_id` and `s3_secret`:

```toml
[storage.onsite-garage.keys]
s3_id = "your-garage-access-key-id"
s3_secret = "your-garage-secret-access-key"

[storage.onsite-minio.keys]
s3_id = "your-access-key-id"
s3_secret = "your-secret-access-key"
```

Native Duplicacy `storj://` storage uses Storj-specific Duplicacy keys:

```toml
[storage.offsite-storj-native.keys]
storj_key = "your-storj-access-grant"
storj_passphrase = "your-storj-passphrase"
```

The bundled installer does not create or rewrite secrets directories or files.

Path-based storage entries do not load storage keys.
They only need a matching secrets file if a notifying storage entry uses
`health_webhook_bearer_token` and/or `health_ntfy_token`.

## Safe Prune Thresholds

Set `common.prune` or a `storage.<name>.prune` override to one or more
`-keep <interval>:<age>` pairs. Both values are whole days. Ages must be
positive and strictly decreasing. An interval of zero removes eligible
revisions older than that age, subject to Duplicacy's retention rules.
For example, `-keep 0:365 -keep 7:30` removes eligible revisions older than
365 days and keeps one per seven days in the older-than-30-day band below
that cut-off. Revisions within the last 30 days stay outside both rules.

`config validate` and `prune` reject malformed schedules and unsupported
flags such as `-r` and `-dry-run` in the policy. The supported modifiers are
`-all`, `-exclusive` and `-exhaustive`. Use the wrapper option `--dry-run`
on the command line to inspect a real preview. With `-all`, the wrapper
counts distinct snapshot ID and revision pairs across the same scope.

The wrapper enforces both limits when the minimum total is met. Below that
minimum the count limit still applies. An exact match to a limit is allowed.


| Threshold | Default | Description |
|---|---|---|
| Max Delete Count | 25 | Maximum revisions a prune may delete |
| Max Delete Percent | 10% | Maximum percentage of revisions a prune may delete |
| Min total for % check | 20 | Percentage threshold only applies at or above this total revision count |

A failed or contradictory inventory normally stops the job. `prune --force`
can override the thresholds and a failed listing command during application.
It cannot authorise an unrecognised successful listing, an inconsistent
preview or an invalid policy. A preview needs a readable inventory even
when `--force` is supplied.

Ordinary prune saves numeric fossil collection records under
`state/fossils-<digest>/` in the operator profile. The digest is the SHA-256
of the configured storage string, including the backend path. Use the same
operator profile and storage string on subsequent runs. Changing either can
separate retention jobs from records needed to reclaim old data. Keep this
directory when moving the profile. The wrapper discards temporary credentials
with the work directory.

`cleanup-storage` is a separate exhaustive, exclusive maintenance command.
Its `--dry-run` displays the planned commands without scanning storage.
Stop other writers before any exclusive operation, including a policy with
`-exclusive`. Local locks cannot coordinate other machines or profiles.

## Health State

The wrapper stores runtime results and health timestamps together in the operator profile.

```text
$HOME/.local/state/duplicacy-backup/state/<label>.<storage>.json
```

When `XDG_STATE_HOME` is set, the state root is
`$XDG_STATE_HOME/duplicacy-backup/state`.

`health status`, `health doctor`, and `health verify` combine this storage-specific state
with live Duplicacy storage inspection. When `duplicacy list` exposes revision
creation times, those storage timestamps are used as the authoritative
freshness signal.

Root-required commands started with `sudo` from the operator account still write
state under the operator profile. The files are kept at mode `0600` and owned by
the operator user so later non-root commands can read the same state.

The state file records the last verification attempt in `last_verify_at`.
The cadence warning uses the previous recorded attempt. A completed,
passing check updates `last_successful_verify_at`. Only a successful
`--chunks` check also updates `last_successful_chunk_verify_at`. An attempt
can therefore be recent while the last successful content check is old
or unavailable.

## Runtime Logs and Locks

Runtime jobs write daily logs to
`$HOME/.local/state/duplicacy-backup/logs/duplicacy-backup.<label>.<storage>-YYYYMMDD.log`
by default. `XDG_STATE_HOME` overrides the state root for logs, locks and
state files. Retention applies only to dated logs for that exact label and
storage. Previous shared logs and other commands' profile logs remain
outside these per-job policies.

A persistent `.guard` file supports a kernel lock. Its presence alone says
nothing about whether a job is running. Keep it in place. The wrapper also
records a diagnostic PID while a job owns the corresponding lock. State
updates use a separate guard and publish complete JSON by atomic rename.

## Conditional Validation

| Validation | Runs when |
|---|---|
| `duplicacy` binary check | backup, prune or cleanup-storage |
| `btrfs` binary check | backup |
| threads validation | `config validate`, backup |
| prune policy syntax validation | `config validate`, prune |
| Btrfs `source_path` subvolume check | `config validate`, backup, `health doctor`; uses unprivileged `stat` filesystem/inode probes and is not required for restore-only access or storage integrity verification |
| storage accessibility check | `config validate` |
| repository readiness and integrity probes | `config validate`, `health status`, `health doctor`, `health verify`; local filesystem repositories are protected OS resources and require `sudo` for these probes |
| storage secrets loading | selected storage scheme requires keys; validation then expects `[storage.<name>.keys]` in the secrets file |

## Output Model

Human-facing screens now make the selected storage shape explicit:

- runtime headers show `Label`, `Storage`, and `Location`
- health headers show `Check`, `Label`, `Storage`, and `Location`
- `config explain` and `config paths` show `Location`
- `config explain` stays read-only by default and does not load storage secrets
- `config validate` assumes the operator-user profile is the normal model and
  reports the selected storage checks directly

`config validate` intentionally keeps its `Resolved` section identity-only:

- `Label`
- `Storage`
- `Config File`

The new storage-model checks are surfaced under `Storage Settings`.

`config validate` keeps repository probing read-only. It does not initialise
storage, create repositories, or modify config/state. Repository readiness is
reported as:

- `Repository Access : Valid`
- `Repository Access : Not initialized`
- `Repository Access : Requires sudo`
- `Repository Access : Invalid (...)`

For an S3 API, run the checks as the operator who owns the secrets file.
This applies to both `location = "local"` and `location = "remote"`.
The name after `--storage` must match the config and keys tables. For
example, `onsite-garage` uses `[storage.onsite-garage]` in the backup TOML
and `[storage.onsite-garage.keys]` in the secrets TOML.

```bash
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup health doctor --storage onsite-garage homes
duplicacy-backup health verify --storage onsite-garage homes
```

`Requires sudo` is expected when validating, checking status, diagnosing, or
integrity-checking a local filesystem repository from the operator account.
Backups write local repository chunk and snapshot metadata as root for
data-at-rest protection, so repository readiness and integrity probes must be
run through `sudo` for those storage entries:

```bash
sudo duplicacy-backup config validate --storage onsite-usb homes
sudo duplicacy-backup health status --storage onsite-usb homes
sudo duplicacy-backup health doctor --storage onsite-usb homes
sudo duplicacy-backup health verify --storage onsite-usb homes
```

For a remote filesystem mount, run the checks as the operator with access
to the mount. See [privileges by storage type](privilege-model.md#privileges-by-storage-type).

When `config validate` can stat a configured `source_path`, Btrfs source
validation is mandatory and fails if the path is not on Btrfs or is not a
subvolume root. Backup uses the same requirement before snapshot work starts,
then relies on sudo/root execution for complete source-tree read access.
Backup and `health doctor` probe the volume that will contain the snapshot.
For a source under `/volume2`, the relevant volume is `/volume2`.

Conditional lines may be reported as `Not checked` when their prerequisite
input is unavailable, such as a missing or non-stat-accessible `source_path`.
In the v9 profile model this should be uncommon; Btrfs source validation,
secrets loading, object repository probing, and remote mounted filesystem
repository probing are designed to run as the operator user when the selected
paths are accessible.

## Current File Naming

The preferred operational layout is one backup config file per label and, when
needed, one matching secrets file:

```text
homes-backup.toml
homes-secrets.toml
```

Every runtime, `config`, and `health` command requires an explicit
`--storage <name>`.
