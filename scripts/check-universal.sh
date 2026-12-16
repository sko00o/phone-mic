#!/bin/bash
set -eu
archs=" $(lipo -archs "$1") "
echo "macOS architectures$archs"
[[ "$archs" == *" arm64 "* && "$archs" == *" x86_64 "* ]]
