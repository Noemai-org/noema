#!/bin/sh
# The provisioning script reads NOEMA_TENANTS and NOEMA_EMITTERS from the compose .env when the shell does not set them (Codex review of noema#181). SYNTHETIC.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
printf 'NOEMA_TENANTS="ten_aa ten_bb"\nNOEMA_EMITTERS=core-edge other # comment\n' > "$work/env"
out="$(unset NOEMA_TENANTS NOEMA_EMITTERS; NOEMA_ENV_FILE="$work/env" PROVISION_DRY_RUN=1 sh "$here/provision-tenants.sh" 2>&1)"
[ "$out" = "provision: tenants: ten_aa ten_bb; emitters: core-edge other" ] || { echo "from .env: got '$out'" >&2; exit 1; }
out="$(NOEMA_TENANTS=ten_cc NOEMA_EMITTERS=core-edge NOEMA_ENV_FILE="$work/env" PROVISION_DRY_RUN=1 sh "$here/provision-tenants.sh" 2>&1)"
[ "$out" = "provision: tenants: ten_cc; emitters: core-edge" ] || { echo "shell wins: got '$out'" >&2; exit 1; }
out="$(unset NOEMA_TENANTS NOEMA_EMITTERS; NOEMA_ENV_FILE="$work/none" PROVISION_DRY_RUN=1 sh "$here/provision-tenants.sh" 2>&1)"
[ "$out" = "provision: tenants: none; emitters: core-edge" ] || { echo "no .env: got '$out'" >&2; exit 1; }
# A1174: the tenants' pack sets. NOEMA_TENANT_PACKS (`<tenant>=<ref>,<ref>`), NOEMA_TENANT_LOCALES (`<tenant>=<code>`), NOEMA_PACK_SET_ROOT and NOEMA_PACK_SET_MANIFESTS (`<ref>=<path under the ref's mount>`)
# say what to bind; each pair is bound with the SHA-256 of its manifest and the tenant's locale. The dry run names each bind and its hash, and refuses a setting out of form before any connection.
mkdir -p "$work/packs/va@1" "$work/packs/vb@2/sub"
printf 'synthetic manifest a' > "$work/packs/va@1/m.json"; printf 'synthetic manifest b' > "$work/packs/vb@2/sub/m.json"
ha="sha256:$(printf 'synthetic manifest a' | sha256sum | cut -d' ' -f1)"; hb="sha256:$(printf 'synthetic manifest b' | sha256sum | cut -d' ' -f1)"
packs() { NOEMA_TENANTS="ten_aa ten_bb" NOEMA_TENANT_PACKS="${P-ten_aa=va@1,vb@2 ten_bb=va@1}" NOEMA_TENANT_LOCALES="${L-ten_aa=yo ten_bb=en-NG}" NOEMA_PACK_SET_ROOT="$work/packs" NOEMA_PACK_SET_MANIFESTS="${M-va@1=m.json vb@2=sub/m.json}" NOEMA_ENV_FILE="$work/none" PROVISION_DRY_RUN=1 sh "$here/provision-tenants.sh" 2>&1; }
out="$(packs)"
want="provision: tenants: ten_aa ten_bb; emitters: core-edge
provision: bind ten_aa va@1 $ha locale yo
provision: bind ten_aa vb@2 $hb locale yo
provision: bind ten_bb va@1 $ha locale en-NG"
[ "$out" = "$want" ] || { echo "pack sets, dry run: got '$out'" >&2; exit 1; }
for bad in "L|ten_aa=yo" "L|ten_aa=yo ten_bb=EN" "L|ten_aa=yo ten_bb=en_NG" "P|ten_aa=va@1,va@1" "P|ten_aa=VA@1" "P|ten_aa=va@1 ten_cc=va@1" "M|va@1=../m.json vb@2=sub/m.json" "M|va@1=/m.json vb@2=sub/m.json" "M|va@1=m.json" "M|va@1=nope.json vb@2=sub/m.json"; do
  name="${bad%%|*}"; val="${bad#*|}"
  if out="$(eval "$name=\$val"; packs)"; then echo "pack sets accepted: $name=$val -> '$out'" >&2; exit 1; fi
done
# TRU-22 (REQ-TRU-017, REQ-SEC-004): the class of each tenant, real or synthetic, is provisioning data that only this script (the migrating role) writes: GOVERNED on a real tenant needs a committed evidence record, so a tenant must
# never be able to make itself synthetic. NOEMA_TENANT_CLASSES (`<tenant>=REAL|SYNTHETIC`) says which; a tenant not named is real. The dry run names each class, and a setting out of form stops the script before any connection.
classes() { NOEMA_TENANTS="ten_aa ten_bb" NOEMA_TENANT_CLASSES="${C-ten_aa=SYNTHETIC ten_bb=REAL}" NOEMA_ENV_FILE="$work/none" PROVISION_DRY_RUN=1 sh "$here/provision-tenants.sh" 2>&1; }
out="$(classes)"
want="provision: tenants: ten_aa ten_bb; emitters: core-edge
provision: class ten_aa SYNTHETIC
provision: class ten_bb REAL"
[ "$out" = "$want" ] || { echo "classes, dry run: got '$out'" >&2; exit 1; }
out="$(C= classes)"
[ "$out" = "provision: tenants: ten_aa ten_bb; emitters: core-edge" ] || { echo "no classes: got '$out'" >&2; exit 1; }
for bad in "ten_aa=synthetic" "ten_aa=SYNTHETIC ten_aa=REAL" "ten_aa=OTHER" "ten_zz=SYNTHETIC" "ten_aa" "=SYNTHETIC" "ten_aa=SYNTHETIC,REAL" "ten_aa=SYNTHETIC;x"; do
  if out="$(C=$bad classes)"; then echo "classes accepted: '$bad' -> '$out'" >&2; exit 1; fi
done
# the class is never taken from the environment of a runtime login: no other file calls the function that sets it
found2="$(cd "$(cd "$here/../../.." && pwd)" && find . \( -name .git -o -name node_modules \) -prune -o -type f ! -name '*_test.go' ! -name 'test_*.sh' ! -name '*.md' ! -name '*.sql' -print0 | xargs -0 grep -l 'tenant_class_set' | sort)"
[ "$found2" = "./deploy/compose/postgres/provision-tenants.sh" ] || { echo "files that set a tenant class: '$found2'" >&2; exit 1; }
# SEC-08 (noema#716 ruling A353): create-tenants.sh, run by the operator's superuser, reads the same two settings the same way and says what it would do.
out="$(unset NOEMA_TENANTS; NOEMA_ENV_FILE="$work/env" PROVISION_DRY_RUN=1 sh "$here/create-tenants.sh" 2>&1)"
[ "$out" = "create-tenants: tenants: ten_aa ten_bb" ] || { echo "create-tenants from .env: got '$out'" >&2; exit 1; }
out="$(NOEMA_TENANTS=ten_cc NOEMA_ENV_FILE="$work/env" PROVISION_DRY_RUN=1 sh "$here/create-tenants.sh" 2>&1)"
[ "$out" = "create-tenants: tenants: ten_cc" ] || { echo "create-tenants, shell wins: got '$out'" >&2; exit 1; }
if out="$(NOEMA_TENANTS='ten_aa x' NOEMA_ENV_FILE="$work/none" PROVISION_DRY_RUN=1 sh "$here/create-tenants.sh" 2>&1)"; then echo "create-tenants accepted 'x' as a tenant ID" >&2; exit 1; fi
# No secret on a command line: the script takes its connection from the libpq environment and never sets or passes a password.
if grep -nE 'PGPASSWORD|PGPASSFILE|--password|-W ' "$here/create-tenants.sh"; then echo "create-tenants.sh handles a password itself" >&2; exit 1; fi
# Nothing but create-tenants.sh creates a tenant row outside the tests (tenant forces row-level security with no INSERT policy, migration 0030): a second creator would be a second path.
root="$(cd "$here/../../.." && pwd)"
# find and xargs, not grep -r with --exclude options: the CI image's grep is a BusyBox one that has none of them.
found="$(cd "$root" && find . \( -name .git -o -name node_modules \) -prune -o -type f ! -name '*_test.go' ! -name 'test_*.sh' ! -name '*.md' -print0 | xargs -0 grep -liE 'insert[[:space:]]+into[[:space:]]+(public\.)?tenant([[:space:]]|\()' | sort)"
[ "$found" = "./deploy/compose/postgres/create-tenants.sh" ] || { echo "files that create a tenant row: '$found'" >&2; exit 1; }
echo "provision env: ok"
