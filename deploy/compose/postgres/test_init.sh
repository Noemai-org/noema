#!/bin/sh
# Runs init.sh and assert_roles.sql against a throwaway local cluster (no Docker), then proves what the core's login can and
# cannot do by connecting as it. Needs PostgreSQL's server binaries (set PG_BIN). Synthetic passwords, a temporary directory.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
pg_bin="${PG_BIN:-$(dirname "$(command -v initdb 2>/dev/null || ls /usr/lib/postgresql/*/bin/initdb | tail -1)")}"
work="$(mktemp -d)"
trap '"$pg_bin/pg_ctl" -D "$work/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
mkdir -p "$work/secrets"
for n in noema_core_password temporal_password noema_migrator_password noema_verify_password noema_verify_result_password accounts_rw_password evidence_verify_password; do echo "synthetic-$n" > "$work/secrets/$n"; done
# SEC-15 (DEBT-13, ruling A112): the shared tenant-login password is retired. A stale copy of it may still sit in an old secrets folder; it opens no login and no login's own secret may equal it.
echo "synthetic-noema_tenant_login_password" > "$work/secrets/noema_tenant_login_password"
# Every tenant login and power login has its own secret, power_logins/<group>__<tenant>: six groups for each of two tenants (ten_bb is there to show that tenant A's secret never opens tenant B's role).
mkdir -p "$work/secrets/power_logins"
for t in ten_aa ten_bb; do for g in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do echo "synthetic-power-${g}__${t}" > "$work/secrets/power_logins/${g}__${t}"; done; done
# A4 (Architect ruling, 6 Nov 2026): each emitter login has its own file-mounted secret, one file per tenant and emitter.
mkdir -p "$work/secrets/emitter_logins"
echo "synthetic-emitter-ten_aa-core-edge" > "$work/secrets/emitter_logins/ten_aa__core-edge"
echo "synthetic-emitter-ten_bb-core-edge" > "$work/secrets/emitter_logins/ten_bb__core-edge"
"$pg_bin/initdb" -D "$work/data" -U postgres --auth=trust >/dev/null
# Passwords must count: the superuser is trusted on the socket (the bootstrap), every other login must present its password.
printf 'local all postgres trust\nlocal all all scram-sha-256\n' > "$work/data/pg_hba.conf"
port=54329
"$pg_bin/pg_ctl" -D "$work/data" -o "-p $port -k $work -c listen_addresses=''" -l "$work/log" -w start >/dev/null
export PGHOST="$work" PGPORT="$port" POSTGRES_USER=postgres NOEMA_SECRETS_DIR="$work/secrets" NOEMA_TENANTS="ten_aa ten_bb"
# init.sh refuses, before it creates a single role, every emitter login whose own secret is missing, empty, or equal to any other secret
# (the shared tenant-login password included). A refusal never prints a secret.
refuses() { # name; the secrets directory is "$work/bad"
  if out="$(NOEMA_SECRETS_DIR="$work/bad" sh "$here/init.sh" 2>&1)"; then echo "init.sh accepted: $1"; exit 1; fi
  case "$out" in *synthetic-*) echo "init.sh printed a secret while refusing: $1"; exit 1 ;; esac
  [ "$(psql -X -q -tA -U postgres -d postgres -c "select count(*) from pg_roles where rolname = 'noema_core'")" = "0" ] || { echo "init.sh created roles before refusing: $1"; exit 1; }
}
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; rm "$work/bad/emitter_logins/ten_aa__core-edge"; refuses "a missing emitter secret"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; : > "$work/bad/emitter_logins/ten_aa__core-edge"; refuses "an empty emitter secret"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_tenant_login_password" "$work/bad/emitter_logins/ten_aa__core-edge"; refuses "an emitter secret equal to the shared tenant-login password"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/emitter_logins/ten_aa__core-edge"; refuses "an emitter secret equal to the core's password"
( export NOEMA_EMITTERS="core-edge other"; rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"
  cp "$work/bad/emitter_logins/ten_aa__core-edge" "$work/bad/emitter_logins/ten_aa__other"; refuses "two emitter logins with the same secret" )
( export NOEMA_EMITTERS="core-edge ../x"; rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; refuses "an emitter name that is a path (SR's note 3 on noema#181)" )
( export NOEMA_EMITTERS="core-edge Other"; rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; refuses "an upper-case emitter name" )
# SEC-15: the same refusals for the power logins. A missing, empty or shared secret stops init.sh before it creates a role, and never prints a secret.
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; rm "$work/bad/power_logins/trust_rw__ten_bb"; refuses "a missing power login secret"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; : > "$work/bad/power_logins/execution_rw__ten_aa"; refuses "an empty power login secret"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_tenant_login_password" "$work/bad/power_logins/outcome_rw__ten_aa"; refuses "a power login secret equal to the retired shared tenant-login password"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/power_logins/evidence_rw__ten_aa"; refuses "a power login secret equal to the core's password"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/emitter_logins/ten_aa__core-edge" "$work/bad/power_logins/record_read__ten_aa"; refuses "a power login secret equal to an emitter login's"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/power_logins/trust_rw__ten_aa" "$work/bad/power_logins/trust_rw__ten_bb"; refuses "the same power login secret for two tenants"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/power_logins/trust_rw__ten_aa" "$work/bad/power_logins/execution_rw__ten_aa"; refuses "one secret for two power logins of one tenant"
# A2323 (SR2 finding 4): no two SERVICE logins share a secret either. The migration, verify and Temporal logins used to pass with the core's password, and the core's password then opened the migration login.
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/noema_migrator_password"; refuses "the migration login's password equal to the core's"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/noema_verify_password"; refuses "the verify login's password equal to the core's"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/temporal_password"; refuses "Temporal's password equal to the core's"
# A2323 (SR2 on noema#1922, finding 3): a power login's secret is a real password, never a bare newline, a short word or a value the DSN step would later refuse. The first case needs the superuser's
# password file to exist, as it does on an upgraded folder: with no such file the empty line already matches the empty superuser value and hides the fault.
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "synthetic-postgres_superuser_password" > "$work/bad/postgres_superuser_password"; printf '\n' > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a power login secret that is only a newline"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "synthetic-postgres_superuser_password" > "$work/bad/postgres_superuser_password"; printf "synthetic-longlonglongline1\nx'; CREATE ROLE injected SUPERUSER; --\n" > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a power login secret whose first line is valid and whose next line is not (SR2 on noema#1922, rotate_logins finding 1, same pattern gap)"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "synthetic-postgres_superuser_password" > "$work/bad/postgres_superuser_password"; echo "password" > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a power login secret that is a short common word"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "synthetic-postgres_superuser_password" > "$work/bad/postgres_superuser_password"; echo "fifteen-chars-ok" | tr -d 'k' > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a power login secret one character short of the 16 the DSN step needs"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "synthetic-postgres_superuser_password" > "$work/bad/postgres_superuser_password"; echo "has a space and :colon@" > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a power login secret holding characters a DSN would have to quote"
sh "$here/init.sh" >/dev/null
# DEBT-13 closed (SEC-15): each login connects with its own secret and with no other. The shared password, another group's secret and the other tenant's secret all fail, for every one of the twelve logins.
login_ok() { PGPASSWORD="$2" psql -X -q -tA -U "$1" -d noema -c "select 1" >/dev/null 2>&1; }
for t in ten_aa ten_bb; do for g in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do
  login_ok "${g}__${t}" "synthetic-power-${g}__${t}" || { echo "${g}__${t} cannot connect with its own secret"; exit 1; }
  login_ok "${g}__${t}" "synthetic-noema_tenant_login_password" && { echo "the retired shared password opens ${g}__${t}"; exit 1; }
  other=ten_aa; [ "$t" = "ten_aa" ] && other=ten_bb
  login_ok "${g}__${t}" "synthetic-power-${g}__${other}" && { echo "tenant ${other}'s ${g} secret opens ${g}__${t}"; exit 1; }
  for g2 in trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read; do
    [ "$g2" = "$g" ] && continue
    login_ok "${g}__${t}" "synthetic-power-${g2}__${t}" && { echo "${g2}__${t}'s secret opens ${g}__${t}"; exit 1; }
  done
done; done
psql -v ON_ERROR_STOP=1 -X -q -U postgres -d noema -f "$here/assert_roles.sql" | grep -q "roles ok"
# D10a: pgsodium is there, its event triggers are disabled, and no pgsodium function is executable by PUBLIC (this script needs a server with pgsodium installed).
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from pg_extension where extname = 'pgsodium'")" = "1" ] || { echo "pgsodium is not created in noema"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from pg_event_trigger e join pg_depend d on d.objid = e.oid and d.deptype = 'e' join pg_extension x on x.oid = d.refobjid and x.extname = 'pgsodium' where e.evtenabled <> 'D'")" = "0" ] || { echo "a pgsodium event trigger is enabled"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from pg_proc p join pg_namespace n on n.oid = p.pronamespace where n.nspname = 'pgsodium' and has_function_privilege('public', p.oid, 'EXECUTE')")" = "0" ] || { echo "a pgsodium function is executable by PUBLIC"; exit 1; }
# As the core's login: it connects, and it creates nothing.
as_core() { PGPASSWORD="synthetic-noema_core_password" psql -X -q -tA -U noema_core -d noema -c "$1" 2>&1; }
[ "$(as_core 'select 1')" = "1" ] || { echo "noema_core cannot connect"; exit 1; }
for stmt in "create table t(i int)" "create schema s" "create temp table t(i int)" "set role noema_migrator"; do
  if as_core "$stmt" | grep -q "^ERROR"; then :; else echo "noema_core was allowed: $stmt"; exit 1; fi
done
# Every migration applies, in order, as the migration login with no CREATE ROLE right (it is a plain role).
for f in "$here"/../../../services/core/migrations/[0-9]*.sql; do
  PGPASSWORD="synthetic-noema_migrator_password" psql -v ON_ERROR_STOP=1 -X -q -U noema_migration_login -d noema -f "$f" >/dev/null
done
psql -v ON_ERROR_STOP=1 -X -q -U postgres -d noema -f "$here/assert_roles.sql" | grep -q "roles ok"
# After the last migration (EXE-08, DEBT-05): the Record tables belong to the migration role and record_append holds no CREATE.
owners="$(psql -X -q -tA -U postgres -d noema -c "select string_agg(pg_get_userbyid(relowner), ',' order by relname) from pg_class where relname in ('record_event','record_chain_head') and relkind = 'r'")"
[ "$owners" = "noema_migrator,noema_migrator" ] || { echo "Record tables are owned by: $owners"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select has_schema_privilege('record_append','public','CREATE')")" = "f" ] || { echo "record_append still holds CREATE on public"; exit 1; }
# The tenant logins and the emitter login are mapped by provision-tenants.sh, run as the migration login (DEBT-04, DEBT-07).
# SEC-08 (migration 0030, noema#716 ruling A353): tenant has FORCE row-level security and no INSERT policy for any role, so only the operator's superuser creates a tenant,
# through create-tenants.sh. Neither a power login (no INSERT privilege) nor the migration login (the table's owner, which FORCE binds) can; the script refuses to run as either.
as_login_tenant() { PGPASSWORD="synthetic-power-$1" psql -X -q -tA -U "$1" -d noema -c "$2" 2>&1; }
as_mig() { PGPASSWORD="synthetic-noema_migrator_password" psql -X -q -tA -U noema_migration_login -d noema -c "$1" 2>&1; }
for role in trust_rw__ten_aa execution_rw__ten_aa outcome_rw__ten_aa evidence_rw__ten_aa orchestrator_rw__ten_aa record_read__ten_aa; do
  as_login_tenant "$role" "insert into tenant (tenant_id, name) values ('ten_aa', 'by $role')" | grep -q "^ERROR" || { echo "the login $role created a tenant"; exit 1; }
done
as_mig "insert into tenant (tenant_id, name) values ('ten_aa', 'by the migration login')" | grep -q "^ERROR" || { echo "the migration login created a tenant"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from tenant")" = "0" ] || { echo "a tenant exists before the operator created one"; exit 1; }
if out="$(PGPASSWORD="synthetic-noema_migrator_password" PGUSER=noema_migration_login PGDATABASE=noema sh "$here/create-tenants.sh" 2>&1)"; then echo "create-tenants.sh ran as the migration login"; exit 1; fi
case "$out" in *synthetic-*) echo "create-tenants.sh printed a secret while refusing"; exit 1 ;; esac
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from tenant")" = "0" ] || { echo "create-tenants.sh created a tenant as the migration login"; exit 1; }
# The order is enforced by the database, not by convention (SEC-08, A353): provision-tenants.sh run before create-tenants.sh has no tenant row for its foreign key, so it stops and maps nothing.
# A sequence that runs the two the wrong way round, or omits the creation step, fails here and at deploy time, loudly, never with a half-mapped tenant. This holds on arrival (it characterises the
# schema); no repository script sequences the migrations and the two steps yet (the one-shot migrate service of EXE-08 does not exist), so the order itself is tested where it is written, when that lands.
if PGPASSWORD="synthetic-noema_migrator_password" PGUSER=noema_migration_login PGDATABASE=noema sh "$here/provision-tenants.sh" >/dev/null 2>&1; then echo "provision-tenants.sh succeeded with no tenant row: it ran before create-tenants.sh"; exit 1; fi
[ "$(psql -X -q -tA -U postgres -d noema -c "select (select count(*) from tenant_login) || '/' || (select count(*) from tenant)")" = "0/0" ] || { echo "provision-tenants.sh mapped a login for a tenant that was never created"; exit 1; }
PGUSER=postgres PGDATABASE=noema sh "$here/create-tenants.sh" >/dev/null
[ "$(psql -X -q -tA -U postgres -d noema -c "select tenant_id || '/' || case when kill_switch then 'on' else 'off' end from tenant order by tenant_id")" = "$(printf 'ten_aa/off\nten_bb/off')" ] || { echo "the tenants ten_aa and ten_bb are not both there with their kill switch off"; exit 1; }
# A second run is a no-op: the row is not rewritten, and a kill switch an operator has since set stays set.
before="$(psql -X -q -tA -U postgres -d noema -c "select name || '|' || created_at from tenant where tenant_id = 'ten_aa'")"
before_bb="$(psql -X -q -tA -U postgres -d noema -c "select name || '|' || created_at from tenant where tenant_id = 'ten_bb'")"
psql -X -q -U postgres -d noema -c "update tenant set kill_switch = true where tenant_id = 'ten_aa'" >/dev/null
PGUSER=postgres PGDATABASE=noema sh "$here/create-tenants.sh" >/dev/null
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) || '/' || bool_and(kill_switch) || '/' || min(name || '|' || created_at) from tenant where tenant_id = 'ten_aa'")" = "1/true/$before" ] || { echo "a second create-tenants.sh run changed the tenant"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) || '/' || bool_or(kill_switch) || '/' || min(name || '|' || created_at) from tenant where tenant_id = 'ten_bb'")" = "1/false/$before_bb" ] || { echo "a second create-tenants.sh run changed the other tenant"; exit 1; }
psql -X -q -U postgres -d noema -c "update tenant set kill_switch = false where tenant_id = 'ten_aa'" >/dev/null
# GOV-08 (A2172, INV-14): the zone of a tenant is that tenant's data, given by the deployment. A name the database does not know stops the run and creates nothing; a tenant that exists keeps its own; with none given the column's default stands.
zone_of() { psql -X -q -tA -U postgres -d noema -c "select coalesce((select timezone from tenant where tenant_id = '$1'), 'none')"; }
if out="$(NOEMA_TENANTS="ten_zz" NOEMA_TENANT_TIMEZONE="Nowhere/Synthetic" PGUSER=postgres PGDATABASE=noema sh "$here/create-tenants.sh" 2>&1)"; then echo "create-tenants.sh accepted a time zone that does not exist"; exit 1; fi
[ "$(zone_of ten_zz)" = "none" ] || { echo "a tenant was created with a time zone that does not exist"; exit 1; }
NOEMA_TENANTS="ten_aa ten_zz" NOEMA_TENANT_TIMEZONE="Africa/Lagos" PGUSER=postgres PGDATABASE=noema sh "$here/create-tenants.sh" >/dev/null 2>&1
[ "$(zone_of ten_aa)/$(zone_of ten_zz)" = "UTC/Africa/Lagos" ] || { echo "time zones: ten_aa $(zone_of ten_aa), ten_zz $(zone_of ten_zz); want UTC (never rewritten) and Africa/Lagos"; exit 1; }
psql -X -q -U postgres -d noema -c "delete from tenant where tenant_id = 'ten_zz'" >/dev/null
PGPASSWORD="synthetic-noema_migrator_password" PGUSER=noema_migration_login PGDATABASE=noema sh "$here/provision-tenants.sh" >/dev/null
mapped="$(psql -X -q -tA -U postgres -d noema -c "select count(*) from tenant_login where tenant_id = 'ten_aa'")"
[ "$mapped" = "7" ] || { echo "tenant_login rows for ten_aa: $mapped, want 7 (six tenant logins and core-edge)"; exit 1; }
# A1174: the pack set of the tenant is bound by provision-tenants.sh, with the manifest's SHA-256 and the tenant's locale, as the migration login. A second run is a no-op; a changed manifest or locale stops it.
packroot="$(mktemp -d)"; mkdir -p "$packroot/va@1"; printf 'synthetic manifest a' > "$packroot/va@1/m.json"
bind_packs() { PGPASSWORD="synthetic-noema_migrator_password" PGUSER=noema_migration_login PGDATABASE=noema NOEMA_TENANT_PACKS="ten_aa=va@1" NOEMA_TENANT_LOCALES="ten_aa=${1:-yo}" NOEMA_PACK_SET_ROOT="$packroot" NOEMA_PACK_SET_MANIFESTS="va@1=m.json" sh "$here/provision-tenants.sh" >/dev/null 2>&1; }
bind_packs || { echo "provision-tenants.sh did not bind the pack set"; exit 1; }
want="va@1|sha256:$(printf 'synthetic manifest a' | sha256sum | cut -d' ' -f1)|yo"
[ "$(psql -X -q -tA -U postgres -d noema -c "select pack_ref || '|' || manifest_sha256 || '|' || locale from tenant_pack_set where tenant_id = 'ten_aa'")" = "$want" ] || { echo "the bound pack is not '$want'"; exit 1; }
bind_packs || { echo "a second provisioning run of the pack set failed"; exit 1; }
[ "$(psql -X -q -tA -U postgres -d noema -c "select count(*) from tenant_pack_set where tenant_id = 'ten_aa'")" = "1" ] || { echo "a second run bound the pack again"; exit 1; }
if bind_packs ha; then echo "a changed locale was accepted"; exit 1; fi
printf 'synthetic manifest changed' > "$packroot/va@1/m.json"
if bind_packs; then echo "a changed manifest was accepted"; exit 1; fi
rm -rf "$packroot"
as_edge() { PGPASSWORD="synthetic-emitter-ten_aa-core-edge" psql -X -q -tA -U record_emitter__ten_aa__core-edge -d noema -c "$1" 2>&1; }
case "$(as_edge 'select count(*) from record_lock_head_t()')" in 1) ;; *) echo "the core-edge login cannot lock its head"; exit 1 ;; esac
for stmt in "select * from record_event" "select * from decision_grant" "select * from execution_receipt"; do
  if as_edge "$stmt" | grep -q "^ERROR"; then :; else echo "the core-edge login was allowed: $stmt"; exit 1; fi
done
# The shared tenant-login password no longer opens an emitter login: impersonation across identities by a leaked shared secret (the security finding on noema#181).
if PGPASSWORD="synthetic-noema_tenant_login_password" psql -X -q -tA -U record_emitter__ten_aa__core-edge -d noema -c "select 1" >/dev/null 2>&1; then echo "the shared tenant-login password opens the core-edge login"; exit 1; fi
# EVD-03: the sealing path as the deployment runs it. The migration login is not a superuser here, so row-level security binds the
# SECURITY DEFINER guard of context_snapshot to its owner's policy (Security Reviewer, noema#268): an owner with no policy on
# evidence_item sees no evidence and every snapshot is refused. The Go tests migrate as a superuser and cannot show that.
as_migrator() { PGPASSWORD="synthetic-noema_migrator_password" psql -v ON_ERROR_STOP=1 -X -q -tA -U noema_migration_login -d noema -c "$1" 2>&1; }
as_login() { PGPASSWORD="synthetic-power-$1" psql -X -q -tA -U "$1" -d noema -c "$2" 2>&1; }
h="sha256:$(printf 'a%.0s' $(seq 1 64))"
as_login evidence_rw__ten_aa "insert into evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) values ('pay_1', 'ten_aa', '{\"synthetic\": true}', '$h', 'S2_internal', now())" >/dev/null
as_login evidence_rw__ten_aa "insert into evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds, authority_class, resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at) values ('evr_aa1', 'ten_aa', 'corr_synthetic', 'fin.src.core_ledger', 'rec-1', 'TRUST', now(), now(), 60, 'NONE', 'res_s', 'prn_s', 'S2_internal', 'KNOWN', '$h', 'pay_1', now())" >/dev/null
seal() { as_login trust_rw__ten_aa "insert into context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at) values ('evs_aa1', 'ten_aa', 'corr_synthetic', array['evr_aa1'], 'rec_synthetic', 'CONSISTENT', $1, now())"; }
bad="$(seal "'$h'" || true)"
echo "$bad" | grep -q "not the hash of the stored items" || { echo "a snapshot with a wrong hash was not refused for that reason: $bad"; exit 1; }
good_hash="$(as_login trust_rw__ten_aa "select evidence_set_hash_of(array['evr_aa1'], array['$h'])")"
out="$(seal "'$good_hash'" || true)"
[ -z "$out" ] || { echo "an honest snapshot was refused under a non-superuser migration login: $out"; exit 1; }
# After 0020 (EVD-03, D9): the evidence recompute's login reads the two tables and can write, read or create nothing else.
as_ev() { PGPASSWORD="synthetic-evidence_verify_password" psql -X -q -tA -U evidence_verify -d noema -c "$1" 2>&1; }
[ "$(as_ev 'select count(*) from context_snapshot')" = "1" ] || { echo "evidence_verify cannot read context_snapshot"; exit 1; }
[ "$(as_ev 'select count(*) from evidence_item')" = "1" ] || { echo "evidence_verify cannot read evidence_item"; exit 1; }
for stmt in "delete from context_snapshot" "delete from evidence_item" "select * from evidence_payload" "select * from record_event" "select * from tenant_login" "create temp table t(i int)" "create table t(i int)" "set role trust_rw"; do
  if as_ev "$stmt" | grep -q "^ERROR"; then :; else echo "evidence_verify was allowed: $stmt"; exit 1; fi
done
# After 0228 (REC-07, A2240): the verification result is written by a login of its own. The reader holds no INSERT on the result table, the writer holds INSERT on it and nothing it could read.
as_vr() { PGPASSWORD="synthetic-noema_verify_result_password" psql -X -q -tA -U noema_verify_result -d noema -c "$1" 2>&1; }
as_vf() { PGPASSWORD="synthetic-noema_verify_password" psql -X -q -tA -U noema_verify -d noema -c "$1" 2>&1; }
[ "$(as_vr "select has_table_privilege('record_verification_result', 'INSERT')")" = "t" ] || { echo "noema_verify_result cannot insert a verification result"; exit 1; }
[ "$(as_vf "select has_table_privilege('record_verification_result', 'INSERT')")" = "f" ] || { echo "noema_verify can insert a verification result"; exit 1; }
[ "$(as_vf "select has_table_privilege('record_verification_result', 'SELECT')")" = "t" ] || { echo "noema_verify cannot read the verification results"; exit 1; }
for stmt in "select * from record_event" "select * from record_verification_result" "select * from tenant" "update tenant set kill_switch = true" "delete from record_verification_result" "create temp table t(i int)"; do
  if as_vr "$stmt" | grep -q "^ERROR"; then :; else echo "noema_verify_result was allowed: $stmt"; exit 1; fi
done
# The evidence_verify secret must differ from every other login's (Security Reviewer, noema#268, non-blocking a): init.sh refuses a shared one before it touches the cluster.
mkdir "$work/secrets_dup"; cp -r "$work/secrets"/. "$work/secrets_dup"/; cp "$work/secrets/noema_verify_password" "$work/secrets_dup/evidence_verify_password"
if NOEMA_SECRETS_DIR="$work/secrets_dup" sh "$here/init.sh" 2>&1 | grep -q "evidence_verify_password"; then :; else echo "init.sh accepted an evidence_verify secret equal to another login's"; exit 1; fi
# The result writer's secret must differ from every other login's, the verifier's above all (A2240): init.sh refuses a shared one before it touches the cluster.
mkdir "$work/secrets_dup2"; cp -r "$work/secrets"/. "$work/secrets_dup2"/; cp "$work/secrets/noema_verify_password" "$work/secrets_dup2/noema_verify_result_password"
if NOEMA_SECRETS_DIR="$work/secrets_dup2" sh "$here/init.sh" 2>&1 | grep -q "noema_verify_result_password"; then :; else echo "init.sh accepted a result writer secret equal to the verifier's"; exit 1; fi
# After 0241 (OD-P-402): the accounts login holds no privilege on any table, executes the accounts functions, and is refused everything else; its secret must differ from every other login's.
as_ac() { PGPASSWORD="synthetic-accounts_rw_password" psql -X -q -tA -U accounts_rw -d noema -c "$1" 2>&1; }
[ "$(as_ac "select count(*) from accounts_by_email('nobody@example.invalid')")" = "0" ] || { echo "accounts_rw cannot run accounts_by_email"; exit 1; }
for stmt in "select * from account" "select * from account_session" "select * from decision_record" "select * from record_event" "select * from tenant_login" "select * from tenant" "create temp table t(i int)"; do
  if as_ac "$stmt" | grep -q "^ERROR"; then :; else echo "accounts_rw was allowed: $stmt"; exit 1; fi
done
mkdir "$work/secrets_dup3"; cp -r "$work/secrets"/. "$work/secrets_dup3"/; cp "$work/secrets/noema_verify_password" "$work/secrets_dup3/accounts_rw_password"
if NOEMA_SECRETS_DIR="$work/secrets_dup3" sh "$here/init.sh" 2>&1 | grep -q "accounts_rw_password"; then :; else echo "init.sh accepted an accounts secret equal to another login's"; exit 1; fi
echo "init.sh: ok"
