# How It Works

This document is the detailed internal guide for `synology-duplicacy-backup`.

It answers questions like:

- What actually happens when the binary starts?
- Which package owns which decisions?
- Where does config become runtime behaviour?
- Where do operator-facing messages come from?
- If I need to change backup, prune, or storage cleanup behaviour, where do I look?

If you want the short version, start with [architecture.md](architecture.md).
This is the longer walkthrough.

## Contents

- [Mental Model](#mental-model)
- [Top-Level Runtime Flow](#top-level-runtime-flow)
- [Architecture Overview](#architecture-overview)
- [Main Packages](#main-packages)
- [Request Phase](#request-phase)
- [Environment and Metadata Seams](#environment-and-metadata-seams)
- [Label-Storage Model](#label-storage-model)
- [Plan Phase](#plan-phase)
- [Execute Phase](#execute-phase)
- [Presentation Layer](#presentation-layer)
- [Error Translation](#error-translation)
- [Backup Flow](#backup-flow)
- [Prune Flow](#prune-flow)
- [Cleanup Lifecycle](#cleanup-lifecycle)
- [Logging and Output](#logging-and-output)
- [Testing Strategy](#testing-strategy)
- [Where To Change Things](#where-to-change-things)
- [Practical Reading Order](#practical-reading-order)
- [Short Summary](#short-summary)

## Mental Model

The application now follows an explicit command-specific request model:

```text
parsed Request -> command-specific request -> handler
```

Only runtime operations continue into the full execution path:

```text
RuntimeRequest -> Plan -> Execute
```

That is the core architectural idea.

- typed command means: the registry-selected command plus its transitional
  request payload.
- command-specific request types mean: the narrow input each handler actually
  needs.
- `Plan` means: the fully validated, resolved runtime execution contract.
- `Execute` means: the side-effecting runtime path that actually does the work.

The main benefit of this split is that the code no longer mixes:

- argument parsing
- environment validation
- config/secrets loading
- summary rendering
- command execution
- cleanup

inside one large coordinator.

## Top-Level Runtime Flow

At runtime, the application enters through:

- [`cmd/duplicacy-backup/main.go`](../cmd/duplicacy-backup/main.go)

The high-level path is:

```text
main
  -> run
    -> runWithArgs
      -> command.ParseRequest
      -> handled help/version output, or typed command dispatch
           -> config / diagnostics / notify / rollback / update / health / runtime
```

In other words:

1. Parse CLI intent.
2. Print handled help/version output immediately, or dispatch the typed command
   by registry family and project its request payload into the matching
   command-specific request type.
3. Initialise logging, build a plan, and execute only when the selected runtime
   path actually needs those steps.

Supporting packages now keep adjacent concerns together:
- `internal/command` owns CLI request parsing and help text
- `internal/health` owns health command orchestration, health reporting, health
  JSON output, and health presentation
- `internal/notify` owns notification delivery and notify-test reporting
- `internal/update` owns self-update planning, download, checksum and
  attestation verification, install execution, and managed rollback activation
- `internal/presentation` owns shared output formatting and the runtime presenter

## Architecture Overview

```mermaid
flowchart TD
    A["main.go"] --> B["command.ParseRequest"]
    B --> C{"Handled output?"}
    C -->|yes| C1["Print help/version text"]
    C -->|no| D["dispatchRequest"]
    D --> E["config command handler"]
    D --> F["notify command handler"]
    D --> G["update command handler"]
    D --> G2["rollback command handler"]
    D --> H["health runner"]
    D --> H2["diagnostics command handler"]
    D --> I["runtime planner"]
    I --> J["Plan"]
    J --> K["Executor.Run"]
    K --> L["Presenter"]
    K --> M["Cleanup helpers"]
    K --> N["Prune policy helpers"]
    I --> O["config"]
    I --> P["secrets"]
    I --> Q["btrfs validation"]
    K --> R["duplicacy"]
    K --> S["btrfs snapshot ops"]
    K --> T["permissions"]
    K --> U["lock"]
    K --> V["logger"]
    K --> W["exec runner"]
    G --> X["Updater.Run"]
    G --> Y["workflow update notification hook"]
```

## Main Packages

### Entry point

- [`cmd/duplicacy-backup/main.go`](../cmd/duplicacy-backup/main.go)

This file should stay thin.

It owns:

- application version/build metadata
- runtime/bootstrap wiring
- logger initialisation for health and runtime execution paths
- transition from CLI arguments into workflow

It should not own business logic for backup, prune, or storage cleanup
behaviour.

### Command package

- [`internal/command`](../internal/command)

This is the command-surface layer.

It owns:

- request parsing
- CLI help and usage text
- request-level validation

### Workflow package

- [`internal/workflow`](../internal/workflow)

This is the orchestration layer.

It owns:

- runtime/environment seams
- plan building
- runtime execution
- workflow-specific execution sequencing and policy

This package is now the heart of the application.

### Health package

- [`internal/health`](../internal/health)

This package owns health-specific report modelling and presentation.

It owns:

- health command orchestration
- health JSON report shaping
- health report status/failure semantics
- verify result reconciliation for failed or missing revision integrity results
- health-specific terminal presentation helpers

The default `health verify` runs `duplicacy -no-script check -persist`.
Passing revision rows confirm that references resolve. A native error still
fails the check, even when all the visible revisions have passing rows.
The report retains any available revision counts.

`health verify --chunks` adds `-chunks` to read chunk contents. The adapter
streams progress and requires a native completion count without skipped
cached checks. JSON distinguishes `verification_depth` (`references` or
`chunks`), `verification_passed` and overall health. Freshness or cadence
can affect the overall result independently of the data check.

### Notify package

- [`internal/notify`](../internal/notify)

This package owns provider delivery and notify-test reports.

It owns:

- generic notification payload modelling
- webhook and native `ntfy` delivery
- notify-test terminal and JSON report shaping

Webhook and `ntfy` requests require a direct HTTP 2xx response. The client
does not follow redirects, so a login page cannot turn a redirected POST
into a successful GET.

### Update package

- [`internal/update`](../internal/update)

This package owns the managed update and rollback command paths.

It owns:

- [`internal/update/update.go`](../internal/update/update.go): updater construction, command handoff, high-level run flow, and update plan assembly
- [`internal/update/release.go`](../internal/update/release.go): GitHub release lookup and platform asset naming
- [`internal/update/attestation.go`](../internal/update/attestation.go): optional GitHub release-asset attestation verification
- [`internal/update/package.go`](../internal/update/package.go): package download, checksum verification, archive extraction, and binary discovery
- [`internal/update/install.go`](../internal/update/install.go): managed install layout detection, operator confirmation, and packaged installer execution
- [`internal/update/rollback.go`](../internal/update/rollback.go): retained-version discovery, rollback confirmation, and managed symlink activation
- [`internal/update/report.go`](../internal/update/report.go): operator-facing update report rendering

### Presentation package

- [`internal/presentation`](../internal/presentation)

This package owns shared runtime/config presentation helpers.

It owns:

- runtime presenter behaviour used by backup/prune/cleanup execution
- config/report line formatting helpers
- shared output-shaping logic that should not live in orchestration code

### Domain packages

These packages do focused work and should stay relatively narrow:

- [`internal/config`](../internal/config)
  Parses and validates config files.
- [`internal/secrets`](../internal/secrets)
  Loads and validates label secrets files.
- [`internal/btrfs`](../internal/btrfs)
  Validates btrfs locations and manages snapshots.
- [`internal/duplicacy`](../internal/duplicacy)
  Prepares and runs Duplicacy commands.
- [`internal/lock`](../internal/lock)
  Kernel-backed advisory locking with diagnostic PID directories.
- [`internal/logger`](../internal/logger)
  Structured log formatting and log cleanup.
- [`internal/exec`](../internal/exec)
  Shared command execution abstraction and test mocks.
- [`internal/errors`](../internal/errors)
  Typed internal error contracts.

## Request Phase

The request phase lives in:

- [`internal/command/registry.go`](../internal/command/registry.go)
- [`internal/command/request.go`](../internal/command/request.go)
- [`internal/command/request_runtime.go`](../internal/command/request_runtime.go)
- [`internal/command/request_restore.go`](../internal/command/request_restore.go)
- [`internal/command/usage.go`](../internal/command/usage.go)
- [`internal/command/usage_restore.go`](../internal/command/usage_restore.go)
- [`internal/workflow/request.go`](../internal/workflow/request.go)

The job of the request phase is to answer:

> What did the operator ask for?

It does not answer:

> Is that possible on this machine?
> Where are the files?
> What are the exact commands?

### What `Request` contains

The parser `Request` contains raw CLI intent only:

- selected runtime command such as `backup`, `prune`, or `cleanup-storage`
- `--force` as a prune-threshold override for `prune`
- `--storage <name>` as the explicit configured storage selector
- `--dry-run`
- config/secrets directory overrides
- source label
- command selectors for `config`, `diagnostics`, `notify`, `restore`,
  `rollback`, `update`, and `health`

Runtime operations are first-class CLI commands rather than combinable
operation flags. Workflow projects the parser request into a `RuntimeRequest`
with one `RuntimeMode`, so backup, prune, and cleanup-storage remain mutually
exclusive inside the runtime planner:

`cleanup-storage` requests `duplicacy -log prune -exhaustive -exclusive` as a
standalone maintenance step. `prune --force` only affects prune threshold
enforcement, so these are valid and distinct intents:

- safe prune
- storage cleanup
- forced prune

`prune --dry-run` reads repository metadata and runs the native preview in
a private work directory. It has the same local repository permissions as
a live prune. `cleanup-storage --dry-run` only displays commands.

### Command registry

`internal/command` keeps one command registry for the public CLI surface. Each
entry records the command family, parser, help coverage, DSM requirement, and
profile/root policy. `ParseRequest` uses that registry for top-level command
routing and returns a typed command value. Dispatch uses the same metadata when
checking DSM and direct-root profile rules, so there is no second command
routing table in the entrypoint.

The remaining transitional piece is the request payload carried by that typed
command. Fully command-specific request structs can replace it later without
creating another parallel dispatch table.

### What happens in `ParseRequest`

`ParseRequest` performs:

1. `--help` and `--version` early handling
2. raw flag parsing
3. explicit operation validation
4. request validation
5. source-label validation

### How parse output is dispatched

`ParseRequest` returns either handled output or a typed command.

Handled output is terminal and side-effect free. `runWithArgs` prints it and
returns without creating a logger, reading config, checking privileges, or
touching backup state.

Unresolved commands go through typed command dispatch in
[`cmd/duplicacy-backup/dispatch.go`](../cmd/duplicacy-backup/dispatch.go):

- config routes to `workflow.HandleConfigCommand`
- diagnostics routes to `workflow.HandleDiagnosticsCommand`
- notify routes to `workflow.HandleNotifyCommand`
- restore routes to `restore.HandleRestoreCommand`
- rollback routes to the managed rollback adapter in the update package
- update routes to the update adapter and the update notification hooks
- health routes to `health.NewHealthRunner(...).Run(...)`
- runtime backup/prune/cleanup projects to `RuntimeRequest`, then passes
  through `Planner.Build` followed by `Executor.Run`

This dispatch point is why global commands such as `update`, `rollback`, and
`notify test update` do not inherit label-storage runtime requirements. It also
keeps diagnostics and restore drill commands out of the runtime executor path:
`diagnostics` is non-mutating, `restore plan` and `restore list-revisions` are
read-only, `restore select` is an interactive revision-first guide that can
inspect or delegate a restore only after explicit confirmation, and
`restore run` prepares or reuses a drill workspace.

After confirmation the wrapper reads the manifest once per job with
`duplicacy -no-script cat -r N`. It matches each snapshot-relative path or
glob against the manifest and stops before transferring files if a selection
has no matches. It creates the directories, including empty ones, and excludes
directory metadata from `duplicacy -no-script restore`. The restore uses
`-ignore-owner` and `-hash`. The wrapper checks the restored entries and sets
private permissions for inspection. For the matching rules and modes, see the
[CLI reference](cli.md#restore-commands). Progress goes to stderr and the
final report goes to stdout.

Local filesystem restore repositories are root-protected OS resources, so
`restore list-revisions`, `restore select`, and `restore run` require `sudo`
for those storage. Object restore remains governed by the operator profile and
storage credentials; remote mounted filesystem restore remains governed by the
operator profile and mount permissions.

`diagnostics` is the support-bundle path. It resolves one label and storage,
redacts secret values, reports config/storage/state/path context, and exits
without running Duplicacy backup, prune, restore, or cleanup operations.

`rollback` is the managed-install recovery path. It inspects retained
versioned binaries under the managed install root, chooses either the newest
previous retained version or an explicit `--version`, and activates it by
changing the managed `current` symlink. It does not download releases and does
not modify runtime config or secrets.

### Why this matters

The request phase is intentionally cheap and non-invasive.

It does not:

- initialise work directories
- read config files
- check for root
- check for `duplicacy`
- acquire a lock

That keeps the CLI boundary predictable and easy to test.

## Environment and Metadata Seams

The environment abstraction lives in:

- [`internal/workflow/env.go`](../internal/workflow/env.go)

It provides injectable functions for:

- effective user id
- `PATH` lookups
- lock construction
- source-lock construction
- time
- temp dir
- PID
- environment variables
- executable discovery
- symlink evaluation
- signal registration

This is the main seam that makes entrypoint and workflow tests practical without
mocking whole packages.

`Metadata` holds stable application-level constants like:

- script name
- version
- build time
- root volume
- lock directory parent
- log directory

## Label-Storage Model

The operational identity is now:

```text
label + storage
```

Examples:

- `homes/onsite-usb`
- `homes/offsite-storj`

That identity flows through:

- config selection: `<label>-backup.toml`
- secrets selection: `<label>-secrets.toml` plus `[storage.<name>]`
- state files: `<label>.<storage>.json`
- machine JSON summaries: `label` plus `storage`
- repository-phase locking: one lock per label-storage pair

The runtime and health writers serialise each read, modification and save
under a separate `<label>.<storage>.json.guard` lock. The writer prepares a
private temporary file, sets its ownership and atomically renames it over
the old file. Readers can see either complete version. A job that fails
to obtain the runtime lock cannot overwrite the owner's state.

The last verification attempt, the last successful verification and the
last successful chunk check have separate timestamps. A failed check
does not advance the success timestamps.

Each storage entry also resolves into a small operational model:

```text
storage + location
```

- `storage` is passed directly to Duplicacy
- `location` is the operational placement: `local` or `remote`

Supported locations are intentionally limited to:

- local
- remote

This keeps every storage backend behind Duplicacy while still giving operators
useful scheduling and reporting language. Local disk paths, mounted remote
filesystem paths, native Duplicacy backends, and S3-compatible services all use
one storage shape. A mounted remote filesystem can use a path-based storage value
with `location = "remote"`; a local RustFS or MinIO service can use URL-like
storage with `location = "local"`.

## Plan Phase

The plan phase lives mainly in:

- [`internal/workflow/planner.go`](../internal/workflow/planner.go)
- [`internal/workflow/plan.go`](../internal/workflow/plan.go)
- [`internal/workflow/summary.go`](../internal/workflow/summary.go)

The job of the planner is to answer:

> Given this request and this machine, what exactly should execution do?

### Planning rules

Planning is allowed to:

- inspect the environment
- validate prerequisites
- read config
- read secrets
- derive paths
- derive operation mode text
- derive summary lines

Planning is not allowed to:

- format operator-facing dry-run command strings
- create directories
- acquire locks
- create snapshots
- run Duplicacy operations
- change permissions
- delete anything

That is an important design rule.

### What `Planner.Build` does

`Build` performs these steps:

1. `validateEnvironment(req)`
2. `deriveRuntimePlan(req)`
3. `loadConfig(plan)`
4. `plan.applyConfig(cfg, runtime)`
5. `loadSecrets(plan)` when the selected storage value needs secrets
6. `SummaryLines(plan)`

### `validateEnvironment`

This checks:

- root execution
- `duplicacy` availability for backup, prune and storage cleanup
- `btrfs` availability when backup work is requested

### `deriveRuntimePlan`

This creates the first concrete runtime shape:

- backup label
- timestamp
- temp work root
- snapshot source and destination
- repository path
- config path
- secrets path
- whether Duplicacy setup and snapshots are needed

This is where abstract user intent becomes machine-specific paths.

### `loadConfig`

This is where config becomes behaviour.

It:

- checks the config file exists
- parses the label config structure
  - top-level `label`
  - top-level `source_path`
  - optional `[common]`
  - optional `[health]`
  - optional `[health.notify]`
    - generic webhook JSON for health outcomes and opt-in runtime failures
    - optional native `[health.notify.ntfy]` destination
  - one or more `[storage.<name>]`
  - optional `[storage.<name>.health]`
  - optional `[storage.<name>.health.notify]`
- applies values into `config.Config`
- validates required keys
- validates thresholds
- validates the storage model:
  - storage value
  - deployment location
- checks the configured prune policy before deriving runtime prune arguments
- validates backup thread rules

The planner checks Btrfs readiness against the configured source and the
volume containing the planned snapshot. For example, a source under
`/volume2` needs a working `/volume2`.

Self-update notifications read global app config from
`<config-dir>/duplicacy-backup.toml` when `[update.notify]` is present.

After this step, the plan is populated with things the executor can use directly:

- `Threads`
- `Filter`
- `FilterLines`
- `PruneArgs`
- `LogRetentionDays`
- safe-prune thresholds
- operation mode string
- storage value
- location

Operationally, `source_path` is expected to be the real Btrfs volume or
subvolume root for the label when the NAS is going to run backups. Fine-grained
inclusion and exclusion under that root is handled by Duplicacy filters, not by
pointing `source_path` at an arbitrary nested child directory.

Restore-only disaster recovery access is deliberately looser. Restore commands
can read an existing repository without `source_path`, because the original
source tree may not exist on a replacement NAS yet. In that mode, copy-back
context is unavailable. The default drill workspace is derived from the restore
job itself:
`/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>`.
If the operator supplies `--workspace-root`, that existing root remains
operator-managed and the tool creates the derived job folder underneath it.

### `loadSecrets`

This runs only when the selected storage value needs secrets.

It:

- resolves the exact secrets path
- loads the file
- validates ownership/permissions
- validates generic storage key values
- requires both `s3_id` and `s3_secret` for S3-compatible storage, or
  `storj_key` and `storj_passphrase` for native Storj

The resulting `Secrets` object is attached to the plan.

Path-based Duplicacy storage entries do not call `loadSecrets` for storage
credentials, even when their `location` is `remote`. URL-like storage values
only call `loadSecrets` when that backend requires runtime keys. That is a
deliberate consequence of the model: the Duplicacy storage value drives
credential requirements, not deployment location.

### What the `Plan` now represents

The `Plan` is no longer just “resolved config plus some flags.”

It is the runtime data contract.

It stores those concerns in explicit named sections so future changes can be
discussed in the right shape:

- `PlanRequest` for mode decisions and resolved operator intent
- `PlanConfig` for label, storage, health notify, prune, and threshold values
- `PlanPaths` for resolved filesystem, config, secrets, snapshot, and storage paths

Together, those sections contain:

- loaded secrets
- summary-ready values
- cleanup-relevant paths

Dry-run command text is not stored in the plan. The runtime command presenter
formats that text lazily from `PlanRequest`, `PlanConfig`, and `PlanPaths` at
the execution edge. That keeps planning data-only while still keeping executor
logic focused on sequencing instead of string assembly.

The more complete the data plan is, the less the executor has to know about
request parsing or config internals.

## Execute Phase

The execution phase lives mainly in:

- [`internal/workflow/executor.go`](../internal/workflow/executor.go)
- [`internal/workflow/cleanup.go`](../internal/workflow/cleanup.go)
- [`internal/workflow/prune.go`](../internal/workflow/prune.go)

The job of the executor is to answer:

> Given this plan, in what order do we perform the side effects?

### What `Executor` owns

`Executor` owns:

- signal handling
- log retention cleanup
- lock acquisition
- header/summary printing
- Duplicacy setup
- backup execution
- prune execution
- storage cleanup execution
- final cleanup
- exit code

It should not need to recalculate planning decisions.

### `Executor.Run`

1. Register deferred cleanup, apply this job's log retention and handle any
   interactive safety prompt.
2. Connect termination signals to the run context and acquire the target lock.
3. Print the run header and, in verbose mode, the planned configuration.
4. Run the selected operation, recording each phase and its result.
5. Clean up owned paths, finish the report and update local state for a
   live job that acquired its lock.
6. Release the target lock, deliver any configured failure notification and
   print the final status.

The executor translates errors through `internal/operator`. Failed or
incomplete operations return code `1`. The signal handler only requests
cancellation. The executor waits for the child command to finish before
cleaning up or releasing its lock.

## Presentation Layer

Presentation is handled by:

- [`internal/presentation/runtime.go`](../internal/presentation/runtime.go)

This package exists so `Executor` does not have to mix sequencing with formatting.

The presenter owns:

- startup header
- configuration summary
- command stdout/stderr streaming
- prune preview summary lines
- final completion block

This is intentionally small, but it helps keep runtime flow readable.

All command surfaces should use the shared operator-facing vocabulary in
`internal/presentation` for repeated labels and status values. Internal report
keys can remain domain-specific for JSON and tests, but display output should
prefer common labels such as `Config File`, `Source Path`, `Repository Access`,
and `Integrity Check` whenever commands describe the same operational concept.

The CLI has two intentional output modes. Report-style commands such as
`config`, `diagnostics`, `restore plan`, and `restore list-revisions` print
compact plain reports for inspection and copy/paste review. Long-running or
state-changing commands such as `backup`, `prune`, `cleanup-storage`, and
`health` print timestamped framed logs so progress, alerts, and final status
remain visible in terminals, DSM scheduled-task logs, and captured smoke output.
Both modes must use the same labels, status values, and remediation language.

## Error Translation

Operator-facing message translation is handled by:

- [`internal/operator/messages.go`](../internal/operator/messages.go)

This is an important boundary.

The design rule is:

- domain packages return typed/internal errors
- `internal/operator` owns final operator-facing wording

That keeps message tone and punctuation consistent.

`config validate` also follows this rule. It performs a read-only readiness
probe for the selected repository and reports operator-facing outcomes such as
`Valid`, `Not initialized`, `Requires sudo`, and `Invalid (...)` without
initialising storage or mutating repository state. `Requires sudo` is used for
local filesystem repositories because their chunk and snapshot metadata is
intentionally protected by root-owned OS permissions.

For source paths, `config validate` proves path presence and Btrfs subvolume
shape with stat-style checks. It does not require the operator account to read
protected source contents; actual backup execution remains the root/sudo path
that creates the snapshot and reads the snapshot tree.

`health status`, `health doctor`, and `health verify` use the same local
repository privilege boundary for repository probes: local filesystem
repositories should be checked with `sudo`, while remote mounted filesystem
repositories remain governed by mount credentials and object repositories
remain governed by configured storage credentials.

### Main error families

The translator understands:

- `RequestError`
- `MessageError`
- `ConfigError`
- `SecretsError`
- `LockError`
- `BackupError`
- `PruneError`
- `SnapshotError`
- `PermissionsError`

If an error is not explicitly translated, the workflow falls back to a normalized sentence version of `err.Error()`.

### Why this is useful

Without this layer, user-facing wording gets scattered across:

- config parsing
- secrets loading
- locking
- backup/prune execution
- cleanup

With this layer, output consistency has one main owner.

## Backup Flow

The executor holds the label and storage lock throughout the run. It
takes the source lock for read-only Btrfs snapshot creation, then opens
the snapshot directory to track ownership. It creates an exclusive private
work directory, writes Duplicacy preferences and any filter rules, then
runs `duplicacy -log backup -stats -threads <n>` against the snapshot.

[The warning parser](../internal/duplicacy/warnings.go) recognises skipped
files and unreadable directories even if Duplicacy returns success. It
reconciles individual warnings with Duplicacy's summary so the same
omission is counted once. A partial backup can create a revision. The
wrapper reports failure and includes the counts in JSON and configured
failure alerts. Expected filter exclusions do not cause a partial result.

## Prune Flow

1. Validate the retention policy and acquire the job lock.
2. Prepare a private work directory and check access with
   `duplicacy -no-script list`. The probe avoids listing every file in
   every revision.
3. For ordinary prune, lock the repository's local fossil records and copy
   the numeric collection files into the disposable cache.
4. Run `duplicacy -no-script prune <policy> -dry-run` and list revisions
   in the matching scope. The adapter compares snapshot ID and revision
   pairs so equal revision numbers under different IDs stay distinct.
5. Reject unrecognised output or inconsistent deletion candidates. Apply
   the count and percentage limits. The percentage comparison uses integer
   cross-multiplication to avoid rounding errors.
6. For `--dry-run`, finish after the preview. Otherwise run
   `duplicacy -log prune <policy>` if the checks permit it. The
   [configuration reference](configuration.md#safe-prune-thresholds)
   describes the limits of `--force`.

[Collection handling](../internal/workflow/fossils.go) preserves the
records needed by later ordinary prune jobs. They live under the profile's
`state/fossils-<digest>/`, keyed by the SHA-256 of the configured storage
string. A preview changes only the temporary copy. After an interrupted
application, the wrapper preserves prior records and saves any new ones it
can read. It retires missing records only after a successful application.
Exclusive operations bypass this cache.

`cleanup-storage` is a separate exhaustive, exclusive operation. Prevent
other clients from writing to the same repository before running it.
Failed native deletion warnings make maintenance fail and appear as
`failed_deletions` in the JSON report and configured alert.

## Cleanup Lifecycle

[Cleanup](../internal/workflow/cleanup.go) runs once under the executor's
control. The job keeps descriptors open for directories it created. Before
removal it compares each current path with the recorded directory identity.
A collision, replacement or source-lock failure leaves the affected path in
place. Snapshot cleanup reacquires the source lock and uses only
`btrfs subvolume delete`. If that fails, the job reports the path and leaves
it for inspection. Recursive removal is confined to the job's own work
directory.

[Lock acquisition](../internal/lock/lock.go) takes an advisory lock on a
stable `.guard` file before publishing the diagnostic PID. A competing job
cannot take over between directory creation and PID publication. A readable
PID known to be absent permits stale recovery. Uncertain ownership blocks
acquisition. Guard files remain on disk after release and must stay in place.
Each profile coordinates its own jobs. A storage alias, another operator
profile or a separate host can still point at the same destination.

## Logging and Output

[The logger](../internal/logger) keeps daily runtime logs for each label and
storage in `duplicacy-backup.<label>.<storage>-YYYYMMDD.log`. A retention
pass matches only that pair's dated logs. Shared historical logs and logs
from other pairs remain untouched.

The wrapper sends human-readable progress and final status to standard
error. `--json-summary` writes one machine-readable report to standard
output. The report includes preview counts where available and non-zero
counts for skipped files, skipped directories and failed deletions.

## Testing Strategy

The refactor changed the testing model too.

The main test layers are now:

### Request tests

These verify:

- flag parsing
- default mode behaviour
- label validation
- help/version handling
- invalid combinations

### Planner tests

These verify:

- config and secrets loading
- path derivation
- command-string population
- summary-ready values
- plan shape

### Executor tests

These verify:

- lifecycle ordering
- prune enforcement
- cleanup behaviour
- dry-run behaviour
- phase dispatch

### Entrypoint tests

These verify the real `runWithArgs` path end to end for representative cases.

See:

- [`TESTING.md`](../TESTING.md)

## Where To Change Things

If you want to change a specific behaviour, start here:

### CLI behaviour

- [`internal/command/request.go`](../internal/command/request.go)
- [`internal/command/request_<family>.go`](../internal/command/request_runtime.go)
- [`internal/command/usage.go`](../internal/command/usage.go)
- [`internal/command/usage_<family>.go`](../internal/command/usage_restore.go)
- [`internal/workflow/request.go`](../internal/workflow/request.go)

`internal/command/request.go` keeps source-label commands on a shared parser
path. Command-specific parser and help files live beside it as
`request_<family>.go` and `usage_<family>.go`, with small extras around common
storage, config, secrets, dry-run, verbose, and JSON-summary flags.

### Path derivation and execution contract

- [`internal/workflow/planner.go`](../internal/workflow/planner.go)
- [`internal/workflow/plan.go`](../internal/workflow/plan.go)

### Summary rendering

- [`internal/workflow/summary.go`](../internal/workflow/summary.go)
- [`internal/presentation/runtime.go`](../internal/presentation/runtime.go)

### Health command subsystem

- [`internal/health/runner.go`](../internal/health/runner.go)
- [`internal/health/report.go`](../internal/health/report.go)
- [`internal/health/verify.go`](../internal/health/verify.go)
- [`internal/health/presenter.go`](../internal/health/presenter.go)

### Operator-facing error text

- [`internal/operator/messages.go`](../internal/operator/messages.go)

### Backup and prune sequencing

- [`internal/workflow/executor.go`](../internal/workflow/executor.go)
- [`internal/workflow/prune.go`](../internal/workflow/prune.go)

### Cleanup behaviour

- [`internal/workflow/cleanup.go`](../internal/workflow/cleanup.go)

### Duplicacy CLI setup and commands

- [`internal/duplicacy`](../internal/duplicacy)

### Config and secrets behaviour

- [`internal/config`](../internal/config)
- [`internal/secrets`](../internal/secrets)

## Practical Reading Order

If you have been away from the codebase and need to re-orient quickly, this is the reading order I would recommend:

1. [`cmd/duplicacy-backup/main.go`](../cmd/duplicacy-backup/main.go)
2. [`internal/command/registry.go`](../internal/command/registry.go)
3. [`internal/command/request.go`](../internal/command/request.go)
4. [`internal/command/usage.go`](../internal/command/usage.go)
5. [`internal/workflow/request.go`](../internal/workflow/request.go)
6. [`internal/workflow/planner.go`](../internal/workflow/planner.go)
7. [`internal/workflow/plan.go`](../internal/workflow/plan.go)
8. [`internal/workflow/executor.go`](../internal/workflow/executor.go)
9. [`internal/presentation/runtime.go`](../internal/presentation/runtime.go)
10. [`internal/operator/messages.go`](../internal/operator/messages.go)

That path usually gives the clearest mental model with the least jumping around.

## Short Summary

If you want the shortest possible internal description:

- typed commands capture CLI intent and registry metadata.
- command handlers project the typed command payload into command-specific
  request types.
- `Planner` turns runtime intent into a validated execution contract.
- `Executor` performs the side effects in order.
- `Presenter` owns runtime rendering.
- `internal/operator/messages.go` owns final operator-facing wording.
- domain packages do focused work and return data or typed errors.

That is now the core shape of the application.
