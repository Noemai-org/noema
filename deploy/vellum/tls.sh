#!/bin/sh
# SYNTHETIC throwaway HTTPS material for the vellum profile (ENV-22): one self-signed certificate in a PKCS12 keystore. Usage: tls.sh [dir] (default deploy/vellum/secrets/tls, git-ignored). Values are never printed.
set -eu
dir="${1:-$(cd "$(dirname "$0")" && pwd)/secrets/tls}"
mkdir -p "$dir"
[ -s "$dir/vellum.p12" ] && exit 0
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=vellum-fineract" -addext "subjectAltName=DNS:vellum-fineract,DNS:localhost,IP:127.0.0.1" -keyout "$dir/k.pem" -out "$dir/vellum.crt" 2>/dev/null
openssl pkcs12 -export -inkey "$dir/k.pem" -in "$dir/vellum.crt" -out "$dir/vellum.p12" -passout pass:vellum-local-synthetic
rm -f "$dir/k.pem"
