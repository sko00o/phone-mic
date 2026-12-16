#!/bin/bash
# Offline Apple and OpenSSL verification using only the test process trust store.
set -euo pipefail
ip="${1:?Pass the local IP displayed in Phone Mic}"
port="${2:-47831}"
dir="$HOME/Library/Application Support/PhoneMic/$ip"
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
openssl x509 -inform der -in "$dir/public/PhoneMic-$ip.cer" -out "$scratch/root.pem"
openssl x509 -in "$dir/identity.pem" -out "$scratch/leaf.pem"
openssl verify -x509_strict -purpose sslserver -verify_ip "$ip" -CAfile "$scratch/root.pem" "$scratch/leaf.pem"
security verify-cert -q -L -p ssl -s "$ip" -c "$scratch/leaf.pem" -r "$scratch/root.pem"
curl --max-time 5 --noproxy '*' -fsS --cacert "$scratch/root.pem" -w 'HTTPS status=%{http_code} version=%{http_version}\n' "https://$ip:$port/" -o "$scratch/live.html"
cmp "$scratch/live.html" web/index.html
