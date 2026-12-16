#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
dest="$HOME/.local/lib/phone-mic"
entry="$HOME/.local/share/applications/local.phonemic.LinuxPanel.desktop"
test -x "$dest/phone-mic"
test ! -L "$entry"
if [[ -f "$entry" ]] && ! grep -q 'phone-mic/panel.py' "$entry";then exit 2;fi
mkdir -p "$(dirname "$entry")"
install -m 700 panel.py "$dest/"
install -m 600 phone-mic.png "$dest/"
python3 - "$entry" <<'PY'
from pathlib import Path
import sys
Path(sys.argv[1]).write_text(Path('phone-mic.desktop').read_text().replace('@HOME@',str(Path.home())))
PY
chmod 600 "$entry"
desktop-file-validate "$entry"
