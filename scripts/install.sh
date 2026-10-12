#!/usr/bin/env bash

set -Eeuo pipefail

APP_NAME="sonor"
PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
CALLER_DIR="$(pwd -P)"
HOME_DIR="${HOME:-}"

die() {
    printf 'Error: %s\n' "$*" >&2
    exit 1
}

[[ -n "$HOME_DIR" ]] || die "HOME is not set."
command -v go >/dev/null 2>&1 || die "Go is not installed or is not available in PATH."
command -v zip >/dev/null 2>&1 || die "zip utility is required to build this project but was not found in PATH."

SYSTEM_NAME="$(uname -s 2>/dev/null || printf '%s' "${OS:-unknown}")"
IS_WINDOWS=0

case "$SYSTEM_NAME" in
    Darwin)
        BINARY_NAME="$APP_NAME"
        BINARY_NAMES=("$APP_NAME")
        COMMON_DIRS=(
            "$HOME_DIR/.local/bin"
            "$HOME_DIR/bin"
            "$HOME_DIR/go/bin"
            "/opt/homebrew/bin"
            "/usr/local/bin"
        )
        ;;
    Linux)
        BINARY_NAME="$APP_NAME"
        BINARY_NAMES=("$APP_NAME")
        COMMON_DIRS=(
            "$HOME_DIR/.local/bin"
            "$HOME_DIR/bin"
            "$HOME_DIR/go/bin"
            "/usr/local/bin"
        )
        ;;
    MINGW*|MSYS*|CYGWIN*|Windows_NT)
        BINARY_NAME="${APP_NAME}.exe"
        BINARY_NAMES=(
            "${APP_NAME}.exe"
            "$APP_NAME"
        )
        COMMON_DIRS=(
            "$HOME_DIR/.local/bin"
            "$HOME_DIR/bin"
            "$HOME_DIR/go/bin"
        )
        IS_WINDOWS=1
        ;;
    *)
        die "Unsupported operating system: $SYSTEM_NAME"
        ;;
esac

normalize_path() {
    local value="$1"
    local converted=""

    if (( IS_WINDOWS )) && command -v cygpath >/dev/null 2>&1; then
        converted="$(cygpath -u "$value" 2>/dev/null || true)"
        if [[ -n "$converted" ]]; then
            value="$converted"
        fi
    fi

    while [[ "$value" != "/" && "$value" == */ ]]; do
        value="${value%/}"
    done

    if (( IS_WINDOWS )); then
        value="$(printf '%s' "$value" | tr '[:upper:]' '[:lower:]')"
    fi

    printf '%s\n' "$value"
}

path_entry_to_directory() {
    local value="$1"
    local converted=""
    local canonical=""

    if [[ -z "$value" ]]; then
        value="$CALLER_DIR"
    fi

    if (( IS_WINDOWS )) && command -v cygpath >/dev/null 2>&1; then
        converted="$(cygpath -u "$value" 2>/dev/null || true)"
        if [[ -n "$converted" ]]; then
            value="$converted"
        fi
    fi

    if [[ "$value" != /* && "$value" != [A-Za-z]:/* ]]; then
        value="$CALLER_DIR/$value"
    fi

    if [[ -d "$value" ]]; then
        if canonical="$(cd "$value" 2>/dev/null && pwd -P)"; then
            printf '%s\n' "$canonical"
            return 0
        fi
    fi

    printf '%s\n' "$value"
}

same_path() {
    [[ "$(normalize_path "$1")" == "$(normalize_path "$2")" ]]
}

PATH_SEPARATOR=":"
if (( IS_WINDOWS )) && [[ "${PATH:-}" == *";"* ]]; then
    PATH_SEPARATOR=";"
fi

PATH_ENTRIES=()
IFS="$PATH_SEPARATOR" read -r -a PATH_ENTRIES <<< "${PATH:-}"

known_directory_is_in_path() {
    local path_entry="$1"
    local known_directory="$2"

    same_path "$(path_entry_to_directory "$path_entry")" "$(path_entry_to_directory "$known_directory")"
}

directory_is_writable() {
    local directory="$1"

    if [[ ! -d "$directory" ]]; then
        mkdir -p "$directory" 2>/dev/null || return 1
    fi

    [[ -d "$directory" && -w "$directory" ]]
}

INSTALL_DIR=""
for known_directory in "${COMMON_DIRS[@]}"; do
    for path_entry in ${PATH_ENTRIES[@]+"${PATH_ENTRIES[@]}"}; do
        if known_directory_is_in_path "$path_entry" "$known_directory" && directory_is_writable "$known_directory"; then
            INSTALL_DIR="$(path_entry_to_directory "$known_directory")"
            break 2
        fi
    done
done

if [[ -z "$INSTALL_DIR" ]]; then
    printf 'Error: no writable known binary directory was found in the current PATH.\n' >&2
    printf '\nKnown directories for this operating system:\n' >&2
    for known_directory in "${COMMON_DIRS[@]}"; do
        printf '    %s\n' "$known_directory" >&2
    done
    printf '\nNo sudo was used.\n' >&2
    exit 1
fi

TARGET_BINARY="$INSTALL_DIR/$BINARY_NAME"

if [[ -d "$TARGET_BINARY" ]]; then
    die "The target path is a directory: $TARGET_BINARY"
fi

TMP_DIR=""
TMP_BINARY=""

cleanup() {
    if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
        rm -rf "$TMP_DIR" || true
    fi
}

trap cleanup EXIT

TMP_DIR="$(mktemp -d "${INSTALL_DIR}/.${APP_NAME}-build.XXXXXX" 2>/dev/null)" || die "Could not create a temporary build directory."
TMP_BINARY="$TMP_DIR/$BINARY_NAME"

is_sonor_binary() {
    local binary_path="$1"
    [[ -f "$binary_path" ]] || return 1
    if (( IS_WINDOWS )); then
        return 0
    fi
    [[ -x "$binary_path" ]]
}

OLD_BINARIES=()

collect_old_binaries() {
    local path_entry=""
    local directory=""
    local binary_name=""
    local binary_path=""
    local old_binary=""
    local duplicate=0

    OLD_BINARIES=()

    for path_entry in ${PATH_ENTRIES[@]+"${PATH_ENTRIES[@]}"}; do
        directory="$(path_entry_to_directory "$path_entry")"
        [[ -d "$directory" ]] || continue

        for binary_name in "${BINARY_NAMES[@]}"; do
            binary_path="$directory/$binary_name"

            if same_path "$binary_path" "$TARGET_BINARY"; then
                continue
            fi

            if [[ -n "$TMP_BINARY" ]] && same_path "$binary_path" "$TMP_BINARY"; then
                continue
            fi

            if is_sonor_binary "$binary_path"; then
                duplicate=0
                for old_binary in ${OLD_BINARIES[@]+"${OLD_BINARIES[@]}"}; do
                    if same_path "$old_binary" "$binary_path"; then
                        duplicate=1
                        break
                    fi
                done

                if (( ! duplicate )); then
                    OLD_BINARIES+=("$binary_path")
                fi
            fi
        done
    done
}

verify_old_binaries_removable() {
    local old_binary=""
    local old_directory=""

    for old_binary in ${OLD_BINARIES[@]+"${OLD_BINARIES[@]}"}; do
        old_directory="${old_binary%/*}"
        if [[ ! -w "$old_directory" ]]; then
            die "Cannot remove old binary without elevated permissions: $old_binary"
        fi
    done
}

if [[ ! -f "$PROJECT_DIR/go.mod" ]]; then
    printf 'go.mod not found in %s. Checking parent directory...\n' "$PROJECT_DIR"
    PROJECT_DIR="$(cd "$PROJECT_DIR/.." && pwd -P)"

    if [[ ! -f "$PROJECT_DIR/go.mod" ]]; then
        die "Could not find go.mod in either the script directory or its parent directory."
    fi
fi

if [[ -d "$PROJECT_DIR/placeholders" ]]; then
    PLACEHOLDERS_DIR="$PROJECT_DIR/placeholders"
elif [[ -d "$PROJECT_DIR/../placeholders" ]]; then
    PLACEHOLDERS_DIR="$(cd "$PROJECT_DIR/../placeholders" && pwd -P)"
else
    die "Placeholders folder could not be found anywhere relative to $PROJECT_DIR"
fi

CACHE_DIR="$PROJECT_DIR/cache"
ARCHIVE_PATH="$CACHE_DIR/placeholders_sonor.zip"

mkdir -p "$CACHE_DIR" || die "Could not create cache directory: $CACHE_DIR"
rm -f "$ARCHIVE_PATH" || die "Could not remove stale archive: $ARCHIVE_PATH"

( cd "$PLACEHOLDERS_DIR" && zip -qr "$ARCHIVE_PATH" . ) || die "Failed to create compressed build cache archive."

printf 'Building %s from %s...\n' "$BINARY_NAME" "$PROJECT_DIR"

( cd "$PROJECT_DIR" && go build -o "$TMP_BINARY" . ) || die "go build failed."

[[ -f "$TMP_BINARY" ]] || die "Go did not produce $TMP_BINARY."

chmod 755 "$TMP_BINARY" 2>/dev/null || true

collect_old_binaries
verify_old_binaries_removable

if ! mv -f "$TMP_BINARY" "$TARGET_BINARY"; then
    if (( IS_WINDOWS )); then
        die "Could not install $TARGET_BINARY. Stop $APP_NAME if it is currently running and try again."
    fi
    die "Could not install $TARGET_BINARY."
fi

chmod 755 "$TARGET_BINARY" 2>/dev/null || true

if (( ${#OLD_BINARIES[@]} > 0 )); then
    printf 'Removing older %s binaries from PATH...\n' "$APP_NAME"

    for old_binary in "${OLD_BINARIES[@]}"; do
        printf '    %s\n' "$old_binary"
        rm -f "$old_binary" || die "Could not remove old binary: $old_binary"
    done
fi

collect_old_binaries

if (( ${#OLD_BINARIES[@]} > 0 )); then
    die "Some older $APP_NAME binaries could not be removed."
fi

hash -r 2>/dev/null || true

printf 'Installed %s at %s\n' "$APP_NAME" "$TARGET_BINARY"
printf '%s is now available through PATH.\n' "$APP_NAME"
printf 'If your shell cached an older location, run `hash -r` in bash or `rehash` in zsh.\n'