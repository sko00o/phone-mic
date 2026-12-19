#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
version=$(cat VERSION)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
./driver/build.sh
export MACOSX_DEPLOYMENT_TARGET=14.0
export CGO_CFLAGS="-O2 -mmacosx-version-min=14.0"
go test -count=1 ./...
clang -O2 tests/ring.c -o .cache/ring-test -framework CoreAudio -framework CoreFoundation
.cache/ring-test
app="dist/Phone Mic.app"
contents="$app/Contents"
mkdir -p "$contents"/{Resources,MacOS}
cp native/Info.plist "$contents/"
plutil -replace CFBundleVersion -string "$version" "$contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$version" "$contents/Info.plist"
cp .cache/PhoneMic.icns dist/PhoneMic-Driver.pkg 使用说明.txt docs/Mac.txt LICENSE NOTICE.md "$contents/Resources/"
mkdir -p "$contents/Resources/"{licenses,en.lproj,zh-Hans.lproj}
cp native/en.lproj/InfoPlist.strings "$contents/Resources/en.lproj/"
cp native/zh-Hans.lproj/InfoPlist.strings "$contents/Resources/zh-Hans.lproj/"
cp licenses/{Go-BSD,x-sys-BSD}.txt "$contents/Resources/licenses/"
for arch in arm64 x86_64; do
  goarch=amd64
  if [[ "$arch" == arm64 ]];then goarch=arm64;fi
  folder=".cache/$arch"
  mkdir -p "$folder"
  CGO_ENABLED=1 GOARCH="$goarch" CC="clang -arch $arch" CGO_CFLAGS="-O2 -mmacosx-version-min=14.0" \
    go build -trimpath -ldflags="-s -w" -buildmode=c-archive -o "$folder/PhoneMicCore.a" .
  swiftc -O -target "$arch-apple-macos14.0" -parse-as-library native/PhoneMic.swift native/AccessGuide.swift \
    -import-objc-header "$folder/PhoneMicCore.h" -I . "$folder/PhoneMicCore.a" \
    -framework CoreAudio -framework CoreFoundation -framework Security -framework SystemConfiguration \
    -framework CoreServices -framework AppKit -framework SwiftUI -o "$folder/PhoneMic"
  strip -S -x "$folder/PhoneMic"
done
cp ".cache/$(uname -m)"/PhoneMicCore.{a,h} .cache/
lipo -create .cache/{arm64,x86_64}/PhoneMic -output "$contents/MacOS/PhoneMic"
./scripts/check-universal.sh "$contents/MacOS/PhoneMic"
codesign --force --timestamp=none --sign - "$app"
codesign --verify --deep --strict --verbose=1 "$app"
