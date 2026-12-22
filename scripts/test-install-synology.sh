#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
temp="$(mktemp -d)"
trap 'rm -rf -- "$temp"' EXIT
install_root="$temp/managed installs"
bin_dir="$temp/operator bin"
source_dir="$temp/package"
mkdir -p "$source_dir"
active=duplicacy-backup_11.0.6_linux_amd64
staged=duplicacy-backup_11.0.7_linux_amd64
install_binary() {
    name="$1"
    shift
    sh "$ROOT/scripts/install-synology.sh" --install-root "$install_root" \
        --bin-dir "$bin_dir" --binary "$source_dir/$name" "$@"
}
check_active() {
    [ "$(readlink "$install_root/current")" = "$active" ]
    [ "$(readlink "$bin_dir/duplicacy-backup")" = "$install_root/current" ]
    [ "$(cksum < "$bin_dir/duplicacy-backup")" = "$digest" ]
}
printf 'original\n' >"$source_dir/$active"
install_binary "$active" >/dev/null
digest="$(cksum < "$source_dir/$active")"
printf 'replacement\n' >"$source_dir/$active"
if install_binary "$active" --no-activate >"$temp/log" 2>&1; then
    echo "staging overwrote active version" >&2
    exit 1
fi
grep -q 'cannot stage over the active binary' "$temp/log"
check_active

# A retained active build can be older than all the staged versions.
touch -t 200001010000 "$install_root/$active"
other_platform="$install_root/duplicacy-backup_11.0.5_linux_arm64"
unrelated="$install_root/an unrelated file"
touch "$other_platform" "$unrelated"
old=duplicacy-backup_11.0.5_linux_amd64
printf 'old\n' >"$source_dir/$old"
install_binary "$old" --no-activate >/dev/null
printf 'staged\n' >"$source_dir/$staged"
install_binary "$staged" --no-activate --keep 1 >/dev/null
check_active
[ ! -e "$install_root/$old" ]
[ -f "$install_root/$staged" ]
[ -f "$other_platform" ]
[ -f "$unrelated" ]

install_binary "$staged" --keep 1 >/dev/null
[ "$(readlink "$install_root/current")" = "$staged" ]
[ ! -e "$install_root/$active" ]
[ -f "$other_platform" ]
[ -f "$unrelated" ]
cmp "$bin_dir/duplicacy-backup" "$source_dir/$staged"
