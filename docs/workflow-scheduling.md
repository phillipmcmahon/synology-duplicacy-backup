# Workflow and Scheduling

## Goal

Use this guide to create simple, repeatable Synology Task Scheduler jobs for
`duplicacy-backup`.

The safest model is:

- run scheduled tasks as the operator user by default
- prefix only root-required commands with `sudo -n`
- keep one scheduled task focused on one operation
- use cadence slots such as daily, weekly, and monthly rather than a large
  custom schedule for every label

## Scheduling Rules

Use these rules before creating tasks:

- `backup` always uses `sudo -n` because it needs btrfs snapshot access and
  full source read access, regardless of whether the storage is local or
  remote.
- `prune` uses `sudo -n` for local filesystem storage because the repository
  files are root-protected OS resources.
- `prune` runs as the operator user for object storage or remote mounted
  filesystem storage when the operator owns the config, secrets, state, log,
  lock, and credential or mount access.
- All health checks, `restore list-revisions`, `restore run` and
  `restore select` require `sudo` for protected local
  filesystem repositories. Use `sudo -n` in scheduled jobs.
- Run these commands as the operator for object storage and remote mounts
  when credentials or mount permissions allow. An S3 endpoint on the local
  network still uses object storage credentials.
- Run `diagnostics` and `restore plan` as the operator for all storage types.
- `cleanup-storage` is manual or exceptional maintenance, not a routine
  schedule.
- `prune --force` is manual only. Do not schedule it routinely.

Keep runtime files in the operator profile and avoid scheduling
non-root-capable tasks as `root` out of habit. Profile-using commands started
from direct root are rejected unless the intended config, secrets, and state
roots are explicit. Schedule the task as the operator user instead, then use
`sudo -n` only for the exact root-required command.

For scheduled root-required commands, add a narrow `/etc/sudoers.d` rule that
allows only the exact `duplicacy-backup` commands used by the scheduler. Do not
grant passwordless sudo for all commands, and avoid granting passwordless sudo
for the whole binary unless that is an explicit site policy decision. See
[`privilege-model.md`](privilege-model.md#least-privilege-sudo-for-scheduled-tasks)
for a generalized sudoers template.

## S3 API tasks

Run these tasks as the operator who owns the config and secrets. Each line
is a **separate DSM task**. Use the same storage name as in the label TOML.
The first group uses the local Garage API. Only the backup task needs a
sudoers entry because it snapshots the source.

```bash
sudo -n /usr/local/bin/duplicacy-backup backup --storage onsite-garage homes
/usr/local/bin/duplicacy-backup health status --storage onsite-garage homes
/usr/local/bin/duplicacy-backup health doctor --storage onsite-garage homes
/usr/local/bin/duplicacy-backup health verify --storage onsite-garage homes
/usr/local/bin/duplicacy-backup prune --storage onsite-garage homes
```

For the remote Storj S3 gateway, use the same privileges.

```bash
sudo -n /usr/local/bin/duplicacy-backup backup --storage offsite-storj homes
/usr/local/bin/duplicacy-backup health status --storage offsite-storj homes
/usr/local/bin/duplicacy-backup health doctor --storage offsite-storj homes
/usr/local/bin/duplicacy-backup health verify --storage offsite-storj homes
/usr/local/bin/duplicacy-backup prune --storage offsite-storj homes
```

Before enabling prune, [preview the policy](cheatsheet.md#prune) for
that destination and check the proposed deletions. Keep maintenance
separate from backups. For content checks, see [verification](#monthly-verify-slot).

## Task Naming

Use a label-first pattern so tasks sort cleanly in DSM:

```text
<Label> Backup <Storage>
<Label> Prune <Storage>
<Label> Health Status <Storage>
<Label> Health Doctor <Storage>
<Label> Health Verify <Storage>
```

Examples:

```text
Homes Backup Onsite USB
Homes Backup Offsite Storj
Homes Prune Onsite USB
Homes Health Status Offsite Storj
```

## Cadence Template

Start with these slots, then put the relevant labels and storage names into each one.

### Frequent Backup Slot

Use for important local or fast storage.

Recommended cadence:

- daily, repeat every 6 hours where appropriate
- keep enough spacing before prune or verify jobs

Command template:

```bash
sudo -n /usr/local/bin/duplicacy-backup backup --storage <storage> <label>
```

Example entries:

```text
homes      -> onsite-usb      -> every 6 hours
plexaudio  -> onsite-usb      -> daily
plexvideo  -> onsite-usb      -> daily
```

### Daily Backup Slot

Use for slower offsite backups or object storage.

Recommended cadence:

- daily
- run after the main onsite backup window

Command template:

```bash
sudo -n /usr/local/bin/duplicacy-backup backup --storage <storage> <label>
```

Example entries:

```text
homes      -> offsite-storj   -> daily
plexaudio  -> offsite-storj   -> daily
```

### Weekly Backup Slot

Use for low-change labels or large data sets that do not need daily backup.

Command template:

```bash
sudo -n /usr/local/bin/duplicacy-backup backup --storage <storage> <label>
```

Example entries:

```text
iso        -> onsite-usb      -> weekly
```

### Prune Slot

Schedule prune separately from backup.

Recommended cadence:

- daily for busy local repositories
- weekly or twice weekly for slower offsite repositories

Command templates:

```bash
# Local filesystem repository
sudo -n /usr/local/bin/duplicacy-backup prune --storage <local-path-storage> <label>

# Object repository or remote mounted filesystem repository
/usr/local/bin/duplicacy-backup prune --storage <object-or-remote-storage> <label>
```

Example entries:

```text
homes      -> onsite-usb      -> daily, with sudo -n
homes      -> offsite-storj   -> weekly, no sudo
```

### Daily Health Slot

Use this for lightweight visibility that a storage entry is reachable and the latest
revision signal is sensible.

Command templates:

```bash
# Local filesystem repositories
sudo -n /usr/local/bin/duplicacy-backup health status --storage <storage> <label>

# Object repositories or remote mounted filesystem repositories
/usr/local/bin/duplicacy-backup health status --storage <storage> <label>
```

Example entries:

```text
homes      -> onsite-usb      -> daily
homes      -> offsite-storj   -> daily
```

### Weekly Doctor Slot

Use this for a deeper repository and configuration check.

Command templates:

```bash
# Local filesystem repositories
sudo -n /usr/local/bin/duplicacy-backup health doctor --storage <storage> <label>

# Object repositories or remote mounted filesystem repositories
/usr/local/bin/duplicacy-backup health doctor --storage <storage> <label>
```

Example entries:

```text
homes      -> onsite-usb      -> weekly
homes      -> offsite-storj   -> weekly
```

### Monthly Verify Slot

Use `health verify` to check that visible revisions reference existing chunks.
A damaged object can still be listed. To check the stored bytes, run
`health verify --chunks` in a separate maintenance window. It uses a fresh
verification cache and can read the entire retained history. Check the
expected runtime and any remote transfer charges before scheduling it.

Choose one command per task. These examples use the `homes` label.

```bash
# Reference checks
/usr/local/bin/duplicacy-backup health verify --storage onsite-garage homes
/usr/local/bin/duplicacy-backup health verify --storage offsite-storj homes
sudo -n /usr/local/bin/duplicacy-backup health verify --storage onsite-usb homes

# Content checks
/usr/local/bin/duplicacy-backup health verify --chunks --storage onsite-garage homes
/usr/local/bin/duplicacy-backup health verify --chunks --storage offsite-storj homes
sudo -n /usr/local/bin/duplicacy-backup health verify --chunks --storage onsite-usb homes
```

For local filesystem jobs, match the scheduled arguments exactly in
[sudoers](privilege-model.md#least-privilege-sudo-for-scheduled-tasks),
including any `--chunks` or `--json-summary` option.

The default `verify_warn_after_hours` is 168 hours (seven days). A monthly
task alone will trigger a warning. Schedule reference checks more frequently
or adjust the threshold to match your policy. The warning uses the previous
recorded attempt at either depth, even if it failed. Monitor
`last_successful_chunk_verify_at` separately for each label and storage.
Only a passing content check updates it.

Schedule a [restore drill](restore-drills.md) as a separate exercise to
confirm that the operator can recover and open files in the workspace.

## Synology Task Scheduler Setup

For each task:

1. Open `Control Panel` -> `Task Scheduler`.
2. Create `Triggered Task` -> `User-defined script`.
3. Choose the operator user as the run-as user.
4. Enter one command from the relevant cadence slot.
5. Use `sudo -n` only where the cadence slot says the command is root-required.
6. Keep one operation per task.

If a task fails with a sudo password prompt or permission error, do not switch
the whole task to run as `root` as a shortcut. Fix the targeted sudoers rule or
the operator profile permissions instead.

## Manual Or Exceptional Maintenance

### Cleanup Storage

Do not make `cleanup-storage` part of the normal recurring schedule.

Use it only for explicit maintenance when no other client is writing to the
repository:

```bash
# Protected local filesystem
sudo /usr/local/bin/duplicacy-backup cleanup-storage --storage onsite-usb homes
```

```bash
# S3 API
/usr/local/bin/duplicacy-backup cleanup-storage --storage onsite-garage homes
```

`cleanup-storage --dry-run` is simulation-only: it prints the validation and
cleanup commands but does not scan chunks or inspect protected repository
metadata.

### Forced Prune

Do not schedule `prune --force` routinely.

Use it only as an explicit operator decision when safe-prune thresholds are
intentionally being overridden:

```bash
# S3 API
/usr/local/bin/duplicacy-backup prune --force --storage onsite-garage homes
```

```bash
# Protected local filesystem
sudo /usr/local/bin/duplicacy-backup prune --force --storage onsite-usb homes
```

## Operational Notes

- Keep DSM scheduler email enabled for raw task failures.
- Use native `ntfy` for richer degraded, unhealthy, and selected runtime alerts.
- Move a later task if it routinely overlaps another task touching the same
  label and storage.
- Prefer changing cadence before combining unrelated commands into one script.

## Supported Boundary

This guide deliberately does not automate Synology Task Scheduler creation.

Reason:

- DSM does not provide a straightforward supported CLI for creating tasks.
- Unsupported internal automation would make the workflow guidance more brittle.

For now, the supported model is:

- documented task naming
- documented cadence slots
- documented script commands
- manual creation in the DSM UI
