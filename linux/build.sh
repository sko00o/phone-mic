#!/bin/bash
# Build the standalone receiver. Run native/build.sh with the target's
# development headers, then scripts/package.py linux for a distributable.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p linux/.build
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
go vet ./...
go build -trimpath -ldflags="-s -w" -o linux/.build/phone-mic .
