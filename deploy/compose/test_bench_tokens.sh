#!/bin/sh
# Proves bench_tokens.sh (EDG-01 slice 3b): it refuses a missing tenant or body limit, writes the core's session settings and the runner's issuer
# settings from the same key, never replaces a key, and prints no key material. The Go build and the issuer are stubs; everything is synthetic and temporary.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
fail() { echo "bench_tokens.sh: $1"; exit 1; }
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
mkdir -p "$work/repo/deploy/compose" "$work/repo/services/core" "$work/repo/packs/fintech/limits"
cp "$here/bench_tokens.sh" "$work/repo/deploy/compose/"
echo '{}' > "$work/repo/packs/fintech/limits/session_limits.json"
# a stub toolchain: `go build -o PATH` writes a stub issuer whose keygen makes two files
cat > "$work/go" <<'GO'
#!/bin/sh
[ "$1" = build ] && [ "$2" = -o ] || exit 1
cat > "$3" <<'IDP'
#!/bin/sh
if [ "$1" = init ]; then echo "$2" > "$(dirname "$0")/operator-init"; exit 0; fi
if [ "$1" = issue ]; then printf '%s\n' "$*" > "$(dirname "$0")/issue.args"; shift; while [ $# -gt 0 ]; do [ "$1" = -principal ] && p="$2"; [ "$1" = -role ] && r="$2"; [ "$1" = -ttl ] && t="$2"; shift; done; echo "token-$p-$r-$t"; exit 0; fi
if [ "$1" = prepare ]; then
  [ "$2" = -dir ] || exit 1
  d="$3"; mkdir -p "$d"; printf '%s\n' "$*" > "$d/prepare.args"
  [ -s "$d/private.pem" ] || echo PRIVATE-STUB > "$d/private.pem"
  echo public-stub > "$d/public.pem"; echo '{"keys":[]}' > "$d/jwks.json"; echo CRED-STUB > "$d/directory.credential"; echo '{}' > "$d/group_roles.json"; echo '{}' > "$d/users.json"
  exit 0
fi
[ "$1" = keygen ] && [ "$2" = -dir ] || exit 1
mkdir -p "$3"; echo PRIVATE-STUB > "$3/private.pem"; echo public-stub > "$3/public.pem"
IDP
chmod +x "$3"
GO
chmod +x "$work/go"
run() { ( cd "$work/repo" && env -i PATH="$PATH" GO="$work/go" BENCH_OUT="$work/out" "$@" sh deploy/compose/bench_tokens.sh ); }
if run BENCH_MAX_BODY_BYTES=1024 >/dev/null 2>&1; then fail "ran without BENCH_TENANT"; fi
if run BENCH_TENANT=tnt_a >/dev/null 2>&1; then fail "ran without BENCH_MAX_BODY_BYTES"; fi
if run BENCH_TENANT='tnt a;x' BENCH_MAX_BODY_BYTES=1024 >/dev/null 2>&1; then fail "accepted a bad tenant"; fi
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=0 >/dev/null 2>&1; then fail "accepted a zero body limit"; fi
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=-1 >/dev/null 2>&1; then fail "accepted a negative body limit"; fi
msg="$(run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024)" || fail "the script failed"
case "$msg" in *PRIVATE*) fail "key material was printed" ;; esac
idp="$work/out/idp"
# A2222: the core is told to use the synthetic login service (all twelve NOEMA_IDP_* settings) and none of the synthetic session settings beside them: one sign-in source
for want in "NOEMA_IDP_TENANTS=tnt_a" "NOEMA_IDP_ISSUER=https://idp.synthetic.invalid/bench" "NOEMA_IDP_AUDIENCE=noema-core" "NOEMA_IDP_ALG=ES256" "NOEMA_IDP_KEYS_FILE=$idp/key/jwks.json" \
  "NOEMA_IDP_DIRECTORY_URL=http://127.0.0.1:8445/directory" "NOEMA_IDP_CREDENTIAL_FILE=$idp/key/directory.credential" "NOEMA_IDP_TENANT_CLAIM=tenant_id" "NOEMA_IDP_GROUPS_CLAIM=roles" \
  "NOEMA_IDP_GROUP_ROLES_FILE=$idp/key/group_roles.json" "NOEMA_IDP_ANSWER_TIMEOUT=2s" "NOEMA_IDP_MAX_ANSWER_AGE=5s" "NOEMA_MAX_BODY_BYTES=1024" "NOEMA_SESSION_LIMITS_FILE=$work/repo/packs/fintech/limits/session_limits.json"; do
  grep -q "^$want$" "$idp/core.env" || fail "core.env lacks $want"
done
for gone in NOEMA_SESSION_PUBLIC_KEY_FILE NOEMA_SESSION_KID NOEMA_SESSION_AUDIENCE NOEMA_SESSION_TENANTS; do
  ! grep -q "^$gone=" "$idp/core.env" || fail "core.env still sets $gone beside the identity provider settings"
done
[ "$(grep -c '^NOEMA_IDP_' "$idp/core.env")" = 12 ] || fail "core.env does not carry exactly the twelve NOEMA_IDP_ settings"
grep -q -- "-dir $idp/key -kid bench-k1" "$idp/key/prepare.args" || fail "the service's files were not prepared for the key id"
for person in "tnt_a:usr_benchops:ops" "tnt_a:usr_benchappr:approver" "tnt_a:usr_benchcust:customer" "tnt_a:usr_benchaudit:audit"; do
  grep -q -- "-person $person" "$idp/key/prepare.args" || fail "no default SYNTHETIC person $person"
done
grep -q -- "--idp-issuer https://idp.synthetic.invalid/bench" "$idp/runner-args" || fail "runner-args does not name the issuer the core is set to"
grep -q -- "--idp-key $idp/key/private.pem" "$idp/runner-args" || fail "runner-args names another private key"
grep -q -- "--tenant-id tnt_a" "$idp/runner-args" || fail "runner-args has no tenant"
! grep -q "PRIVATE\|CRED-STUB" "$idp/core.env" "$idp/runner-args" || fail "a settings file holds key material or the credential"
cp "$idp/key/private.pem" "$work/first"
run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 >/dev/null || fail "the second run failed"
cmp -s "$work/first" "$idp/key/private.pem" || fail "a second run replaced the key"
# Tokens: only with a principal list and a lifetime, one 0400 file per principal named for it; a bad id, role or missing lifetime is refused.
[ ! -d "$idp/tokens" ] || fail "tokens were made without a principal list"
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 BENCH_PRINCIPALS="cust_1:customer" >/dev/null 2>&1; then fail "issued tokens without BENCH_TOKEN_TTL"; fi
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 BENCH_PRINCIPALS="cust_1:root" BENCH_TOKEN_TTL=10m >/dev/null 2>&1; then fail "accepted a role that does not exist"; fi
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 BENCH_PRINCIPALS="-x:ops" BENCH_TOKEN_TTL=10m >/dev/null 2>&1; then fail "accepted a principal id that reads as a flag"; fi
run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 BENCH_PRINCIPALS="cust_1:customer ops_1:ops" BENCH_TOKEN_TTL=10m >/dev/null || fail "the token run failed"
grep -q -- "-person tnt_a:cust_1:customer" "$idp/key/prepare.args" || fail "a bench principal is not a person of the service"
[ "$(grep -o -- "-person tnt_a:usr_benchops:" "$idp/key/prepare.args" | wc -l)" = 1 ] || fail "a default person is given twice"
# a principal that is also a default is given once, with its own role
run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 BENCH_PRINCIPALS="usr_benchops:audit" BENCH_TOKEN_TTL=10m >/dev/null || fail "the run with a default principal failed"
[ "$(grep -o -- "-person tnt_a:usr_benchops:" "$idp/key/prepare.args" | wc -l)" = 1 ] || fail "a principal that is a default person was given twice"
grep -q -- "-person tnt_a:usr_benchops:audit" "$idp/key/prepare.args" || fail "the bench principal's own role did not win"
# the issuer the tokens carry is the one the core is set to
grep -q -- "-iss https://idp.synthetic.invalid/bench" "$idp/issue.args" || fail "a token was issued without the service's issuer"
[ "$(cat "$idp/tokens/cust_1")" = "token-cust_1-customer-10m" ] || fail "the token of cust_1 is not for cust_1 with its role and lifetime"
[ "$(cat "$idp/tokens/ops_1")" = "token-ops_1-ops-10m" ] || fail "the token of ops_1 is not for ops_1"
[ "$(stat -c %a "$idp/tokens/cust_1")" = "400" ] || fail "a token file is not mode 0400"
# The synthetic operator (BEN-42): set up only for a stack whose ops listener takes operator tokens, and then with that listener's own limit as the lifetime; a value that is no number is refused.
[ ! -e "$idp/operator-token" ] || fail "an operator's issuer was made for a stack that has no operator"
run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS= >/dev/null || fail "an empty operator lifetime failed the run"
[ ! -e "$idp/operator-token" ] || fail "an operator's issuer was made for an empty lifetime"
if run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS=5m >/dev/null 2>&1; then fail "accepted an operator lifetime that is not whole seconds"; fi
run BENCH_TENANT=tnt_a BENCH_MAX_BODY_BYTES=1024 NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS=77 >/dev/null || fail "the operator run failed"
[ -x "$idp/operator-token" ] && [ "$(cat "$idp/operator-init")" = "-ttl=77s" ] || fail "the operator's issuer was not set up with the listener's own lifetime"
echo "bench_tokens.sh: ok"
