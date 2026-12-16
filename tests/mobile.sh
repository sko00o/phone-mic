#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
export TEST_PHONE_FILE="$PWD/.cache/endpoint-$$.json"
go test -count=1 -run TestBrowserEndpoint . &
pid=$!
trap 'touch "$TEST_PHONE_FILE.done"' EXIT
node tests/mobile.cjs
wait "$pid"
trap - EXIT
