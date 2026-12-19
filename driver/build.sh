#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat driver/VERSION)
# v1.2.0 inherited upstream's build 596. Keep upgrades ordered independently
# from changes to the receiver. Bump driver/VERSION when the HAL changes.
IFS=. read -r major minor patch_version < driver/VERSION
driver_build="$((596 + 10#$major)).$minor.$patch_version"
mkdir -p .cache/PhoneMic.iconset dist
if [[ ! -f .cache/PhoneMic.icns || native/Icon.swift -nt .cache/PhoneMic.icns ]]; then
  xcrun swift native/Icon.swift .cache/PhoneMic.iconset
  iconutil -c icns .cache/PhoneMic.iconset -o .cache/PhoneMic.icns
fi
staging=$(mktemp -d /tmp/phone-mic-hal.XXXXXXXX)
trap 'rm -rf "$staging"' EXIT
driver="$staging/root/PhoneMic.driver"
contents="$driver/Contents"
mkdir -p "$contents"/{Resources,MacOS}
install -m 644 .cache/PhoneMic.icns driver/upstream/LICENSE "$contents/Resources/"
install -m 644 NOTICE.md "$contents/Resources/"
sed -e 's/${EXECUTABLE_NAME}/PhoneMic/g' -e 's/$(PRODUCT_BUNDLE_IDENTIFIER)/local.phonemic.hal/g' \
    -e 's/${PRODUCT_NAME}/PhoneMic/g' -e "s/\$(MARKETING_VERSION)/$version/g" \
    -e 's/e395c745-4eea-4d94-bb92-46224221047c/8b798549-398b-4416-ae2f-97148958919e/g' driver/upstream/BlackHole.plist > "$contents/Info.plist"
plutil -replace CFBundleVersion -string "$driver_build" "$contents/Info.plist"
patch -s -o "$staging/PhoneMic.c" driver/upstream/BlackHole.c < driver/hal.patch
clang -arch arm64 -arch x86_64 -mmacosx-version-min=14.0 -fblocks -O2 -bundle -include driver/config.h "$staging/PhoneMic.c" -framework CoreAudio -framework Accelerate -framework CoreFoundation -o "$contents/MacOS/PhoneMic"
./scripts/check-universal.sh "$contents/MacOS/PhoneMic"
strip -S -x "$contents/MacOS/PhoneMic"
chmod 755 "$staging/root" "$driver" "$contents" "$contents/MacOS" "$contents/Resources" "$contents/MacOS/PhoneMic"
codesign --force -s - --timestamp=none "$driver"
codesign --verify --strict "$driver"
/usr/bin/pkgbuild --root "$staging/root" --identifier local.phonemic.hal --version "$version" \
  --ownership recommended --install-location /Library/Audio/Plug-Ins/HAL "$staging/PhoneMic-Driver.pkg"
mv "$staging/PhoneMic-Driver.pkg" dist/
/usr/sbin/pkgutil --payload-files dist/PhoneMic-Driver.pkg
pkgutil --expand-full dist/PhoneMic-Driver.pkg "$staging/inspect"
codesign --verify --strict "$staging/inspect/Payload/PhoneMic.driver"
diff -qr "$driver" "$staging/inspect/Payload/PhoneMic.driver"
installed_plist="$staging/inspect/Payload/PhoneMic.driver/Contents/Info.plist"
[[ "$(plutil -extract CFBundleShortVersionString raw "$installed_plist")" == "$version" ]]
[[ "$(plutil -extract CFBundleVersion raw "$installed_plist")" == "$driver_build" ]]
clang tests/driver.c -o "$staging/check" -framework CoreAudio -framework CoreFoundation
"$staging/check" "$staging/inspect/Payload/PhoneMic.driver/Contents/MacOS/PhoneMic"
