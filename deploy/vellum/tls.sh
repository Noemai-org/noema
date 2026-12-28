#!/bin/sh
# SYNTHETIC throwaway HTTPS material for the vellum profile (ENV-22, ENV-21): a bench CA signs the one server certificate, its key is removed at once, and the server key is kept only inside a PKCS12 keystore.
# ca.crt is what the hostility proxy trusts for Fineract (file-mounted). Usage: tls.sh [dir] (default deploy/vellum/secrets/tls, git-ignored). Values are never printed.
set -eu
dir="${1:-$(cd "$(dirname "$0")" && pwd)/secrets/tls}"
mkdir -p "$dir"
[ -s "$dir/vellum.p12" ] && [ -s "$dir/ca.crt" ] && exit 0
trap 'rm -f "$dir/ca.key" "$dir/ca.srl" "$dir/k.pem" "$dir/s.csr" "$dir/ext"' EXIT
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=SYNTHETIC vellum bench CA" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign" -keyout "$dir/ca.key" -out "$dir/ca.crt" 2>/dev/null
openssl req -newkey rsa:2048 -nodes -subj "/CN=vellum-fineract" -keyout "$dir/k.pem" -out "$dir/s.csr" 2>/dev/null
printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:vellum-fineract,DNS:localhost,IP:127.0.0.1\n' > "$dir/ext"
openssl x509 -req -in "$dir/s.csr" -CA "$dir/ca.crt" -CAkey "$dir/ca.key" -CAcreateserial -days 30 -extfile "$dir/ext" -out "$dir/vellum.crt" 2>/dev/null
openssl pkcs12 -export -inkey "$dir/k.pem" -in "$dir/vellum.crt" -certfile "$dir/ca.crt" -out "$dir/vellum.p12" -passout pass:vellum-local-synthetic
