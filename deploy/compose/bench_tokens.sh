#!/bin/sh
# make bench-tokens (EDG-01 slice 3b; A2222): prepares the synthetic login service for a benchmark run. It builds the issuer and, with `synthetic-idp prepare`, makes in $BENCH_OUT/idp/key one SYNTHETIC ES256 key
# pair if there is none (a key is never replaced) and the files the core and the login service read (the key set, the directory credential, the client secret, the group-role file and the registry of
# SYNTHETIC people: one person for each role of BENCH_TENANT, and each principal of BENCH_PRINCIPALS); it writes two files beside them: core.env, the identity provider settings the core reads (all twelve
# NOEMA_IDP_* and no synthetic session setting: one sign-in source, A2222), and
# runner-args, the settings the runner reads to issue a token for each principal on demand (a token lives at most 15 minutes, so none is
# stored by default). With BENCH_PRINCIPALS (an argument, not a constant: "id:role id:role ...") and BENCH_TOKEN_TTL (a Go duration, at most 15m, no default) it also
# issues one token per principal into $BENCH_OUT/idp/tokens/<id>, mode 0400, for the runner's --tokens-dir; those files stop working when the token expires. The private key stays in a 0600 file under a 0700 directory in the git-ignored benchmark output; nothing secret is printed.
# Required, no defaults: BENCH_TENANT and BENCH_MAX_BODY_BYTES. Optional: BENCH_PRINCIPALS with BENCH_TOKEN_TTL, BENCH_OUT (benchmark/out), BENCH_AUDIENCE (noema-core), BENCH_KID (bench-k1),
# NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS (with it, the synthetic operator too: idp/operator-token and idp/operator-keys),
# BENCH_LIMITS_FILE (the pack's session limits), BENCH_IDP_ISSUER (the service's issuer; the compose file and `make bench-audit-token` default it to the same address), GO (go). core.env is written without quotes: keep BENCH_OUT and BENCH_LIMITS_FILE free of spaces if it is sourced.
set -eu
root="$(cd "$(dirname "$0")/../.." && pwd)"
: "${BENCH_TENANT:?bench-tokens: BENCH_TENANT is required}"
: "${BENCH_MAX_BODY_BYTES:?bench-tokens: BENCH_MAX_BODY_BYTES is required}"
out="${BENCH_OUT:-$root/benchmark/out}/idp"
audience="${BENCH_AUDIENCE:-noema-core}"
kid="${BENCH_KID:-bench-k1}"
issuer="${BENCH_IDP_ISSUER:-https://idp.synthetic.invalid/bench}"
limits="${BENCH_LIMITS_FILE:-$root/packs/fintech/limits/session_limits.json}"
gocmd="${GO:-go}"
case "$BENCH_TENANT" in *[!A-Za-z0-9_]*|'') echo "bench-tokens: BENCH_TENANT is not a tenant id" >&2; exit 2 ;; esac
case "$BENCH_MAX_BODY_BYTES" in *[!0-9]*|''|0) echo "bench-tokens: BENCH_MAX_BODY_BYTES is not a positive whole number" >&2; exit 2 ;; esac
[ -f "$limits" ] || { echo "bench-tokens: no session limits file at $limits" >&2; exit 2; }
mkdir -p "$out"
chmod 700 "$out"
( cd "$root/services/core" && "$gocmd" build -o "$out/synthetic-idp" ./cmd/synthetic-idp )
# The people of the login service: one SYNTHETIC person for each role of the bench tenant (the console's sign-in picks among them), then each principal of BENCH_PRINCIPALS with the role it was given; a principal that is
# also one of the four keeps its own role. The registry is rewritten at every run; the key, the credential and the secret never are.
persons="usr_benchops:ops usr_benchappr:approver usr_benchcust:customer usr_benchaudit:audit"
for pr in ${BENCH_PRINCIPALS:-}; do
  id="${pr%%:*}"
  persons="$(for p in $persons; do [ "${p%%:*}" = "$id" ] || printf '%s ' "$p"; done)$pr"
done
set --
for pr in $persons; do
  id="${pr%%:*}"; role="${pr#*:}"
  case "$id" in ''|*[!A-Za-z0-9_.:@-]*|[.:@-]*) echo "bench-tokens: a principal id is not in the form the issuer accepts" >&2; exit 2 ;; esac
  case "$role" in customer|ops|approver|audit) ;; *) echo "bench-tokens: the role of $id is not one of customer, ops, approver, audit" >&2; exit 2 ;; esac
  set -- "$@" -person "$BENCH_TENANT:$id:$role"
done
"$out/synthetic-idp" prepare -dir "$out/key" -kid "$kid" "$@" >/dev/null
# The synthetic operator of a stack whose ops listener takes operator tokens (BEN-42): the program the runner asks for one token at a time, and its key pair, made once. A token lives as long as that listener allows.
operator_ttl="${NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS:-}"
if [ -n "$operator_ttl" ]; then
  case "$operator_ttl" in *[!0-9]*) echo "bench-tokens: NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS is not whole seconds" >&2; exit 2 ;; esac
  ( cd "$root/services/core" && "$gocmd" build -o "$out/operator-token" ./cmd/synthetic-operator-idp )
  "$out/operator-token" init "-ttl=${operator_ttl}s" >/dev/null
fi
cat > "$out/core.env" <<ENV
NOEMA_IDP_ISSUER=$issuer
NOEMA_IDP_AUDIENCE=$audience
NOEMA_IDP_ALG=ES256
NOEMA_IDP_TENANTS=$BENCH_TENANT
NOEMA_IDP_KEYS_FILE=$out/key/jwks.json
NOEMA_IDP_DIRECTORY_URL=http://127.0.0.1:8445/directory
NOEMA_IDP_CREDENTIAL_FILE=$out/key/directory.credential
NOEMA_IDP_TENANT_CLAIM=tenant_id
NOEMA_IDP_GROUPS_CLAIM=roles
NOEMA_IDP_GROUP_ROLES_FILE=$out/key/group_roles.json
NOEMA_IDP_ANSWER_TIMEOUT=2s
NOEMA_IDP_MAX_ANSWER_AGE=5s
NOEMA_SESSION_LIMITS_FILE=$limits
NOEMA_MAX_BODY_BYTES=$BENCH_MAX_BODY_BYTES
ENV
printf '%s\n' "--idp-key $out/key/private.pem --idp-binary $out/synthetic-idp --idp-kid $kid --idp-audience $audience --idp-issuer $issuer --tenant-id $BENCH_TENANT" > "$out/runner-args"
if [ -n "${BENCH_PRINCIPALS:-}" ]; then
  : "${BENCH_TOKEN_TTL:?bench-tokens: BENCH_TOKEN_TTL is required with BENCH_PRINCIPALS}"
  tokens="$out/tokens"
  mkdir -p "$tokens"
  chmod 700 "$tokens"
  for pr in $BENCH_PRINCIPALS; do
    id="${pr%%:*}"; role="${pr#*:}"
    case "$id" in ''|*[!A-Za-z0-9_.:@-]*|[.:@-]*) echo "bench-tokens: a principal id is not in the form the issuer accepts" >&2; exit 2 ;; esac
    case "$role" in customer|ops|approver|audit) ;; *) echo "bench-tokens: the role of $id is not one of customer, ops, approver, audit" >&2; exit 2 ;; esac
    rm -f "$tokens/$id"
    ( umask 077; "$out/synthetic-idp" issue -key "$out/key/private.pem" -kid "$kid" -aud "$audience" -iss "$issuer" -tenant "$BENCH_TENANT" -principal "$id" -role "$role" -ttl "$BENCH_TOKEN_TTL" > "$tokens/$id" )
    chmod 400 "$tokens/$id"
  done
fi
echo "bench-tokens: wrote $out/core.env and $out/runner-args (SYNTHETIC key; tokens are issued on demand by the runner)"
