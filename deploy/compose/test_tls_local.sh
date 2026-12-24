#!/bin/sh
# A721 (SR's note on A699): the operator CA is a different CA from the service-to-service mTLS CA, so a service certificate can never act as an operator. This runs tls_local.sh into a
# scratch folder and checks, on the real files, that the two CAs differ in every way that matters: the file, the subject, the public key, and that neither CA's private key is left behind.
# Needs openssl. Prints no key. SYNTHETIC throwaway material only.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM
fail() { echo "test_tls_local.sh: $1" >&2; exit 1; }
sh "$here/tls_local.sh" "$work/tls" >/dev/null || fail "tls_local.sh failed"
[ -s "$work/tls/ca.crt" ] || fail "the service CA certificate is missing"
[ -s "$work/tls/operator-ca.crt" ] || fail "the operator CA certificate is missing"
cmp -s "$work/tls/ca.crt" "$work/tls/operator-ca.crt" && fail "the operator CA is the service CA file"
subj_service="$(openssl x509 -in "$work/tls/ca.crt" -noout -subject)"
subj_operator="$(openssl x509 -in "$work/tls/operator-ca.crt" -noout -subject)"
[ "$subj_service" != "$subj_operator" ] || fail "the two CAs have the same subject"
key_service="$(openssl x509 -in "$work/tls/ca.crt" -noout -pubkey | openssl dgst -sha256)"
key_operator="$(openssl x509 -in "$work/tls/operator-ca.crt" -noout -pubkey | openssl dgst -sha256)"
[ "$key_service" != "$key_operator" ] || fail "the two CAs have the same key"
# no certificate the service CA signed verifies against the operator CA (a service certificate is never an operator)
for c in model core-client model-health temporal; do
  if openssl verify -CAfile "$work/tls/operator-ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1; then fail "the service certificate $c verifies against the operator CA"; fi
  openssl verify -CAfile "$work/tls/ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1 || fail "the service certificate $c no longer verifies against the service CA"
done
# the operator side (A775): the ops listener's server certificate and one synthetic operator's client certificate verify against the operator CA and NOT against the service CA
for c in ops operator-client; do
  [ -s "$work/tls/$c.crt" ] && [ -s "$work/tls/$c.key" ] || fail "$c is missing"
  openssl verify -CAfile "$work/tls/operator-ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1 || fail "$c does not verify against the operator CA"
  if openssl verify -CAfile "$work/tls/ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1; then fail "$c verifies against the service CA: an operator certificate would be a service certificate"; fi
done
openssl x509 -in "$work/tls/operator-client.crt" -noout -subject | grep -q "CN *= *op_synthetic" || fail "the synthetic operator's common name is not op_synthetic"
openssl x509 -in "$work/tls/operator-client.crt" -noout -text | grep -q "TLS Web Client Authentication" || fail "the synthetic operator's certificate is not a client certificate"
openssl x509 -in "$work/tls/ops.crt" -noout -text | grep -q "DNS:ops" || fail "the ops server certificate does not name ops"
# the operator CA is a CA, and neither CA's private key is kept (nothing can mint a further certificate afterwards)
openssl x509 -in "$work/tls/operator-ca.crt" -noout -text | grep -q "CA:TRUE" || fail "the operator CA certificate is not a CA"
for f in ca.key operator-ca.key; do [ ! -e "$work/tls/$f" ] || fail "$f was left behind"; done
ls -A "$work/tls" | grep -q '^\.work' && fail "the work area was left behind"
# A831 (the Architect, on noema#1063): the operator certificates are valid for at most 24 hours, and the operator side alone is made again when the client certificate is about to expire.
for c in operator-client ops; do
  openssl x509 -in "$work/tls/$c.crt" -noout -checkend 86401 >/dev/null 2>&1 && fail "$c is valid for more than 24 hours"
  openssl x509 -in "$work/tls/$c.crt" -noout -checkend 3600 >/dev/null 2>&1 || fail "$c is already about to expire"
done
# The Architect's order of 5 Dec (A831): every run mints a FRESH operator side of at most 24 hours; the service side is kept.
svc_sum() { cat "$work"/tls/ca.crt "$work"/tls/model.crt "$work"/tls/core-client.crt "$work"/tls/temporal.crt | cksum; }
svc_before="$(svc_sum)"
op_before="$(cksum < "$work/tls/operator-client.crt")"
sh "$here/tls_local.sh" "$work/tls" >/dev/null || fail "a second run failed"
[ "$op_before" != "$(cksum < "$work/tls/operator-client.crt")" ] || fail "a second run kept the operator certificate"
[ "$svc_before" = "$(svc_sum)" ] || fail "a second run changed the service side"
openssl verify -CAfile "$work/tls/operator-ca.crt" "$work/tls/operator-client.crt" "$work/tls/ops.crt" >/dev/null 2>&1 || fail "the fresh operator certificates do not verify against the fresh operator CA"
# A set from before A831 holds 365-day operator certificates: they are never kept.
for old in operator-client ops; do
  ( cd "$work" && MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*" openssl req -x509 -newkey rsa:2048 -nodes -keyout old.key -out old.crt -days 365 -subj "/CN=$old" >/dev/null 2>&1 ) || fail "could not make a long-lived certificate"
  cp "$work/old.crt" "$work/tls/$old.crt"; cp "$work/old.key" "$work/tls/$old.key"
  sh "$here/tls_local.sh" "$work/tls" >/dev/null || fail "tls_local.sh failed on an old set"
  openssl x509 -in "$work/tls/$old.crt" -noout -checkend 86401 >/dev/null 2>&1 && fail "a 365-day $old certificate was kept"
done
# STM-04 (DEBT-46): the bench Temporal requires a client certificate. A CA of its own signs the two clients (the core and the server image's own CLI), so no service or operator certificate
# opens Temporal; the certificates live for at most 24 hours; and the server's certificate is also a client certificate, because the server's own services dial each other with it.
t="$work/tls"
fresh() { for c in temporal-client-ca temporal-core temporal-cli; do openssl x509 -in "$t/$c.crt" -noout -checkend 43200 >/dev/null 2>&1 || return 1; done; }
[ -s "$t/temporal-client-ca.crt" ] || fail "the Temporal client CA is missing"
for c in temporal-core temporal-cli; do
  [ -s "$t/$c.crt" ] && [ -s "$t/$c.key" ] || fail "$c is missing"
  openssl verify -purpose sslclient -CAfile "$t/temporal-client-ca.crt" "$t/$c.crt" >/dev/null 2>&1 || fail "$c is not a client certificate of the Temporal client CA"
  if openssl verify -purpose sslserver -CAfile "$t/temporal-client-ca.crt" "$t/$c.crt" >/dev/null 2>&1; then fail "$c can act as a server"; fi
  for other in ca operator-ca; do if openssl verify -CAfile "$t/$other.crt" "$t/$c.crt" >/dev/null 2>&1; then fail "$c verifies against $other"; fi; done
done
for c in model core-client model-health temporal ops operator-client; do
  if openssl verify -CAfile "$t/temporal-client-ca.crt" "$t/$c.crt" >/dev/null 2>&1; then fail "$c would open Temporal"; fi
done
for c in temporal-client-ca temporal-core temporal-cli; do
  if openssl x509 -in "$t/$c.crt" -noout -checkend 86401 >/dev/null 2>&1; then fail "$c is valid for more than 24 hours"; fi
done
fresh || fail "the Temporal client side has less than 12 hours left"
[ ! -e "$t/temporal-client-ca.key" ] || fail "the Temporal client CA's private key was left behind"
openssl verify -purpose sslclient -CAfile "$t/ca.crt" "$t/temporal.crt" >/dev/null 2>&1 || fail "the Temporal server's certificate cannot be used between its own services"
# A running stack keeps its set (a new CA would shut the core out at its next connection); a set with less than 12 hours left, or with a file missing, is made again as a whole.
client_sum() { cat "$t/temporal-client-ca.crt" "$t/temporal-core.crt" "$t/temporal-cli.crt" | cksum; }
before="$(client_sum)"
sh "$here/tls_local.sh" "$t" >/dev/null || fail "a run on a fresh Temporal set failed"
[ "$before" = "$(client_sum)" ] || fail "a run replaced a fresh Temporal client side"
rm "$t/temporal-cli.key"
sh "$here/tls_local.sh" "$t" >/dev/null || fail "a run on an incomplete Temporal set failed"
[ -s "$t/temporal-cli.key" ] && [ "$before" != "$(client_sum)" ] || fail "an incomplete Temporal client side was not made again as a whole"
# An openssl that says "less than 12 hours left" for every certificate stands in for a set that is half a day old.
mkdir -p "$work/late"
printf '#!/bin/sh\ncase " $* " in *" -checkend 43200 "*) exit 1;; esac\nexec "%s" "$@"\n' "$(command -v openssl)" > "$work/late/openssl"
chmod +x "$work/late/openssl"
before="$(client_sum)"
PATH="$work/late:$PATH" sh "$here/tls_local.sh" "$t" >/dev/null || fail "a run on an old Temporal set failed"
[ "$before" != "$(client_sum)" ] || fail "a Temporal client side with less than 12 hours left was kept"
fresh || fail "the new Temporal client side is not fresh"
# A service set from before STM-04 holds a Temporal certificate that is a server's only: it is made again.
( cd "$work" && printf 'extendedKeyUsage=serverAuth\n' > only.ext && openssl x509 -in "$t/temporal.crt" -signkey "$t/temporal.key" -days 1 -clrext -extfile only.ext -out only.crt >/dev/null 2>&1 ) || fail "could not make a server-only certificate"
cp "$work/only.crt" "$t/temporal.crt"
sh "$here/tls_local.sh" "$t" >/dev/null || fail "a run on an old service set failed"
openssl verify -purpose sslclient -CAfile "$t/ca.crt" "$t/temporal.crt" >/dev/null 2>&1 || fail "a server-only Temporal certificate was kept"
# A longer lifetime is refused: an issuer that ignores the day count must not leave a long-lived operator certificate behind.
mkdir -p "$work/bin"
real="$(command -v openssl)"
printf '#!/bin/sh\nfor a in "$@"; do shift; [ "$prev" = -days ] && a=30; prev="$a"; set -- "$@" "$a"; done\nexec "%s" "$@"\n' "$real" > "$work/bin/openssl"
chmod +x "$work/bin/openssl"
if PATH="$work/bin:$PATH" sh "$here/tls_local.sh" "$work/long" >/dev/null 2>&1; then fail "an operator certificate longer than 24 hours was accepted"; fi
[ ! -e "$work/long/operator-client.crt" ] || fail "a refused operator certificate was left behind"
[ ! -e "$work/long/operator-client.key" ] || fail "a refused operator key was left behind"
for f in operator-ca.key ca.key; do [ ! -e "$work/tls/$f" ] || fail "$f was left behind"; done
echo "test_tls_local.sh: ok"
