#!/bin/bash

set -e

if [ -f "go.mod" ]; then
    S="placeholders"
    ROOT="."
elif [ -f "../go.mod" ]; then
    S="../placeholders"
    ROOT=".."
else
    echo "must be run in sonor directory or sonor/scripts" && exit 1
fi

mkdir -p "$ROOT/cache"

ABS_ROOT=$(cd "$ROOT" && pwd)
OUT="$ABS_ROOT/cache/placeholders_sonor.zip"

rm -f "$OUT"

(cd "$S" && zip -qr "$OUT" . -x "go.mod" "./go.mod")

if zipinfo -1 "$OUT" | grep -qx "go.mod"; then
    echo "FAIL: go.mod still in archive" && exit 1
fi
