#!/bin/sh
# Makes the bench-only mutual-TLS material of the Mode 2 facade (A1743; BEN-39 M2; PERD 36.1, AGENTS section 6: mTLS, never a shared bearer token).
# Usage: mode2_tls_local.sh [directory]   (default: secrets/mode2-tls next to this script; the folder is git-ignored, OD-P-22). SYNTHETIC throwaway material for a bench or CI stack only.
# Production certificates are the customer's, not ours: nothing here is a production issuer, and the CA below exists for one run.
#
# One CA, made for this run, signs two certificates, each with its own key:
#   facade.crt/.key        the facade listener's server certificate (DNS mcp-facade, localhost; IP 127.0.0.1), server use only. Mounted into the facade only
#                          (NOEMA_MCP_LISTEN_TLS_CERT_FILE, NOEMA_MCP_LISTEN_TLS_KEY_FILE).
#   agent-client.crt/.key  the agent's client certificate (CN agent_synthetic), client use only. Mounted into the agent only.
#   facade-ca.crt          the CA certificate: the facade's client CA (NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE) and the agent's CA for verifying the facade.
# The CA's private key exists only while this script runs and is deleted before it ends: nothing can mint a further certificate afterwards. This CA is not the service CA or the operator CA of
# tls_local.sh and signs nothing of theirs. EVERY run mints a fresh set, valid for at most 24 hours (as the operator side, A831): a longer one is refused and nothing is installed. The facade must be
# restarted to trust a new CA. Keys are written with mode 600 (the bench containers run as the invoking user, NOEMA_BENCH_UID) and are never printed or committed. Values are never printed.
set -eu
# Git Bash on Windows rewrites an argument that starts with / (such as -subj /CN=x) into a Windows path; these two variables stop that and mean nothing elsewhere.
export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*"
here="$(cd "$(dirname "$0")" && pwd)"
dir="${1:-$here/secrets/mode2-tls}"
mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
files="facade-ca.crt facade.crt facade.key agent-client.crt agent-client.key"
command -v openssl >/dev/null || { echo "mode2_tls_local.sh: openssl is required to make the Mode 2 mTLS material" >&2; exit 2; }
umask 077
chmod 700 "$dir"
rm -f $(for f in $files; do printf '%s ' "$dir/$f"; done)
# The work area is inside the target directory and openssl is given only relative names from there, so no path is ever translated between a POSIX shell and a native openssl.
work="$dir/.work.$$"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT INT TERM
cd "$work"

# openssl prints key-generation progress on stderr; keep it out of the log and show it only if a command fails.
ssl() {
  openssl "$@" >/dev/null 2>err || { cat err >&2; exit 1; }
}

# issue NAME CN EXTENDED-KEY-USAGE SAN-or-empty
issue() {
  name="$1"; cn="$2"; eku="$3"; san="$4"
  { printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=%s\n' "$eku"; [ -z "$san" ] || printf 'subjectAltName=%s\n' "$san"; } > "$name.ext"
  ssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$name.key" -out "$name.csr" -subj "/CN=$cn"
  ssl x509 -req -in "$name.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -out "$name.crt" -days 1 -extfile "$name.ext"
}
ssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout ca.key -out ca.crt -days 1 -subj "/CN=noema-poc-mode2-bench-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"
issue facade mcp-facade serverAuth "DNS:mcp-facade,DNS:localhost,IP:127.0.0.1"
issue agent-client agent_synthetic clientAuth ""
# Refused, never installed: a certificate still valid 86401 seconds from now was issued for more than 24 hours.
for n in ca facade agent-client; do
  if openssl x509 -in "$n.crt" -noout -checkend 86401 >/dev/null 2>&1; then echo "mode2_tls_local.sh: a certificate longer than 24 hours was issued; refused" >&2; exit 1; fi
done
cp ca.crt "$dir/facade-ca.crt"
for n in facade agent-client; do
  cp "$n.crt" "$dir/$n.crt"
  cp "$n.key" "$dir/$n.key"
done
chmod 644 "$dir/facade-ca.crt" "$dir/facade.crt" "$dir/agent-client.crt"
chmod 600 "$dir/facade.key" "$dir/agent-client.key"
