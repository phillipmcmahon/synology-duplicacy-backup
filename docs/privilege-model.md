# Privilege Model

`duplicacy-backup` defaults to non-root operation. Root is required only when
the command performs an operating-system action that a normal user cannot do
safely.

## Default User Profile

By default, runtime files live under the user running the command:

```text
$HOME/.config/duplicacy-backup/<label>-backup.toml
$HOME/.config/duplicacy-backup/secrets/<label>-secrets.toml
$HOME/.local/state/duplicacy-backup/logs/
$HOME/.local/state/duplicacy-backup/state/
$HOME/.local/state/duplicacy-backup/locks/
```

`XDG_CONFIG_HOME` and `XDG_STATE_HOME` are honoured when set.

Secrets files must use mode `0600`. For normal non-root commands, the file
must be owned by the user running `duplicacy-backup`. For root-required commands
started with `sudo` from the operator account, the same operator-owned secrets
file is accepted so root-required operations do not require a separate root copy
of the runtime profile. The secrets directory should use mode `0700`.

## Root-Required Commands

These commands require root because of the work they perform:

| Command | Why root is required |
|---|---|
| `backup` | Creates a btrfs snapshot and needs complete source-tree read access. |
| `config validate`, health checks and restore access for protected local filesystem storage | Reads protected metadata and, for content checks or file restores, the stored chunks. `restore plan` only reads configuration and state. |
| `prune` / `prune --dry-run` for local filesystem storage | Reads protected local repository snapshot metadata to produce the safe-prune preview, and may then mutate the repository. |
| `cleanup-storage` for local filesystem storage | Mutates a protected local backup repository. Local repository chunks and snapshots should remain OS-protected and policy-managed. |
| `update --yes` | Activates a managed install under system-owned paths. |
| `rollback --yes` | Changes managed install symlinks under system-owned paths. |

For root-required commands, keep the canonical runtime profile under the
operator user and invoke through `sudo` from that operator account:

```bash
sudo duplicacy-backup backup --storage onsite-usb homes
```

When invoked this way with normal sudo metadata, default config, secrets, logs,
state, and lock paths resolve to the sudoing operator profile, and
`duplicacy-backup` accepts `0600` secrets owned by that operator account.
Profile artefacts written by the sudo-backed process, including logs, locks,
state directories, and state files, are chowned back to that operator account
so later non-root health, diagnostics, and restore commands can keep using the
same profile.

## Ambiguous Direct Root Guard

Do not run profile-using commands from a direct root shell. A direct root shell,
or a stripped environment without complete sudo metadata, has no reliable
operator identity. Older versions silently resolved defaults under `/root`; the
current model rejects that ambiguous posture before config or secrets are read.

For routine use:

- run non-root-capable commands as the operator user
- run root-required commands with `sudo` from that same operator user
- keep config, secrets, logs, state, and locks under the operator profile

Expert direct-root use is intentionally explicit. If a site policy requires a
direct root shell, pass the intended profile roots and state root every time:

```bash
XDG_STATE_HOME=/var/services/homes/operator/.local/state \
  duplicacy-backup config explain \
    --config-dir /var/services/homes/operator/.config/duplicacy-backup \
    --secrets-dir /var/services/homes/operator/.config/duplicacy-backup/secrets \
    --storage onsite-usb homes
```

For label/storage commands, pass both `--config-dir` and `--secrets-dir` so the
whole runtime profile is explicit even when a particular storage entry does not need a
secrets file. Setting `XDG_STATE_HOME` prevents logs, state, and locks from
falling back to `/root`.

## Least-Privilege Sudo For Scheduled Tasks

Synology Task Scheduler can run tasks as the operator user and call `sudo` only
for the exact commands that need root. This keeps the runtime profile under the
operator account while avoiding broad passwordless sudo.

Create a narrow sudoers file with `visudo`:

```bash
sudo visudo -f /etc/sudoers.d/duplicacy-backup-operator
```

Keep only the commands you schedule. Match their absolute path, arguments
and option order exactly. For example, the two verification tasks below
need separate entries because only one includes `--chunks`.

```sudoers
Cmnd_Alias DUPLICACY_BACKUP_SCHEDULED_BACKUPS = \
    /usr/local/bin/duplicacy-backup backup --storage onsite-usb homes, \
    /usr/local/bin/duplicacy-backup backup --storage offsite-storj homes

Cmnd_Alias DUPLICACY_BACKUP_LOCAL_PRUNE = \
    /usr/local/bin/duplicacy-backup prune --storage onsite-usb homes

Cmnd_Alias DUPLICACY_BACKUP_LOCAL_HEALTH = \
    /usr/local/bin/duplicacy-backup health status --storage onsite-usb homes, \
    /usr/local/bin/duplicacy-backup health doctor --storage onsite-usb homes, \
    /usr/local/bin/duplicacy-backup health verify --storage onsite-usb homes, \
    /usr/local/bin/duplicacy-backup health verify --chunks --storage onsite-usb homes

operator ALL=(root) NOPASSWD: DUPLICACY_BACKUP_SCHEDULED_BACKUPS, DUPLICACY_BACKUP_LOCAL_PRUNE, DUPLICACY_BACKUP_LOCAL_HEALTH
```

For a scheduled JSON report, replace the relevant command with its exact
JSON variant, such as `/usr/local/bin/duplicacy-backup health verify --json-summary --storage onsite-usb homes`.
Keep `cleanup-storage` and forced pruning out of the routine schedule.

Set the file mode and validate the rule.

```bash
sudo chmod 0440 /etc/sudoers.d/duplicacy-backup-operator
sudo visudo -cf /etc/sudoers.d/duplicacy-backup-operator
```

Replace `operator`, labels, and storage names with the real scheduled task values.
Use `/usr/local/bin/duplicacy-backup` rather than relying on `PATH`, and use
`sudo -n` in scheduled commands so a missing sudoers entry fails immediately
instead of waiting for a password prompt.

Do not grant passwordless access to the binary without arguments. That
would allow the operator to run every subcommand as root.

## Non-Root-Capable Commands

These commands are intended to run as a normal user when their selected config,
secrets, storage, workspace, state, log, and lock paths are accessible:

| Command | Notes |
|---|---|
| `restore plan` | Reads config/state only and does not probe repository metadata. |
| `restore select` / `restore run` / `restore list-revisions` | Use the operator's credentials for object storage or mount permissions for remote filesystems. Restores write to a private drill workspace without replaying DSM ACLs. Use `sudo` for protected local filesystem repositories. |
| `health status` / `health doctor` | Use `sudo` for protected local filesystem repositories. The Btrfs readiness probes in `health doctor` use unprivileged `stat` calls. |
| `health verify` / `health verify --chunks` | The default checks revision references. Adding `--chunks` reads and verifies chunk contents. Both require `sudo` for protected local filesystem repositories. Use the operator's credentials for object storage or mount permissions for remote filesystems. Neither check needs source Btrfs access. |
| `prune` / `cleanup-storage` for object storage or remote mounted filesystem storage | Mutates storage through Duplicacy credentials or mount permissions. The authority boundary is the credential or mount, not OS root. |
| `cleanup-storage --dry-run` | Simulation-only; prints the repository validation and cleanup commands but does not scan chunks or inspect protected repository metadata. |
| `config` / `diagnostics` / `notify` | Reads config/secrets and writes only normal command output or notifications. |
| `update --check-only` / `rollback --check-only` | Inspects managed install state without changing it. |

## Repository Mutation Boundary

There are three repository access models:

- Local filesystem repositories are protected operating-system resources.
  Backups normally write them as root. Prune, including `prune --dry-run`,
  reads snapshot metadata and must run as root. Actual cleanup-storage mutation
  must also run as root. This prevents ordinary users from inspecting,
  deleting, or rewriting chunks and snapshot metadata outside the tool's
  retention policy.
- Remote mounted filesystem repositories use path-based storage but are not
  root-protected by this tool. Their access boundary is the mount credentials
  and permissions, similar to SMB-over-VPN storage mounted by the operator.
- Object repositories are governed by backend credentials. If the operator owns
  the storage keys and the backend accepts them, prune and cleanup-storage can
  run as that operator user.

This distinction is intentional. Do not chown local backup repositories to make
routine mutation easier unless you have deliberately chosen a different
site-specific security model.

If a command fails with a path permission error, fix the selected path
ownership/mode or pass explicit `--config-dir`, `--secrets-dir`, `--workspace`,
or `--workspace-root` values. Use `sudo` only when the command is performing a
root-required operation or when `config validate` needs to probe a path-based
local repository whose chunk and snapshot metadata is intentionally
root-protected.
