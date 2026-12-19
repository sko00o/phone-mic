# Build, test and release

[中文开发说明](development.md) · [CI workflow](../.github/workflows/ci.yml)

Run commands from the repository root. Use the Go version in go.mod and Python 3.11 or later for release verification. The
receiver, pairing, certificates and phone client are shared. Platform code
is selected through Go file suffixes. A driver installation is unnecessary
for the automated build and test suite.

## Shared checks

```sh
go mod download
go mod verify
go vet ./...
go test -race -count=1 -v ./...
python3 scripts/test_release.py
```

These cover TLS identities, private network boundaries, origin and IP binding,
limited pairing attempts, sequence handling, muting, expiry and bounded audio
queues. Windows race tests need a compatible MinGW-w64 C compiler.

## macOS and the browser

Use Xcode Command Line Tools, Go and Node.js. These commands build the driver
and app for Apple silicon and Intel. The macOS CI job executes the tests on an Intel runner.

```sh
npm ci --prefix tests --ignore-scripts
tests/node_modules/.bin/playwright install chromium webkit
./build.sh
./tests/guide.sh
node tests/site.cjs
./tests/mobile.sh
TEST_MULTI=1 go test -race -count=1 -v -run '^TestBrowserOutputs$' -timeout 120s .
./tests/loop.sh
./release.sh
```

The QR test decodes the complete sample URL at two scales. Browser tests use
temporary profiles, loopback certificates and synthetic media. The multi-output
test runs three independent receivers, checks mute and resume across all three,
revokes one and verifies the others still receive audio. The loopback harness
opens the driver from the extracted package in a test process.

To regenerate both screenshots without changing the video, run `./tests/demo.sh --poster-only` after building.
To regenerate both screenshots and the silent demo on macOS, install FFmpeg with
H.264 encoding support and run `./tests/demo.sh` after building. This optional
step records the browser with a synthetic input and renders SwiftUI panels
with inert fixture data. Check the result for layout and privacy before
committing updated media.

## Linux

Use Ubuntu 24.04 x86-64. The [workflow](../.github/workflows/ci.yml) lists
the PipeWire SDK, GTK 3, WirePlumber 0.4, FFmpeg, D-Bus and Xvfb dependencies.
Build and run the harness as an unprivileged user.

```sh
mkdir -p .cache
./linux/build.sh
./linux/native/build.sh
go test -c -o .cache/receiver.test .
./scripts/linux-test.sh
python3 scripts/package.py linux
```

The script creates a temporary home and isolated audio session, tests the
native source and GTK panel, and captures a 500 Hz tone through pipewire-pulse.
It checks the tail for silence after muting. See [Linux setup](../linux/README.md)
to install the packaged binaries.

## Windows

Use Windows x64 with PowerShell, Go and Python 3.

```powershell
go test -count=1 -v ./...
./windows/build.ps1
```

Tests create a hidden Win32 window to check pairing, scaling, mute,
connection and driver states in both languages. CI uses simulated audio
queues and does not install a driver.

On a PC with standard VB-CABLE, close other apps using the cable first.
This opt-in check sends two tones through a temporary local HTTPS receiver
and reads them back from CABLE Output. It verifies the muted gap in memory
and does not save any audio. The tones will be audible to other apps
listening to this input.

```powershell
$env:PHONE_MIC_VB_CABLE_TEST = '1'
try {
    go test -count=1 -v -run '^TestWindowsCableLoopback$' .
} finally {
    Remove-Item Env:PHONE_MIC_VB_CABLE_TEST
}
```

## Releases

Pushes to main, pull requests targeting main and manual runs execute the OS
matrix. Only a tag push can publish. Update VERSION, the Mac Info.plist and
[release notes](release.md), including versioned links. Merge into main and
verify all three platforms pass. Tag that commit with a stable version.

```sh
git tag "v$(cat VERSION)"
git push origin "v$(cat VERSION)"
```

The publishing job checks the tag against VERSION and the history of main.
It validates packages from the same run, including licenses and the embedded
driver, archives the exact commit, calculates digests, then creates a GitHub
release. Only this tag job requests write access to repository contents.
Keep published tags fixed. Temporary job artifacts expire after one day.

Before recommending a device combination, also verify a real phone's
certificate trust, browser permission, OS driver loading, the recording app's
input level and mute behavior. Automated audio fixtures cover a different
part of the path.

## Update signing and website

The build checks extraction of each real distribution. The publish job builds
`cmd/sign-update` first. Only the signing step receives the environment secret
`PHONE_MIC_UPDATE_SEED`, a standard Base64 Ed25519 seed (32 bytes before
encoding). The `phone-mic-releases` environment is restricted to version
tags. The signer checks against `internal/update/release.pub`, signs the
exact JSON payload and verifies it before release. The manifest and its
digest ship alongside the packages. Missing or mismatched keys stop publication.

Keep signing material out of the working tree and logs. A planned key
rotation requires a transition release signed with the previous key and
built to trust the next key. Update the signer and verifier accordingly
before changing the secret. If the old key is lost or compromised, suspend
automatic release and distribute a verified, manual upgrade with a new
trust anchor. Forks need their own release URLs, key pair and job guard.

Bump `driver/VERSION` only for an actual Mac driver change. In-app updates
never elevate privileges or install system drivers. The static website lives
in `docs/` on main. Run `node tests/site.cjs` after the browser setup above
to test both languages, the demo and each download.
