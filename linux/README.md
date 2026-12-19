# Phone Mic for Linux

[中文使用说明](使用说明.md)

The receiver creates a native PipeWire source called **Phone Mic** in the
current user's session. A GTK 3 panel is optional. The x86-64 release targets
Ubuntu 24.04 with a systemd user session, PipeWire, WirePlumber, pipewire-bin,
Python 3 and iproute2. PulseAudio clients need pipewire-pulse. The panel
also needs python3-gi, gir1.2-gtk-3.0 and desktop-file-utils.

## Install from a release

Extract the archive, enter `PhoneMic-Linux` and run as the user who will use
the input. Find an assigned private LAN address with `ip -br -4 address`.
Replace `PRIVATE_IPV4` below with that address. Keep it stable.

```sh
./install.sh PRIVATE_IPV4
~/.local/bin/phone-mic pair
```

The installer starts a per-user service on TCP 47831. It checks for an
existing installation, port and audio node before writing files. It leaves
the firewall and system packages alone. To add the app launcher, run
`./desktop/install.sh`. To start the service with the user manager, run
`systemctl --user enable phone-mic.service`. The panel can close while the
receiver continues to run.

## Pair and check audio

1. Display the QR in the panel or with `~/.local/bin/phone-mic pair`. Keep
   that terminal private. Scan on a phone on the same subnet, or open the
   HTTPS address and enter the eight-digit PIN.
2. Verify the address and certificate fingerprints. If needed, transfer only
   the public .cer over a trusted channel. Never share identity.pem. Trusting
   a CA changes phone settings. Remove the matching trust after use.
3. Tap **Start streaming**, allow the mic, and keep the browser visible. In
   each recording app select **Phone Mic**. The panel indicates when an app
   is reading the source. With no reader, incoming frames are discarded.
4. Tap the mic to mute or resume, or stop on the phone. Run
   `~/.local/bin/phone-mic rotate` to invalidate existing pairing links.

For a headless receiver, you can also run these commands on a trusted client.
Replace `HOST` with your SSH host. Store the page privately and delete it
after use. A restart or PIN change invalidates the embedded link.

```sh
umask 077
ssh HOST '~/.local/bin/phone-mic page' > pairing.html
ssh HOST '~/.local/bin/phone-mic certificate' > PhoneMic-Root.cer
```

Inspect the input with `wpctl status -n`. With FFmpeg and pipewire-pulse,
this optional four-second check reports the level and discards all samples.
Use a test tone or speech you are comfortable sharing with local audio apps.

```sh
ffmpeg -hide_banner -f pulse -i phone_mic -t 4 -af volumedetect -f null -
```

Another user, a container, a hardware-only ALSA client or a remote desktop
may have a separate audio session. Closing the panel keeps the service alive.
Stop it with `systemctl --user stop phone-mic.service`.

## Remove

Quit the panel. Run `systemctl --user disable --now phone-mic.service`. Remove
the installed directory `~/.local/lib/phone-mic`, symlink `~/.local/bin/phone-mic`,
unit `~/.config/systemd/user/phone-mic.service` and optional launcher
`~/.local/share/applications/local.phonemic.LinuxPanel.desktop`. Run
`systemctl --user daemon-reload`. Remove the certificate trust on the phone
before clearing `~/.local/state/phone-mic` and exported pairing pages.

## Updates

The service checks GitHub at startup and every 24 hours. End streaming and
click **Update to …** or use the installed commands as the same user.

    ~/.local/bin/phone-mic version
    ~/.local/bin/phone-mic check-update
    ~/.local/bin/phone-mic update

Phone Mic verifies the signed manifest and package and preserves the service,
its startup settings and certificates. It removes old binaries after success
and tries to roll back on service startup failure. Scan again after restart.
Set `PHONE_MIC_NO_UPDATE_CHECK=1` in the service environment to disable
background checks.
