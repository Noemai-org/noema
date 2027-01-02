#!/bin/sh
# A799: the bench policy publisher's own login in init.sh and provision-tenants.sh, tested with a recording stand-in for psql (no server needed; the real flow is in test_init.sh, run by CI).
# Proves: nothing is made without NOEMA_POLICY_PUBLISHER; with it, a missing, empty or duplicated secret stops init.sh before any role is created, and a refusal never prints a secret;
# with valid secrets one policy_publisher__<tenant> login is created per tenant, a member of record_emitter and never of trust_rw, and provision binds it as an admin emitter login (SEC-04, A1963). SYNTHETIC values.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/secrets/emitter_logins" "$work/secrets/policy_publisher_logins" "$work/secrets/power_logins"
cat > "$work/bin/psql" <<'EOF'
#!/bin/sh
{ printf 'ARGS %s\n' "$*"; cat; } >> "$PSQL_LOG"
EOF
chmod +x "$work/bin/psql"
for n in noema_core_password temporal_password noema_migrator_password noema_verify_password noema_verify_result_password accounts_rw_password evidence_verify_password; do echo "synthetic-$n" > "$work/secrets/$n"; done
for t in ten_aa ten_bb; do for g in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do echo "synthetic-power-${g}__${t}" > "$work/secrets/power_logins/${g}__${t}"; done; done
echo "synthetic-emitter-ten_aa" > "$work/secrets/emitter_logins/ten_aa__core-edge"
echo "synthetic-emitter-ten_bb" > "$work/secrets/emitter_logins/ten_bb__core-edge"
echo "synthetic-publisher-ten_aa" > "$work/secrets/policy_publisher_logins/ten_aa"
echo "synthetic-publisher-ten_bb" > "$work/secrets/policy_publisher_logins/ten_bb"
export PATH="$work/bin:$PATH" PSQL_LOG="$work/log" POSTGRES_USER=postgres NOEMA_SECRETS_DIR="$work/secrets" NOEMA_TENANTS="ten_aa ten_bb"

fresh() { : > "$work/log"; }
refuses() { # name; the secrets directory is "$work/bad"
  fresh
  if out="$(NOEMA_SECRETS_DIR="$work/bad" NOEMA_POLICY_PUBLISHER=1 sh "$here/init.sh" 2>&1)"; then echo "init.sh accepted: $1"; exit 1; fi
  case "$out" in *synthetic-*) echo "init.sh printed a secret while refusing: $1"; exit 1 ;; esac
  [ ! -s "$work/log" ] || { echo "init.sh ran psql before refusing: $1"; exit 1; }
}
bad() { rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; }
bad; rm "$work/bad/policy_publisher_logins/ten_bb"; refuses "a missing publisher secret"
bad; : > "$work/bad/policy_publisher_logins/ten_aa"; refuses "an empty publisher secret"
bad; cp "$work/bad/noema_core_password" "$work/bad/policy_publisher_logins/ten_aa"; refuses "a publisher secret equal to the core's password"
bad; rm "$work/bad/power_logins/record_read__ten_bb"; refuses "a missing power login secret (SEC-15)"
bad; cp "$work/bad/power_logins/trust_rw__ten_aa" "$work/bad/power_logins/execution_rw__ten_bb"; refuses "one secret for two power logins (SEC-15)"
bad; cp "$work/bad/noema_core_password" "$work/bad/power_logins/outcome_rw__ten_aa"; refuses "a power login secret equal to the core's password (SEC-15)"
bad; cp "$work/bad/power_logins/trust_rw__ten_aa" "$work/bad/policy_publisher_logins/ten_bb"; refuses "a publisher secret equal to a power login's secret (SEC-15)"
bad; cp "$work/bad/emitter_logins/ten_aa__core-edge" "$work/bad/policy_publisher_logins/ten_aa"; refuses "a publisher secret equal to an emitter secret"
bad; cp "$work/bad/policy_publisher_logins/ten_aa" "$work/bad/policy_publisher_logins/ten_bb"; refuses "two publisher logins with one secret"

# Without the setting: nothing is made, and the folder need not even be there.
fresh; rm -rf "$work/none"; cp -r "$work/secrets" "$work/none"; rm -rf "$work/none/policy_publisher_logins"
NOEMA_SECRETS_DIR="$work/none" sh "$here/init.sh" > /dev/null
! grep -q "policy_publisher" "$work/log" || { echo "init.sh made a publisher login without NOEMA_POLICY_PUBLISHER"; exit 1; }

# With it: one login per tenant, a member of record_emitter, with its own password; the secrets are never printed.
fresh
out="$(NOEMA_POLICY_PUBLISHER=1 sh "$here/init.sh" 2>&1)"
case "$out" in *synthetic-*) echo "init.sh printed a secret"; exit 1 ;; esac
[ "$(grep -c 'role=policy_publisher__' "$work/log")" = "2" ] || { echo "expected two publisher logins"; exit 1; }
grep -q 'role=policy_publisher__ten_aa -v pw=synthetic-publisher-ten_aa' "$work/log" || { echo "ten_aa's login does not use its own secret"; exit 1; }
grep -q 'role=policy_publisher__ten_bb -v pw=synthetic-publisher-ten_bb' "$work/log" || { echo "ten_bb's login does not use its own secret"; exit 1; }
! grep -A2 'role=policy_publisher__' "$work/log" | grep -q 'trust_rw' || { echo "the publisher login is a member of trust_rw, which may not publish"; exit 1; }
[ "$(grep -A2 'role=policy_publisher__' "$work/log" | grep -c "NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'pw' IN ROLE record_emitter;")" = "2" ] || { echo "a publisher login is not a plain login"; exit 1; }

# provision-tenants.sh binds each as an admin emitter login, only when asked.
fresh; NOEMA_ENV_FILE=/nonexistent sh "$here/provision-tenants.sh" > /dev/null 2>&1
! grep -q "policy_publisher" "$work/log" || { echo "provision mapped a publisher without NOEMA_POLICY_PUBLISHER"; exit 1; }
fresh; NOEMA_ENV_FILE=/nonexistent NOEMA_POLICY_PUBLISHER=1 sh "$here/provision-tenants.sh" > /dev/null 2>&1
[ "$(grep -c 'role=policy_publisher__' "$work/log")" = "2" ] || { echo "provision did not map two publisher logins"; exit 1; }
grep -q "provision_emitter_login(:'role', :'tenant', 'admin')" "$work/log" || { echo "the publisher is not bound as an admin emitter login"; exit 1; }
echo "init publisher: ok"
