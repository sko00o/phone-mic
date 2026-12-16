#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export PATH=/usr/bin:/bin
ip="${1:?Usage: ./install.sh PRIVATE_IPV4}"
test "$(id -u)" != 0
python3 - "$ip" <<'PY'
import ipaddress, subprocess, json, sys
ip=ipaddress.IPv4Address(sys.argv[1])
nets=('10.0.0.0/8','172.16.0.0/12','192.168.0.0/16')
if not any(ip in ipaddress.ip_network(n) for n in nets):sys.exit("Private IPv4 only")
if not any(i['local']==str(ip) for entry in json.loads(subprocess.check_output(['ip','-j','-4','addr'])) for i in entry['addr_info']):sys.exit('Address not assigned')
PY
systemctl --user is-active --quiet pipewire.service
test -x /usr/bin/pw-metadata
test -d "$XDG_RUNTIME_DIR"
umask 077
dest="$HOME/.local/lib/phone-mic"
unit="$HOME/.config/systemd/user/phone-mic.service"
launcher="$HOME/.local/bin/phone-mic"
if [[ -e "$dest" || -L "$dest" || -e "$unit" || -L "$unit" || -e "$launcher" || -L "$launcher" ]];then
  echo 'Existing Phone Mic installation detected, refusing to overwrite.' >&2
  exit 1
fi
if [[ -n "$(ss -H -lnt 'sport = :47831')" ]];then
  echo 'TCP port 47831 is already in use.' >&2
  exit 1
fi
if pw-dump | python3 -c 'import json,sys;sys.exit(not any(item.get("info",{}).get("props",{}).get("node.name")=="phone_mic" for item in json.load(sys.stdin)))';then
  echo 'An audio node named phone_mic already exists.' >&2
  exit 1
fi
test -x dist/phone-mic && test -x native/phone-mic-source && test -s dist/QR-LICENSE
mkdir -p "$HOME/.local/lib" "$HOME/.local/bin" "$(dirname "$unit")"
mkdir -m 700 "$dest"
install -m 700 dist/phone-mic native/phone-mic-source "$dest/"
install -m 600 dist/QR-LICENSE "$dest/"
ln -s "$dest/phone-mic" "$launcher"
sed "s/@ADDRESS@/$ip/g" phone-mic.service >"$unit"
systemctl --user daemon-reload
systemctl --user start phone-mic.service
for n in {1..24};do
   if "$launcher" status 2>/dev/null;then exit 0;fi
   sleep 0.25
done
systemctl --user status phone-mic.service --no-pager
exit 1
