#!/bin/sh
# A1339 (bench and test profiles only): seeds each bench tenant's exposure envelope from the pack's own declared residual_risk_envelope, as the MIGRATION login, through provision_exposure_envelope.
# NOEMA_ENVELOPE_TENANTS (A1343) names the tenants that get one; a provisioned tenant left out has none, which is case 5's revocable-with-no-envelope tenant. The value is read from the pack's limits file and never written here; this script is in no runtime profile and no core code seeds an envelope. Idempotent: an envelope already there with the same
# limit is left alone, one with another limit stops the script. SYNTHETIC.
set -eu
limits="${GW1_LIMITS_FILE:-/limits/governed_write_limits.json}"
die() { echo "seed-envelope: $*" >&2; exit 1; }
[ -f "$limits" ] || die "no limits file"
flat="$(tr -d '\n' < "$limits")"
amount="$(printf '%s' "$flat" | sed -n 's/.*"open_exposure_per_tenant"[^}]*"amount_minor"[[:space:]]*:[[:space:]]*\([0-9]\{1,16\}\).*/\1/p')"
unit="$(printf '%s' "$flat" | sed -n 's/.*"open_exposure_per_tenant"[^}]*"currency"[[:space:]]*:[[:space:]]*"\([A-Z]\{3\}\)".*/\1/p')"
[ -n "$unit" ] && [ -n "$amount" ] || die "the pack declares no open_exposure_per_tenant envelope"
for tenant in ${NOEMA_ENVELOPE_TENANTS:-${NOEMA_TENANTS:-}}; do
  case "$tenant" in ten_[0-9A-Za-z][0-9A-Za-z]*) ;; *) die "'$tenant' is not a tenant ID" ;; esac
  have="$(psql -X -At -v ON_ERROR_STOP=1 -v tenant="$tenant" -v unit="$unit" <<'SQL'
SELECT limit_magnitude FROM exposure_envelope WHERE tenant_id = :'tenant' AND unit = :'unit';
SQL
)"
  if [ -n "$have" ]; then
    [ "$have" = "$amount" ] || die "the envelope of $tenant is already provisioned with another limit"
    continue
  fi
  psql -X -q -v ON_ERROR_STOP=1 -v tenant="$tenant" -v unit="$unit" -v amount="$amount" <<'SQL'
SELECT provision_exposure_envelope(:'tenant', :'unit', :'amount'::bigint);
SQL
  echo "seed-envelope: $tenant $unit provisioned" >&2
done
# A1469 diagnostic (read only): which packs each tenant is bound to, as the core reads them. Tenant IDs and pack refs only; a failed read prints psql's own error and stops nothing.
psql -X -At -F ' ' -c "SELECT tenant_id, pack_ref FROM tenant_pack_set ORDER BY 1, 2" 2>&1 | sed 's/^/seed-envelope: bound /' >&2 || true
