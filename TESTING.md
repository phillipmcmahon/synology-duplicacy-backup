# Testing Guide

## Overview

The test suite follows the same layered architecture as the application:

- `Request` tests validate CLI intent parsing
- `Plan` tests validate config, secrets, and derived runtime state
- `Executor` tests validate side effects and phase ordering
- `cmd/duplicacy-backup` tests exercise the real `runWithArgs` entrypoint

The Go suite uses `internal/exec.Runner` for command mocks. A separate
Linux smoke test exercises the real Duplicacy CLI.

## Restore permission regression

Run `scripts/smoke-restore-permissions.sh` as a non-root Linux user with
Python 3, Duplicacy 3.3.1 and Go 1.26 on PATH. Populate the Go module cache
first with `go mod download`. The test builds a temporary binary that
substitutes the DSM platform check using a Go overlay. Release builds keep
the production check.

The script uses a disposable local repository. It checks archived mode
`000`, content, permissions, file and directory times, links, scope,
repeat restores and conflicts. It also checks that a dry run preserves
legacy permissions and that a confirmed retry tightens job permissions
without changing the credential bytes. The Go test `TestRestoreDSMModeZeroParents`
adds a non-empty locked parent and child. Linux cannot back up that tree as
an ordinary user without a DSM ACL. Confirm the full artist selection on
DSM before deploying the release candidate.

### Native integrity and retention checks

The restore script also runs `scripts/smoke-integrity.py`. A disposable
store receives a good, truncated, zero-byte and recovered object in turn.
Check the separate verification results, exit codes and a byte-for-byte
restore. The real CLI job pins the Linux amd64 Duplicacy 3.3.1 release by
SHA-256. It runs these checks as an ordinary Linux user with Python 3,
Go 1.26 and `liblz4.so.1` available.

```sh
go mod download
sh scripts/smoke-restore-permissions.sh
DUPLICACY_NATIVE_TEST=1 go test -count=1 -run '^TestNativeTwoPruneCycles$' ./internal/workflow
```

The native prune test ages a disposable revision, runs a preview and an
ordinary prune, adds a revision, simulates an interruption before a second
prune and checks reclamation and both retained restores. It uses no NAS
credentials.

For an optional local benchmark, run the command below. It uses 100,000
synthetic entries and excludes network and native process time. Record wall
time and peak memory on a representative NAS job separately.

```sh
go test -run '^$' -bench '^BenchmarkManifestSelection$' -benchmem ./internal/restore
```

The offline mirror tests under `make validate` also require Python 3 and
`jq`. They simulate GitHub and SSH using local test programs and test a
disconnection on either side of the promotion step. The real NAS acceptance
check remains a separate release task.

## Quick Start

Use the [GitHub Actions release checks](docs/release-playbook.md#3-validate-the-release-commit-in-github-actions)
for the exact commit on `main`. Confirm the lint and test jobs, all four
smoke jobs and the three Linux builds passed. The Release job runs only
on a version tag. A documentation update ends with the successful `main`
run. Leave the tag and mirror alone.

### Optional local reproduction

Use `make validate` with the Linux toolchain to run the local checks.
To reproduce individual checks in Docker, run the following commands
from the repository root. The normal GitHub Actions path requires no
Docker installation on the Mac.

```bash
# Representative Linux Go 1.26 validation
GO_CONTAINER_IMAGE="$(awk 'toupper($1) == "FROM" { print $2; exit }' tools/release-validation/Dockerfile)"
docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test ./... && /usr/local/go/bin/go vet ./... && /usr/local/go/bin/go run honnef.co/go/tools/cmd/staticcheck ./...'

# Full coverage pass in the same environment
docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test -cover ./...'
```

Run platform-specific tests on Linux. A macOS host can coordinate the
release and inspect the results.

The standard Linux setup is documented in
[`docs/linux-environment.md`](docs/linux-environment.md).

For the full release process, use [`docs/release-playbook.md`](docs/release-playbook.md).

## Toolchain consistency

`scripts/test-release-toolchain.sh` checks the Go series in `go.mod`,
the Docker image and every CI job. Its negative tests simulate a changed
image, one mismatched CI job and a missing pin. Both `make validate` and
CI run it. Use the Go version reported by the GitHub Actions Test job for
release notes. The optional `make release-prep` command reports the Go
version inside its local container.

## Current Release Baseline

Release baseline for `v11.0.7`

Refresh this baseline from the GitHub Actions coverage report during release
preparation. Recheck the final commit after any edits.

- `go test ./...`
- `go vet ./...`
- `go run honnef.co/go/tools/cmd/staticcheck ./...`
- `go test -cover ./...`
- `scripts/check-coverage-floor.sh`
- default package coverage floor: `85.0%`
- package-specific floors:
  - `internal/secrets`: `93.1%`
  - `internal/exec`: `95.2%`
  - `internal/duplicacy`: `89.7%`
- overall coverage: `88.9%`
- `cmd/duplicacy-backup`: `86.7%`
- `internal/btrfs`: `94.4%`
- `internal/command`: `86.9%`
- `internal/config`: `88.8%`
- `internal/displaytime`: `88.2%`
- `internal/duplicacy`: `93.1%`
- `internal/errors`: `100.0%`
- `internal/exec`: `95.7%`
- `internal/health`: `87.8%`
- `internal/lock`: `91.1%`
- `internal/logger`: `89.6%`
- `internal/notify`: `91.9%`
- `internal/operator`: `89.4%`
- `internal/presentation`: `92.1%`
- `internal/restore`: `87.4%`
- `internal/restorepicker`: `90.0%`
- `internal/secrets`: `93.1%`
- `internal/update`: `86.6%`
- `internal/workflow`: `87.7%`
- `internal/workflowcore`: `90.7%`

Additional #294 validation:

- The local validation gate now runs `scripts/check-coverage-floor.sh`, which
  fails when any package or the aggregate coverage total drops below `85.0%`.
- GitHub Actions runs the same coverage-floor guard in the test job, so the
  threshold is enforced even when a contributor pushes without running local
  validation first.
- The CI coverage guard is intentionally self-contained: it reruns coverage
  after the race test step instead of sharing artefacts between steps. Keep
  that simpler shape unless CI runtime becomes a measured bottleneck.
- Coverage is enforced on the canonical Ubuntu Go 1.26 test job. If future CI
  adds OS or Go-version test matrices, review whether the coverage guard should
  stay on the canonical Linux leg or run on every matrix entry.
- Coverage guard fixture tests pin package failures, aggregate failures,
  package lines without a leading `ok` status field, and no-test package
  handling.
- Direct `internal/workflowcore` tests now cover the neutral metadata,
  environment, request, plan, and run-state primitives introduced during the
  architecture cleanup.

Additional #295 validation:

- `scripts/check-coverage-floor.sh` now applies package-specific floors for
  high-signal packages on top of the default `85.0%` package and aggregate
  floor.
- Initial package-specific floors snapshot current measured coverage for:
  `internal/secrets` at `93.1%`, `internal/exec` at `95.2%`, and
  `internal/duplicacy` at `89.7%`.
- Packages without explicit package-specific floors continue to use the
  default `85.0%` floor. New packages do not need an explicit entry unless a
  reviewer deliberately adds a stricter floor.
- A package-specific floor entry for a package that no longer appears in
  coverage output fails the guard. Treat that as config drift: fix the floor
  entry in the same change as the package rename, removal, or policy decision.
- The guard reports all violations in one pass: packages below their
  applicable floor, stale package-specific floor entries, and aggregate
  coverage below the default floor.
- To change a package-specific floor, update
  `scripts/check-coverage-floor.sh`, this guide, and release notes in the same
  commit. Keep floor changes grounded in measured coverage, and document any
  intentional slack in that commit.
- Coverage guard fixture tests pin default floors, stricter package floors,
  stale floor entries, new-package fallback to the default floor, and
  aggregated failure output.

Additional v9.1.1 validation:

- Release validation covers sudo-backed root-required commands keeping
  operator-profile artefacts operator-owned after state, log, and lock writes.
- Ownership repair coverage now includes fail-closed handling for incomplete or
  malformed sudo UID/GID metadata.

Additional v9.1.2 validation:

- Config validation coverage now checks that non-root validation of path-based
  local repositories reports `Repository Access : Requires sudo` instead of a
  misleading repository readiness failure.
- Operator-facing help and documentation now distinguish sudo-required local
  repository probes from operator-user object and remote repository validation.

Additional v9.1.0 validation:

- Direct-root execution coverage now checks ambiguous profile-using command
  rejection before config loading, explicit expert profile allowance, and the
  policy table for runtime, config, diagnostics, health, restore, notify,
  update, and rollback command shapes.
- Project-board automation coverage now pins the corrected Review state:
  `Status=In Progress`, `Workflow=Review`, with `Status=Done` reserved for
  completed items.
- Release validation includes the refreshed script-test fixture that caught the
  prior Review/Done mismatch in CI.

Additional v9.0.0 validation:

- UI surface smoke validation now enforces colour semantics when
  `CAPTURE_COLOUR=1`: successful validation values must be green, warning
  values must be yellow, and failure values must be red. This turns colour
  consistency from a visual review step into an automated release-smoke check.
- Release validation covers the removal of the former filesystem-permission
  utility command: local filesystem repository ownership and permissioning are
  now an OS and operator policy boundary, not an application command surface.
- Storage boundary coverage now pins local-disk repository detection for plain
  paths and `file://` URLs, while URL-backed storage remains credential or
  backend mediated.
- CI smoke validation now includes posture-level checks for non-root operator
  commands and sudo/operator-owned secrets before release builds can publish.

Additional runtime-profile validation:

- Release validation covers the breaking operator-owned runtime profile:
  default config, secrets, logs, state, and locks now resolve under the
  invoking user's profile rather than root/system locations.
- Restore workspace coverage now checks `0700` derived job workspaces beneath
  operator-managed roots and clearer missing-root validation.
- Documentation and help validation now covers the non-root privilege model,
  restore picker TTY guidance, diagnostics in new-NAS recovery, restore
  subsystem structure, and consolidated exit-code help.

Additional #206 validation:

- The minimum package coverage floor is now 85%; the current development
  snapshot keeps every package at or above that threshold.
- CLI dispatch coverage now checks restore cancellation/interruption outcomes,
  rollback privilege gating, update failure handling, and health JSON failure
  output.
- Coverage/quality review identified the best short-term value in Duplicacy
  storage/list parsing, restore primitive compilation, restore progress and
  interrupt helpers, and shared presentation text helpers.
- Duplicacy parser coverage now checks status/summary-line filtering,
  duplicate suppression, minute-precision timestamps, and digest validation.
- Storage backend coverage now checks `Value`, `NeedsSecrets`, nil-secret
  failures, and no-op secret validation for backends without known required
  keys.
- Restore picker coverage now checks no-selection previews, prefixed file
  selections, command quoting, complex multi-command selection notes, direct
  picker input handling, inspect-mode guards, focus switching, detail-panel
  fallbacks, and tree navigation edge cases.
- Restore progress coverage now checks full/selective activity text, path
  shortening, no-op progress safety, and interrupt progress clamping.
- Workflow coverage now checks restore prompt helpers, restore confirmation
  handling, restore dependency defaults, plan section copies, narrow request
  projections, and presenter failure/status paths.
- Presentation helper coverage now pins title-casing and blank-value fallback
  behaviour used in operator-facing reports.

Additional v7.2.0 validation:

- Restore workspace coverage now checks `--workspace-root` for `restore run`
  and `restore select`, including predictable derived job folders beneath an
  existing operator-managed parent.
- Restore workspace-root validation now rejects missing parent roots with an
  operator-actionable error and refuses ambiguous `--workspace` plus
  `--workspace-root` combinations.
- Restore workspace permission coverage now confirms the existing root folder
  mode is preserved while the derived restore job workspace is prepared
  safely beneath it.
- Restore help and documentation now distinguish exact `--workspace` overrides
  from `--workspace-root` parent selection and include a NAS smoke check for
  Synology shared-folder visibility.

Additional v7.1.2 validation:

- Restore output coverage now checks compact success summaries, diagnostic-only
  failure output, and explicit messaging when Duplicacy emits no diagnostics.
- Restore interrupt coverage now checks the Ctrl-C reporting contract:
  workspace retained, no automatic deletion, completed path count, active path,
  and live-source safety.
- Restore command coverage now checks cancellation versus interruption
  semantics so clean operator exits remain exit code 0 while active restore
  interruption remains exit code 1.
- Full documentation review confirmed the public help surface describes the
  structured NAS smoke-test bundle layout and active-restore interrupt
  behaviour.

Additional v7.1.0 validation:

- New NAS restore documentation now covers installing the tool on replacement
  hardware, recreating minimum config/secrets files, and proving restore access
  before rebuilding live source paths.
- Restore access coverage now allows restore-oriented flows without
  `source_path`, while backup/full `config validate` still requires source
  readiness.
- Restore workspace coverage now pins the default
  `/volume1/restore-drills/<label>-<storage>-<restore-point-timestamp>-rev<id>`
  naming model independently of `source_path`.
- Restore help and documentation now consistently describe `source_path` as
  live-source and copy-back context, not a prerequisite for reading backup
  data.

Additional v7.0.0 validation:

- Release validation covers the breaking restore command simplification:
  `restore prepare`, `restore files`, and the hidden `restore select
  --execute` path are removed from the public command surface.
- Restore execution coverage now includes self-prepared drill workspaces using
  the deterministic `<label>-<storage>-<restore-point-timestamp>-rev<id>`
  workspace naming model.
- Restore help and documentation checks pin the current operator flow:
  `restore select`, `restore plan`, `restore list-revisions`, and
  `restore run`.

Additional v6.2.1 validation:

- Restore drill defaults now cover timestamped workspace recommendations and
  restore execution with a derived workspace when `restore run` omits
  `--workspace`.
- Restore-picker help and restore guidance now pin the `g` action as
  “generate the restore commands” so the picker controls and operator docs
  stay aligned.

Additional v6.2.0 validation:

- Restore select now has production Linux coverage for the tree picker
  interaction layer, including collapse and expand behaviour, root selection,
  selective restore primitive compilation, independent detail-pane scrolling,
  and rejection of Duplicacy summary footer lines as selectable restore paths.
- Restore help and documentation checks now pin the shipped tree-picker
  controls and operator guidance so the release surface stays aligned with the
  production picker workflow.

Additional v6.1.1 validation:

- CLI help rendering checks cover concise `--help` and detailed
  `--help-full` output for the refreshed command groups.
- Command-entrypoint and release-surface tests now pin diagnostics, rollback,
  restore drill, notification, update, and managed-install help coverage.

Additional v6.1.0 validation:

- Diagnostics command tests cover config-path reporting, state freshness,
  last-run status, path-permission context, JSON summary output, and redaction
  of storage URL credentials and query secrets.
- Rollback command tests cover retained-version discovery, newest-previous
  selection, explicit version selection, check-only reporting, root gating, and
  managed `current` symlink activation.
- Command-entrypoint tests cover the new `diagnostics` and `rollback`
  dispatch paths, including non-root safe modes and privileged install changes.

Additional v6.0.0 validation:

- CLI parser, release-surface, and command-entrypoint tests cover the runtime
  command model for backup and repository maintenance commands.
- Tests assert unsupported removed runtime-operation flags are rejected.
- Restore tests cover the current restore surface: `restore select`,
  `restore plan`, `restore list-revisions`, and `restore run`.
- Restore workspace tests cover local preference generation, unsafe workspace
  rejection, non-empty workspace rejection, remote storage secret loading,
  read-only revision listing, picker inspection, workspace-only restore
  execution, and interactive command generation with guarded delegated
  execution. NAS smoke also covers real Duplicacy file-list rows and
  directory/subtree restore patterns.

Additional v4.4.1 validation:

- Operator documentation now includes a lightweight troubleshooting entry point
  for common scheduled-task, repository-readiness, health, notification,
  update, and privilege-related support cases.
- Release process guidance now treats NAS mirroring and full verifier output as
  standard release closure evidence.
- Concise update help now shows the default retention, version-selection, and
  attestation settings operators need before scheduling updates.

Additional v5.0.0 validation:

- Config semantics now use direct Duplicacy `storage` values and generic
  storage keys.

Additional v5.1.0 validation:

- Duplicacy storage scheme handling is covered by focused `StorageSpec` tests.
- Runtime JSON, health reports, and notification payload tests assert the
  retired `storage_type` field is no longer emitted.
- Plan section views have a focused regression test to ensure request, config,
  path, and display data remain available as distinct reviewable groups.
- Notification event IDs have a focused contract test so request validation and
  payload builders share the same supported event list.
- Notification provider registry tests cover built-in provider lookup and
  destination construction.
- State persistence tests now cover the shared mutate-and-save helper used by
  runtime state and health recency updates.
- Planner tests confirm URL-like storage values load storage keys when the
  selected backend needs them while remaining operationally local or remote
  according to `location`.
- Runtime failure, config command, summary, and notification tests confirm
  storage entries preserve `Location` in operator-facing output and webhook
  payloads without exposing a redundant storage type.
- Config tests confirm the retired `type`, `destination`, and `repository`
  schema is rejected with clear current-model messages.
- Required-value validation now points operators at current `common.*` and
  `storage.<name>.*` keys instead of the retired single-storage key names.

Additional #114, #115, and #128 validation:

- CI now runs module-pinned Staticcheck validation with
  `honnef.co/go/tools/cmd/staticcheck`; Dependabot updates the tool version
  through Go module metadata.
- Dependabot now monitors Go modules, GitHub Actions, and the release
  validation Go container image.
- Staticcheck findings are resolved rather than suppressed, including unused
  helpers, deprecated title casing, error style, and one unused test assignment.
- Command redaction tests now cover env-style `KEY=value` wrappers for token,
  secret access key, and webhook URL values.

Additional #110 validation:

- Update attestation tests cover `off`, `auto`, and `required` verifier modes,
  including missing GitHub CLI, successful verification, and failed verification
  before extraction/install.
- Update failure notification classification maps attestation verification
  failures to the dedicated `update_attestation_failed` event.
- CLI parser, command adapter, help text, and operator documentation now cover
  `--attestations off|auto|required`.

Previous Linux Go 1.26 validation snapshot for `v4.3.2`:

- overall coverage: `81.0%`
- `cmd/duplicacy-backup`: `91.9%`
- `internal/workflow`: `83.1%`
- `internal/duplicacy`: `81.2%`
- `internal/exec`: `97.4%`
- `internal/secrets`: `90.9%`
- `internal/update`: `82.3%`

Additional v4.3.2 release-prep validation:

- Update notification mapping contract tests lock success, failure, and
  notify-test event mappings to structured status values.
- Update HTTP timeout tests verify release metadata and asset download requests
  carry explicit context deadlines and return operator-friendly timeout errors.
- CLI adapter tests lock the mapping from update-domain status values to
  workflow notification statuses.
- Update package coverage is back above the 80% minimum after focused tests for
  release lookup, package extraction, install execution, and report handling.
- Release-prep notes were generated under `build/release-prep/v4.3.2/`.

Current Linux Go 1.26 validation snapshot for `v4.3.1`:

- overall coverage: `79.8%`
- `cmd/duplicacy-backup`: `91.4%`
- `internal/workflow`: `82.7%`
- `internal/duplicacy`: `81.2%`
- `internal/config`: `83.8%`
- `internal/secrets`: `90.9%`
- `internal/update`: `69.8%`

Additional v4.3.1 release smoke:

- The updater regression deletes the caller working directory before launching
  the installer and confirms the installer runs from the extracted package
  directory without `getcwd` warnings.
- Linux amd64 test packaging produced
  `duplicacy-backup_4.3.1-getcwd.1_linux_amd64.tar.gz` successfully for the
  working-directory fix.

## Packaging Rule

Release artefacts are built by GitHub Actions from the pushed release tag.
Local packaging is optional and is only for test-package generation. After a
release is published, the canonical GitHub-built artefacts and the two
GitHub-generated source archives should be downloaded and mirrored to:

- `homestorage:/volume1/homes/phillipmcmahon/code/duplicacy-backup/latest/<tag>/`

After publication, follow the [release mirror guide](docs/release-mirror.md).
Set `tag` to the published tag and `issue` to the release issue number.
Replace both example values before running the script.

```sh
tag=vX.Y.Z
issue=123
sh ./scripts/finalize-release.sh --tag "$tag" --issue "$issue"
```

The script verifies the published assets and source archives, checks the
new NAS copy before archiving older releases, audits the project board
and prints the closure comment. Post that evidence before closing the
issue, then run the release doctor as described in the
[release playbook](docs/release-playbook.md). Mirroring leaves the
installed NAS client unchanged.

Use `scripts/mirror-release-assets.sh --tag vX.Y.Z` only when repairing the
mirror step directly. Use `scripts/verify-release.sh --tag vX.Y.Z` when you
need to rerun full verification without re-mirroring.

When you do create a local test package, it must be generated inside the Linux
container, not on the macOS host. All local test packages must be written under
the structured `build/test-packages` tree:

- `build/test-packages/release/` for standard `duplicacy-backup` package output
- `build/test-packages/poc/<name>/` for experimental or proof-of-concept bundles

Do not create one-off package directories elsewhere under `build/`, and do not
drop new artefacts flat into the root of `build/test-packages`.

That includes:

- binary build
- tarball creation
- checksum generation
- packaged-artefact smoke checks
- binary architecture verification

The macOS host may orchestrate the container run and inspect the resulting
files, but it should not create the final Linux test archives itself.

Use the standard packaging scripts for local test-package flows:

- `scripts/package-linux-docker.sh`
- `scripts/package-linux-artifact.sh`
- `make package-synology`

`scripts/package-linux-artifact.sh` now enforces the Linux-only packaging rule directly and will
fail on non-Linux hosts. On macOS, the supported entrypoint is
`scripts/package-linux-docker.sh`.

## Test Layout

| Package | Focus |
|---|---|
| `cmd/duplicacy-backup` | Real entrypoint coverage through `runWithArgs` |
| `internal/workflow` | Request parsing, planning, summary composition, executor flow |
| `internal/btrfs` | Snapshot and volume helper behaviour |
| `internal/config` | TOML parsing, defaults, validation |
| `internal/duplicacy` | Duplicacy CLI wrapper and prune preview |
| `internal/exec` | Command runner and mock runner behaviour |
| `internal/logger` | Log formatting, colour handling, rotation |
| `internal/restore` | Restore selection, workspace boundaries and private drill permissions |
| `internal/secrets` | File validation, parsing, masking |

## Current Approach

### `cmd/duplicacy-backup`

`main_test.go` now stays narrow on purpose. It covers the actual entrypoint:

- `--help`
- `--version`
- invalid flag handling
- non-root rejection
- config-load failure translation
- lock-acquisition failure translation
- backup dry-run success
- representative install/help/doc consistency checks

These tests use the same seams as production:

- `geteuid`
- `lookPath`
- `Env.NewLock` / `Env.NewSourceLock`
- temporary `logDir`

The goal is to validate real top-level behaviour without duplicating all
workflow internals in the `cmd` package.

### `internal/workflow`

This package now carries most coordinator-oriented tests.

Request tests cover:

- help/version handled responses
- explicit operation requirement
- runtime mode derivation
- invalid flag combinations
- invalid labels

Planner tests cover:

- path derivation
- config loading
- storage-model resolution (`storage` + `location`)
- operation-mode derivation
- backup storage derivation
- summary precomputation
- execution-ready plan fields
- execution-ready command strings
- btrfs validation during backup planning

Executor tests cover:

- operation-mode rendering for first-class runtime commands
- end-to-end dry-run execution for runtime commands
- lock lifecycle during execution
- cleanup and prune-policy behaviour through focused workflow helpers

Acceptance coverage for the current storage model should always include:

- path-based storage with `location = "local"`
- path-based storage with `location = "remote"`
- URL-like storage with `location = "local"`
- URL-like storage with `location = "remote"`

That includes both behaviour and output:

- path-based storage entries do not load storage keys
- URL-like storage entries load storage keys only when the selected backend requires them
- path-based filesystem repository mutation requires root
- URL-like storage mutation is governed by storage credentials
- runtime and health headers include `Location`
- `config validate` keeps `Resolved` identity-only and checks storage settings
  under `Storage Settings`

Workflow tests also cover:

- operator-message translation
- summary layout for runtime and offsite-storage flows
- logger activity rendering for interactive TTY runs

### `internal/btrfs`

The btrfs package now explicitly tests dry-run volume validation as well as the
existing stat / filesystem / subvolume paths.

## Test Utilities

### `exec.MockRunner`

All external command execution still flows through `internal/exec.Runner`.
Tests use `exec.MockRunner` to provide deterministic command results and to
assert on invocations.

### `captureOutput`

The `cmd` package keeps a small `captureOutput` helper so the `runWithArgs`
tests can assert on real stdout/stderr behaviour without depending on logger
internals.

### Real Logger, Temporary Log Directory

Tests use a real logger pointed at a temporary directory rather than mocking the
logger itself. That keeps formatting behaviour realistic while avoiding writes to
system log paths.

## Design Intent

The main testing goal of the refactor is to stop treating the old monolithic
coordinator as the only seam. The suite should now match the code structure:

```text
Request -> Plan -> Execute -> runWithArgs
```

That makes failures easier to locate and lets new features land in the layer
they actually belong to.

The test split is also meant to keep `cmd/duplicacy-backup` small. As more
workflow behaviour moves under `internal/workflow`, most new coordinator tests
should be added there unless they are specifically about the real entrypoint.

As the plan gets richer, new tests should prefer asserting plan fields and
workflow translations directly instead of reconstructing execution behaviour from
raw request/config state in the `cmd` package.

## Operator Message Style

Operator-facing wording is owned by `internal/workflow`.

Rules:

- translated operator messages should be concise and consistent
- status lines should not force terminal punctuation
- domain packages should return typed errors rather than pre-formatted final wording
- `internal/workflow/messages.go` is the translation contract for final stderr text

When adding a new high-value error path, prefer:

1. return a typed domain error from the package
2. translate it in `internal/workflow/messages.go`
3. add or update a table-driven translation test
4. add a `runWithArgs` assertion if the message is part of the real entrypoint UX

## Release-Gated Surfaces

The following are treated as release-sensitive operator surfaces and should get
targeted coverage whenever they change:

- help text in `UsageText`
- health command help and output shape
- install script help/output
- README / CLI / operations examples for the current flag set
- phase-oriented stderr output for normal, verbose, dry-run, and failure paths
- JSON summaries for both run and health commands
- release tarball smoke checks for all architectures, including archive
  contents, checksums, binary architecture and installer help
- binary `--help` and `--version` on the native amd64 runner
