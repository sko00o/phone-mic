#!/bin/bash
set -eu
cd "$(dirname "$0")"
headers="${1:-/usr/include}"
cc -std=gnu11 -Wall -Wextra -Werror -O2 -fPIE -pie -D_FORTIFY_SOURCE=2 -fstack-protector-strong \
    -Wl,-z,relro,-z,now -isystem "$headers/pipewire-0.3" -isystem "$headers/spa-0.2" \
    source.c -o phone-mic-source -l:libpipewire-0.3.so.0
