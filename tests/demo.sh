#!/bin/bash
# Optional documentation recording. Run ./build.sh first.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p docs/media
swiftc -D GUIDE_TEST -parse-as-library native/PhoneMic.swift native/AccessGuide.swift tests/preview.swift \
  -import-objc-header .cache/PhoneMicCore.h -I . .cache/PhoneMicCore.a \
  -framework CoreAudio -framework CoreFoundation -framework Security -framework SystemConfiguration \
  -framework CoreServices -framework AppKit -framework SwiftUI -o .cache/preview-test
.cache/preview-test -AppleLanguages "(en)"
work=$(mktemp -d "$PWD/.cache/demo.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export TEST_PHONE_FILE="$work/endpoint.json"
go test -count=1 -run '^TestBrowserEndpoint$' . &
pid=$!
node tests/demo.cjs || { touch "$TEST_PHONE_FILE.done"; wait "$pid"; exit 1; }
wait "$pid"
ffmpeg -loglevel error -y -ss "$(cat "$work/start")" -i "$work/movie.webm" \
  -t "$(cat "$work/duration")" -an -c:v libx264 -crf 18 -pix_fmt yuv420p \
  -movflags +faststart "$work/demo.mp4"
mv "$work/demo.mp4" docs/media/demo.mp4
mv "$work/preview.png" docs/media/preview.png
