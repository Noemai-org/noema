#!/bin/sh
# SEC-15 / DEBT-13 (A2323; Codex on noema#1922): a volume made before the per-login secrets keeps the ONE shared password on every tenant and power login, and init.sh never runs again on it.
# rotate_logins.sh is the operator's way off that password without destroying the volume. This test builds the OLD layout on a throwaway cluster (twelve logins, one shared password), then proves:
#   - `check` REFUSES while any login still accepts the shared password (exit 3), naming logins, never a secret;
#   - `apply` refuses bad secrets before it changes anything (exit 2), and a failure half way rolls EVERY login back (all or nothing: the old password still opens all twelve);
#   - after `apply` each login opens with its own secret and with no other, the shared password opens none, and `check` passes;
#   - privileges are the same before and after (same members, same attributes, nobody is a member of noema_migrator);
#   - a second run changes nothing, and a login put back on the shared password is found by `check`;
#   - `check` cannot prove anything without the retired password to probe with (exit 4), and fails closed;
#   - an empty tenant list is exit 2 for both `check` and `apply` (nothing probed is never a clean bill), and a secret with an embedded newline is refused whole, never run as SQL (SR2 on noema#1922).
# `--mutants` plants each fault in a COPY of the script and requires this suite to fail on every one (A2323). Needs PostgreSQL's server binaries and an unprivileged user (initdb refuses root).
# SYNTHETIC passwords, a temporary directory, no secret.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
pg_bin="${PG_BIN:-$(dirname "$(command -v initdb 2>/dev/null || ls /usr/lib/postgresql/*/bin/initdb | tail -1)")}"
mode="${1:-suite}"
script="${ROTATE_SCRIPT:-$here/rotate_logins.sh}"
work="$(mktemp -d)"
trap '"$pg_bin/pg_ctl" -D "$work/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
groups="trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read"

if [ "$mode" = "--mutants" ]; then
  # Each mutant is a sed over a copy of the script; the suite must fail (non-zero) on it. A mutant the suite lets through is a check that cannot fail.
  mut="$work/mutants"; mkdir -p "$mut"
  caught=0; total=0
  run_mutant() { # name sed-expression
    total=$((total + 1))
    sed -e "$2" "$here/rotate_logins.sh" > "$mut/$1.sh"
    if cmp -s "$here/rotate_logins.sh" "$mut/$1.sh"; then echo "mutant $1 changed nothing: the sed does not match the script"; exit 1; fi
    if ROTATE_SCRIPT="$mut/$1.sh" sh "$here/test_rotate_logins.sh" suite >"$work/m.out" 2>&1; then echo "SURVIVED $1"; tail -3 "$work/m.out"; exit 1; fi
    caught=$((caught + 1)); echo "caught $1: $(tail -1 "$work/m.out")"
  }
  run_mutant autocommit-not-all-or-nothing 's/echo "BEGIN;"/:/'
  run_mutant skips-one-group 's/ record_read"/"/'
  run_mutant check-does-not-refuse-a-shared-login 's/shared=1/shared=0/'
  run_mutant apply-does-not-validate-the-pattern 's/^        printf .%s. "\$pw" | grep -Eq "\$pattern" .*$/        :/'
  run_mutant apply-allows-a-line-break 's/^        \[ "\$(printf .%s. "\$pw" | wc -l)" = "0" \].*$/        :/'
  run_mutant empty-tenant-list-is-success 's/\[ -n "\$(printf .%s. "\${NOEMA_TENANTS:-}"/[ -n "x$(printf "%s" "${NOEMA_TENANTS:-}"/'
  run_mutant prints-the-secret 's/^        pw="\$(cat "\$f")"$/        pw="$(cat "$f")"; echo "pw=$pw" >\&2/'
  run_mutant check-passes-when-a-login-is-pending 's/pending=1/pending=0/'
  run_mutant no-retired-file-passes 's/exit 4/exit 0/'
  echo "rotate_logins mutants: $caught of $total caught"
  [ "$caught" = "$total" ]
  exit 0
fi

[ -f "$script" ] || { echo "rotate_logins.sh is not there ($script)"; exit 1; }
mkdir -p "$work/secrets/power_logins" "$work/secrets/emitter_logins"
for n in noema_core_password temporal_password noema_migrator_password noema_verify_password evidence_verify_password; do echo "synthetic-service-secret-$n" > "$work/secrets/$n"; done
shared="synthetic-the-one-shared-tenant-login-password"
echo "$shared" > "$work/secrets/noema_tenant_login_password"
for t in ten_aa ten_bb; do for g in $groups; do echo "synthetic-power-login-secret-${g}__${t}" > "$work/secrets/power_logins/${g}__${t}"; done; done
"$pg_bin/initdb" -D "$work/data" -U postgres --auth=trust >/dev/null
printf 'local all postgres trust\nlocal all all scram-sha-256\n' > "$work/data/pg_hba.conf"
port=54331
"$pg_bin/pg_ctl" -D "$work/data" -o "-p $port -k $work -c listen_addresses=''" -l "$work/log" -w start >/dev/null
export NOEMA_PROBE_DB=postgres PGHOST="$work" PGPORT="$port" POSTGRES_USER=postgres NOEMA_SECRETS_DIR="$work/secrets" NOEMA_TENANTS="ten_aa ten_bb"
sql() { psql -X -q -tA -U postgres -d postgres -c "$1"; }

# The OLD volume, as init.sh made it before SEC-15: the group roles, the migrator, and one login per group and tenant, every one with the SAME password.
sql "CREATE ROLE noema_migrator NOLOGIN" >/dev/null
for g in $groups; do sql "CREATE ROLE $g NOLOGIN" >/dev/null; done
for t in ten_aa ten_bb; do for g in $groups; do
  sql "CREATE ROLE \"${g}__${t}\" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '$shared' IN ROLE $g" >/dev/null
done; done

login_ok() { PGPASSWORD="$2" psql -X -q -tA -w -U "$1" -d postgres -c "select 1" >/dev/null 2>&1; }
all_logins() { for t in ten_aa ten_bb; do for g in $groups; do echo "${g}__${t}"; done; done; }
no_secret() { case "$1" in *synthetic-*) echo "the output printed a secret: $2"; exit 1 ;; esac; }
privileges() { sql "select string_agg(r.rolname || ':' || r.rolsuper || r.rolcreatedb || r.rolcreaterole || r.rolreplication || r.rolbypassrls || r.rolcanlogin || ':' || coalesce((select string_agg(g.rolname, ',' order by g.rolname) from pg_auth_members m join pg_roles g on g.oid = m.roleid where m.member = r.oid), ''), E'\n' order by r.rolname) from pg_roles r where r.rolname !~ '^pg_' and r.rolname <> 'postgres'"; }
run() { sh "$script" "$@" 2>&1; }

# 1. The old volume: check REFUSES (exit 3), names every login that still takes the shared password, prints no secret.
set +e; out="$(run check)"; rc=$?; set -e
[ "$rc" = "3" ] || { echo "check on the old volume exited $rc, want 3: $out"; exit 1; }
for l in $(all_logins); do case "$out" in *"$l"*) ;; *) echo "check did not name $l"; exit 1 ;; esac; done
no_secret "$out" "check on the old volume"
before="$(privileges)"
for l in $(all_logins); do login_ok "$l" "$shared" || { echo "setup: $l does not take the shared password"; exit 1; }; done

# 2. Without the retired password there is nothing to probe with: check cannot prove "no shared credential remains" and fails closed (exit 4).
mv "$work/secrets/noema_tenant_login_password" "$work/retired.keep"
set +e; out="$(run check)"; rc=$?; set -e
[ "$rc" = "4" ] || { echo "check without the retired password exited $rc, want 4: $out"; exit 1; }
mv "$work/retired.keep" "$work/secrets/noema_tenant_login_password"

# 2b. An empty or unset tenant list probes nothing: check and apply both refuse (exit 2) instead of printing a clean bill or writing an empty transaction (SR2 on noema#1922, finding 2).
for tenants in "" "   "; do
  set +e; out="$(NOEMA_TENANTS="$tenants" run check)"; rc=$?; set -e
  [ "$rc" = "2" ] || { echo "check with no tenants exited $rc, want 2: $out"; exit 1; }
  case "$out" in *"no shared credential remains"*) echo "check with no tenants said that no shared credential remains"; exit 1 ;; esac
  set +e; out="$(NOEMA_TENANTS="$tenants" run apply)"; rc=$?; set -e
  [ "$rc" = "2" ] || { echo "apply with no tenants exited $rc, want 2: $out"; exit 1; }
  case "$out" in *applied*) echo "apply with no tenants said it applied"; exit 1 ;; esac
done
set +e; out="$(env -u NOEMA_TENANTS sh "$script" check 2>&1)"; rc=$?; set -e
[ "$rc" = "2" ] || { echo "check with NOEMA_TENANTS unset exited $rc, want 2: $out"; exit 1; }

# 3. apply refuses bad secrets BEFORE it changes a login (exit 2): a missing file, a bare newline, a short word, a secret equal to the shared one, two logins with one secret.
refuses() { # name; secrets directory $work/bad
  set +e; out="$(NOEMA_SECRETS_DIR="$work/bad" run apply)"; rc=$?; set -e
  [ "$rc" = "2" ] || { echo "apply accepted ($rc): $1: $out"; exit 1; }
  no_secret "$out" "apply refusing: $1"
  for l in $(all_logins); do login_ok "$l" "$shared" || { echo "apply changed $l while refusing: $1"; exit 1; }; done
  [ "$(sql "select count(*) from pg_roles where rolname = 'injected'")" = "0" ] || { echo "apply ran a secret as SQL while refusing: $1"; exit 1; }
}
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; rm "$work/bad/power_logins/trust_rw__ten_bb"; refuses "a missing secret"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; printf '\n' > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a bare newline"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; printf "synthetic-longlonglongline1\nx'; CREATE ROLE injected SUPERUSER; --\n" > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a valid first line with SQL after an embedded newline"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; echo "password" > "$work/bad/power_logins/trust_rw__ten_aa"; refuses "a short word"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_tenant_login_password" "$work/bad/power_logins/outcome_rw__ten_aa"; refuses "a secret equal to the shared password"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/power_logins/trust_rw__ten_aa" "$work/bad/power_logins/trust_rw__ten_bb"; refuses "one secret for two logins"
rm -rf "$work/bad"; cp -r "$work/secrets" "$work/bad"; cp "$work/bad/noema_core_password" "$work/bad/power_logins/evidence_rw__ten_aa"; refuses "a secret equal to the core's"

# 4. A failure half way rolls EVERY login back: one login does not exist (dropped), so its ALTER fails after others were altered. The ones that were there still take the shared password, and none takes its new secret.
sql 'DROP ROLE "record_read__ten_bb"' >/dev/null
set +e; out="$(run apply)"; rc=$?; set -e
[ "$rc" != "0" ] || { echo "apply succeeded with a login missing: $out"; exit 1; }
no_secret "$out" "a failed apply"
for l in $(all_logins | grep -v '^record_read__ten_bb$'); do
  login_ok "$l" "$shared" || { echo "a failed apply left $l changed: its shared password no longer works (not all or nothing)"; exit 1; }
  login_ok "$l" "synthetic-power-login-secret-$l" && { echo "a failed apply gave $l its new secret (not all or nothing)"; exit 1; }
done
sql "CREATE ROLE \"record_read__ten_bb\" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '$shared' IN ROLE record_read" >/dev/null

# 5. apply on the whole volume: exit 0, each login takes its own secret and no other, and the shared password opens none.
out="$(run apply)" || { echo "apply failed: $out"; exit 1; }
no_secret "$out" "apply"
for l in $(all_logins); do
  login_ok "$l" "synthetic-power-login-secret-$l" || { echo "$l does not take its own secret after apply"; exit 1; }
  login_ok "$l" "$shared" && { echo "the shared password still opens $l after apply"; exit 1; }
  for o in $(all_logins); do [ "$o" = "$l" ] && continue; login_ok "$l" "synthetic-power-login-secret-$o" && { echo "$o's secret opens $l"; exit 1; }; done
done
out="$(run check)" || { echo "check failed after a complete apply: $out"; exit 1; }
case "$out" in *"no shared credential remains"*) ;; *) echo "check did not say that no shared credential remains: $out"; exit 1 ;; esac
no_secret "$out" "check after apply"

# 6. Least privilege: nothing but the passwords changed (same members, same attributes), and no login can reach noema_migrator.
after="$(privileges)"
[ "$before" = "$after" ] || { echo "the rotation changed privileges"; echo "$before" > "$work/b"; echo "$after" > "$work/a"; diff "$work/b" "$work/a" || true; exit 1; }
[ "$(sql "select count(*) from pg_auth_members m join pg_roles r on r.oid = m.member join pg_roles g on g.oid = m.roleid where g.rolname = 'noema_migrator' and r.rolname ~ '__ten_'")" = "0" ] || { echo "a rotated login is a member of noema_migrator"; exit 1; }

# 7. A second apply changes nothing that matters: every login still takes its own secret.
out="$(run apply)" || { echo "a second apply failed: $out"; exit 1; }
for l in $(all_logins); do login_ok "$l" "synthetic-power-login-secret-$l" || { echo "$l lost its secret on a second apply"; exit 1; }; done

# 8. A login put back on the shared password is a mixed credential: check refuses (exit 3) and names exactly that login.
sql "ALTER ROLE \"execution_rw__ten_bb\" PASSWORD '$shared'" >/dev/null
set +e; out="$(run check)"; rc=$?; set -e
[ "$rc" = "3" ] || { echo "check with one login back on the shared password exited $rc, want 3: $out"; exit 1; }
case "$out" in *execution_rw__ten_bb*) ;; *) echo "check did not name execution_rw__ten_bb: $out"; exit 1 ;; esac
case "$out" in *trust_rw__ten_aa*) echo "check named a login that is fine: $out"; exit 1 ;; esac
no_secret "$out" "check with a mixed credential"

# 9. A login that takes neither secret is pending (exit 5), not clean: check never reports success for a login it could not open.
sql "ALTER ROLE \"execution_rw__ten_bb\" PASSWORD 'synthetic-some-other-password-entirely'" >/dev/null
set +e; out="$(run check)"; rc=$?; set -e
[ "$rc" = "5" ] || { echo "check with a login on neither secret exited $rc, want 5: $out"; exit 1; }
echo "rotate_logins: ok"
