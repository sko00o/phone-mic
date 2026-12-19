# Phone Mic

[简体中文](README.zh-CN.md) · [Website](https://sko00o.github.io/phone-mic/?lang=en) · [Download](https://github.com/sko00o/phone-mic/releases/latest) · [Watch the demo](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4) · [Build and test](docs/build.md)

[![Build, test and release](https://github.com/sko00o/phone-mic/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sko00o/phone-mic/actions/workflows/ci.yml) [![License GPL v3](https://img.shields.io/badge/license-GPL--3.0--only-27785f)](LICENSE)

Turn your phone into a **wireless microphone for macOS, Windows, and Linux**.
Open Phone Mic on your computer, scan the QR code and use Safari or Chrome
on your phone. Audio travels directly over your local network. No mobile app
or account required.

[![The macOS receiver and phone browser streaming a synthetic signal. The QR code and PIN are examples.](docs/media/preview.png)](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4)

Desktop previews · [Windows](docs/media/windows.png) · [Linux](docs/media/linux.png) · [macOS and phone](docs/media/preview.png)

## Install a receiver

| Download | What you need | Input to select in your app |
| --- | --- | --- |
| [Linux x86-64](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Linux-x86_64.tar.gz) | Ubuntu 24.04, PipeWire and WirePlumber | **Phone Mic** |
| [Windows x64](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Windows-x86_64.zip) | Windows 10 or 11 and [VB-CABLE](https://vb-audio.com/Cable/) | **CABLE Output** |
| [macOS universal](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-macOS-universal.zip) | macOS 14 or later on Apple silicon or Intel | **Phone Mic** |

Check your download against [SHA256SUMS](https://github.com/sko00o/phone-mic/releases/latest/download/SHA256SUMS).
The Mac app and driver are locally signed without Apple notarization. The
Windows receiver has no Authenticode signature.

- **[Linux](linux/README.md)** — Extract the archive and enter `PhoneMic-Linux`.
  Run `./install.sh PRIVATE_IPV4` as the user who will use the input, replacing
  `PRIVATE_IPV4` with the computer's LAN address. Run `./desktop/install.sh`
  for a GTK panel or `~/.local/bin/phone-mic pair` on a headless server.
- **[Windows](windows/README.txt)** — Install the standard VB-CABLE from the
  vendor, restart Windows, extract the zip and open `PhoneMic.exe`. Phone Mic
  writes to CABLE Input. Your call or dictation app reads **CABLE Output**.
  After installing the driver, check that Windows still uses your speakers
  or headphones for both regular playback and communications.
- **[macOS](docs/Mac.txt)** — Move Phone Mic to Applications, open it and choose
  **Install driver**. Approve the system installer as an administrator. The zip
  already includes `PhoneMic-Driver.pkg`. If needed, save your work and restart.

## Get updates

From v1.5, the receiver checks GitHub for stable releases at launch and every
24 hours. Click **Update to …** when you’re ready. End any stream first,
even if muted. The updater verifies the signed manifest and the download,
keeps your certificates, settings and installed audio drivers, then removes
the previous app files on success. If startup fails, it tries to restore the
previous version. Scan the new QR code after restart.

On a Linux server use `~/.local/bin/phone-mic check-update` and
`~/.local/bin/phone-mic update`. For offline networks, start the receiver with
`PHONE_MIC_NO_UPDATE_CHECK=1` to disable background checks. The updater uses GitHub Releases and can fall back to the public GitHub API. No audio, LAN address or pairing data
is included in the request. [First upgrade and recovery](docs/updates.md)

## Make your first call

1. Connect the phone and computer to the same trusted IPv4 subnet. Open the
   receiver. Scan the QR code or enter the displayed HTTPS address and PIN.
2. **Verify the certificate.** If your phone needs a local root, open
   **Certificates** on the computer. Check the address and SHA-256 fingerprints.
   Transfer only the public `.cer` to your own phone. Never share `identity.pem`.
   Installing a root changes the phone's trust settings. Stop if you cannot
   verify the certificate, and remove that trust when you finish using it.
3. Tap **Start streaming** and allow the phone microphone. Keep the page in
   the foreground. In your meeting, recording or dictation app, allow
   microphone access and choose the input in the table. Use headphones or speakers for playback.
4. Tap the microphone to mute or resume. **Stop streaming** ends all streams.
   Reset the PIN on the receiver if a pairing link or QR code was exposed.

### Send to more computers

To send audio to another computer, verify its HTTPS certificate on your
phone. Before streaming, open **Add another computer** and enter that
receiver's private IPv4 address or HTTPS URL and its own eight-digit PIN.
The default port is TCP 47831.

The current limit is three computers, including the primary. Disconnecting
a secondary receiver leaves the others running. Losing the primary ends
the session.

### If the meter moves but your app is silent

- **Meter only** means the receiver can see the phone signal but the virtual
  device is unavailable. Check the driver or PipeWire, then restart streaming.
- Check the microphone permission of the app that records. For a website,
  check both the browser's OS permission and the site's permission. On macOS
  the **Connect an app** guide walks you through this.
- If the app only uses the system default, set its input in your OS sound
  settings. On Linux the app must have access to the same PipeWire user session.

## Data path and privacy

The browser captures once and sends separate HTTPS streams directly to the
receivers. Each carries 48 kHz mono, 16-bit PCM in 40 ms packets, about
0.77 Mbit/s of audio per computer. Each receiver accepts one phone at a time.
Audio buffers are bounded and stay in memory. The phone page has no third-party
scripts. Other apps that read the input have their own privacy policies.

Keep QR codes, PINs and links private. Do not expose the receiver through
public port forwarding. See [Security](SECURITY.md) to report a problem privately.

## Development and licensing

[Build and test](docs/build.md) · [Contribute](CONTRIBUTING.md) · [Corresponding source](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Source.tar.gz)

Phone Mic is licensed under [GPL-3.0-only](LICENSE). The Mac HAL driver is
built from the included [BlackHole v0.7.2 source](driver/upstream) with local
changes. Third-party components retain their own [licenses and credits](NOTICE.md).
VB-CABLE is distributed separately.
