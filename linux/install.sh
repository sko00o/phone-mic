#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export PATH=/usr/bin:/bin
if [[ $# != 1 || "$1" == "-h" || "$1" == "--help" ]]; then
    echo 'Usage: ./install.sh PRIVATE_IPV4'
    echo 'Run as the user who will use the input. Choose a private address assigned to this machine.'
    echo '使用需要收音的普通用户执行，选择本机已分配的局域网 IPv4。'
    echo 'List addresses / 查看地址  ip -br -4 address'
    [[ $# == 1 ]] && exit 0
    exit 2
fi
ip="$1"
if [[ "$(id -u)" == 0 ]]; then
    echo 'Run this per-user installer without sudo. 请勿使用 root 安装。' >&2
    exit 1
fi
python3 - "$ip" <<'PY'
import ipaddress, subprocess, json, sys
try: ip=ipaddress.IPv4Address(sys.argv[1])
except ValueError: sys.exit('Enter an IPv4 address. See ./install.sh --help')
nets=('10.0.0.0/8','172.16.0.0/12','192.168.0.0/16')
if not any(ip in ipaddress.ip_network(n) for n in nets):sys.exit("Private IPv4 only")
if not any(i['local']==str(ip) for entry in json.loads(subprocess.check_output(['ip','-j','-4','addr'])) for i in entry['addr_info']):sys.exit('Address not assigned')
PY
for tool in pw-metadata pw-dump ss systemctl; do
    command -v "$tool" >/dev/null || { echo "Missing $tool. See README.md" >&2; exit 1; }
done
if [[ -z "${XDG_RUNTIME_DIR:-}" || ! -d "$XDG_RUNTIME_DIR" ]] || ! systemctl --user is-active --quiet pipewire.service; then
    echo 'An active PipeWire user session is required. See README.md' >&2
    exit 1
fi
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
for program in dist/phone-mic native/phone-mic-source; do
  [[ -x "$program" ]] || { echo "Missing executable $program" >&2; exit 1; }
done
for doc in VERSION LICENSE NOTICE.md licenses/{Go-BSD,go-qrcode-MIT}.txt; do
  [[ -s "$doc" ]] || { echo "Missing notice $doc" >&2; exit 1; }
done
mkdir -p "$HOME/.local/lib" "$HOME/.local/bin" "$(dirname "$unit")"
mkdir -m 700 "$dest"
install -m 700 dist/phone-mic native/phone-mic-source "$dest/"
install -m 600 LICENSE NOTICE.md VERSION "$dest/"
mkdir -m 700 "$dest/licenses"
install -m 600 licenses/{Go-BSD,go-qrcode-MIT}.txt "$dest/licenses/"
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
