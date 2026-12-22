# Quickstart

This is the shortest useful path from an installed binary to one validated
backup on Synology DSM. It assumes a Btrfs-backed source and a storage entry
that uses S3-compatible Duplicacy credentials.

`duplicacy-backup` does not initialise new Duplicacy repositories. Use the
Duplicacy CLI once for each new storage path. Skip step 3 if the repository
already exists.

| Name in this example | Purpose |
|---|---|
| `homes` | Wrapper label for the source and its configuration files |
| `offsite-s3` | Storage entry selected by `--storage` |
| `data` | Duplicacy snapshot ID used by the wrapper for backups and restores |

Use a separate storage directory or bucket prefix for each source. The
wrapper label alone does not separate their histories.

## 1. Create One Config File

Create `$HOME/.config/duplicacy-backup/homes-backup.toml`:

```toml
label = "homes"
source_path = "/volume1/homes"

[common]
threads = 8
filter = "e:(?i)^(.*/)?(@eaDir|#recycle|tmp|exclude|\\.Trash(-[0-9]+)?)/$|(?i)^(.*/)?(\\.DS_Store|\\._.*|Thumbs\\.db)$"
prune = "-keep 91:728 -keep 28:364 -keep 7:182 -keep 1:28"

[health]
freshness_warn_hours = 24
freshness_fail_hours = 48
doctor_warn_after_hours = 48
verify_warn_after_hours = 168

[storage.offsite-s3]
location = "remote"
storage = "s3://s3.example.com/my-backup-bucket/homes"
```

Secure it:

```sh
mkdir -p "$HOME/.config/duplicacy-backup"
chmod 700 "$HOME/.config/duplicacy-backup"
chmod 600 "$HOME/.config/duplicacy-backup/homes-backup.toml"
```

## 2. Create One Secrets File

Create `$HOME/.config/duplicacy-backup/secrets/homes-secrets.toml`:

```toml
[storage.offsite-s3.keys]
s3_id = "replace-with-access-key"
s3_secret = "replace-with-secret-key"
```

Secure it:

```sh
mkdir -p "$HOME/.config/duplicacy-backup/secrets"
chmod 700 "$HOME/.config/duplicacy-backup/secrets"
chmod 600 "$HOME/.config/duplicacy-backup/secrets/homes-secrets.toml"
```

## 3. Initialise new storage with Duplicacy

Run the native CLI from a dedicated setup directory. Pass `data` as the
snapshot ID and copy the `storage` value from the selected TOML entry.
Supply the backend credentials when Duplicacy prompts for them.

```sh
(
  mkdir -p "$HOME/duplicacy-init/homes/offsite-s3" &&
  cd "$HOME/duplicacy-init/homes/offsite-s3" &&
  duplicacy init data s3://s3.example.com/my-backup-bucket/homes
)
```

If this step fails, check the path and credentials before continuing. If
an existing repository has backups under another snapshot ID, inspect
those revisions with Duplicacy before starting a new history. Changing
the wrapper label does not rename an existing snapshot ID.

## 4. Validate

```sh
duplicacy-backup config validate --storage offsite-s3 homes
```

Validation should report `Result : Passed`. If you see
`Repository Access : Not initialized`, check the endpoint, bucket and
prefix first. Only initialise the location if you intended to start a new
repository there.

## 5. Dry Run

```sh
sudo duplicacy-backup backup --storage offsite-s3 --dry-run homes
```

Backup uses `sudo` because it creates a Btrfs snapshot and reads the full source
tree. Normal sudo metadata keeps config, secrets, logs, state, and locks rooted
under the operator profile rather than `/root`.

## 6. Real Backup

```sh
sudo duplicacy-backup backup --storage offsite-s3 homes
```

After the first backup, check health:

```sh
duplicacy-backup health status --storage offsite-s3 homes
```

For scheduling, restore drills, local filesystem repository rules, and update
workflow, continue with the [documentation index](README.md).
