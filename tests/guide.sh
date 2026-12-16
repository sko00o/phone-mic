#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
swiftc -D GUIDE_TEST -parse-as-library native/PhoneMic.swift native/AccessGuide.swift tests/guide.swift -import-objc-header .cache/PhoneMicCore.h -I . .cache/PhoneMicCore.a -framework CoreAudio -framework CoreFoundation -framework Security -framework SystemConfiguration -framework CoreServices -framework AppKit -framework SwiftUI -o .cache/guide-test
.cache/guide-test
