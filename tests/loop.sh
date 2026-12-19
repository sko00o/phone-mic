#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d "$PWD/.cache/loop.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
pkgutil --expand-full dist/PhoneMic-Driver.pkg "$tmp/pkg"
export TEST_DRIVER_BINARY="$tmp/pkg/Payload/PhoneMic.driver/Contents/MacOS/PhoneMic"
codesign --verify --strict "$tmp/pkg/Payload/PhoneMic.driver"
mkdir "$tmp/test"
cp *.go VERSION go.mod go.sum audio.h "$tmp/test/"
cp -R web internal "$tmp/test/"
cp tests/loop.c "$tmp/test/audio_darwin.c"
sed -i '' 's|#include "../audio_darwin.c"|#include "actual_audio.inc"|' "$tmp/test/audio_darwin.c"
cp audio_darwin.c "$tmp/test/actual_audio.inc"
sed -i '' '/func TestBrowserEndpoint/,$s/f := \&fakeSink{}/f := audioSink{}/' "$tmp/test/receiver_test.go"
export TEST_PHONE_FILE="$tmp/server.json"
(cd "$tmp/test"; go test -count=1 -run TestBrowserEndpoint .) &
pid=$!
node tests/mobile.cjs || { touch "$TEST_PHONE_FILE.done";wait "$pid";exit 1; }
wait "$pid"
