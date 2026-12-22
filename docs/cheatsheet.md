# Operator Cheat Sheet

Start from the DSM account that owns the profile. The examples use the
`homes` label. Replace the storage name with the entry from your backup TOML.
For a new repository, follow the [quickstart](quickstart.md) first.

| Storage entry | Access | When to use sudo |
|---|---|---|
| `onsite-garage` | Local S3 API | Backup and its preview |
| `offsite-storj` | Remote Storj S3 gateway | Backup and its preview |
| `onsite-usb` | Protected local filesystem | Backup, validation, health, reading or restoring revisions, prune and actual cleanup |

See the [privilege table](privilege-model.md#privileges-by-storage-type)
for exceptions and [DSM tasks](workflow-scheduling.md) for scheduled commands.
Use the [CLI reference](cli.md) for all flags. To schedule a job, run it
as the operator and use `sudo -n` only for commands that need root.

## S3 API storage

Run the following checks without `sudo`. Both S3 examples use the
[operator's keys](configuration.md#secrets). For the remote gateway, replace
`onsite-garage` with `offsite-storj` throughout. The [quickstart](quickstart.md)
uses the name `offsite-s3`.

```bash
duplicacy-backup config paths --storage onsite-garage homes
duplicacy-backup config explain --storage onsite-garage homes
duplicacy-backup config validate --storage onsite-garage homes
duplicacy-backup health status --storage onsite-garage homes
duplicacy-backup health doctor --storage onsite-garage homes
duplicacy-backup health verify --storage onsite-garage homes
duplicacy-backup diagnostics --storage onsite-garage homes
```

To check a different destination, select it explicitly. For example, these
commands report on the offsite copy and list its restore points.

```bash
duplicacy-backup config validate --storage offsite-storj homes
duplicacy-backup health status --storage offsite-storj homes
duplicacy-backup health doctor --storage offsite-storj homes
duplicacy-backup restore list-revisions --storage offsite-storj homes
```

## Common Runs

### Backup

Use `sudo` even for a preview. The wrapper checks the privileges needed
to snapshot the Btrfs source and read all files for any destination.
Choose a destination and preview the backup first.

```bash
sudo duplicacy-backup backup --dry-run --storage onsite-garage homes
sudo duplicacy-backup backup --dry-run --storage onsite-usb homes
```

After checking the preview, run the matching command.

```bash
sudo duplicacy-backup backup --storage onsite-garage homes
```

```bash
sudo duplicacy-backup backup --storage onsite-usb homes
```

### Prune

Preview the proposed deletions for the selected destination. Review the
revision list and retention thresholds before applying the policy.

```bash
duplicacy-backup prune --dry-run --verbose --storage onsite-garage homes
duplicacy-backup prune --dry-run --verbose --storage offsite-storj homes
sudo duplicacy-backup prune --dry-run --verbose --storage onsite-usb homes
```

Run only the command for the reviewed repository. The API credentials
must allow the changes. Reserve `--force` for a deliberate manual override.

```bash
duplicacy-backup prune --storage onsite-garage homes
```

```bash
duplicacy-backup prune --storage offsite-storj homes
```

```bash
sudo duplicacy-backup prune --storage onsite-usb homes
```

### Manual cleanup

`cleanup-storage --dry-run` only prints the planned commands. It does
not scan chunks. You can simulate cleanup as the operator for either type.

```bash
duplicacy-backup cleanup-storage --dry-run --storage onsite-garage homes
duplicacy-backup cleanup-storage --dry-run --storage onsite-usb homes
```

Use actual cleanup only for exceptional maintenance. Keep other clients
idle and run one command for the intended repository.

```bash
duplicacy-backup cleanup-storage --storage onsite-garage homes
```

```bash
duplicacy-backup cleanup-storage --storage offsite-storj homes
```

```bash
sudo duplicacy-backup cleanup-storage --storage onsite-usb homes
```

## Health Checks

`health verify` checks that the chunks referenced by visible revisions exist.
A chunk can pass that check and still be unreadable. `health verify --chunks`
reads and verifies the contents with a fresh cache. Allow time for the entire
retained history and check remote transfer costs first.

```bash
# Protected local filesystem
sudo duplicacy-backup health status --storage onsite-usb homes
sudo duplicacy-backup health doctor --storage onsite-usb homes
sudo duplicacy-backup health verify --storage onsite-usb homes

# Remote S3 gateway
duplicacy-backup health verify --storage offsite-storj homes
```

Choose one destination for a content check. The remote check can incur
download charges.

```bash
duplicacy-backup health verify --chunks --storage onsite-garage homes
```

```bash
duplicacy-backup health verify --chunks --storage offsite-storj homes
```

```bash
sudo duplicacy-backup health verify --chunks --storage onsite-usb homes
```

Add `--json-summary` to collect a machine-readable report.

```bash
duplicacy-backup health verify --json-summary --storage onsite-garage homes
sudo duplicacy-backup health verify --json-summary --storage onsite-usb homes
```

In the JSON report, check `verification_depth` and `verification_passed`.
`last_successful_chunk_verify_at` records the most recent successful content
check when available. A freshness warning can still affect overall health.

Health exit codes

- `0` healthy
- `1` degraded
- `2` unhealthy

Runtime, config, notify, and update failures exit `1`. Health commands keep
their health-specific exit-code contract, so a health pre-run failure such as a
logger or privilege problem exits `2`.

## Config Commands

```bash
# Validate a protected local filesystem repository
sudo duplicacy-backup config validate --storage onsite-usb homes

# Explain config for homes on storage offsite-storj
duplicacy-backup config explain --storage offsite-storj homes

# Show resolved paths for homes on storage offsite-storj
duplicacy-backup config paths --storage offsite-storj homes
```

## Diagnostics

```bash
# Gather a redacted support bundle for homes on storage onsite-usb
duplicacy-backup diagnostics --storage onsite-usb homes

# Write machine-readable diagnostics for support or automation
duplicacy-backup diagnostics --storage offsite-storj --json-summary homes
```

- Use `diagnostics` when you need one pasteable view of resolved config paths, storage scheme, secrets presence, state freshness, last run status, and basic path permissions.
- Diagnostics redacts secret values; it reports whether required storage keys are present, not the key contents.
- It does not run backup, prune, restore, or storage cleanup.

## Restore Drills

```bash
# List, plan or start a guided restore using the S3 API
duplicacy-backup restore list-revisions --storage onsite-garage homes
duplicacy-backup restore plan --storage onsite-garage homes
duplicacy-backup restore select --storage onsite-garage homes
duplicacy-backup restore select --storage offsite-storj homes

# Protected USB filesystem
duplicacy-backup restore plan --storage onsite-usb homes
sudo duplicacy-backup restore list-revisions --storage onsite-usb homes
sudo duplicacy-backup restore select --storage onsite-usb homes
```

For a single file, substitute a listed revision and the path within it.
Use an existing drill root the operator can write to outside the live
source. Check the destination before confirming the restore.

```bash
duplicacy-backup restore run --storage onsite-garage --revision 2403 --path docs/readme.md --workspace-root /volume1/restore-drills homes
```

At the restore-point prompt, enter the displayed choice number, or type a
revision ID with `r<id>` or `rev <id>`. Compare a restored file with a known
good copy from the same revision. The drill uses private permissions and
does not recreate DSM ACLs. Review permissions before
[manual copy-back](restore-drills.md#copy-back-deliberately).

## Notifications

```bash
# Preview the notification settings for the S3 destination
duplicacy-backup notify test --dry-run --storage onsite-garage homes

# Test label-scoped notification delivery for one storage
duplicacy-backup notify test --storage onsite-usb homes

# Test global update notification delivery
duplicacy-backup notify test update --provider ntfy --dry-run
```

Notification setup, auth tokens, and policy live in
[Configuration and secrets](configuration.md#notifications).

## Updates

```bash
duplicacy-backup update --check-only
sudo duplicacy-backup update --yes
duplicacy-backup rollback --check-only
sudo duplicacy-backup rollback --yes
```

Check the rollback selection before activation. It can be a release candidate.
Use [Operations](operations.md#upgrade-and-rollback) for install, update, and
rollback workflow. Use [Update trust model](update-trust-model.md) for checksum
and attestation choices.

## Key Paths

```text
/usr/local/bin/duplicacy-backup
$HOME/.config/duplicacy-backup/<label>-backup.toml
$HOME/.config/duplicacy-backup/secrets/<label>-secrets.toml
$HOME/.local/state/duplicacy-backup/state/<label>.<storage>.json
```

Use [Operations](operations.md#runtime-locations-after-install) for install
layout and runtime path details.

## Rules Of Thumb

- Start with `--dry-run` for destructive or unfamiliar commands.
- Initialise new storage once with the snapshot ID `data`. See the [quickstart](quickstart.md).
- Schedule backup, prune, health, and diagnostics as separate DSM tasks.
- Use `sudo -n` only for root-required scheduled commands.
- Use `--json-summary` when automation needs machine-readable output.
- Use `duplicacy-backup --help-full` or [CLI reference](cli.md) for full syntax.

Detailed guides:

- [Workflow and scheduling](workflow-scheduling.md)
- [Configuration and secrets](configuration.md)
- [Privilege model](privilege-model.md)
- [Restore drills](restore-drills.md)
- [Operations](operations.md)
- [Update trust model](update-trust-model.md)

## Help

```bash
duplicacy-backup --help
duplicacy-backup --help-full
duplicacy-backup config --help
duplicacy-backup update --help
duplicacy-backup restore --help-full
```
