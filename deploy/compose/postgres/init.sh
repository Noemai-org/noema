#!/bin/sh
# Runs once, on first start of an empty data volume. Passwords come from file-mounted secrets (OD-P-22).
# W1 D14, D14a: the database is owned by the migration role, never by the core's login; the migrator's credential is read
# here and mounted nowhere else but the one-shot migrate step (W4). The core's login owns nothing and creates nothing.
set -eu
secrets="${NOEMA_SECRETS_DIR:-/run/secrets}"
core_pw="$(cat "$secrets/noema_core_password")"
temporal_pw="$(cat "$secrets/temporal_password")"
migrator_pw="$(cat "$secrets/noema_migrator_password")"
verify_pw="$(cat "$secrets/noema_verify_password")"
evidence_verify_pw="$(cat "$secrets/evidence_verify_password")"
accounts_pw="$(cat "$secrets/accounts_rw_password")" # OD-P-402 (renumbered OD-P-419 in docs): the accounts service has its own login and its own secret
# SEC-15 (DEBT-13, ruling A112): the shared tenant-login password is retired. Nothing reads it as a secret any more; a stale copy in an old secrets folder is only a value no login may equal.
retired_pw="$(cat "$secrets/noema_tenant_login_password" 2>/dev/null || true)"
verify_result_pw="$(cat "$secrets/noema_verify_result_password")"
# The evidence recompute's secret is its own: a login that shares another login's secret is that login (Security Reviewer, noema#268).
for other in "$core_pw" "$temporal_pw" "$migrator_pw" "$verify_pw" "$retired_pw"; do
  [ -n "$other" ] || continue
  [ "$evidence_verify_pw" != "$other" ] || { echo "init: evidence_verify_password equals another login's secret; give it its own" >&2; exit 1; }
done
# The verification-result writer's secret is its own too (A2240): a writer that shares the verifier's secret is the verifier, and the separate login would separate nothing.
for other in "$core_pw" "$temporal_pw" "$migrator_pw" "$verify_pw" "$retired_pw" "$evidence_verify_pw"; do
  [ -n "$other" ] || continue
  [ "$verify_result_pw" != "$other" ] || { echo "init: noema_verify_result_password equals another login's secret; give it its own" >&2; exit 1; }
done

# A2323 (SR2 finding 4; SEC-15 done_when: no two logins share a secret): the service logins' secrets are pairwise different as well, so the core's password never opens the migration, verify, evidence or Temporal login.
dup="$(printf '%s\n' "$core_pw" "$temporal_pw" "$migrator_pw" "$verify_pw" "$evidence_verify_pw" "$accounts_pw" "$(cat "$secrets/postgres_superuser_password" 2>/dev/null || true)" | grep -v '^$' | sort | uniq -d | wc -l)"
[ "$dup" = "0" ] || { echo "init: two service logins share one secret; give each its own" >&2; exit 1; }

# A4 (Architect ruling, 6 Nov 2026): each emitter login has its own file-mounted secret, $secrets/emitter_logins/<tenant>__<emitter>. Checked
# before anything is created: every file must exist, be non-empty and differ from every other secret, including the other emitter logins'.
# A refusal names the file, never a value. SEC-15 (DEBT-13) extends it to the tenant and power logins below: power_logins/<group>__<tenant>, one file for each of the six groups and each tenant,
# present, non-empty and different from every other secret, the retired shared tenant-login password and the emitter logins' secrets included.
seen="$(printf '%s\n' "$core_pw" "$temporal_pw" "$migrator_pw" "$verify_pw" "$retired_pw" "$evidence_verify_pw" "$verify_result_pw" "$accounts_pw" "$(cat "$secrets/postgres_superuser_password" 2>/dev/null || true)")"
for tenant in ${NOEMA_TENANTS:-}; do
  case "$tenant" in
    ten_[0-9A-Za-z][0-9A-Za-z]*) ;;
    *) echo "init: '$tenant' is not a tenant ID" >&2; exit 1 ;;
  esac
  for emitter in ${NOEMA_EMITTERS:-core-edge}; do
    case "$emitter" in
      core-trust|core-execution|core-outcome|core-evidence|core-workflows) echo "init: '$emitter' is a power's identity" >&2; exit 1 ;;
      '') echo "init: an emitter name is empty" >&2; exit 1 ;;
      *[!a-z0-9-]*|[!a-z]*) echo "init: '$emitter' is not an emitter name (^[a-z][a-z0-9-]*\$)" >&2; exit 1 ;;
      *) ;;
    esac
    f="$secrets/emitter_logins/${tenant}__${emitter}"
    [ -f "$f" ] && [ -s "$f" ] || { echo "init: the emitter login ${tenant}__${emitter} has no secret file of its own ($f)" >&2; exit 1; }
    pw="$(cat "$f")"
    if printf '%s\n' "$seen" | grep -Fxq -- "$pw"; then echo "init: the secret of the emitter login ${tenant}__${emitter} equals another secret ($f)" >&2; exit 1; fi
    seen="$(printf '%s\n%s\n' "$seen" "$pw")"
  done
done

for tenant in ${NOEMA_TENANTS:-}; do
  for group in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do
    f="$secrets/power_logins/${group}__${tenant}"
    [ -f "$f" ] && [ -s "$f" ] || { echo "init: the login ${group}__${tenant} has no secret file of its own ($f)" >&2; exit 1; }
    pw="$(cat "$f")"
    # A2323: the same pattern the DSN step enforces (trust-dsn/init.py PASSWORD), so a bare newline, a short word or a value a DSN would have to quote stops here, before any role has a password it cannot use.
    # grep matches per line: a valid first line hid anything after a line break (SR2 on noema#1922), so a secret with a line break is refused whole first.
    [ "$(wc -l < "$f")" -le 1 ] && [ "$(printf '%s' "$pw" | wc -l)" = "0" ] || { echo "init: the secret of the login ${group}__${tenant} holds a line break ($f)" >&2; exit 1; }
    printf '%s' "$pw" | grep -Eq '^[A-Za-z0-9._~-]{16,}$' || { echo "init: the secret of the login ${group}__${tenant} is not 16 or more of A-Za-z0-9._~- ($f)" >&2; exit 1; }
    if printf '%s\n' "$seen" | grep -Fxq -- "$pw"; then echo "init: the secret of the login ${group}__${tenant} equals another secret ($f)" >&2; exit 1; fi
    seen="$(printf '%s\n%s\n' "$seen" "$pw")"
  done
done

# A799 (bench only): with NOEMA_POLICY_PUBLISHER set, each tenant also gets the policy publisher's OWN login, policy_publisher__<tenant>, with its own secret file
# $secrets/policy_publisher_logins/<tenant>, checked like the emitter secrets: present, non-empty, different from every other secret. The helper holds this login and no other; the core's
# Trust login (trust_rw__<tenant>) is not in its mount. The login is a member of record_emitter and is bound to the emitter `admin` after migration: the operations path alone publishes a policy
# (SEC-04, A1963, migration 0222; DEBT-63). It holds none of Trust's rights.
if [ -n "${NOEMA_POLICY_PUBLISHER:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    f="$secrets/policy_publisher_logins/${tenant}"
    [ -f "$f" ] && [ -s "$f" ] || { echo "init: the policy publisher login for ${tenant} has no secret file of its own ($f)" >&2; exit 1; }
    pw="$(cat "$f")"
    if printf '%s\n' "$seen" | grep -Fxq -- "$pw"; then echo "init: the secret of the policy publisher login for ${tenant} equals another secret ($f)" >&2; exit 1; fi
    seen="$(printf '%s\n%s\n' "$seen" "$pw")"
  done
fi
# UI-08 (A2028): with NOEMA_CONSOLE_LOGINS set, each tenant gets the console's OWN login, console_read__<tenant>, with its own secret file $secrets/console_logins/<tenant>, checked like the publisher's:
# present, non-empty, different from every other secret. The console's process holds this login and no other; it is a member of console_read and of nothing else, so it is NOT a member of any power
# group and the shared tenant-login password never opens it (a console that knew that password could log in as a power).
if [ -n "${NOEMA_CONSOLE_LOGINS:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    f="$secrets/console_logins/${tenant}"
    [ -f "$f" ] && [ -s "$f" ] || { echo "init: the console login for ${tenant} has no secret file of its own ($f)" >&2; exit 1; }
    pw="$(cat "$f")"
    if printf '%s\n' "$seen" | grep -Fxq -- "$pw"; then echo "init: the secret of the console login for ${tenant} equals another secret ($f)" >&2; exit 1; fi
    seen="$(printf '%s\n%s\n' "$seen" "$pw")"
  done
fi
psql -v ON_ERROR_STOP=1 -v core_pw="$core_pw" -v temporal_pw="$temporal_pw" -v migrator_pw="$migrator_pw" -v verify_pw="$verify_pw" -v evidence_verify_pw="$evidence_verify_pw" -v verify_result_pw="$verify_result_pw" -v accounts_pw="$accounts_pw" \
  --username "$POSTGRES_USER" --dbname postgres <<'SQL'
-- The migration role owns the database and, from migration W4 on, the signed tables. It cannot log in; its one login can.
CREATE ROLE noema_migrator NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
CREATE ROLE noema_migration_login LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'migrator_pw';
GRANT noema_migrator TO noema_migration_login;
-- The core's role: not a superuser, cannot create roles or databases, owns nothing. It is never a member of noema_migrator.
CREATE ROLE noema_core LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'core_pw';
-- Temporal's own role and databases. Noema code never uses them.
CREATE ROLE temporal LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'temporal_pw';
-- The six power roles (PERD §38.3). Created here so that no migration needs CREATE ROLE (Architect, 3 Nov 2026). NOLOGIN; the
-- migration login can hand them over (migration 0001: GRANT record_append TO CURRENT_USER) through noema_migrator's admin option.
CREATE ROLE trust_rw NOLOGIN;
CREATE ROLE execution_rw NOLOGIN;
CREATE ROLE outcome_rw NOLOGIN;
CREATE ROLE record_append NOLOGIN;
CREATE ROLE evidence_rw NOLOGIN;
CREATE ROLE orchestrator_rw NOLOGIN;
GRANT record_append TO noema_migrator WITH ADMIN OPTION;
-- The read and verification group roles (REC-03, REC-05; DEBT-04 option A). Migrations 0003 and 0006 grant to them and never create them.
CREATE ROLE record_read NOLOGIN;
CREATE ROLE record_verify NOLOGIN;
-- The Record-only role of a login bound to an emitter that is not a power (DEBT-07): migration 0004 grants it the append functions and nothing else.
CREATE ROLE record_emitter NOLOGIN;
-- The operator console's read-only group (UI-08, migration 0230): it holds no table privilege and executes two functions. NOLOGIN; one login per tenant is a member of it (below, with its own secret).
CREATE ROLE console_read NOLOGIN;
-- The verification job logs in as this; migration 0006 grants record_verify its privileges.
CREATE ROLE noema_verify LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'verify_pw' IN ROLE record_verify;
-- The verification result is written by a login of its own (REC-07, A2240): migration 0228 grants record_verify_result INSERT on record_verification_result and nothing else. noema_verify READS and is
-- never a member of this role, nor this login of record_verify.
CREATE ROLE record_verify_result NOLOGIN;
-- The accounts service's login (OD-P-402, migration 0241): it holds no privilege on any table and may execute the accounts_* SECURITY DEFINER functions only. It is a member of no role.
CREATE ROLE accounts_rw LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'accounts_pw';
CREATE ROLE noema_verify_result LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'verify_result_pw' IN ROLE record_verify_result;
-- The nightly evidence recompute's login (EVD-03, D9): a member of no role, so it holds only what migration 0020 grants it directly (SELECT on
-- context_snapshot and evidence_item, with one SELECT policy on each). It is not a power and not noema_verify (the Record verifier).
CREATE ROLE evidence_verify LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'evidence_verify_pw';
CREATE DATABASE noema OWNER noema_migrator;
CREATE DATABASE temporal OWNER temporal;
CREATE DATABASE temporal_visibility OWNER temporal;
REVOKE ALL ON DATABASE noema FROM PUBLIC;
REVOKE ALL ON DATABASE temporal FROM PUBLIC;
REVOKE ALL ON DATABASE temporal_visibility FROM PUBLIC;
-- The core may connect and nothing more: no CREATE, no TEMPORARY. Rights on tables come from the per-power roles (migrations).
GRANT CONNECT ON DATABASE noema TO noema_core, trust_rw, execution_rw, outcome_rw, evidence_rw, orchestrator_rw, record_read, record_verify, record_verify_result, record_emitter, evidence_verify, console_read, accounts_rw;
\connect noema
-- DEC-2026-11-01 D10, D10a (EXE-08 slice B, ruling A2): pgsodium verifies Ed25519 signatures in the database; the private keys never are in it. The extension
-- is created without shared_preload_libraries (no server key management). Its event trigger reads a setting that exists only when the library is preloaded,
-- so it is disabled here, once, as a superuser, before any Noema migration, and the setting is off. Nothing in its schema is executable by PUBLIC; only
-- noema_migrator may call the one verification function noema_sig.verify uses. db.Migrate and the core refuse to run if the event trigger is enabled again.
CREATE EXTENSION pgsodium;
DO $$ DECLARE r record; BEGIN
  FOR r IN SELECT e.evtname FROM pg_event_trigger e JOIN pg_depend d ON d.objid = e.oid AND d.deptype = 'e'
           JOIN pg_extension x ON x.oid = d.refobjid AND x.extname = 'pgsodium' LOOP
    EXECUTE format('ALTER EVENT TRIGGER %I DISABLE', r.evtname);
  END LOOP;
END $$;
ALTER DATABASE noema SET pgsodium.enable_event_trigger = 'off';
REVOKE ALL ON SCHEMA pgsodium FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pgsodium FROM PUBLIC;
GRANT USAGE ON SCHEMA pgsodium TO noema_migrator;
GRANT EXECUTE ON FUNCTION pgsodium.crypto_sign_verify_detached(bytea, bytea, bytea) TO noema_migrator;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO noema_core;
-- Migration 0001 runs ALTER TABLE ... OWNER TO record_append, which PostgreSQL allows only if the new owner can CREATE in the schema
-- (a superuser is exempt). Held until EXE-08 (W4) transfers both Record tables to noema_migrator and revokes it, before any runtime
-- login can reach the schema; EXE-08's test 7 pins that no runtime role keeps CREATE. Debt: DEBT-05 (status/GOV-28.md).
GRANT CREATE ON SCHEMA public TO record_append;
SQL

# One login per tenant and power (DEBT-04 option A, migration 0004): <group>__<tenant>, a member of the group. The mapping rows
# (tenant_login) are added after migration by deploy/compose/postgres/provision-tenants.sh, run as the migration login. Each login has its
# own secret, power_logins/<group>__<tenant> (SEC-15, DEBT-13), checked above: a leaked secret opens one login and no other. The database's
# mapping still binds the login to its tenant; the secret no longer lets one login act as several identities.
for tenant in ${NOEMA_TENANTS:-}; do
  case "$tenant" in
    ten_[0-9A-Za-z][0-9A-Za-z]*) ;;
    *) echo "init: '$tenant' is not a tenant ID" >&2; exit 1 ;;
  esac
  for group in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do
    login_pw="$(cat "$secrets/power_logins/${group}__${tenant}")"
    psql -v ON_ERROR_STOP=1 -v role="${group}__${tenant}" -v grp="$group" -v pw="$login_pw" --username "$POSTGRES_USER" --dbname postgres <<'SQL'
CREATE ROLE :"role" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'pw' IN ROLE :"grp";
SQL
  done
done

# One login per tenant and emitter that is not a power (DEBT-07, migration 0011): record_emitter__<tenant>__<emitter>, a member of
# record_emitter only, which holds the Record append functions and nothing else. The mapping row is added after migration by
# provision-tenants.sh through provision_emitter_login. NOEMA_EMITTERS lists the emitters; the default is core-edge, the one the edge
# needs for SESSION_VALIDATED. An emitter without a login (model-service, the adapters; OD-P-73) cannot be written.
for tenant in ${NOEMA_TENANTS:-}; do
  for emitter in ${NOEMA_EMITTERS:-core-edge}; do
    case "$emitter" in
      core-trust|core-execution|core-outcome|core-evidence|core-workflows) echo "init: '$emitter' is a power's identity" >&2; exit 1 ;;
      '') echo "init: an emitter name is empty" >&2; exit 1 ;;
      *[!a-z0-9-]*|[!a-z]*) echo "init: '$emitter' is not an emitter name (^[a-z][a-z0-9-]*\$)" >&2; exit 1 ;;
      *) ;;
    esac
    emitter_pw="$(cat "$secrets/emitter_logins/${tenant}__${emitter}")"
    psql -v ON_ERROR_STOP=1 -v role="record_emitter__${tenant}__${emitter}" -v pw="$emitter_pw" --username "$POSTGRES_USER" --dbname postgres <<'SQL'
CREATE ROLE :"role" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'pw' IN ROLE record_emitter;
SQL
  done
done

# The policy publisher's login per tenant (A799, bench only; see the check above): policy_publisher__<tenant>, a member of record_emitter, with its own password. The mapping row is added after migration by
# provision-tenants.sh (emitter admin).
if [ -n "${NOEMA_POLICY_PUBLISHER:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    publisher_pw="$(cat "$secrets/policy_publisher_logins/${tenant}")"
    psql -v ON_ERROR_STOP=1 -v role="policy_publisher__${tenant}" -v pw="$publisher_pw" --username "$POSTGRES_USER" --dbname postgres <<'SQL'
CREATE ROLE :"role" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'pw' IN ROLE record_emitter;
SQL
  done
fi

# The console's login per tenant (UI-08, A2028; see the check above): console_read__<tenant>, a member of console_read only, with its own password. The mapping row is added after migration by
# provision-tenants.sh (power console_read).
if [ -n "${NOEMA_CONSOLE_LOGINS:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    console_pw="$(cat "$secrets/console_logins/${tenant}")"
    psql -v ON_ERROR_STOP=1 -v role="console_read__${tenant}" -v pw="$console_pw" --username "$POSTGRES_USER" --dbname postgres <<'SQL'
CREATE ROLE :"role" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'pw' IN ROLE console_read;
SQL
  done
fi
