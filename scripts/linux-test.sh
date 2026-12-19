#!/bin/bash
# Separate HOME, D-Bus, PipeWire and PulseAudio sockets. No installed service
# or physical sound device is used. Test image: Ubuntu 24.04, WirePlumber 0.4.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# == 0 ]];then
    ./linux/install.sh --help | grep PRIVATE_IPV4 >/dev/null
    if ./linux/install.sh 203.0.113.14 2>/dev/null; then
        echo "Installer unexpectedly accepted a public address" >&2
        exit 1
    fi
    work=$(mktemp -d /tmp/phone-mic-test.XXXXXXXX)
    trap 'rm -rf "$work"' EXIT
    export HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_STATE_HOME="$work/state"
    export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share" XDG_CACHE_HOME="$HOME/.cache"
    export PIPEWIRE_RUNTIME_DIR="$work/run" PULSE_SERVER="unix:$work/run/pulse/native"
    unset PIPEWIRE_REMOTE PIPEWIRE_CONFIG_DIR PIPEWIRE_CONFIG_NAME DBUS_SESSION_BUS_ADDRESS
    dest="$HOME/.local/lib/phone-mic"
    mkdir -p -m 700 "$dest" "$XDG_RUNTIME_DIR" "$XDG_STATE_HOME"
    export PHONE_MIC_NO_UPDATE_CHECK=1
    cp VERSION linux/desktop/{panel.py,phone-mic.png} linux/.build/phone-mic linux/native/phone-mic-source .cache/receiver.test "$dest/"
    test "$("$dest/phone-mic" version)" = "$(cat VERSION)"
    "$dest/phone-mic" update-json "$(cat VERSION)" | python3 -c 'import sys,json; assert json.load(sys.stdin)["Error"] == "invalid"'
    ./linux/desktop/install.sh
    dbus-run-session -- ./scripts/linux-test.sh --isolated
    exit 0
fi
[[ "$1" == --isolated && "$HOME" == /tmp/phone-mic-test.????????/home && "$XDG_RUNTIME_DIR" == "$(dirname "$HOME")/run" ]]
config="$XDG_CONFIG_HOME/wireplumber"
mkdir -p "$config"/{main.lua.d,bluetooth.lua.d}
sed -E '/^(alsa|v4l2|libcamera)_monitor.enable\(\)/d' /usr/share/wireplumber/main.lua.d/90-enable-all.lua > "$config/main.lua.d/90-enable-all.lua"
echo '-- No Bluetooth devices during test' >"$config/bluetooth.lua.d/90-enable-all.lua"
export PATH=/usr/bin:/bin PYTHONDONTWRITEBYTECODE=1
cleanup() {
    for pid in $(jobs -pr);do kill "$pid" 2>/dev/null || :;done
    wait || :
}
trap cleanup EXIT
pipewire >"$HOME/pipewire.log" 2>&1 &
for _ in {1..80};do [[ -S "$XDG_RUNTIME_DIR/pipewire-0" ]] && break; sleep .05;done
wireplumber >"$HOME/wireplumber.log" 2>&1 &
pipewire-pulse >"$HOME/pulse.log" 2>&1 &
for _ in {1..80};do [[ -S "$XDG_RUNTIME_DIR/pulse/native" ]] && break; sleep .05;done
[[ -S "$XDG_RUNTIME_DIR/pulse/native" ]] || { tail -20 "$HOME"/*.log; exit 1; }
cd linux
python3 tests/source_test.py
export PHONE_MIC_ISOLATED="$XDG_RUNTIME_DIR"
"$HOME/.local/lib/phone-mic/receiver.test" -test.v -test.run '^TestIsolatedPipeWire$' -test.timeout=40s
