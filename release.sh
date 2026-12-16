#!/bin/bash
# Only package the verified Mac application. The universal driver and its
# license are embedded. CI attaches a matching complete source archive.
set -euo pipefail
cd "$(dirname "$0")"
app='dist/Phone Mic.app'
codesign --verify --deep --strict "$app"
[[ "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "$(cat VERSION)" ]]
cmp 使用说明.txt "$app/Contents/Resources/使用说明.txt"
cmp dist/PhoneMic-Driver.pkg "$app/Contents/Resources/PhoneMic-Driver.pkg"
stage=$(mktemp -d "$PWD/.cache/package.XXXXXX")
trap 'rm -rf "$stage"' EXIT
name=PhoneMic-macOS-universal.zip
ditto -c -k --norsrc --keepParent "$app" "$stage/$name"
unzip -tq "$stage/$name"
ditto -x -k "$stage/$name" "$stage/check"
codesign --verify --deep --strict "$stage/check/Phone Mic.app"
diff -qr "$app" "$stage/check/Phone Mic.app"
./scripts/check-universal.sh "$stage/check/Phone Mic.app/Contents/MacOS/PhoneMic"
mv "$stage/$name" dist/
