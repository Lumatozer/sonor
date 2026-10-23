#!/bin/bash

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

(cd "$S" && zip -qr "$ABS_ROOT/cache/placeholders_sonor.zip" . -x "go.mod")