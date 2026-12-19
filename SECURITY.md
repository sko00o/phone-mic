# Reporting a security issue

Use the repository's [private vulnerability report form](https://github.com/sko00o/phone-mic/security/advisories/new).
Please do not put vulnerability details in a public issue. If the form is
temporarily unavailable, open a minimal issue asking for a private channel
without sharing the findings.

Include the release, OS, browser, affected component, impact and reproduction
steps using test devices you control. **Never attach a live QR code, PIN,
pairing link, identity.pem, private certificate key, recording or unredacted
network log.** A synthetic tone is enough for audio tests.

## Intended environment

Use the latest release on a trusted private IPv4 subnet. Devices on that
network can reach the listener. The PIN or QR authenticates a sender, not
the people with permission to record on the receiving computer. Other apps
with access to the selected microphone may also hear the stream.

- Compare the displayed address and certificate fingerprints before trusting
  a local certificate. Installing a root changes the phone's trust settings.
  Transfer only the public .cer file. Remove that trust when no longer needed.
- Treat links, screenshots, clipboard contents and browser history as private.
  If a PIN or QR is exposed, disconnect and rotate on each affected receiver.
- Stop reception outside trusted networks. Do not expose the service through
  public port forwarding, tunnels or a reverse proxy.
- Phone Mic keeps audio buffers in memory. The app you select for calls,
  recording or transcription has its own privacy and retention policies.

Security fixes target the latest stable release. See [Releases](https://github.com/sko00o/phone-mic/releases)
for matching source, binary downloads and file checksums.

## Desktop updates

The receiver checks a fixed HTTPS URL on GitHub Releases. On a network
failure, it may request the same assets from api.github.com. Only numeric
asset IDs from the pinned repository are used to construct API download URLs. GitHub sees normal
request metadata. The request contains no pairing secrets or audio. Starting
with 1.5.0, a public key embedded in the app verifies an Ed25519 signature over
the release version, repository and the size and SHA-256 of each desktop
archive. The app accepts only newer, stable versions. Installation requires
local user action and runs as that user. This signature does not provide
Apple notarization or Windows Authenticode. Verify the initial download
independently. See [update and recovery instructions](docs/updates.md).
