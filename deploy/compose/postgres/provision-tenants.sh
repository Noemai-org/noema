#!/bin/sh
# Adds the tenant_login mapping rows for NOEMA_TENANTS, after the migrations have run (DEBT-04 option A). Run it as the migration login (noema_migration_login, never the core's noema_core):
#   NOEMA_TENANTS="ten_aa ten_bb" PGHOST=... PGUSER=noema_migration_login PGPASSWORD=... PGDATABASE=noema deploy/compose/postgres/provision-tenants.sh
# The tenant rows themselves are created by create-tenants.sh, run first as the operator's superuser (the table forces row-level security and no role may insert; migration 0030). It is idempotent: a login that is
# already mapped to the same tenant is left alone; a login mapped to another tenant stops the script.
# It also binds each tenant's packs (A1174, bench): NOEMA_TENANT_PACKS ("<tenant>=<ref>,<ref> ..."), NOEMA_TENANT_LOCALES ("<tenant>=<code> ...", one locale per tenant, no default), and the same
# NOEMA_PACK_SET_ROOT and NOEMA_PACK_SET_MANIFESTS ("<ref>=<path under the ref's mount> ...") the core reads. Each pair is bound with bind_tenant_pack(tenant, ref, the SHA-256 of that manifest,
# the tenant's locale). A pair already bound with the same hash and locale is left alone; one bound with another hash or locale stops the script. A setting out of form stops it before any connection.
# It also gives each tenant its class (TRU-22, migration 0203): NOEMA_TENANT_CLASSES ("<tenant>=REAL|SYNTHETIC ..."), written with tenant_class_set(tenant, class), which only this migrating role may call. GOVERNED on
# a real tenant needs a committed capability evidence record, so the class is the one thing an operator must not be able to set: a tenant not named is real, a class is never changed once set, and a class that
# differs from the one stored stops the script.
set -eu
# Compose reads its .env for interpolation and does not export it to this shell, so a list set only there would be missed (Codex review of noema#181):
# read the same values the same way secrets_local.sh does. A variable set in the shell wins over .env, as in Compose. NOEMA_ENV_FILE overrides the path.
envfile="${NOEMA_ENV_FILE:-$(cd "$(dirname "$0")/.." && pwd)/.env}"
dotenv() {
  [ -f "$envfile" ] || return 0
  val="$(sed -n "s/^$1=//p" "$envfile" | tail -n 1)"
  case "$val" in
    \"*) val="${val#\"}"; val="${val%%\"*}" ;;
    \'*) val="${val#\'}"; val="${val%%\'*}" ;;
    *) val="$(printf '%s' "$val" | sed 's/[[:space:]]*#.*$//')" ;;
  esac
  printf '%s' "$val"
}
NOEMA_TENANTS="${NOEMA_TENANTS-$(dotenv NOEMA_TENANTS)}"
NOEMA_EMITTERS="${NOEMA_EMITTERS-$(dotenv NOEMA_EMITTERS)}"
NOEMA_TENANT_PACKS="${NOEMA_TENANT_PACKS-$(dotenv NOEMA_TENANT_PACKS)}"
NOEMA_TENANT_LOCALES="${NOEMA_TENANT_LOCALES-$(dotenv NOEMA_TENANT_LOCALES)}"
NOEMA_PACK_SET_ROOT="${NOEMA_PACK_SET_ROOT-$(dotenv NOEMA_PACK_SET_ROOT)}"
NOEMA_PACK_SET_MANIFESTS="${NOEMA_PACK_SET_MANIFESTS-$(dotenv NOEMA_PACK_SET_MANIFESTS)}"
NOEMA_TENANT_CLASSES="${NOEMA_TENANT_CLASSES-$(dotenv NOEMA_TENANT_CLASSES)}"
echo "provision: tenants: ${NOEMA_TENANTS:-none}; emitters: ${NOEMA_EMITTERS:-core-edge}" >&2
die() { echo "provision: $*" >&2; exit 1; }
# The binds, one "<tenant> <ref> <hash> <locale>" line each, worked out and checked before any connection.
binds=""
if [ -n "$NOEMA_TENANT_PACKS" ]; then
  [ -n "$NOEMA_PACK_SET_ROOT" ] || die "NOEMA_TENANT_PACKS needs NOEMA_PACK_SET_ROOT"
  for pair in $NOEMA_TENANT_PACKS; do
    case "$pair" in *=*) ;; *) die "'$pair' is not <tenant>=<ref>[,<ref>]" ;; esac
    tenant="${pair%%=*}"; refs="${pair#*=}"
    case " ${NOEMA_TENANTS:-} " in *" $tenant "*) ;; *) die "'$tenant' has packs but is not in NOEMA_TENANTS" ;; esac
    locale=""
    for l in $NOEMA_TENANT_LOCALES; do
      if [ "${l%%=*}" = "$tenant" ]; then locale="${l#*=}"; fi
    done
    case "$locale" in
      [a-z][a-z] | [a-z][a-z][a-z] | [a-z][a-z]-[A-Z][A-Z] | [a-z][a-z][a-z]-[A-Z][A-Z]) ;;
      *) die "the tenant $tenant has no locale in NOEMA_TENANT_LOCALES, or one that is not a language code" ;;
    esac
    seen=","
    for ref in $(printf '%s' "$refs" | tr ',' ' '); do
      printf '%s' "$ref" | grep -Eq '^[a-z][a-z0-9_]*@[1-9][0-9]{0,8}$' || die "'$ref' is not a pack ref"
      case "$seen" in *",$ref,"*) die "the tenant $tenant names $ref twice" ;; esac
      seen="$seen$ref,"
      path=""
      for m in $NOEMA_PACK_SET_MANIFESTS; do
        if [ "${m%%=*}" = "$ref" ]; then path="${m#*=}"; fi
      done
      case "$path" in "" | /* | *..*) die "the pack $ref has no manifest path in NOEMA_PACK_SET_MANIFESTS, or one that leaves its mount" ;; esac
      [ -f "$NOEMA_PACK_SET_ROOT/$ref/$path" ] || die "the manifest of $ref is not at its path under NOEMA_PACK_SET_ROOT"
      hash="sha256:$(sha256sum "$NOEMA_PACK_SET_ROOT/$ref/$path" | cut -d' ' -f1)"
      echo "provision: bind $tenant $ref $hash locale $locale" >&2
      binds="$binds$tenant $ref $hash $locale
"
    done
  done
fi
# The classes, one "<tenant> <CLASS>" line each, checked before any connection.
classes=""
if [ -n "$NOEMA_TENANT_CLASSES" ]; then
  seen=","
  for pair in $NOEMA_TENANT_CLASSES; do
    case "$pair" in *=*) ;; *) die "'$pair' is not <tenant>=<class>" ;; esac
    tenant="${pair%%=*}"; class="${pair#*=}"
    case " ${NOEMA_TENANTS:-} " in *" $tenant "*) ;; *) die "'$tenant' has a class but is not in NOEMA_TENANTS" ;; esac
    case "$class" in REAL | SYNTHETIC) ;; *) die "the class of $tenant is not REAL or SYNTHETIC" ;; esac
    case "$seen" in *",$tenant,"*) die "the tenant $tenant is given a class twice" ;; esac
    seen="$seen$tenant,"
    echo "provision: class $tenant $class" >&2
    classes="$classes$tenant $class
"
  done
fi
[ -z "${PROVISION_DRY_RUN:-}" ] || exit 0
for tenant in ${NOEMA_TENANTS:-}; do
  case "$tenant" in
    ten_[0-9A-Za-z][0-9A-Za-z]*) ;;
    *) echo "provision: '$tenant' is not a tenant ID" >&2; exit 1 ;;
  esac
  for pair in trust_rw:trust execution_rw:execution outcome_rw:outcome evidence_rw:evidence orchestrator_rw:orchestrator record_read:record_read; do
    group="${pair%%:*}"; power="${pair##*:}"
    psql -v ON_ERROR_STOP=1 -v role="${group}__${tenant}" -v power="$power" -v tenant="$tenant" <<'SQL'
SELECT CASE
  WHEN EXISTS (SELECT 1 FROM tenant_login WHERE login_role = :'role' AND tenant_id = :'tenant' AND power = :'power') THEN NULL
  ELSE provision_tenant_login(:'role', :'power', :'tenant') END;
SQL
  done
done
# The policy publisher's own login (A799, bench only): policy_publisher__<tenant>, bound to the tenant as an admin emitter login, because the operations path alone publishes a policy (SEC-04, A1963, migration 0222).
if [ -n "${NOEMA_POLICY_PUBLISHER:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    psql -v ON_ERROR_STOP=1 -v role="policy_publisher__${tenant}" -v tenant="$tenant" <<'SQL'
SELECT CASE
  WHEN EXISTS (SELECT 1 FROM tenant_login WHERE login_role = :'role' AND tenant_id = :'tenant' AND emitter = 'admin') THEN NULL
  ELSE provision_emitter_login(:'role', :'tenant', 'admin') END;
SQL
  done
fi
# The console's login (UI-08, A2028, bench and any tenant that has a console): console_read__<tenant>, mapped to the tenant with the power console_read (migration 0100).
if [ -n "${NOEMA_CONSOLE_LOGINS:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    psql -v ON_ERROR_STOP=1 -v role="console_read__${tenant}" -v tenant="$tenant" <<'SQL'
SELECT CASE
  WHEN EXISTS (SELECT 1 FROM tenant_login WHERE login_role = :'role' AND tenant_id = :'tenant' AND power = 'console_read') THEN NULL
  ELSE provision_tenant_login(:'role', 'console_read', :'tenant') END;
SQL
  done
fi
# The logins of emitters that are not powers (DEBT-07): record_emitter__<tenant>__<emitter>, bound with provision_emitter_login.
for tenant in ${NOEMA_TENANTS:-}; do
  for emitter in ${NOEMA_EMITTERS:-core-edge}; do
    psql -v ON_ERROR_STOP=1 -v role="record_emitter__${tenant}__${emitter}" -v tenant="$tenant" -v emitter="$emitter" <<'SQL'
SELECT CASE
  WHEN EXISTS (SELECT 1 FROM tenant_login WHERE login_role = :'role' AND tenant_id = :'tenant' AND emitter = :'emitter') THEN NULL
  ELSE provision_emitter_login(:'role', :'tenant', :'emitter') END;
SQL
  done
done
# The tenants' pack sets (A1174): bind_tenant_pack(tenant, ref, manifest hash, locale), as the migration login. A binding is never rewritten, so a pair already bound is compared and left alone.
printf '%s' "$binds" | while read -r tenant ref hash locale; do
  [ -n "$tenant" ] || continue
  bound="$(psql -X -At -v ON_ERROR_STOP=1 -v tenant="$tenant" -v ref="$ref" <<'SQL'
SELECT manifest_sha256 || ' ' || coalesce(locale, '') FROM tenant_pack_set WHERE tenant_id = :'tenant' AND pack_ref = :'ref';
SQL
)"
  if [ "$bound" = "$hash $locale" ]; then continue; fi
  [ -z "$bound" ] || die "the pack $ref of $tenant is already bound with another manifest or locale"
  psql -X -q -v ON_ERROR_STOP=1 -v tenant="$tenant" -v ref="$ref" -v hash="$hash" -v locale="$locale" <<'SQL'
SELECT bind_tenant_pack(:'tenant', :'ref', :'hash', :'locale');
SQL
done
# The tenants' classes (TRU-22): tenant_class_set(tenant, class), as the migration login. A class is never rewritten, so one already set is compared and left alone.
printf '%s' "$classes" | while read -r tenant class; do
  [ -n "$tenant" ] || continue
  have="$(psql -X -At -v ON_ERROR_STOP=1 -v tenant="$tenant" <<'SQL'
SELECT class FROM tenant_class WHERE tenant_id = :'tenant';
SQL
)"
  if [ "$have" = "$class" ]; then continue; fi
  [ -z "$have" ] || die "the class of $tenant is already set to another value"
  psql -X -q -v ON_ERROR_STOP=1 -v tenant="$tenant" -v class="$class" <<'SQL'
SELECT tenant_class_set(:'tenant', :'class');
SQL
done
