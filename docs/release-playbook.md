# Release Playbook

GitHub Actions runs the release checks and builds the published packages on
Linux. The Mac coordinates Git, review, tagging and the NAS mirror. This
workflow requires no local Docker installation.

| Trigger | Result |
| --- | --- |
| Push to `main` | The [Build and Release workflow](../.github/workflows/build.yml) tests the commit and builds three development packages. The Release job is skipped. |
| Push an annotated stable tag | GitHub Actions repeats the checks, builds versioned packages and publishes the release. |
| Run the finalisation script after publication | The operator verifies GitHub attestations, mirrors the published files over SSH and audits the project board. |

For documentation-only work, check the `main` run and stop. Leave existing
tags, published releases and the NAS mirror untouched.

## Rules

- Release from a clean `main` checkout. Tag only the exact commit that passed
  the `main` workflow and release review.
- Use the [mirror prerequisites](release-mirror.md#prerequisites) for the
  operator workstation. Check access to GitHub Actions and GitHub Projects,
  permission to push the tag, and SSH access to the NAS before starting.
- Keep the Linux Go 1.26 lint, test, native Duplicacy, non-root, sudo, UI
  packaging and architecture checks enabled. The workflow runs Staticcheck
  using the version pinned in `go.mod`.
- Get the measured Go patch version and coverage from the successful Test
  job. Keep any local results separate. See the [Linux environment
  guide](linux-environment.md) for optional reproduction.
- Public release notes must include `Highlights`, `Operator impact`,
  `Validation`, and `Coverage`.
- Treat the CLI, config files, scheduler commands, restore/update behaviour,
  privilege model, published packages, and operator-facing output as the public
  compatibility contract. Go packages under `internal/` are implementation
  detail. Only a change to the operator contract can require a major release.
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
- After the GitHub release is live, run the standard finalisation script so
  the published release is mirrored, verified, and tied back to the release
  issue. The current site-specific mirror storage is documented in
  [release-mirror.md](release-mirror.md).

## Release Tracking Conventions

- Create one release-prep issue for each actual release.
- Use focused child tasks under `#24` for release and operational-tooling
  improvements such as mirroring, verification, or baseline reconciliation.
- Move each active release item through `Ready` -> `In Progress` -> `Done`.
- After each release-prep commit, tag publication, release repair, or closure
  action, reconcile the board before moving on. The GitHub issue state,
  `status:*` label, project `Status` field, and custom `Workflow` field should
  agree.
- During release finalisation, perform a full board consistency sweep, not only
  a check of the release-prep issue. Closed issues should be `Done`/`Done` with
  no stale `status:*` labels, and open issues should not be left in `Done`
  unless they are intentionally open tracking epics.
- Use `scripts/project-transition.sh` for issue workflow changes where
  possible, and use `scripts/project-board-audit.sh` as the objective board
  consistency gate.
- When creating or editing multiline GitHub issue bodies, write the body to a
  temporary Markdown file and pass it with `gh issue create --body-file` or
  `gh issue edit --body-file`. Do not pass escaped `\n` sequences in an inline
  shell string. GitHub displays those sequences literally.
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
- [ ] prep commit pushed to `main` and project board reconciled
- [ ] Linux Go 1.26 validation passed on that commit in GitHub Actions
- [ ] four smoke jobs and three Linux builds passed
- [ ] NAS smoke evidence reviewed and scope recorded for operator-facing changes
- [ ] release notes prepared with the measured Go version and coverage
- [ ] annotated release tag pushed from the validated commit
- [ ] tag workflow passed and GitHub release verified
- [ ] nine mirror files verified by `scripts/finalize-release.sh`
- [ ] closure comment posted, release issue closed and full board audit passed
- [ ] `scripts/release-doctor.sh` passed

### 2. Prepare Version

- Leave the default version fallback in `cmd/duplicacy-backup/main.go` as
  `dev`. Release and package builds inject the real version with `-ldflags`.
- Add the new release entry to `CHANGELOG.md`.
- Make sure the changelog text reflects the release that will actually publish.

### 3. Validate the release commit in GitHub Actions

Commit the release preparation changes and push `main`. If a pull request
was merged, fast-forward your clean local `main` to the merge result.
Check the push run for that commit even when the pull request passed.

Run these commands from the repository root. Stop if any check fails.
If the run has not appeared yet, repeat the lookup after GitHub queues it.

```bash
git fetch origin main &&
commit=$(git rev-parse HEAD) &&
test "$(git branch --show-current)" = main &&
changes=$(git status --porcelain) &&
test -z "$changes" &&
test "$commit" = "$(git rev-parse origin/main)" &&
run=$(gh run list --workflow build.yml --branch main --event push \
  --commit "$commit" --limit 1 --json databaseId --jq '.[0].databaseId // empty') &&
test -n "$run" &&
gh run watch "$run" --exit-status &&
gh run view "$run" --json headSha,conclusion,url,jobs
```

Check that `headSha` matches `$commit` and the workflow conclusion is
`success`. Record the run URL in the release issue. Confirm every required
job passed. Only `Release` should be skipped on `main`.

| Job | Evidence |
| --- | --- |
| Lint | Formatting, `go vet`, Staticcheck and the Plan section boundary |
| Test | Race-enabled tests, package and overall coverage floors, and all `scripts/test-*.sh` checks |
| Smoke (Duplicacy 3.3.1) | A checksum-pinned CLI runs `scripts/smoke-restore-permissions.sh`, including integrity checks, and `TestNativeTwoPruneCycles` against disposable repositories |
| Smoke (non-root operator) | A Btrfs loopback fixture tests access to a protected local repository |
| Smoke (sudo + operator-owned secrets) | A dry run under `sudo` checks that profile and secrets resolve to the operator |
| Smoke (UI surface package) | The runner builds and checks the amd64 UI bundle in Linux, including the checksum, archive layout and shell syntax |
| Build | Three Linux packages for amd64, arm64 and armv7. Every archive gets content, checksum, architecture and installer checks. The runner only executes the compatible native binary |

#### Collect release figures

Open the **Test** job in GitHub Actions or extract the relevant lines from
its log using the same `run` value.

```bash
test_job=$(gh run view "$run" --json jobs --jq '.jobs[] | select(.name == "Test") | .databaseId') &&
test -n "$test_job" &&
gh run view --job "$test_job" --log | grep -E 'go version go|coverage:|Coverage floor check passed'
```

Use **Set up Go** for the full Go version. In **Check coverage floor**,
take the overall percentage from the final success line and the package
percentages from the individual test lines. Include `internal/workflow`,
`internal/workflowcore`, `internal/restore`, `internal/health` and
`internal/operator` in the notes. Explain significant movement. If you
change `TESTING.md` or any other tracked file, commit and repeat validation
for the new `main` commit.

#### Review the NAS evidence

The UI job validates the bundle on Ubuntu. Only a run on Synology DSM
can demonstrate the operator experience with the deployed storage,
permissions and ACLs. For operator-facing changes, review the
[NAS UI smoke capture](ui-surface-smoke.md) before tagging.

- Build a trusted bundle with `scripts/package-ui-surface-smoke.sh` in the
  [Linux test environment](linux-environment.md). The normal Actions build
  uploads development packages. The UI capture bundle stays on the runner.
- For restore changes, supply `--default-run-restore 1`,
  `--default-restore-storage <storage>` and
  `--default-restore-path '<snapshot-relative-path>'` when packaging, or
  set `RUN_RESTORE=1` and a small `RESTORE_PATH` at runtime.
- Use only the documented extraction layout and trusted smoke account.
  Investigate unexpected paths before proceeding. Keep the sudo rules narrow.
- On the NAS, source `. ./setup-env.sh` and run
  `CAPTURE_COLOUR=1 ./run-ui-surface-smoke.sh`. Review the private
  `ui-surface-captures-<timestamp>.tar.gz` archive. Treat unexpected outcomes,
  stale wording, missing colour, invalid JSON or managed update and rollback
  failures as blockers unless explicitly addressed in the release issue.
- Record the build, test scope, results and limitations in the issue.
  If the maintainer accepts a targeted DSM restore instead of a full UI
  capture, document that decision and the checks left untested. A successful
  restore covers only the selected data and repository. Keep raw captures
  and credentials private.

Local Linux checks are optional. See the [reproduction
instructions](linux-environment.md) for `make validate`, `make validate-full`
and the Docker-based `make release-prep` command. Public packages always
come from the tag workflow.

### 4. Write Release Notes

Replace `vX.Y.Z` with the intended stable tag. Keep these variables in
the same shell for the next steps.

```bash
tag=vX.Y.Z
notes="build/release-prep/$tag/release-notes.md"
mkdir -p "build/release-prep/$tag"
```

Write the reviewed notes to `$notes`. Keep this file local. GitHub Actions
takes the public release body from the tag message.

```text
## Highlights

- Describe the changes operators will see, including any superseded attempts.

## Operator impact

- Explain changes to the CLI, config, schedules, restore, update or privileges.
- Give any required operator actions.

## Validation

- Link the main run and identify the tested commit and Linux Go patch version.
- Summarise the automated checks and the scope of any NAS testing.

## Coverage

- Report the measured overall and package percentages from the Test job.
- Explain material changes and link any test follow-up.

## Further reading

- Link the relevant changelog entry and operator guidance.
```

Keep the first four headings exactly as shown. The release job checks them
before publishing.

### 5. Tag the validated commit

Use the `commit` and `run` values saved in step 3. Check the annotated tag
message against the reviewed notes before pushing. Stop if the checkout,
remote branch or validation result has changed. Never replace an existing
release tag.

```bash
(
  set -eu
  printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'
  git fetch origin main --tags
  test "$(git branch --show-current)" = main
  changes=$(git status --porcelain)
  test -z "$changes"
  test "$(git rev-parse HEAD)" = "$commit"
  test "$(git rev-parse origin/main)" = "$commit"
  test "$(gh run view "$run" --json headBranch --jq .headBranch)" = main
  test "$(gh run view "$run" --json event --jq .event)" = push
  test "$(gh run view "$run" --json headSha --jq .headSha)" = "$commit"
  test "$(gh run view "$run" --json conclusion --jq .conclusion)" = success
  grep -F "## [$tag]" CHANGELOG.md
  grep -F 'version   = "dev"' cmd/duplicacy-backup/main.go
  for heading in "## Highlights" "## Operator impact" "## Validation" "## Coverage"
  do
    grep -Fx "$heading" "$notes"
  done
  git tag -a "$tag" --cleanup=verbatim -F "$notes" "$commit"
  test "$(git tag -l --format='%(contents)' "$tag")" = "$(cat "$notes")"
  git push origin "refs/tags/$tag"
)
```

Follow the new tag run in GitHub Actions. Check the commit and confirm the
**Release** job succeeded. The workflow builds fresh, versioned packages
and checks the exact set of seven assets and their checksums. Keep local
test packages and development builds out of the published release and NAS
mirror.

### 6. Check the Published Release

Confirm the release title and reviewed notes, verify the tagged commit,
and check the seven published assets. Keep the issue open until the
mirrored files also pass verification.

```bash
gh release view "$tag" --json tagName,name,body,isDraft,isPrerelease,assets,url
```

For a historical release published before release attestations were enabled,
use `--skip-attestations`. Do not use that option for new releases.

To inspect the release attestation and an already downloaded Linux amd64
package manually, replace `X.Y.Z` in the filename and run from the
checkout root.

```bash
gh release verify "$tag"
gh release verify-asset "$tag" ./duplicacy-backup_X.Y.Z_linux_amd64.tar.gz
```

### 7. Finalise the release

Replace `vX.Y.Z` and `123` with the published tag and its release issue
number. Run from the checkout root after the tag workflow has finished.

```bash
tag=vX.Y.Z
issue=123
sh ./scripts/finalize-release.sh --tag "$tag" --issue "$issue"
```

The finaliser runs `scripts/mirror-release-assets.sh`,
`scripts/verify-release.sh` and `scripts/project-board-audit.sh` in order.
Stop on failure and keep the issue open. If the transfer was interrupted,
follow [release mirror recovery](release-mirror.md#retry-a-transfer).

On success the script prints a proposed closure comment. Add the commit
and links to the main and tag runs, then post the complete comment on the
release issue. Keep the NAS mirror result and attestation status in that
same comment. The script leaves the issue open for this step.

Reconcile any shipped stories and check the board. Use the transition
script with `--stage in-progress` or `--stage review` for any issue still
in progress. After recording the release evidence, close the release
issue and check the board again.

```bash
sh ./scripts/project-transition.sh --issue "$issue" --stage done --close &&
sh ./scripts/project-board-audit.sh
```

#### Expected files on the NAS

- `duplicacy-backup_<version>_linux_amd64.tar.gz`
- `duplicacy-backup_<version>_linux_amd64.tar.gz.sha256`
- `duplicacy-backup_<version>_linux_arm64.tar.gz`
- `duplicacy-backup_<version>_linux_arm64.tar.gz.sha256`
- `duplicacy-backup_<version>_linux_armv7.tar.gz`
- `duplicacy-backup_<version>_linux_armv7.tar.gz.sha256`
- `SHA256SUMS.txt`
- `Source code (zip)`
- `Source code (tar.gz)`

To repair just the mirror step, run the mirror script from the same checkout.

```bash
sh ./scripts/mirror-release-assets.sh --tag "$tag"
```

For the complete workflow, use Git, a recent GitHub CLI with release
verification and GitHub Projects access, `jq`, SSH and Python 3. The NAS
must provide Python 3 and keep staging, `latest` and `archive` on one filesystem. Preflight checks
the current release and any older release about to move. The script saves
a local receipt before transfer and rechecks the private upload before
promotion. Older copies move only after rechecking the new release at its
final path. See [release mirror recovery](release-mirror.md#retry-a-transfer).

### 8. Manually Verify the Complete Release

`scripts/finalize-release.sh` runs the full verifier automatically. This
command repeats verification without transferring the files again.

```bash
sh ./scripts/verify-release.sh --tag "$tag"
```

The script verifies the published GitHub release, required release-note
headings, expected packaged assets, GitHub release attestations, individual
asset attestations, local-versus-remote tag commit alignment, and the mirrored
artefact set under the configured NAS release mirror.

After closing the issue, confirm the release doctor passes.

```bash
sh ./scripts/release-doctor.sh --tag "$tag" --issue "$issue"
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
