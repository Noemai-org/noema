#!/bin/sh
# A1743 (the Architect's order of 23 Dec 2026; BEN-39 M2, SR's condition 1 on noema#1595): the Mode 2 facade listener is mutual TLS, so something must issue the facade's server certificate and the
# agent's client certificate. This runs mode2_tls_local.sh into a scratch folder and checks, on the real files: one bench-only CA signs both; the facade's certificate is a server certificate that
# names the facade; the agent's is a client certificate; neither verifies as the other; the CA key is never kept; the lifetime is at most 24 hours; the keys are not world-readable; and every run
# mints a fresh set. A certificate from another run's CA never verifies. Needs openssl. Prints no key. SYNTHETIC throwaway material only; production certificates are the customer's.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM
fail() { echo "test_mode2_tls_local.sh: $1" >&2; exit 1; }
[ -f "$here/mode2_tls_local.sh" ] || fail "mode2_tls_local.sh does not exist"
sh "$here/mode2_tls_local.sh" "$work/tls" >/dev/null || fail "mode2_tls_local.sh failed"
for f in facade-ca.crt agent-ca.crt facade.crt facade.key agent-client.crt agent-client.key facade-hop.crt facade-hop.key core-hop-ca.crt; do [ -s "$work/tls/$f" ] || fail "$f is missing"; done
# the CA is installed twice, as two files with the same content, so that each file is mounted into one container only: facade-ca.crt into the facade (its client CA),
# agent-ca.crt into the agent (to verify the facade); neither container is given the other's file (the prompt of 24 Dec 2026, item 8; A2056)
cmp -s "$work/tls/facade-ca.crt" "$work/tls/agent-ca.crt" || fail "agent-ca.crt is not the CA's certificate"
# the CA is a CA, and only the CA's certificate is kept: its private key is deleted before the script ends, so nothing can mint a further certificate
openssl x509 -in "$work/tls/facade-ca.crt" -noout -text | grep -q "CA:TRUE" || fail "facade-ca.crt is not a CA"
for f in facade-ca.key ca.key; do [ ! -e "$work/tls/$f" ] || fail "$f was left behind"; done
ls -A "$work/tls" | grep -q '^\.work' && fail "the work area was left behind"
# both certificates verify against that CA
for c in facade agent-client; do
  openssl verify -CAfile "$work/tls/facade-ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1 || fail "$c does not verify against the CA"
done
# the facade's certificate is a server certificate that names the facade, and it is not a client certificate; the agent's is a client certificate, and not a server certificate
openssl x509 -in "$work/tls/facade.crt" -noout -text | grep -q "TLS Web Server Authentication" || fail "the facade certificate is not a server certificate"
openssl x509 -in "$work/tls/facade.crt" -noout -text | grep -q "TLS Web Client Authentication" && fail "the facade certificate is also a client certificate"
openssl x509 -in "$work/tls/facade.crt" -noout -text | grep -q "DNS:mcp-facade" || fail "the facade certificate does not name mcp-facade"
openssl x509 -in "$work/tls/agent-client.crt" -noout -text | grep -q "TLS Web Client Authentication" || fail "the agent certificate is not a client certificate"
openssl x509 -in "$work/tls/agent-client.crt" -noout -text | grep -q "TLS Web Server Authentication" && fail "the agent certificate is also a server certificate"
openssl x509 -in "$work/tls/facade.crt" -noout -text | grep -q "CA:TRUE" && fail "the facade certificate is a CA"
openssl x509 -in "$work/tls/agent-client.crt" -noout -text | grep -q "CA:TRUE" && fail "the agent certificate is a CA"
# the purposes are enforced by a verifier, not only written: a client certificate is refused as a server certificate and the other way round
openssl verify -purpose sslserver -CAfile "$work/tls/facade-ca.crt" "$work/tls/agent-client.crt" >/dev/null 2>&1 && fail "the agent certificate verifies as a server certificate"
openssl verify -purpose sslclient -CAfile "$work/tls/facade-ca.crt" "$work/tls/facade.crt" >/dev/null 2>&1 && fail "the facade certificate verifies as a client certificate"
# the CA is not any other CA of this stack: a run of tls_local.sh makes the service and operator CAs, and nothing signed by the Mode 2 CA verifies against them
sh "$here/tls_local.sh" "$work/svc" >/dev/null || fail "tls_local.sh failed"
for ca in ca operator-ca; do
  cmp -s "$work/tls/facade-ca.crt" "$work/svc/$ca.crt" && fail "the Mode 2 CA is the $ca file"
  for c in facade agent-client; do
    openssl verify -CAfile "$work/svc/$ca.crt" "$work/tls/$c.crt" >/dev/null 2>&1 && fail "$c verifies against the $ca of tls_local.sh"
  done
done
# at most 24 hours, and not about to expire
for c in facade agent-client; do
  openssl x509 -in "$work/tls/$c.crt" -noout -checkend 86401 >/dev/null 2>&1 && fail "$c is valid for more than 24 hours"
  openssl x509 -in "$work/tls/$c.crt" -noout -checkend 3600 >/dev/null 2>&1 || fail "$c is already about to expire"
done
openssl x509 -in "$work/tls/facade-ca.crt" -noout -checkend 86401 >/dev/null 2>&1 && fail "the CA is valid for more than 24 hours"
# keys are for their owner only
for k in facade agent-client; do
  mode="$(stat -c %a "$work/tls/$k.key" 2>/dev/null || stat -f %Lp "$work/tls/$k.key")"
  [ "$mode" = "600" ] || fail "$k.key has mode $mode, not 600"
done
# the key matches its certificate
for c in facade agent-client; do
  a="$(openssl x509 -in "$work/tls/$c.crt" -noout -pubkey | openssl dgst -sha256)"
  b="$(openssl pkey -in "$work/tls/$c.key" -pubout | openssl dgst -sha256)"
  [ "$a" = "$b" ] || fail "$c.key is not the key of $c.crt"
done
# the hop (A1743, A2114): the facade's own client certificate for its hop to the core, signed by a second CA made for this run, the hop CA, which signs nothing else. The core
# trusts the hop CA only (core-hop-ca.crt, mounted into the core only), so only the facade reaches the hop: the agent's certificate, though a client certificate, does not
hopca="$work/tls/core-hop-ca.crt"
openssl x509 -in "$hopca" -noout -text | grep -q "CA:TRUE" || fail "core-hop-ca.crt is not a CA"
cmp -s "$hopca" "$work/tls/facade-ca.crt" && fail "the hop CA is the listener CA"
openssl verify -purpose sslclient -CAfile "$hopca" "$work/tls/facade-hop.crt" >/dev/null 2>&1 || fail "facade-hop.crt does not verify as a client certificate against the hop CA"
for c in agent-client facade; do
  openssl verify -CAfile "$hopca" "$work/tls/$c.crt" >/dev/null 2>&1 && fail "$c verifies against the hop CA: it could reach the core's hop"
done
openssl verify -CAfile "$work/tls/facade-ca.crt" "$work/tls/facade-hop.crt" >/dev/null 2>&1 && fail "facade-hop.crt verifies against the listener CA"
openssl x509 -in "$work/tls/facade-hop.crt" -noout -text | grep -q "TLS Web Server Authentication" && fail "the hop certificate is also a server certificate"
openssl x509 -in "$work/tls/facade-hop.crt" -noout -text | grep -q "CA:TRUE" && fail "the hop certificate is a CA"
openssl x509 -in "$work/tls/facade-hop.crt" -noout -checkend 86401 >/dev/null 2>&1 && fail "facade-hop is valid for more than 24 hours"
openssl x509 -in "$hopca" -noout -checkend 86401 >/dev/null 2>&1 && fail "the hop CA is valid for more than 24 hours"
mode="$(stat -c %a "$work/tls/facade-hop.key" 2>/dev/null || stat -f %Lp "$work/tls/facade-hop.key")"
[ "$mode" = "600" ] || fail "facade-hop.key has mode $mode, not 600"
a="$(openssl x509 -in "$work/tls/facade-hop.crt" -noout -pubkey | openssl dgst -sha256)"; b="$(openssl pkey -in "$work/tls/facade-hop.key" -pubout | openssl dgst -sha256)"
[ "$a" = "$b" ] || fail "facade-hop.key is not the key of facade-hop.crt"
for f in core-hop-ca.key hop-ca.key; do [ ! -e "$work/tls/$f" ] || fail "$f was left behind"; done
# a second run makes a fresh CA and fresh certificates, and the first run's certificates do not verify against the second's CA
cp "$work/tls/agent-client.crt" "$work/first-agent.crt"
sh "$here/mode2_tls_local.sh" "$work/tls" >/dev/null || fail "a second run failed"
cmp -s "$work/first-agent.crt" "$work/tls/agent-client.crt" && fail "a second run kept the agent certificate"
openssl verify -CAfile "$work/tls/facade-ca.crt" "$work/first-agent.crt" >/dev/null 2>&1 && fail "an earlier run's agent certificate verifies against the new CA"
openssl verify -CAfile "$work/tls/facade-ca.crt" "$work/tls/facade.crt" "$work/tls/agent-client.crt" >/dev/null 2>&1 || fail "the fresh certificates do not verify against the fresh CA"
# a longer lifetime is refused: an issuer that ignores the day count must not leave a long-lived certificate behind
mkdir -p "$work/bin"
real="$(command -v openssl)"
printf '#!/bin/sh\nfor a in "$@"; do shift; [ "$prev" = -days ] && a=30; prev="$a"; set -- "$@" "$a"; done\nexec "%s" "$@"\n' "$real" > "$work/bin/openssl"
chmod +x "$work/bin/openssl"
if PATH="$work/bin:$PATH" sh "$here/mode2_tls_local.sh" "$work/long" >/dev/null 2>&1; then fail "a certificate longer than 24 hours was accepted"; fi
for f in facade.crt facade.key agent-client.crt agent-client.key facade-hop.crt facade-hop.key facade-ca.crt core-hop-ca.crt; do [ ! -e "$work/long/$f" ] || fail "a refused set left $f behind"; done
# a long hop certificate alone is refused too: an issuer that lengthens only the hop CA's or the facade's hop certificate must not leave them behind
printf '#!/bin/sh\nhop=0; for a in "$@"; do case "$a" in *hop*) hop=1;; esac; done\nfor a in "$@"; do shift; [ "$prev" = -days ] && [ "$hop" = 1 ] && a=30; prev="$a"; set -- "$@" "$a"; done\nexec "%s" "$@"\n' "$real" > "$work/bin/openssl"
if PATH="$work/bin:$PATH" sh "$here/mode2_tls_local.sh" "$work/longhop" >/dev/null 2>&1; then fail "a hop certificate longer than 24 hours was accepted"; fi
for f in facade-hop.crt facade-hop.key core-hop-ca.crt facade.crt facade.key; do [ ! -e "$work/longhop/$f" ] || fail "a refused hop set left $f behind"; done
printf '#!/bin/sh\nfor a in "$@"; do shift; [ "$prev" = -days ] && a=30; prev="$a"; set -- "$@" "$a"; done\nexec "%s" "$@"\n' "$real" > "$work/bin/openssl"
# a refused run into a folder that holds an earlier set leaves none of that set behind (an old certificate is never kept as if it were new)
if PATH="$work/bin:$PATH" sh "$here/mode2_tls_local.sh" "$work/tls" >/dev/null 2>&1; then fail "a certificate longer than 24 hours was accepted into an existing folder"; fi
for f in facade.crt facade.key agent-client.crt agent-client.key facade-hop.crt facade-hop.key facade-ca.crt core-hop-ca.crt; do [ ! -e "$work/tls/$f" ] || fail "a refused run kept the earlier $f"; done
# a failed install leaves no certificate without its key, and no part of a set: an install that fails at any file, keys and certificates alike, leaves the folder empty
mkdir -p "$work/failbin"
for tool in cp mv; do
  realtool="$(command -v $tool)"
  printf '#!/bin/sh\nfor last; do :; done\ncase "$last" in "$FAIL_INSTALL") exit 1;; esac\nexec "%s" "$@"\n' "$realtool" > "$work/failbin/$tool"
  chmod +x "$work/failbin/$tool"
done
for f in facade.key facade.crt agent-client.key agent-client.crt facade-hop.key facade-hop.crt facade-ca.crt agent-ca.crt core-hop-ca.crt; do
  out="$work/failed-$f"
  if FAIL_INSTALL="$out/$f" PATH="$work/failbin:$PATH" sh "$here/mode2_tls_local.sh" "$out" >/dev/null 2>&1; then fail "an install that failed at $f reported success"; fi
  for c in facade agent-client facade-hop; do
    [ -e "$out/$c.crt" ] && [ ! -e "$out/$c.key" ] && fail "an install that failed at $f left $c.crt without its key"
  done
  left="$(ls -A "$out" 2>/dev/null)"
  [ -z "$left" ] || fail "an install that failed at $f left: $(echo $left)"
done
# a crash during the install (the script killed, so no trap runs) still leaves no certificate without its key: each key goes in before its certificate
for tool in cp mv; do
  realtool="$(command -v $tool)"
  printf '#!/bin/sh\nfor last; do :; done\ncase "$last" in "$CRASH_INSTALL") kill -9 $PPID; exit 1;; esac\nexec "%s" "$@"\n' "$realtool" > "$work/failbin/$tool"
done
for f in facade.key facade.crt agent-client.key agent-client.crt facade-hop.key facade-hop.crt facade-ca.crt agent-ca.crt core-hop-ca.crt; do
  out="$work/crashed-$f"
  CRASH_INSTALL="$out/$f" PATH="$work/failbin:$PATH" sh "$here/mode2_tls_local.sh" "$out" >/dev/null 2>&1 || true
  for c in facade agent-client facade-hop; do
    [ -e "$out/$c.crt" ] && [ ! -e "$out/$c.key" ] && fail "a crash at $f left $c.crt without its key"
  done
done
# a crashed run leaves its work area, which holds the CA's private key; the next run into that folder removes it before anything else, so the key does not outlive the next run
ls -A "$work/crashed-facade.crt" | grep -q '^\.work' || fail "the crash case left no work area: it does not test the clean-up"
sh "$here/mode2_tls_local.sh" "$work/crashed-facade.crt" >/dev/null || fail "a run after a crash failed"
ls -A "$work/crashed-facade.crt" | grep -q '^\.work' && fail "a run after a crash kept the crashed run's work area (and its CA key)"
# nothing of this is committed: the default folder is git-ignored
git -C "$here" check-ignore -q "$here/secrets/mode2-tls/facade.key" || fail "the default output folder is not git-ignored"
echo "test_mode2_tls_local.sh: ok"
