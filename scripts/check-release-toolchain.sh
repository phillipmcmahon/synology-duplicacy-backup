#!/bin/sh
# Keep the validation image and each setup-go job on the go.mod release line.
# Print just the series so release-prep can also check the running toolchain.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

series=$(awk '$1 == "go" && $2 ~ /^[0-9]+\.[0-9]+(\.[0-9]+)?$/ {
    split($2, v, /\./)
    print v[1] "." v[2]
    exit
}' go.mod)
[ -n "$series" ] || { echo "Missing Go version in go.mod" >&2; exit 1; }
image=$(awk 'toupper($1) == "FROM" {print $2; exit}' tools/release-validation/Dockerfile)
[ "$image" = "golang:$series" ] || {
    echo "Expected golang:$series in the release Dockerfile, found $image" >&2
    exit 1
}

# The workflow uses one explicit go-version per setup-go step.
awk -v expected="$series" '
    /^[[:space:]]*#/ { next }
    /uses:[[:space:]]*actions\/setup-go@/ { jobs++ }
    $1 == "go-version:" {
        pins++
        gsub(/["\047]/, "", $2)
        if ("go" $2 != "go" expected) {
            print FILENAME ":" FNR ": expected Go " expected ", found " $2
            failed=1
        }
    }
    END {
        if (!jobs || jobs != pins) {
            print "Expected one explicit Go version per setup-go step"
            failed=1
        }
        exit failed
    }
' .github/workflows/build.yml >&2
printf '%s\n' "$series"
