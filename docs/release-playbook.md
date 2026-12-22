# Release Playbook

Use this checklist for every public release. Do not skip steps, improvise the
release notes from memory, or generate release artefacts on the macOS host.

## Rules

- Release from a clean `main` tree only.
- Validate from the actual release tree, not from an older commit.
- Before pushing to `origin`, run the local validation gate with
  `make validate`. This mirrors GitHub's lint/test gate and always includes
  Staticcheck.
- Run release validation in Linux Go 1.26 only.
- Run Staticcheck as part of release validation; CI uses
  `honnef.co/go/tools/cmd/staticcheck` and the version is pinned in Go module
  metadata so Dependabot can update it.
- Keep CI smoke jobs for non-root runtime posture, sudo/operator-owned secrets,
  and UI smoke bundle integrity in the release gate. These jobs are
  Ubuntu-based DSM proxies, not replacements for NAS smoke testing.
- Use the Go container image declared in
  [`tools/release-validation/Dockerfile`](../tools/release-validation/Dockerfile);
  Dependabot monitors that Dockerfile for image updates.
  The toolchain guard checks the image against `go.mod` and every CI
  setup-go step. Release notes record the actual Go patch version reported
  by the container. Keep that measured version when editing the notes.
- Refresh coverage numbers before writing release notes.
- Public release notes must include `Highlights`, `Operator impact`,
  `Validation`, and `Coverage`.
- Treat the CLI, config files, scheduler commands, restore/update behaviour,
  privilege model, published packages, and operator-facing output as the public
  compatibility contract. Go packages under `internal/` are implementation
  detail; changing them does not require a major release unless it also changes
  that operator contract.
- Keep `CHANGELOG.md` as the repo-rooted mirror for `Unreleased` and the
  current major release line. Historical major-version notes stay
  offline-greppable under [`docs/changelog/`](changelog/README.md).
- If one or more release attempts were superseded, fold their user-facing
  changes into the successful release notes so nothing important disappears.
- Let the tag-triggered GitHub Actions workflow build and publish the release
  artefacts.
- Keep GitHub immutable releases enabled for the repository. The release
  workflow depends on that setting for the release attestations verified by
  `gh release verify` and `gh release verify-asset`.
- Do not build local release tarballs as part of the normal release flow.
- After the GitHub release is live, run the standard finalization script so
  the published release is mirrored, verified, and tied back to the release
  issue. The current site-specific mirror storage is documented in
  [release-mirror.md](release-mirror.md).

## Release Tracking Conventions

Use the project board and release issues in a lightweight, repeatable way:

- Create one release-prep issue for each actual release.
- Use focused child tasks under `#24` for release and operational-tooling
  improvements such as mirroring, verification, or baseline reconciliation.
- Move each active release item through `Ready` -> `In Progress` -> `Done`.
- After each release-prep commit, tag publication, release repair, or closure
  action, reconcile the board before moving on. The GitHub issue state,
  `status:*` label, project `Status` field, and custom `Workflow` field should
  agree.
- During release finalization, perform a full board consistency sweep, not only
  a check of the release-prep issue. Closed issues should be `Done`/`Done` with
  no stale `status:*` labels, and open issues should not be left in `Done`
  unless they are intentionally open tracking epics.
- Use `scripts/project-transition.sh` for issue workflow changes where
  possible, and use `scripts/project-board-audit.sh` as the objective board
  consistency gate.
- When creating or editing multiline GitHub issue bodies, write the body to a
  temporary Markdown file and pass it with `gh issue create --body-file` or
  `gh issue edit --body-file`. Do not pass escaped `\n` sequences in an inline
  shell string; they render literally in GitHub issues and make the board
  harder to scan.
- Close each release child with a short comment that includes:
  - landed commit
  - validation run
  - published release URL
  - NAS mirror result
  - full release verification result
- Do not create a separate publish issue by default. Treat tag-and-publish as
  the operational completion of the prepared release unless a failed release or
  repair path is substantial enough to justify its own issue.

Recommended project support:

- Keep `#24` as the umbrella for release and operational-tooling follow-ons.
- Optionally create a saved project view in the GitHub UI filtered to
  `area:release` items so release work is easier to review at a glance.

## Checklist

### 1. Confirm Scope

- Decide exactly which user-visible changes are shipping.
- Prefer clear, simple contracts over backwards compatibility. If a release
  intentionally changes CLI, config, output, or workflow surfaces, document the
  new contract and operator transition path rather than preserving
  compatibility shims.
- Review `CHANGELOG.md` and fold superseded release-attempt notes into the next
  real release entry if needed. Do not add new release entries to historical
  changelog files unless intentionally archiving an older major line.
- Create or update the release-prep issue and move it to `In Progress`.
- Update repo docs that describe the shipped behaviour:
  - `README.md`
  - `docs/cli.md`
  - `docs/operations.md`
  - `docs/configuration.md`
  - `docs/cheatsheet.md`
  - `TESTING.md`

Suggested release-prep checklist:

- [ ] version metadata updated
- [ ] changelog entry added or refreshed
- [ ] testing baseline refreshed
- [ ] local pre-push validation passed with `make validate`
- [ ] Linux Go 1.26 validation passed
- [ ] CI smoke jobs passed on `main`
- [ ] NAS UI surface smoke capture reviewed for operator-output consistency
- [ ] project board and status labels reconciled after prep commit
- [ ] release-prep notes generated
- [ ] prep commit pushed to `main`
- [ ] release tag pushed from the validated commit
- [ ] GitHub release workflow passed
- [ ] release finalized with `scripts/finalize-release.sh`
- [ ] full project board consistency sweep completed after release finalization
- [ ] `scripts/release-doctor.sh` passed
- [ ] closure summary pasted into the release issue

### 2. Prepare Version

- Leave the default version fallback in `cmd/duplicacy-backup/main.go` as
  `dev`; release and package builds inject the real version with `-ldflags`.
- Add the new release entry to `CHANGELOG.md`.
- Make sure the changelog text reflects the release that will actually publish.

### 3. Validate the Release Tree in Linux

Before any push to `origin`, run the local validation gate from the release
candidate tree:

```bash
make validate
```

This command mirrors GitHub's lint and test jobs by checking formatting,
running `go vet ./...`, running
`go run honnef.co/go/tools/cmd/staticcheck ./...`, checking the `Plan`
section-boundary architecture guard, running race-enabled tests, and running
all `scripts/test-*.sh` checks. If the change touches UI smoke
automation, release packaging, or GitHub workflow gating, run the fuller local
gate too:

```bash
make validate-full
```

That additionally builds and verifies the UI surface smoke bundle locally.

Use the standard Linux environment described in
[`linux-environment.md`](linux-environment.md).

Default command:

```bash
make release-prep RELEASE_VERSION=v11.x.y
```

This command is the standard release-prep automation. It:

- checks that the tree is clean
- checks that you are on `main`
- checks that the source fallback version is still `dev`
- checks that `CHANGELOG.md` contains the requested release entry
- runs Linux Go 1.26 validation
- captures coverage
- writes a draft release-notes file under `build/release-prep/`

Run these from the release candidate tree:

```bash
GO_CONTAINER_IMAGE="$(awk 'toupper($1) == "FROM" { print $2; exit }' tools/release-validation/Dockerfile)"

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test ./...'

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go vet ./...'

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test -cover ./...'
```

Capture:

- overall coverage
- `internal/workflow` coverage
- significant package coverage from the generated release notes, especially
  architecture packages such as `internal/workflowcore`, `internal/restore`,
  `internal/health`, and `internal/operator`

If these numbers changed materially, explain the movement in the release notes.
For example, call out a coverage decrease when new registry, package-boundary,
or orchestration code paths were added before all follow-up tests landed, and
link the story that tracks the backfill. If the movement changes the documented
test baseline, update `TESTING.md`.

Local packaging is optional here and should be treated as a test-package flow
only, not as the source of truth for public release artefacts. Any local test
package must be written under the structured `build/test-packages` tree:

- `build/test-packages/release/<run-id>/` for standard `duplicacy-backup`
  package output and NAS smoke bundles
- `build/test-packages/poc/<name>/<run-id>/` for experimental or
  proof-of-concept bundles

Do not create ad-hoc package directories elsewhere under `build/`, and do not
drop new artefacts flat into `build/test-packages` or
`build/test-packages/release`.

Use `scripts/package-test-bundle.sh` for operator-facing smoke packages that
need bundled instructions. It creates one self-contained per-run folder and a
bundle whose extracted layout is `README.md`, `setup-env.sh`, `artifacts/`,
`checksums/`, `instructions/`, and `metadata/`.

Smoke bundles should use a campaign-style run id such as
`nas-runtime-smoke-<timestamp>` rather than a fix-specific name. The exact
commit, version, build time, platform, and original instruction filename belong
in `metadata/build.json`. The operator instructions should start with:

```bash
. ./setup-env.sh
```

That setup script extracts the packaged tarball and exports `BIN`, `CFG`,
`SEC`, `LABEL`, `STORAGE`, `WORKSPACE_ROOT`, and `RESTORE_ROOT`, while allowing
operators to override any of those values before sourcing it.

CI smoke coverage:

- `scripts/ci-smoke-non-root.sh` provisions a DSM marker plus Btrfs loopback
  and validates non-root config, diagnostics, and restore-plan posture.
- `scripts/ci-smoke-sudo-boundary.sh` invokes a root-required dry-run through
  `sudo` from an operator account and verifies operator-owned profile/secrets
  resolution.
- `scripts/ci-smoke-ui-surface.sh` validates the UI smoke automation itself by
  building the Linux `amd64` UI smoke bundle, checking its archive structure,
  verifying its checksum, and syntax-checking the packaged runner.

These smoke checks gate release builds, but they remain proxy tests. Continue
to run NAS smoke tests for hardware-specific behavior and real operator output.

NAS UI surface smoke coverage:

- Generate the bundle with `scripts/package-ui-surface-smoke.sh`. For
  restore-sensitive releases, bake the restore smoke path into the bundle with
  `--default-run-restore 1 --default-restore-storage <storage>
  --default-restore-path '<snapshot-relative-path>'`; the runner auto-selects
  the latest visible revision.
- Run `CAPTURE_COLOUR=1 ./run-ui-surface-smoke.sh` on the NAS before tagging
  operator-facing releases.
- If the bundle was not packaged with restore defaults, include
  `RUN_RESTORE=1` with a small path such as
  `RESTORE_PATH='phillipmcmahon/code/*'` when restore output changed.
- Bring back the generated `ui-surface-captures-<timestamp>.tar.gz` archive
  and review it with [`ui-surface-smoke.md`](ui-surface-smoke.md).
- Treat unexpected outcomes, stale wording, missing colour where colour is
  expected, broken JSON summaries, or managed update/rollback capture failures
  as release blockers unless explicitly documented in the release issue.
- The NAS smoke sudo policy trusts the CI-produced bundle and the documented
  extraction layout. Only use the passwordless smoke install rule for trusted
  release validation accounts, and treat unexpected bundle paths as a release
  process failure rather than broadening the sudoers glob.

### 4. Write Release Notes

The public GitHub release body must use this format:

```text
## Highlights
- ...

## Operator impact
- State whether CLI, config-file, scheduling, restore, update, or privilege
  behaviour changed. If the release is internal-only, say so explicitly.

## Validation
- Linux Go 1.26: go test ./...
- Linux Go 1.26: go vet ./...
- Linux Go 1.26: go test -cover ./...

## Coverage
- Linux Go 1.26: overall coverage = ...
- Linux Go 1.26: internal/workflow coverage = ...

## Further reading
- Link the changelog entry or docs that explain the release rationale.
```

Rules for release notes:

- Write for operators, not for developers reading git history.
- Include the important shipped story from any failed or superseded release
  attempts.
- Frame material coverage movement honestly. Do not hide a drop; explain why
  it happened and whether follow-up test work is tracked.
- Include the significant package coverage lines generated by release prep
  unless there is a clear reason to omit a package from the public notes.
- Link relevant docs when a release highlights architecture, release-process,
  privilege-model, or operator-workflow changes.
- Do not publish thin auto-generated notes if a richer hand-written summary is
  needed.

### 5. Commit and Tag

Keep test candidates outside the published mirror. The workflow requires
an annotated stable `vX.Y.Z` tag pointing at the build commit. It checks the
exact seven files and checksums and requires the four headings `Highlights`,
`Operator impact`, `Validation` and `Coverage` before creating the release.

- Commit the release prep changes.
- Push `main`.
- Tag the release from that exact commit, using the validated release notes as
  the annotated tag message.
- Push the tag.
- Let the tag-triggered GitHub Actions workflow publish the release artefacts.
- Do not manually upload local release tarballs to GitHub after tagging unless
  you are explicitly repairing a broken release.
- Keep `build/release-prep/` outputs local. They are generated release working
  notes for tagging and validation, not source artefacts to commit.

Example:

```bash
git push origin main
git tag -a vX.Y.Z --cleanup=verbatim -F build/release-prep/vX.Y.Z/release-notes.md
git push origin vX.Y.Z
```

### 6. Check the Published Release

After the release workflow finishes:

- confirm the GitHub release exists
- confirm the release notes body is correct
- confirm there is one canonical asset set only, with filenames like
  `duplicacy-backup_3.1.0_linux_amd64.tar.gz` and no duplicate `v3.1.0`
  variants
- confirm the GitHub release and each release asset verify against GitHub
  release attestations
- confirm the artefacts were built from the tagged release commit
- if needed, edit the GitHub release body so it matches the validated release
  story
- do not close the release-prep issue yet; full verification runs after the NAS
  mirror step

For a historical release published before release attestations were enabled,
use `--skip-attestations`. Do not use that option for new releases.

To manually verify the release attestation:

```bash
gh release verify vX.Y.Z --repo phillipmcmahon/synology-duplicacy-backup
```

To manually verify one downloaded asset:

```bash
gh release verify-asset vX.Y.Z ./duplicacy-backup_X.Y.Z_linux_amd64.tar.gz \
  --repo phillipmcmahon/synology-duplicacy-backup
```

### 7. Finalize the Release

After the release exists and the GitHub Actions asset set is complete:

- download all published release assets from GitHub
- download the GitHub-generated source archives:
  - `Source code (zip)`
  - `Source code (tar.gz)`
- mirror the full artefact set to the configured NAS release mirror
- run the full release verifier
- paste the generated closure summary into the release issue before closing it
- reconcile the release-prep issue, shipped implementation stories, and project
  board so issue state, labels, project `Status`, and project `Workflow` agree
- run a full board consistency sweep and correct stale items before declaring
  the release complete

Supported command:

```bash
sh ./scripts/finalize-release.sh --tag vX.Y.Z --issue <release-issue-number>
```

This is the standard release closure gate. It runs
`scripts/mirror-release-assets.sh`, then `scripts/verify-release.sh`, then
`scripts/project-board-audit.sh`, then prints a concise release-issue comment
that includes the GitHub release URL, NAS mirror path, verification result, and
attestation result. The default mirror storage is documented in
[release-mirror.md](release-mirror.md). `--issue` is required so the release
cannot be finalized as an untracked side quest.

Board consistency sweep:

```bash
sh ./scripts/project-board-audit.sh
```

The command should pass with no findings. If it fails, correct the listed
items before closing the release task. To apply one issue workflow transition
without manually juggling labels and project fields, use:

```bash
sh ./scripts/project-transition.sh --issue <number> --stage in-progress
sh ./scripts/project-transition.sh --issue <number> --stage review
sh ./scripts/project-transition.sh --issue <number> --stage done --close
```

Expected artefacts for each release:

- `duplicacy-backup_<version>_linux_amd64.tar.gz`
- `duplicacy-backup_<version>_linux_amd64.tar.gz.sha256`
- `duplicacy-backup_<version>_linux_arm64.tar.gz`
- `duplicacy-backup_<version>_linux_arm64.tar.gz.sha256`
- `duplicacy-backup_<version>_linux_armv7.tar.gz`
- `duplicacy-backup_<version>_linux_armv7.tar.gz.sha256`
- `SHA256SUMS.txt`
- `Source code (zip)`
- `Source code (tar.gz)`

If you need to repair only the mirror step, use:

```bash
sh ./scripts/mirror-release-assets.sh --tag vX.Y.Z
```

The mirror and verification scripts require Git, a recent GitHub CLI with
release verification, SSH and Python 3. The NAS must provide Python 3 and
keep staging, `latest` and `archive` on one filesystem. Preflight checks
the current release and any older release about to move. The script saves
a local receipt before transfer and rechecks the private upload before
promotion. Older copies move only after rechecking the new release at its
final path. See [release mirror recovery](release-mirror.md#retry-a-transfer).

### 8. Manually Verify the Complete Release

`scripts/finalize-release.sh` runs the full verifier automatically. If you need
to rerun verification without re-mirroring, use:

```bash
sh ./scripts/verify-release.sh --tag vX.Y.Z
```

The script verifies the published GitHub release, required release-note
headings, expected packaged assets, GitHub release attestations, individual
asset attestations, local-versus-remote tag commit alignment, and the mirrored
artefact set under the configured NAS release mirror.

Before declaring the release fully complete, run the release doctor:

```bash
sh ./scripts/release-doctor.sh --tag vX.Y.Z --issue <release-issue-number>
```

The doctor verifies that local `main` matches `origin/main`, the local and
remote tags agree, `verify-release.sh` passes, the release issue is closed
with the final closure evidence in one comment, and the project board audit
passes. Later unrelated comments do not invalidate the recorded evidence.

## Release Failure Rule

If a release workflow fails after the tag is pushed:

- fix `main` first
- do not pretend the failed tag is the real release
- cut a new patch release from the fixed tree
- fold the earlier release attempt notes into the successful release

Current example:

- `v2.1.4` and `v2.1.5` were superseded
- `v2.1.6` became the first successful public release carrying that combined
  feature set
