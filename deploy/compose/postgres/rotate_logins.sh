#!/bin/sh
# SEC-15 / DEBT-13 (A2323; Codex on noema#1922): move an EXISTING data volume off the one shared tenant-login password onto the per-login secrets (power_logins/<group>__<tenant>).
# init.sh runs only on an empty volume, so a volume made before SEC-15 keeps the shared password on every tenant and power login. This is the operator's way off it, with no volume reset.
#
#   check   Probes every login with the retired shared password and with its own secret. Exit 0 only when no login takes the shared password and every login takes its own secret.
#           Exit 3 = REFUSED: at least one login still takes the shared password (the logins are named, never a secret). Exit 5 = a login takes neither (not yet rotated, or broken). Exit 4 = the retired
#           password is not in the secrets folder, so nothing can be proved; it fails closed.
#   apply   Validates every secret first (exit 2, nothing changed), then sets all logins' passwords in ONE transaction: all or nothing. Only the password changes; membership and attributes do not.
#           Rollback: apply is a transaction, so a failure changes nothing. To undo a finished rotation, put the retired file's value back as each login's secret and run apply again.
#
# Environment: NOEMA_SECRETS_DIR (default /run/secrets), NOEMA_TENANTS, NOEMA_PROBE_DB (default noema), and the usual PG* variables; apply runs as the superuser named by POSTGRES_USER (default postgres).
# Passwords reach psql on its standard input, never its arguments. A refusal names a login or a file, never a value. SYNTHETIC data only in the tests.
set -eu
mode="${1:-}"
secrets="${NOEMA_SECRETS_DIR:-/run/secrets}"
db="${NOEMA_PROBE_DB:-noema}"
groups="trust_rw execution_rw outcome_rw evidence_rw orchestrator_rw record_read"
retired_file="$secrets/noema_tenant_login_password"
pattern='^[A-Za-z0-9._~-]{16,}$'
export PGCONNECT_TIMEOUT="${PGCONNECT_TIMEOUT:-10}"

# SR2 on noema#1922, finding 2: a tenant list that is empty or unset probes and rotates nothing, so it must never read as success. Only the listed tenants are ever probed (a tenant not listed is not checked).
case "$mode" in check|apply)
  [ -n "$(printf '%s' "${NOEMA_TENANTS:-}" | tr -d '[:space:]')" ] || { echo "rotate_logins: NOEMA_TENANTS is empty or unset; no login would be probed or changed" >&2; exit 2; } ;;
esac

retired=""
[ -f "$retired_file" ] && retired="$(cat "$retired_file")"

probe() { # login password
  PGPASSWORD="$2" psql -X -q -tA -w -U "$1" -d "$db" -c "select 1" >/dev/null 2>&1
}

case "$mode" in
  check)
    [ -n "$retired" ] || { echo "rotate_logins: the retired shared password is not in $secrets, so check cannot prove that no login still takes it" >&2; exit 4; }
    shared=0; pending=0
    for tenant in ${NOEMA_TENANTS:-}; do
      for group in $groups; do
        login="${group}__${tenant}"
        if probe "$login" "$retired"; then
          echo "rotate_logins: REFUSED: $login still takes the retired shared password"
          shared=1
          continue
        fi
        f="$secrets/power_logins/$login"
        if [ -s "$f" ] && probe "$login" "$(cat "$f")"; then :; else
          echo "rotate_logins: $login takes neither the shared password nor its own secret ($f)"
          pending=1
        fi
      done
    done
    [ "$shared" = "0" ] || exit 3
    [ "$pending" = "0" ] || exit 5
    echo "rotate_logins: no shared credential remains; every login takes only its own secret"
    ;;
  apply)
    seen="$retired"
    for other in noema_core_password temporal_password noema_migrator_password noema_verify_password evidence_verify_password postgres_superuser_password; do
      [ -f "$secrets/$other" ] && seen="$(printf '%s\n%s' "$seen" "$(cat "$secrets/$other")")"
    done
    sql="$(mktemp)"; trap 'rm -f "$sql"' EXIT
    echo "BEGIN;" > "$sql"
    for tenant in ${NOEMA_TENANTS:-}; do
      for group in $groups; do
        login="${group}__${tenant}"
        f="$secrets/power_logins/$login"
        [ -f "$f" ] && [ -s "$f" ] || { echo "rotate_logins: the login $login has no secret file of its own ($f)" >&2; exit 2; }
        pw="$(cat "$f")"
        # SR2 on noema#1922, finding 1: grep matches per line, so a valid first line hid SQL on the next. Refuse any secret holding a line break, then match the whole value.
        [ "$(printf '%s' "$pw" | wc -l)" = "0" ] && [ "$(wc -l < "$f")" -le 1 ] || { echo "rotate_logins: the secret of $login holds a line break ($f)" >&2; exit 2; }
        printf '%s' "$pw" | grep -Eq "$pattern" || { echo "rotate_logins: the secret of $login is not 16 or more of A-Za-z0-9._~- ($f)" >&2; exit 2; }
        if printf '%s\n' "$seen" | grep -Fxq -- "$pw"; then echo "rotate_logins: the secret of $login equals another secret ($f)" >&2; exit 2; fi
        seen="$(printf '%s\n%s' "$seen" "$pw")"
        printf 'ALTER ROLE "%s" PASSWORD '"'"'%s'"'"';\n' "$login" "$pw" >> "$sql"
      done
    done
    echo "COMMIT;" >> "$sql"
    # One session, one transaction, stop at the first error: a login that does not exist rolls every other change back.
    psql -v ON_ERROR_STOP=1 -X -q -U "${POSTGRES_USER:-postgres}" -d postgres -f "$sql" >/dev/null 2>"$sql.err" || { echo "rotate_logins: apply failed and changed nothing: $(sed -e 's/PASSWORD.*//' "$sql.err" | head -3)" >&2; rm -f "$sql.err"; exit 1; }
    rm -f "$sql.err"
    echo "rotate_logins: applied; run check to prove that no shared credential remains"
    ;;
  *)
    echo "usage: rotate_logins.sh check|apply" >&2; exit 64 ;;
esac
