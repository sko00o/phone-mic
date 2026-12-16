#!/bin/bash
# Run under a separate D-Bus and Xvfb session.
set -euo pipefail
gtk-launch local.phonemic.LinuxPanel
for i in {1..45};do
    if gdbus call --session --dest local.phonemic.LinuxPanel --object-path /local/phonemic/LinuxPanel --method org.freedesktop.DBus.Peer.Ping >/dev/null 2>&1 && xwininfo -root -tree | grep 'Phone Mic' | head -1 | grep -q 'Phone Mic';then
        echo 'PASS: Linux desktop launcher opened Phone Mic in isolated desktop'
        exit 0
    fi
    sleep .1
done
exit 1
