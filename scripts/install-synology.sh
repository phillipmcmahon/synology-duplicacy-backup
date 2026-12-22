#!/bin/sh

set -eu

INSTALL_ROOT="/usr/local/lib/duplicacy-backup"
BIN_DIR="/usr/local/bin"
ACTIVATE=1
KEEP=0
BINARY_PATH=""
TEMP_TARGET_PATH=""

usage() {
    cat <<'EOF'
Usage: ./install.sh [OPTIONS]

Install a versioned duplicacy-backup binary into a stable Synology layout:

  <install-root>/
    duplicacy-backup_<version>_linux_<arch>
    current -> duplicacy-backup_<version>_linux_<arch>

and create a stable command path:

  <bin-dir>/duplicacy-backup -> <install-root>/current

Runtime config, secrets, logs, state, and locks are user-profile data. The
application defaults to:

  $HOME/.config/duplicacy-backup/
  $HOME/.config/duplicacy-backup/secrets/
  $HOME/.local/state/duplicacy-backup/

Runtime config and secrets are operator-owned files. For root-required commands
such as backup, invoke the stable command with sudo from the operator account
so the application resolves the operator profile.

Options:
  --binary <path>         Install this binary instead of auto-detecting one
  --install-root <path>   Versioned binary directory
                          default: /usr/local/lib/duplicacy-backup
  --bin-dir <path>        Directory for the stable command symlink
                          default: /usr/local/bin
  --keep <count>          Keep this many newest binaries for the installed platform
                          default: 0 (keep all), always preserve the active binary
  --no-activate           Copy the binary but do not update the current/bin symlinks
  --help                  Show this help text
EOF
}

fail() {
    echo "Error: $*" >&2
    exit 1
}

cleanup_temp_target() {
    if [ -n "$TEMP_TARGET_PATH" ]; then
        rm -f -- "$TEMP_TARGET_PATH"
    fi
}

trap cleanup_temp_target EXIT HUP INT TERM

require_command() {
    command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

script_dir() {
    CDPATH= cd -- "$(dirname -- "$0")" && pwd
}

nearest_existing_dir() {
    path="$1"
    while [ ! -e "$path" ] && [ "$path" != "/" ]; do
        path=$(dirname "$path")
    done
    if [ -d "$path" ]; then
        printf '%s\n' "$path"
        return 0
    fi
    printf '%s\n' "$(dirname "$path")"
}

ensure_writable_target() {
    target="$1"
    label="$2"
    existing="$(nearest_existing_dir "$target")"

    if [ -w "$existing" ]; then
        return 0
    fi

    if [ "$(id -u)" -ne 0 ]; then
        fail "$label is not writable: $target (nearest existing directory: $existing). Run as root or choose a user-writable path."
    fi
}

find_binary() {
    dir="$1"
    found=""
    count=0
    for candidate in "$dir"/duplicacy-backup_*_linux_*; do
        if [ ! -f "$candidate" ]; then
            continue
        fi
        found="$candidate"
        count=$((count + 1))
    done

    if [ "$count" -eq 0 ]; then
        fail "no versioned duplicacy-backup binary found in $dir"
    fi
    if [ "$count" -gt 1 ]; then
        fail "multiple candidate binaries found in $dir; use --binary <path>"
    fi

    printf '%s\n' "$found"
}

active_name() {
    if [ -L "$1" ]; then
        resolved="$(readlink -f "$1")" || fail "cannot resolve active link: $1"
        basename "$resolved"
    fi
}

prune_old_binaries() (
    [ "$KEEP" -gt 0 ] || exit 0
    cd "$INSTALL_ROOT"
    # Only sort complete, ordinary release filenames for this architecture.
    # Neither the parent directory nor unrecognised files are parsed as names.
    set --
    for file in duplicacy-backup_?*_linux_"$ARCH"; do
        [ -f "$file" ] && [ ! -L "$file" ] || continue
        case "$file" in
            *[!a-zA-Z0-9._+-]*|"$BINARY_NAME") continue ;;
        esac
        set -- "$@" "$file"
    done
    [ "$#" -gt 0 ] || exit 0

    # The just-installed binary takes the first slot, including on filesystems
    # whose timestamps cannot distinguish two consecutive installs.
    sorted="$(ls -1t "$@")"
    count=1
    while IFS= read -r file; do
        count=$((count + 1))
        if [ "$count" -le "$KEEP" ] || [ "$file" = "$CURRENT_NAME" ] || [ "$file" = "$STABLE_NAME" ]; then
            continue
        fi
        rm -f -- "$file"
        echo "Pruned old binary: $file"
    done <<EOF
$sorted
EOF
)

while [ "$#" -gt 0 ]; do
    case "$1" in
        --binary)
            [ "$#" -ge 2 ] || fail "--binary requires a value"
            BINARY_PATH="$2"
            shift 2
            ;;
        --install-root)
            [ "$#" -ge 2 ] || fail "--install-root requires a value"
            INSTALL_ROOT="$2"
            shift 2
            ;;
        --bin-dir)
            [ "$#" -ge 2 ] || fail "--bin-dir requires a value"
            BIN_DIR="$2"
            shift 2
            ;;
        --keep)
            [ "$#" -ge 2 ] || fail "--keep requires a value"
            KEEP="$2"
            shift 2
            ;;
        --no-activate)
            ACTIVATE=0
            shift
            ;;
        --help)
            usage
            exit 0
            ;;
        *)
            fail "unknown option: $1"
            ;;
    esac
done

case "$KEEP" in
    ''|*[!0-9]*)
        fail "--keep must be a non-negative integer"
        ;;
esac

require_command id
require_command dirname
require_command grep
require_command readlink

PKG_DIR="$(script_dir)"

if [ -z "$BINARY_PATH" ]; then
    BINARY_PATH="$(find_binary "$PKG_DIR")"
fi

[ -f "$BINARY_PATH" ] || fail "binary not found: $BINARY_PATH"

ensure_writable_target "$INSTALL_ROOT" "install root"
ensure_writable_target "$BIN_DIR" "binary directory"

BINARY_NAME="$(basename "$BINARY_PATH")"
TARGET_PATH="$INSTALL_ROOT/$BINARY_NAME"
CURRENT_LINK="$INSTALL_ROOT/current"
STABLE_LINK="$BIN_DIR/duplicacy-backup"
ARCH=${BINARY_NAME##*_linux_}
case "$BINARY_NAME" in
    duplicacy-backup_?*_linux_amd64|duplicacy-backup_?*_linux_arm64|duplicacy-backup_?*_linux_armv7) ;;
    *) fail "expected a versioned Linux release binary, got $BINARY_NAME" ;;
esac

CURRENT_NAME="$BINARY_NAME"
STABLE_NAME="$BINARY_NAME"
if [ "$ACTIVATE" -eq 0 ]; then
    CURRENT_NAME="$(active_name "$CURRENT_LINK")"
    STABLE_NAME="$(active_name "$STABLE_LINK")"
    if [ "$BINARY_NAME" = "$CURRENT_NAME" ] || [ "$BINARY_NAME" = "$STABLE_NAME" ]; then
        fail "cannot stage over the active binary $BINARY_NAME with --no-activate"
    fi
fi

mkdir -p "$INSTALL_ROOT" "$BIN_DIR"
chmod 755 "$INSTALL_ROOT" "$BIN_DIR"

TEMP_TARGET_PATH="$INSTALL_ROOT/.$BINARY_NAME.$$"
cp "$BINARY_PATH" "$TEMP_TARGET_PATH"
chmod 755 "$TEMP_TARGET_PATH"
mv -f "$TEMP_TARGET_PATH" "$TARGET_PATH"
TEMP_TARGET_PATH=""

if [ "$ACTIVATE" -eq 1 ]; then
    ln -sfn "$BINARY_NAME" "$CURRENT_LINK"
    ln -sfn "$CURRENT_LINK" "$STABLE_LINK"
fi

prune_old_binaries

echo "Installed: $TARGET_PATH"
if [ "$ACTIVATE" -eq 1 ]; then
    echo "Activated: $CURRENT_LINK -> $BINARY_NAME"
    echo "Stable command path: $STABLE_LINK"
else
    echo "Installed without activation. Re-run without --no-activate to switch current."
fi
if [ "$KEEP" -gt 0 ]; then
    echo "Retention policy: keeping newest $KEEP installed binaries"
fi
echo "Runtime config default: \$HOME/.config/duplicacy-backup"
echo "Runtime secrets default: \$HOME/.config/duplicacy-backup/secrets"
echo "Runtime state/log/lock default: \$HOME/.local/state/duplicacy-backup"
echo "Runtime config and secrets are operator-owned files"
echo "Scheduled tasks should call: $STABLE_LINK"
echo "Rollback hint: ln -sfn <older-binary-name> $CURRENT_LINK"
