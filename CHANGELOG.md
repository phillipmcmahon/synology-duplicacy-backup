# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Coverage snapshots list aggregate statement coverage plus selected
release-signal packages or packages with notable movement. They are not
exhaustive package coverage tables; use `TESTING.md` for the current full
coverage floor and package-level baseline.

## [Unreleased]

## [v11.0.7] - 2026-12-22

### Fixed

- A native integrity failure now makes verification unhealthy even when
  all revision references pass. Skipped data and failed chunk deletions
  cause a non-zero result with counts in reports and notifications.
- Reject empty selections and mismatched restore workspaces. Keep literal
  names separate from globs. Preserve owner access after a partial restore
  and distinguish unavailable snapshots from invalid manifests.
- Use the native prune preview and check the snapshot ID and revision
  together. Validate retention before execution. Persist ordinary fossil
  collection records independently of temporary credentials.
- Serialise competing jobs and state updates. Wait for stopped child
  processes before cleanup. Delete only resources created by this run.
- Validate backend keys and the actual source volume. Reject missing values
  and integer overflow. Treat delivery redirects as failures. Keep log
  retention separate for each label and storage.
- Check the rollback target and preserve the active binary during staging.
  Check coverage failures, annotated tags, notes, release assets, closure
  evidence and the NAS copy before declaring a release complete.
- Prevent a Synology directory recorded with mode `000` from locking
  the operator out of nested restores. Full, scoped and multi-path drills
  keep empty directories, symbolic links and selected directory times.
- Check restored file access and size before reporting success. Check
  content hashes when reusing files with identical timestamps and sizes.
  Refuse redirected workspaces and unsafe links before changing modes.

### Changed

- `health verify` checks references by default. Add `--chunks` to read
  chunk contents with a fresh cache. The report separates verification
  depth, attempt time and successful checks. Metadata probes no longer
  enumerate every file in retained history.
- The restore picker shows empty folders and links. Indexed selections
  avoid repeatedly matching each literal path against the whole listing.
- Stage the new NAS release privately. Check its bytes before and after
  promotion, then archive earlier copies. Retain a local receipt for retries.
- Confirmed drills read the revision manifest once per job and apply
  operator-only permissions. Use relative paths or quoted globs with
  `--path`. The wrapper treats filter directives as path text.
- Restore plans recommend wrapper commands so the permission checks run.
  The copy-back preview compares file contents, lists changes and explains
  how to handle skipped symbolic links and restrictive permissions.
- A confirmed retry checks the workspace before restricting its job directory
  and `.duplicacy` to `0700` and the preferences file to `0600`.
  Dry runs leave existing permissions untouched.
- CLI help and operator guides cover glob selection, unmatched selections
  and disabled Duplicacy hooks for manifest and restore commands.
- Align the release image with the Go 1.26 CI jobs. A new test detects
  toolchain drift. Release preparation records the measured Go version.

### Validation

- Linux Go 1.26 with race detection, vet, Staticcheck and coverage checks.
- Duplicacy 3.3.1 with disposable restore, integrity and prune exercises.
- A Synology DSM operator restored four selections into one private
  workspace on a remote repository, including a nested directory that
  previously denied access. The drill did not replay DSM ACLs.

### Coverage snapshot

- Overall coverage was `88.9%`, up from `87.7%` for v11.0.6.
- `internal/workflow` reached `87.7%`, `internal/restore` reached `87.4%`
  and `internal/health` reached `87.8%`.

## [v11.0.6] - 2026-05-08

### Changed
- Clarify the operator documentation and generated help around two setup
  boundaries: production use is Synology DSM only, and Duplicacy repositories
  must be initialized with the Duplicacy CLI before this tool validates or uses
  them.
- Simplify the Synology setup flow so operators are directed toward published
  Synology release tarballs, existing Duplicacy repositories, and focused
  operational docs instead of generic platform build paths.
- Document an on-demand DSM Task Scheduler pattern for managed updates, with
  checksum-only validation as the default and release attestations as the
  stricter option when GitHub CLI is installed and authenticated on the NAS.

### Validation
- **Local pre-push**: `make validate`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.7%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.9%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `86.0%`
- `internal/health`: `87.8%`
- `internal/notify`: `91.1%`
- `internal/operator`: `89.4%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## [v11.0.5] - 2026-05-08

### Changed
- Enforce package-specific coverage floors for high-signal packages on top of
  the default `85.0%` package and aggregate floor. The initial stricter floors
  snapshot current coverage for `internal/secrets`, `internal/exec`, and
  `internal/duplicacy`, and stale package-specific floor entries now fail the
  coverage guard.
- Clean up release-prep documentation so current release examples and testing
  guidance use v11 storage terminology instead of stale target-era wording.

### Validation
- **Local pre-push**: `make validate`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.7%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.9%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `86.0%`
- `internal/health`: `87.8%`
- `internal/notify`: `91.1%`
- `internal/operator`: `89.4%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## [v11.0.4] - 2026-05-07

### Changed
- Render native `ntfy` alerts as concise operator messages with `What`,
  `Affected`, `Why`, optional `Action`, and `Context` lines instead of a raw
  payload-shaped field dump.
- Keep `ntfy` tags compact and predictable: `duplicacy`, the broad category,
  and one routing tag such as `needs-sudo`, `update-failed`, or
  `prune-blocked`.
- Make health notifications preserve the check context and configured health
  policy when reporting stale backup freshness or health-check cadence.
- Normalize managed-update path failures into a short operator reason and
  action instead of sending the full smoke-bundle executable path.
- Render native `ntfy` context timestamps in the NAS system timezone resolved
  from `/etc/localtime` when available, keeping sudo/root health alerts aligned
  with operator-user alerts.
- Document the finalized native `ntfy` output contract in the configuration
  guide, CLI reference, and generated notify help.

### Validation
- **Local Go**: `go test ./...`
- **Local Go**: `go test ./internal/command ./cmd/duplicacy-backup`
- **Local Go**: `go test ./internal/notify ./internal/workflow`
- **Local Git**: `git diff --check`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **NAS UI surface smoke**:
  `RUN_NOTIFY=1 RUN_RESTORE=0 CAPTURE_COLOUR=1 ./run-ui-surface-smoke.sh`
  on `homestorage`, with `72 CAPTURED`, `6 EXPECTED_FAIL`, `3 PASS`,
  `3 SKIPPED`, and no unexpected outcomes.
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.7%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.9%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `86.0%`
- `internal/health`: `87.8%`
- `internal/notify`: `91.0%`
- `internal/operator`: `89.4%`

## [v11.0.3] - 2026-05-04

### Changed
- Reserve an eight-digit choice-number column in the guided restore-point
  picker so long restore histories keep a consistent table layout.
- Keep the restore revision column sized from the actual displayed revision
  values, so normal histories remain compact while larger revision IDs still
  align cleanly.

### Validation
- **Local Go**: `go test ./internal/restore`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`

### Coverage snapshot
- overall coverage: `87.6%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.8%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `86.0%`
- `internal/health`: `88.2%`
- `internal/operator`: `89.4%`

## [v11.0.2] - 2026-05-04

### Changed
- Improve the guided restore-point picker so choice numbers and Duplicacy
  revision IDs no longer share the same bare integer input. Plain numbers now
  select the displayed choice, while explicit revisions use `r<id>` or
  `rev <id>`.
- Present restore points in a stable table with separate choice, timestamp, and
  revision columns. The choice column reserves four digits by default so longer
  restore histories do not shift the table layout.
- Document the guided restore-point input convention in the restore drill guide.

### Validation
- **Local pre-push**: `make validate`
- **Local Go**: `go test ./...`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`

### Coverage snapshot
- overall coverage: `87.6%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.8%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `86.0%`
- `internal/health`: `88.2%`
- `internal/operator`: `89.4%`

## [v11.0.1] - 2026-05-01

### Changed
- Republish the v11 migration guidance with a DSM-safe TOML update recipe that
  uses `sed` and temporary files instead of relying on `perl`.
- Clarify that storage state file paths keep the same
  `<label>.<storage-name>.json` filename when the storage name is unchanged;
  only the JSON field names inside refreshed state move from target-oriented
  names to storage-oriented names.

### Validation
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`

### Coverage snapshot
- overall coverage: `87.6%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.8%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `85.9%`
- `internal/health`: `88.2%`
- `internal/operator`: `89.4%`

## [v11.0.0] - 2026-04-30

### Breaking
- **Hard break: target terminology has been renamed to storage everywhere**.
  No compatibility aliases are retained; operators pulling `main` must update
  local command lines, TOML files, secrets files, restore templates, and any
  automation before running this build. The public CLI now uses
  `--storage <name>` instead of `--target <name>`; backup config uses
  `[storage.<name>]` instead of `[targets.<name>]`; secrets use
  `[storage.<name>]` and `[storage.<name>.keys]` instead of target tables;
  restore workspace templates use `{storage}` instead of `{target}`; and
  runtime, health, notification, diagnostics, restore, and state JSON now use
  storage-oriented names such as `storage` and `storage_name`. State file paths
  keep the same `<label>.<storage-name>.json` filename when the storage name is
  unchanged; only the JSON field names inside refreshed state shift to the new
  storage terminology.

  Minimal migration recipe:

  ```sh
  # Update CLI and scheduler invocations.
  # Example:
  #   duplicacy-backup backup --target onsite-usb homes
  # becomes:
  #   duplicacy-backup backup --storage onsite-usb homes

  # Update backup and secrets TOML files. This avoids perl because it is not
  # installed on DSM by default.
  CONFIG_DIR="$HOME/.config/duplicacy-backup"

  for file in "$CONFIG_DIR"/*-backup.toml "$CONFIG_DIR"/secrets/*-secrets.toml; do
    [ -f "$file" ] || continue
    tmp="${file}.tmp.$$"
    sed \
      -e 's/\[targets\./[storage./g' \
      -e 's/{target}/{storage}/g' \
      "$file" > "$tmp" &&
      mv "$tmp" "$file"
  done

  # If you keep restore workspace templates outside those TOML files, update
  # those template files too.
  RESTORE_TEMPLATE_DIR="/path/to/custom-restore-templates"

  find "$RESTORE_TEMPLATE_DIR" -type f | while IFS= read -r file; do
    [ -f "$file" ] || continue
    tmp="${file}.tmp.$$"
    sed -e 's/{target}/{storage}/g' "$file" > "$tmp" &&
      mv "$tmp" "$file"
  done

  # Then validate each label/storage pair before scheduled jobs resume.
  duplicacy-backup config validate --storage <storage-name> <label>
  ```

  Review any downstream scripts that parse JSON or state files for
  `target`-named fields and update them to the new storage fields before
  consuming output from this build.

### Added
- Local validation now enforces the `85.0%` coverage floor with
  `scripts/check-coverage-floor.sh`, checking both every coverable package and
  aggregate coverage before changes are pushed or released.
- GitHub Actions now runs the same coverage-floor guard in the test job, so
  coverage regressions are blocked in CI as well as by local validation.
- Direct `internal/workflowcore` tests now cover the neutral metadata,
  environment, request, plan, and run-state primitives added during the
  architecture cleanup.

### Changed
- Release-prep notes now include an explicit operator-impact section, further
  reading placeholders, and coverage lines for `internal/workflowcore`,
  `internal/restore`, `internal/health`, and `internal/operator` so new
  architecture packages remain visible in release evidence.
- The current testing baseline is refreshed to show all coverable packages at
  or above the `85.0%` floor, with aggregate coverage at `87.6%`.
- The release playbook now requires commentary for material coverage movement,
  explicit CLI/config/operator-impact wording, and links to deeper docs when a
  release highlights architecture or process changes.

### Fixed
- Release-prep package coverage extraction now also handles packages reported
  by `go test -cover` without the leading `ok` status field, such as packages
  with no direct test files.
- Release verification now has fixture coverage for the new operator-impact
  section gate so historical releases remain verifiable while future releases
  enforce the strengthened note contract.
- The v10.0.0 changelog entry now describes the removed legacy schema as
  `[storage.<name>]`, matching the hard-break rename.

### Validation
- **Local pre-push**: `make validate`
- **Local UI smoke packaging**: `make validate-full`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **NAS UI surface smoke**: `84` captures, `0` unexpected outcomes, colour
  capture enabled, storage terminology reviewed, and converted NAS TOML files
  exercised with `offsite-storj`, `onsite-garage`, and root-protected
  `onsite-usb`.

### Coverage snapshot
- overall coverage: `87.6%`
- `cmd/duplicacy-backup`: `86.4%`
- `internal/workflow`: `85.8%`
- `internal/workflowcore`: `90.7%`
- `internal/restore`: `85.9%`
- `internal/health`: `88.2%`
- `internal/operator`: `89.4%`

## [v10.0.3] - 2026-04-30

### Changed
- Command parsing now records a single canonical command discriminator on the
  request envelope, and dispatch/policy lookup use that discriminator instead
  of independently probing command-family fields.
- Neutral workflow primitives now live in `internal/workflowcore`, giving
  extracted subsystems a shared request, environment, metadata, plan, and
  read-only state home without importing those data types from the workflow
  orchestrator.
- Health command orchestration now lives with health reports and presentation in
  `internal/health`, leaving `internal/workflow` as the shared planning/state
  bridge rather than the owner of health-specific behaviour.
- Command parsing/help files are now split by command family, restore command
  tests are split by plan/run/select responsibilities, and the architecture docs
  now reflect the extracted restore/health subsystem boundaries.
- Command parsing and dispatch now use neutral `workflowcore.Request`
  primitives directly where possible, and registry tests assert parsers set the
  canonical command discriminator during the transition to typed commands.
- Parsers now return typed command values from the command registry, allowing
  entrypoint dispatch to route by registry family and removing the separate
  dispatch registry table.
- Operator-facing error translation now lives in `internal/operator`, with
  workflow keeping only compatibility aliases while runtime files are narrowed.
- Runtime rename readiness now documents why `internal/workflow` remains an
  orchestration package for now, and command/health code uses
  `internal/operator` directly for operator-facing messages.
- Operator and maintainer documentation now reflects the latest package
  ownership boundaries, restore/operator message handling, and colour-capture
  environment variable surface.
- Release-prep coverage extraction now matches package paths exactly, so
  `internal/workflow` release notes are not confused with
  `internal/workflowcore`.
- The root changelog now carries only the active major release line plus
  `Unreleased`; older major-version history lives under `docs/changelog/` so
  release notes stay focused while historical entries remain offline-greppable.

### Fixed
- Empty or malformed internal requests no longer fall through to the runtime
  backup/prune dispatcher; missing dispatch coverage now fails explicitly.

### Validation
- **Local pre-push**: `make validate`
- **Local UI smoke packaging**: `make validate-full`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `84.7%`
- `cmd/duplicacy-backup`: `84.7%`
- `internal/workflow`: `84.9%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## [v10.0.2] - 2026-04-29

### Changed
- NAS UI smoke bundles now use a stable root-owned smoke binary path for
  sudo-required captures and automatically refresh that binary from the trusted
  extracted bundle layout before the run starts.
- The release playbook now documents the trust boundary for the smoke install
  path so release operators keep the sudoers glob narrow and treat unexpected
  bundle paths as release-process failures.

### Fixed
- Report-style output now has regression coverage that keeps neutral values
  such as `Not required` and `Custom` uncoloured while preserving semantic
  success, warning, and failure colour checks.

### Validation
- **Local pre-push**: `make validate`
- **Local UI smoke packaging**: `make validate-full`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **NAS UI surface smoke**: automatic smoke binary refresh verified with
  passwordless sudo, colour capture enabled, and dual-target restore smoke with
  `onsite-garage` plus root-protected `onsite-usb`.
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.4%`
- `cmd/duplicacy-backup`: `86.0%`
- `internal/workflow`: `85.5%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## [v10.0.1] - 2026-04-29

### Changed
- UI surface smoke captures now enable colour by default, so semantic colour
  assertions are active during the standard NAS release smoke path unless an
  operator deliberately sets `CAPTURE_COLOUR=0`.
- The UI smoke package and CI proxy now assert that packaged smoke runners keep
  colour capture enabled by default, preventing future release tests from
  silently skipping colour checks.
- Release-surface documentation checks now tolerate normal Markdown line
  wrapping for storage-key guidance instead of depending on adjacent substring
  matches.

### Fixed
- UI smoke colour assertions now ignore structural section headers such as
  `Section: Resolved`, avoiding false positives while continuing to verify
  semantic validation values.
- `config validate` now colourizes `Source Path Access : Present` as a
  successful green validation value.

### Validation
- **Local pre-push**: `make validate`
- **Local UI smoke packaging**: `make validate-full`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **NAS UI surface smoke**: `109` captures, `0` unexpected outcomes, colour
  capture enabled, and dual-target restore smoke with `onsite-garage` plus
  root-protected `onsite-usb` restoring `phillipmcmahon/code/*`.
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.4%`
- `cmd/duplicacy-backup`: `86.0%`
- `internal/workflow`: `85.5%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## [v10.0.0] - 2026-04-29

### Changed
- Renamed the deterministic test metadata helper to `MetadataForLogDir`, making
  the production `DefaultMetadataForRuntime` path the only default-named
  metadata constructor.
- Restore selection now calls the canonical Duplicacy list-file parser directly
  and handles parser errors explicitly, removing the old compact helper that
  discarded parser errors.
- Health and config tests now use current `storage` terminology and fixtures
  directly instead of translating legacy-shaped `destination`/`repository`
  snippets.
- Operator and release documentation now avoids retired migration-helper and
  old-schema wording in active guidance, and the cheat sheet aligns local prune
  previews with the root-protected repository policy.
- Added a docs index that gives operators a task-oriented path through install,
  configuration, scheduling, restore, update, troubleshooting, and maintainer
  guidance.
- Trimmed duplicated notification and health JSON detail from the operations
  guide so configuration policy remains the source of truth.
- Slimmed the architecture overview to avoid duplicating the detailed
  how-it-works walkthrough, and split site-specific release mirror details out
  of the release playbook.

### Removed
- Removed retired config-schema parsing for the old `[local]`, `[remote]`,
  `[target]`, `[storage]`, `[capture]`, and `[retention]` layouts. Config files
  now use only the current `[storage.<name>]` model.
- Removed the v8 runtime-profile migration helper, migration smoke job,
  release-package migration asset, and operator migration guide.

### Validation
- **Local pre-push**: `make validate`
- **Local UI smoke packaging**: `make validate-full`
- **Linux Go 1.26**: `go test ./...`
- **Linux Go 1.26**: `go vet ./...`
- **Linux Go 1.26**:
  `go run honnef.co/go/tools/cmd/staticcheck ./...`
- **Linux Go 1.26**: `go test -cover ./...`
- **NAS UI surface smoke**: `109` captures, `0` unexpected outcomes, and
  dual-target restore smoke with `onsite-garage` plus root-protected
  `onsite-usb` restoring `phillipmcmahon/code/*`.
- **Project board audit**: `scripts/project-board-audit.sh`

### Coverage snapshot
- overall coverage: `87.4%`
- `cmd/duplicacy-backup`: `86.0%`
- `internal/workflow`: `85.5%`
- `internal/duplicacy`: `89.7%`
- `internal/exec`: `95.2%`
- `internal/secrets`: `93.1%`

## Historical Changelogs

Older major-version changelogs are kept offline-greppable under `docs/changelog/`:

- [v9](docs/changelog/v9.md)
- [v8](docs/changelog/v8.md)
- [v7](docs/changelog/v7.md)
- [v6](docs/changelog/v6.md)
- [v5](docs/changelog/v5.md)
- [v4](docs/changelog/v4.md)
- [v3](docs/changelog/v3.md)
- [v2](docs/changelog/v2.md)
- [v1](docs/changelog/v1.md)
