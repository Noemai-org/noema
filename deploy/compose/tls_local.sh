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
#   temporal-client-ca.crt a THIRD CA (STM-04, DEBT-46): the bench Temporal requires a client certificate and trusts this CA for it, so no service or operator certificate opens Temporal.
#   temporal-core.crt/.key the core's client certificate for Temporal; temporal-cli.crt/.key the one the server image's own CLI shows (its namespace set-up and its health check).
#                          These three are one unit, valid for 24 hours at most. A run keeps a set with 12 hours or more left, because a new CA would shut a running core out at its next
#                          connection; otherwise it makes the whole set again, and a stack that is up must be taken down first.
# The CA's private key exists only while this script runs and is deleted before it ends: nothing can mint a further certificate afterwards. If any file of the
# service side is missing or empty, the whole service side is made again (a partial set would pair keys with certificates of different CAs) and a complete one is kept.
# The operator side is its own unit: EVERY run mints it afresh, for at most 24 hours, and a longer one is refused (A831 and the Architect's order of 5 Dec). A running
# ops listener must be restarted to trust the new operator CA. Values are never printed.
set -eu
# Git Bash on Windows rewrites an argument that starts with / (such as -subj /CN=x) into a Windows path; these two variables stop that and mean nothing elsewhere.
export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*"
here="$(cd "$(dirname "$0")" && pwd)"
dir="${1:-$here/secrets/tls}"
# An absolute path, made before anything changes directory: the work area below is entered with cd, and a relative target would then point inside it (Codex P1 on noema#568: the
# copy failed and the trap left the CA's private key behind in the work area).
mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
service_files="ca.crt model.crt model.key core-client.crt core-client.key model-health.crt model-health.key temporal.crt temporal.key"
operator_files="operator-ca.crt ops.crt ops.key operator-client.crt operator-client.key"
temporal_files="temporal-client-ca.crt temporal-core.crt temporal-core.key temporal-cli.crt temporal-cli.key"
command -v openssl >/dev/null || { echo "tls_local.sh: openssl is required to make the local mTLS material" >&2; exit 2; }
need_service=0
for f in $service_files; do
  [ -s "$dir/$f" ] || need_service=1
done
# Temporal's own services dial each other with the server's certificate, so one that cannot be a client (made before STM-04) is not a complete set.
openssl verify -purpose sslclient -CAfile "$dir/ca.crt" "$dir/temporal.crt" >/dev/null 2>&1 || need_service=1
need_temporal=0
for f in $temporal_files; do
  [ -s "$dir/$f" ] || need_temporal=1
done
for c in temporal-client-ca temporal-core temporal-cli; do
  openssl x509 -in "$dir/$c.crt" -noout -checkend 43200 >/dev/null 2>&1 || need_temporal=1
done
umask 077
# The directory can be entered but not listed by other users (the containers run as unprivileged users that are not the owner and read the files by name).
chmod 711 "$dir"
[ "$need_service" -eq 0 ] || rm -f $(for f in $service_files; do printf '%s ' "$dir/$f"; done)
[ "$need_temporal" -eq 0 ] || rm -f $(for f in $temporal_files; do printf '%s ' "$dir/$f"; done)
rm -f $(for f in $operator_files; do printf '%s ' "$dir/$f"; done)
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
# The core's one certificate: a client to the model service and, since A1244, the server of its internal evidence listener, which the model service reaches as "core" (mTLS both ways).
issue core-client core "serverAuth,clientAuth" "DNS:core,DNS:localhost,IP:127.0.0.1"
issue model-health model-health clientAuth ""
# The Temporal frontend's server certificate (A296): the name the clients verify is "temporal"; localhost and the loopback address are there for the container's own healthcheck.
# It is also the certificate the server's own services show each other (STM-04), so it is a client certificate too.
issue temporal temporal "serverAuth,clientAuth" "DNS:temporal,DNS:localhost,IP:127.0.0.1"
fi

# The operator CA (A721): a different key and a different name from the service CA above; it signs only the two operator-side certificates below (the ops listener's own server certificate and one synthetic operator's client certificate), never a service certificate.
ssl req -x509 -newkey rsa:2048 -nodes -keyout operator-ca.key -out operator-ca.crt -days 7 -subj "/CN=noema-poc-local-operator-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"

# The operator side (A775), signed by the operator CA only. `ops` is the name an operator verifies; op_synthetic is the one synthetic operator (its common name becomes the principal, A721).
issue ops ops serverAuth "DNS:ops,DNS:localhost,IP:127.0.0.1" operator-ca 1
issue operator-client op_synthetic clientAuth "" operator-ca 1
if [ "$need_temporal" -eq 1 ]; then
ssl req -x509 -newkey rsa:2048 -nodes -keyout temporal-client-ca.key -out temporal-client-ca.crt -days 1 -subj "/CN=noema-poc-local-temporal-client-ca" -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign"
issue temporal-core core-temporal clientAuth "" temporal-client-ca 1
issue temporal-cli temporal-cli clientAuth "" temporal-client-ca 1
for n in temporal-client-ca temporal-core temporal-cli; do
  if openssl x509 -in "$n.crt" -noout -checkend 86401 >/dev/null 2>&1; then echo "tls_local.sh: a Temporal client certificate longer than 24 hours was issued; refused" >&2; exit 1; fi
done
fi
# Refused, never installed: a certificate still valid 86401 seconds from now was issued for more than 24 hours.
for n in ops operator-client; do
  if openssl x509 -in "$n.crt" -noout -checkend 86401 >/dev/null 2>&1; then echo "tls_local.sh: an operator certificate longer than 24 hours was issued; refused" >&2; exit 1; fi
done

if [ "$need_service" -eq 1 ]; then
  cp ca.crt "$dir/ca.crt"
  for n in model core-client model-health temporal; do
    cp "$n.crt" "$dir/$n.crt"
    cp "$n.key" "$dir/$n.key"
  done
fi
if [ "$need_temporal" -eq 1 ]; then
  for f in $temporal_files; do cp "$f" "$dir/$f"; done
fi
cp operator-ca.crt "$dir/operator-ca.crt"
for n in ops operator-client; do
  cp "$n.crt" "$dir/$n.crt"
  cp "$n.key" "$dir/$n.key"
done
cd "$dir"
# The containers run as unprivileged users (uid 10001 in the model image) that are not the owner of these bind-mounted files, so the keys must be readable by others, like the other
# local secret files (OD-P-22). That is the known limit of a bind mount: the folder is git-ignored, cannot be listed by other users (mode 711), and holds throwaway SYNTHETIC material
# for a local or CI stack whose CA key is deleted above. A mode of 0600 would need the containers to run as the invoking user, or a one-shot step that writes into a volume owned
# by them; neither is built here (noema#568, Security Reviewer's note c).
chmod 644 "$dir"/*.crt "$dir"/*.key
