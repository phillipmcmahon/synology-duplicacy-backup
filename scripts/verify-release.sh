#!/bin/sh
set -eu
root="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
exec python3 -B "$root/release_assets.py" verify "$@"
