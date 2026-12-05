#!/bin/sh
# Creates the local mTLS material between the core and the model service (PERD 36.1, AGENTS section 6: mTLS between the two services, never a shared bearer; noema#555).
# Usage: tls_local.sh [directory]   (default: secrets/tls next to this script; the folder is git-ignored, OD-P-22). SYNTHETIC throwaway material for a local or CI stack only.
#
# One local CA signs three certificates, each with its own key:
#   model.crt/.key         the model service's server certificate (DNS model, localhost; IP 127.0.0.1). Mounted into the model only.
#   core-client.crt/.key   the core's client certificate (the peer identity the model accepts). Mounted into the core only.
#   model-health.crt/.key  the model's own health-check client certificate, so the core's key never sits in the model container. Mounted into the model only.
#   ca.crt                 the CA certificate, mounted into both.
#   ops.crt/.key           the ops listener's server certificate (A775; DNS ops, localhost; IP 127.0.0.1), signed by the OPERATOR CA. Mounted into the ops service only.
#   operator-client.crt/.key  one SYNTHETIC operator's client certificate (CN op_synthetic), signed by the OPERATOR CA, for the stack-check and tests; a real operator brings their own.
#   operator-ca.crt        a SECOND, separate CA (A721): its own key and subject, signs no service certificate here. The ops listener trusts this one for operator client certificates and the
#                          service CA never, so a service certificate can never act as an operator. Its private key is deleted with the service CA's: operator certificates are issued by whoever holds an operator CA key.
# The CA's private key exists only while this script runs and is deleted before it ends: nothing can mint a further certificate afterwards. If any file of the
# service side is missing or empty, the whole service side is made again (a partial set would pair keys with certificates of different CAs); the operator side is its own unit with a 24 hour
# certificate (A831) and is made again alone. Existing complete, unexpired sets are kept. Values are never printed.
set -eu
# Git Bash on Windows rewrites an argument that starts with / (such as -subj /CN=x) into a Windows path; these two variables stop that and mean nothing elsewhere.
export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*"
here="$(cd "$(dirname "$0")" && pwd)"
dir="${1:-$here/secrets/tls}"
# An absolute path, made before anything changes directory: the work area below is entered with cd, and a relative target would then point inside it (Codex P1 on noema#568: the
# copy failed and the trap left the CA's private key behind in the work area).
mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
# A831 (the Architect, on noema#1063): the synthetic operator certificate, and with it the whole operator side, is valid for at most 24 hours (the ops listener refuses a longer one,
# NOEMA_OPS_MAX_CERT_VALIDITY_HOURS 24). So the operator side is its own unit: made again, alone, when any of its files is missing or the client certificate has less than
# TLS_OPERATOR_MIN_REMAINING_SECONDS (default 7200) left. The service side (the service CA and its certificates) is kept as before: complete sets are kept.
service_files="ca.crt model.crt model.key core-client.crt core-client.key model-health.crt model-health.key temporal.crt temporal.key"
operator_files="operator-ca.crt ops.crt ops.key operator-client.crt operator-client.key"
need_service=0
need_operator=0
for f in $service_files; do
  [ -s "$dir/$f" ] || need_service=1
done
for f in $operator_files; do
  [ -s "$dir/$f" ] || need_operator=1
done
if [ "$need_operator" -eq 0 ] && command -v openssl >/dev/null 2>&1; then
  openssl x509 -in "$dir/operator-client.crt" -noout -checkend "${TLS_OPERATOR_MIN_REMAINING_SECONDS:-7200}" >/dev/null 2>&1 || need_operator=1
  # -checkend asks how long is left, not how long the certificate lives. One still valid in 86401 seconds was issued for more than 24 hours (a set from before A831): the listener refuses it, so
  # it is made again.
  for f in operator-client.crt ops.crt; do
    if openssl x509 -in "$dir/$f" -noout -checkend 86401 >/dev/null 2>&1; then need_operator=1; fi
  done
fi
if [ "$need_service" -eq 0 ] && [ "$need_operator" -eq 0 ]; then
  exit 0
fi
command -v openssl >/dev/null || { echo "tls_local.sh: openssl is required to make the local mTLS material" >&2; exit 2; }
umask 077
# The directory can be entered but not listed by other users (the containers run as unprivileged users that are not the owner and read the files by name).
chmod 711 "$dir"
[ "$need_service" -eq 0 ] || rm -f $(for f in $service_files; do printf '%s ' "$dir/$f"; done)
[ "$need_operator" -eq 0 ] || rm -f $(for f in $operator_files; do printf '%s ' "$dir/$f"; done)
# The work area is inside the target directory and openssl is given only relative names from there, so no path is ever translated between a POSIX shell and a native openssl.
work="$dir/.work.$$"
mkdir -p "$work"
trap 'rm -rf "$work"' EXIT INT TERM
cd "$work"

# openssl prints key-generation progress on stderr; keep it out of the log and show it only if a command fails.
ssl() {
  openssl "$@" >/dev/null 2>err || { cat err >&2; exit 1; }
}

# issue NAME CN EXTENDED-KEY-USAGE SAN-or-empty [CA-PREFIX [DAYS]]  (CA-PREFIX defaults to ca: the service CA; "operator-ca" signs with the operator CA; DAYS defaults to 365)
issue() {
  name="$1"; cn="$2"; eku="$3"; san="$4"; signer="${5:-ca}"; days="${6:-365}"
  { printf 'basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=%s
' "$eku"; [ -z "$san" ] || printf 'subjectAltName=%s
' "$san"; } > "$name.ext"
  ssl req -newkey rsa:2048 -nodes -keyout "$name.key" -out "$name.csr" -subj "/CN=$cn"
  ssl x509 -req -in "$name.csr" -CA "$signer.crt" -CAkey "$signer.key" -CAcreateserial -out "$name.crt" -days "$days" -extfile "$name.ext"
}
if [ "$need_service" -eq 1 ]; then
ssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 365 -subj "/CN=noema-poc-local-ca"   -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"
issue model model serverAuth "DNS:model,DNS:localhost,IP:127.0.0.1"
issue core-client core clientAuth ""
issue model-health model-health clientAuth ""
# The Temporal frontend's server certificate (A296): the name the clients verify is "temporal"; localhost and the loopback address are there for the container's own healthcheck.
issue temporal temporal serverAuth "DNS:temporal,DNS:localhost,IP:127.0.0.1"
fi

if [ "$need_operator" -eq 1 ]; then
# The operator CA (A721): a different key and a different name from the service CA above; it signs only the two operator-side certificates below (the ops listener's own server certificate and one synthetic operator's client certificate), never a service certificate.
ssl req -x509 -newkey rsa:2048 -nodes -keyout operator-ca.key -out operator-ca.crt -days 7 -subj "/CN=noema-poc-local-operator-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"

# The operator side (A775), signed by the operator CA only. `ops` is the name an operator verifies; op_synthetic is the one synthetic operator (its common name becomes the principal, A721).
issue ops ops serverAuth "DNS:ops,DNS:localhost,IP:127.0.0.1" operator-ca 1
issue operator-client op_synthetic clientAuth "" operator-ca 1
fi

if [ "$need_service" -eq 1 ]; then
  cp ca.crt "$dir/ca.crt"
  for n in model core-client model-health temporal; do
    cp "$n.crt" "$dir/$n.crt"
    cp "$n.key" "$dir/$n.key"
  done
fi
if [ "$need_operator" -eq 1 ]; then
  cp operator-ca.crt "$dir/operator-ca.crt"
  for n in ops operator-client; do
    cp "$n.crt" "$dir/$n.crt"
    cp "$n.key" "$dir/$n.key"
  done
fi
cd "$dir"
# The containers run as unprivileged users (uid 10001 in the model image) that are not the owner of these bind-mounted files, so the keys must be readable by others, like the other
# local secret files (OD-P-22). That is the known limit of a bind mount: the folder is git-ignored, cannot be listed by other users (mode 711), and holds throwaway SYNTHETIC material
# for a local or CI stack whose CA key is deleted above. A mode of 0600 would need the containers to run as the invoking user, or a one-shot step that writes into a volume owned
# by them; neither is built here (noema#568, Security Reviewer's note c).
chmod 644 "$dir"/*.crt "$dir"/*.key
