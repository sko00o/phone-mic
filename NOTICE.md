# Phone Mic licensing and credits

Copyright © 2026 sko00o and Phone Mic contributors.

The original Phone Mic code, documentation and project artwork are offered
under the **GNU General Public License, version 3 only** (SPDX identifier
GPL-3.0-only). This grant includes the original Phone Mic material in v1.2.0.
You may use, modify and redistribute this work under the terms of the [license](LICENSE).
The program is distributed without any warranty, including the implied
warranties of merchantability or fitness for a particular purpose.

Download the corresponding source from the same release as the binary at
<https://github.com/sko00o/phone-mic/releases>. Each PhoneMic-Source.tar.gz
includes the build scripts and driver changes. The third-party components
below retain their own copyright notices and licensing terms.

## Components used by the builds

| Component | Where it is used | License |
| --- | --- | --- |
| [BlackHole v0.7.2](https://github.com/ExistentialAudio/BlackHole/tree/561d934c77a1fa64987e01ccabe890fed30e181f) by Existential Audio Inc. | Source for the macOS HAL driver | [Upstream GPL v3 notice](driver/upstream/LICENSE) |
| [Go](https://go.dev/) runtime and standard library | All receivers | [BSD 3-Clause](licenses/Go-BSD.txt) |
| [go-qrcode](https://github.com/skip2/go-qrcode/tree/da1b6568686e) by Tom Harwood | Windows and Linux QR generation | [MIT](licenses/go-qrcode-MIT.txt) |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | macOS and Windows system calls | [BSD 3-Clause](licenses/x-sys-BSD.txt) |

Phone Mic builds its own macOS driver from source. The upstream C and plist
files are preserved in driver/upstream. The changes in driver/config.h,
driver/hal.patch and driver/build.sh split the visible microphone and hidden
playback device, configure 48 kHz stereo, adjust property handling and supply
independent identifiers and artwork. No official BlackHole binary, installer
or branding is redistributed. This is an independent project.

Linux uses system-provided PipeWire, WirePlumber and optional GTK libraries.
Windows users install [VB-CABLE](https://vb-audio.com/Cable/) separately under
the vendor's terms. Its driver and installer are not included. Product names
identify compatible software and belong to their respective owners.
