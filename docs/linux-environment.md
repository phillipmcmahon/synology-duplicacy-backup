# Linux Test and Packaging Environment

## GitHub Actions validation

GitHub Actions is the standard release validation environment. The
[Build and Release workflow](../.github/workflows/build.yml) runs on
Ubuntu. It checks the commit on `main` and repeats the checks on the
stable tag before publishing the Linux packages. The Mac can review these
runs, push the annotated tag and finalise the NAS mirror without Docker
or a local Go installation. See the [release playbook](release-playbook.md)
for the commands and the evidence to collect.

The jobs use Go 1.26 from `actions/setup-go`. The UI package job also runs
the Go image declared in
[the release Dockerfile](../tools/release-validation/Dockerfile).
`sh scripts/check-release-toolchain.sh` checks the Go series in `go.mod`,
the Dockerfile and each CI setup step. Use the actual patch version
reported in the GitHub Actions Test job for release notes. Update the
playbook and test baseline when changing the Go series.

Production use requires Synology DSM. Backups require Btrfs snapshots
on the source volume. See the [runtime requirements](requirements.md).

## Optional local reproduction

Docker is optional for release operators. Use a Linux development host
to reproduce a failure or build a private test package. The container
commands below also work from a Mac with a Docker-compatible runtime
and the `docker` CLI. Keep public packaging in GitHub Actions.

| Task | Local requirements |
| --- | --- |
| Reproduce the lint and test jobs with `make validate` | Linux, Go 1.26 with race support, Make, Git, Python 3, `jq` and the shell utilities used by the test scripts |
| Run `make validate-full` | The above plus Docker for the UI bundle check |
| Run `make release-prep` or build a local NAS test bundle | The repository scripts, a working Docker CLI and daemon, and access to the declared Go image |

Run from the repository root. For the container examples, check that
`docker version` reports both a client and server. A Colima user can
check `colima status` and use `colima start` if necessary. The scripts mount
the checkout at `/work` and use a temporary Go cache.

### Local pre-push validation

```bash
make validate
```

This checks formatting, `go vet`, Staticcheck, the Plan section boundary,
the coverage floors, race-enabled tests and the shell test scripts.
For local UI packaging checks, use the extended command.

```bash
make validate-full
```

The native Duplicacy and Btrfs smoke jobs run separately in GitHub
Actions. See the [testing guide](../TESTING.md#restore-permission-regression)
for disposable Duplicacy 3.3.1 test instructions.

### Optional container release preparation

For a local draft and Linux measurements, use a clean `main` checkout
with the intended changelog entry. Replace `v11.x.y` with the planned tag.

```bash
make release-prep RELEASE_VERSION=v11.x.y
```

The command checks the source version fallback, runs Linux tests, vet,
Staticcheck and coverage, and records the container's measured Go version.
It writes a draft and logs under `build/release-prep/<tag>/`. Compare
these with the Test job on the exact release commit before using them.

### Individual container checks

```bash
GO_CONTAINER_IMAGE="$(awk 'toupper($1) == "FROM" { print $2; exit }' tools/release-validation/Dockerfile)"

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test ./...'

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go vet ./...'

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go run honnef.co/go/tools/cmd/staticcheck ./...'
```

### Coverage run

```bash
GO_CONTAINER_IMAGE="$(awk 'toupper($1) == "FROM" { print $2; exit }' tools/release-validation/Dockerfile)"

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && /usr/local/go/bin/go test -cover ./...'
```

### Aggregate coverage

```bash
GO_CONTAINER_IMAGE="$(awk 'toupper($1) == "FROM" { print $2; exit }' tools/release-validation/Dockerfile)"

docker run --rm -v "$PWD":/work -w /work "$GO_CONTAINER_IMAGE" /bin/sh -lc \
  'export GOCACHE=/tmp/gocache && \
   /usr/local/go/bin/go test -coverprofile=/tmp/cover.out ./... >/tmp/cover.txt && \
   /usr/local/go/bin/go tool cover -func=/tmp/cover.out | tail -n 1'
```

## Optional test packages

Use the repo scripts for local test-package builds. They already enforce the
Linux-only packaging flow. Keep all local test packages under the structured
`build/test-packages` tree:

- `build/test-packages/release/<run-id>/` for standard `duplicacy-backup`
  package output and NAS smoke bundles
- `build/test-packages/poc/<name>/<run-id>/` for experimental or
  proof-of-concept bundles

Do not create ad-hoc package directories elsewhere under `build/`, and do not
drop new artefacts flat into `build/test-packages` or
`build/test-packages/release`.

Use a separate run ID for each NAS test. Include the scope and commit in
the metadata and use the UI bundle helper for operator output checks.

```bash
sh ./scripts/package-ui-surface-smoke.sh
```

See [`ui-surface-smoke.md`](ui-surface-smoke.md) for the NAS execution and
review process. For a custom test bundle, first set `instructions` to an
existing Markdown file containing the test procedure.

```bash
RUN_ID="nas-runtime-smoke-$(date -u '+%Y%m%d%H%M%S')"

sh ./scripts/package-test-bundle.sh \
  --run-id "$RUN_ID" \
  --kind release \
  --version "$(git describe --tags --always --dirty)-$RUN_ID" \
  --build-time "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" \
  --goos linux \
  --goarch amd64 \
  --default-label homes \
  --default-storage onsite-garage \
  --default-workspace-root /volume1/restore-drills \
  --instructions "$instructions"
```

The helper writes all artefacts for that run under
`build/test-packages/release/<run-id>/`. The self-contained bundle extracts
with this operator-facing layout:

- `README.md` starts with the setup command and points to the smoke-test
  instructions.
- `setup-env.sh` extracts the packaged tarball and exports `BIN`, `CFG`, `SEC`,
  `LABEL`, `STORAGE`, `WORKSPACE_ROOT`, and `RESTORE_ROOT`.
- `artifacts/<platform>/` contains the Linux package tarball.
- `checksums/<platform>/` contains the package checksum.
- `instructions/smoke-test.md` contains the NAS smoke-test procedure.
- `metadata/build.json` records the run id, version, commit, build time,
  platform, package name, and original instructions file.

Smoke instructions should begin with:

```bash
. ./setup-env.sh
```

Operators can override values before sourcing the setup file:

```bash
STORAGE=onsite-usb LABEL=homes . ./setup-env.sh
```

### One artefact

```bash
sh ./scripts/package-linux-docker.sh \
  --version "$(git describe --tags --always --dirty 2>/dev/null || echo dev)" \
  --build-time "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" \
  --goos linux \
  --goarch amd64 \
  --output-dir /work/build/test-packages/release/manual-$(date -u '+%Y%m%d%H%M%S')
```

### Supported Synology package set

```bash
make package-synology
```

## What the Packaging Scripts Do

`scripts/package-linux-docker.sh`:

- starts the Linux container
- mounts the repo at `/work`
- installs `file` inside the container
- delegates to the in-container packaging script

`scripts/package-linux-artifact.sh`:

- builds the target binary
- creates the tarball
- generates the `.sha256` file
- verifies checksum validity
- unpacks the archive and checks contents
- verifies binary architecture with `file`
- checks installer `--help` for every package
- runs binary `--version` and `--help` only for a matching native Linux
  architecture, excluding armv7. On an amd64 runner, ARM packages receive
  archive and architecture checks without executing the ARM binaries.

## Do Not Do These

- Do not build a local Linux tarball on macOS.
- Do not generate checksums on macOS for local Linux test artefacts.
- Do not trust a host-side smoke test for a Linux binary.
- Do not mix ad-hoc packaging commands with the standard scripts unless you are
  actively fixing the packaging scripts themselves.

## If Something Fails

For a workflow failure, open the failed GitHub Actions job and inspect
the failing step. For a local container failure, check the following.

- `docker version`
- enough disk space for the container image and Go cache
- the repo is mounted at `/work`
- `GOCACHE` is set inside the container
- the target files do not already exist in the intended structured output
  directory under `build/test-packages`

If packaging still fails:

- fix the repo scripts
- rerun the same standard commands
- do not switch to manual macOS packaging as a workaround
