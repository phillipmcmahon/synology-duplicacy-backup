#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
check=scripts/check-release-toolchain.sh
series=$(sh "$root/$check")
echo "Release image and CI match go.mod (Go $series)"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/scripts" "$tmp/tools/release-validation" "$tmp/.github/workflows"
cp "$root/$check" "$tmp/$check"
cd "$tmp"
printf 'module example.org/test\ngo 1.26.0\n' >go.mod
printf 'FROM golang:1.26\n' >tools/release-validation/Dockerfile
cat > .github/workflows/build.yml <<'YAML'
- uses: actions/setup-go@v7
  with:
    go-version: '1.26'
- uses: actions/setup-go@v7
  with:
    go-version: "1.26"
YAML
[ "$(sh "$check")" = 1.26 ]
reject_drift() {
    if sh "$check" >/dev/null 2>&1; then
        echo "Toolchain check accepted $1" >&2
        exit 1
    fi
}
printf 'FROM golang:1.27\n' >tools/release-validation/Dockerfile
reject_drift "different Docker release line"
printf 'FROM golang:1.26\n' >tools/release-validation/Dockerfile
sed '$s/1.26/1.27/' .github/workflows/build.yml >changed
mv changed .github/workflows/build.yml
reject_drift "one mismatched CI job"
sed '$d' .github/workflows/build.yml >changed
mv changed .github/workflows/build.yml
reject_drift "missing CI version"
