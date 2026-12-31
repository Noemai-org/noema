#!/bin/sh
# Makes the bench-only mutual-TLS material of the Mode 2 facade (A1743; BEN-39 M2; PERD 36.1, AGENTS section 6: mTLS, never a shared bearer token).
# Usage: mode2_tls_local.sh [directory]   (default: secrets/mode2-tls next to this script; the folder is git-ignored, OD-P-22). SYNTHETIC throwaway material for a bench or CI stack only.
# Production certificates are the customer's, not ours: nothing here is a production issuer, and the CA below exists for one run.
#
# One CA, made for this run, signs two certificates, each with its own key:
#   facade.crt/.key        the facade listener's server certificate (DNS mcp-facade, localhost; IP 127.0.0.1), server use only. Mounted into the facade only
#                          (NOEMA_MCP_LISTEN_TLS_CERT_FILE, NOEMA_MCP_LISTEN_TLS_KEY_FILE).
#   agent-client.crt/.key  the agent's client certificate (CN agent_synthetic), client use only. Mounted into the agent only.
#   facade-ca.crt          the CA certificate, as the facade's client CA (NOEMA_MCP_LISTEN_TLS_CLIENT_CA_FILE). Mounted into the facade only.
#   agent-ca.crt           the same CA certificate, as the agent's CA for verifying the facade. Mounted into the agent only. Two files, so each goes into one container.
# A second CA made for this run, the hop CA (A1743, A2114), signs one certificate, the facade's own client certificate for its hop to the core, and nothing else:
#   facade-hop.crt/.key    the facade's hop client certificate (CN mcp-facade), client use only. Mounted into the facade only (NOEMA_MCP_TLS_CERT_FILE, NOEMA_MCP_TLS_KEY_FILE).
#   core-hop-ca.crt        the hop CA's certificate, the CA the core's hop listener trusts (NOEMA_FACADE_HOP_TLS_CA_FILE). Mounted into the core only. The agent's certificate is
#                          not signed by it, so only the facade reaches the hop.
# The CAs' private keys exist only while this script runs and is deleted before it ends: nothing can mint a further certificate afterwards. This CA is not the service CA or the operator CA of
# tls_local.sh and signs nothing of theirs. EVERY run mints a fresh set, valid for at most 24 hours (as the operator side, A831): a longer one is refused and nothing is installed. The facade must be
# restarted to trust a new CA. Keys are written with mode 600 (the bench containers run as the invoking user, NOEMA_BENCH_UID) and are never printed or committed. Values are never printed.
set -eu
# Git Bash on Windows rewrites an argument that starts with / (such as -subj /CN=x) into a Windows path; these two variables stop that and mean nothing elsewhere.
export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*"
here="$(cd "$(dirname "$0")" && pwd)"
dir="${1:-$here/secrets/mode2-tls}"
mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
files="facade-ca.crt agent-ca.crt facade.crt facade.key agent-client.crt agent-client.key facade-hop.crt facade-hop.key core-hop-ca.crt"
command -v openssl >/dev/null || { echo "mode2_tls_local.sh: openssl is required to make the Mode 2 mTLS material" >&2; exit 2; }
umask 077
chmod 700 "$dir"
rm -f $(for f in $files; do printf '%s ' "$dir/$f"; done)
# A run killed before its trap ran leaves its work area, which holds the CA's private key: remove every one an earlier run left, before anything else is made.
rm -rf "$dir"/.work.*
# The work area is inside the target directory and openssl is given only relative names from there, so no path is ever translated between a POSIX shell and a native openssl.
work="$dir/.work.$$"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT INT TERM
cd "$work"

# openssl prints key-generation progress on stderr; keep it out of the log and show it only if a command fails.
ssl() {
  openssl "$@" >/dev/null 2>err || { cat err >&2; exit 1; }
}

# issue NAME CN EXTENDED-KEY-USAGE SAN-or-empty CA-PREFIX
issue() {
  name="$1"; cn="$2"; eku="$3"; san="$4"; ca="$5"
  { printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=%s\n' "$eku"; [ -z "$san" ] || printf 'subjectAltName=%s\n' "$san"; } > "$name.ext"
  ssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$name.key" -out "$name.csr" -subj "/CN=$cn"
  ssl x509 -req -in "$name.csr" -CA "$ca.crt" -CAkey "$ca.key" -CAcreateserial -out "$name.crt" -days 1 -extfile "$name.ext"
}
ssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout ca.key -out ca.crt -days 1 -subj "/CN=noema-poc-mode2-bench-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"
ssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout hop-ca.key -out hop-ca.crt -days 1 -subj "/CN=noema-poc-mode2-hop-bench-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"
issue facade mcp-facade serverAuth "DNS:mcp-facade,DNS:localhost,IP:127.0.0.1" ca
issue agent-client agent_synthetic clientAuth "" ca
issue facade-hop mcp-facade clientAuth "" hop-ca
# Refused, never installed: a certificate still valid 86401 seconds from now was issued for more than 24 hours.
for n in ca hop-ca facade agent-client facade-hop; do
  if openssl x509 -in "$n.crt" -noout -checkend 86401 >/dev/null 2>&1; then echo "mode2_tls_local.sh: a certificate longer than 24 hours was issued; refused" >&2; exit 1; fi
done
# Install all or nothing (the prompt of 24 Dec 2026, item 8). Every file is made ready, with its mode, in the work area, which is inside the target folder, so each install is a
# rename on one file system. Each key goes in before its certificate, so no certificate is ever without its key, and if any step fails every file installed so far is removed.
# The CA certificate is installed twice, as facade-ca.crt (the facade's client CA) and agent-ca.crt (the agent's, to verify the facade), so each file goes into one container.
cp ca.crt agent-ca.crt
mv ca.crt facade-ca.crt
mv hop-ca.crt core-hop-ca.crt
chmod 644 facade-ca.crt agent-ca.crt core-hop-ca.crt facade.crt agent-client.crt facade-hop.crt
chmod 600 facade.key agent-client.key facade-hop.key
installed=""
trap 'rc=$?; if [ "$rc" -ne 0 ]; then for f in $installed; do rm -f "$dir/$f"; done; fi; cd "$dir"; rm -rf "$work"' EXIT
trap 'exit 1' INT TERM
for f in facade.key facade.crt agent-client.key agent-client.crt facade-hop.key facade-hop.crt facade-ca.crt agent-ca.crt core-hop-ca.crt; do
  installed="$installed $f"
  mv "$f" "$dir/$f"
done
