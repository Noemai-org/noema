#!/bin/sh
# Proves secrets_local.sh makes one secret file per emitter login for the tenants and emitters Compose will give postgres: from the shell
# when set there (Compose's rule: the shell wins), otherwise from the compose folder's .env (Codex review of noema#181). Synthetic, temporary.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
fail() { echo "secrets_local.sh: $1"; exit 1; }
run() { # name, .env content (may be empty for no file); the rest of the environment is the caller's
  work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
  cp "$here/secrets_local.sh" "$here/tls_local.sh" "$work/"
  [ -z "$2" ] || printf '%s\n' "$2" > "$work/.env"
  ( cd "$work" && sh secrets_local.sh >/dev/null ) || fail "$1: the script failed"
  ls "$work/secrets/emitter_logins" | sort | tr '\n' ' '
}
unset NOEMA_TENANTS NOEMA_EMITTERS || true
[ "$(run 'no variables anywhere' '')" = "" ] || fail "files were made with no tenants"
[ "$(run 'unquoted .env' 'NOEMA_TENANTS=ten_aa ten_bb')" = "ten_aa__core-edge ten_bb__core-edge " ] || fail "unquoted .env was not read"
[ "$(run 'quoted .env with emitters' '# comment
NOEMA_TENANTS="ten_aa"
NOEMA_EMITTERS='"'"'core-edge core-record'"'"'')" = "ten_aa__core-edge ten_aa__core-record " ] || fail "quoted .env was not read"
[ "$(run 'a similar name and a comment' 'XNOEMA_TENANTS=ten_zz
#NOEMA_TENANTS=ten_yy
NOEMA_TENANTS=ten_aa # trailing')" = "ten_aa__core-edge " ] || fail "a look-alike line was read"
[ "$(NOEMA_TENANTS="ten_cc" run 'shell wins' 'NOEMA_TENANTS=ten_aa')" = "ten_cc__core-edge " ] || fail "the shell did not win over .env"
# Every file differs (a random value each), and a second run keeps the first values.
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
cp "$here/secrets_local.sh" "$here/tls_local.sh" "$work/"
( cd "$work" && NOEMA_TENANTS="ten_aa ten_bb" sh secrets_local.sh >/dev/null && cp secrets/emitter_logins/ten_aa__core-edge first && NOEMA_TENANTS="ten_aa ten_bb" sh secrets_local.sh >/dev/null )
cmp -s "$work/first" "$work/secrets/emitter_logins/ten_aa__core-edge" || fail "a second run changed an existing secret"
[ "$(cat "$work"/secrets/emitter_logins/* | sort -u | wc -l)" = "2" ] || fail "two logins share a secret"
# Trust's two Ed25519 signing seeds (SEC-09, SEC-20) are made, distinct, and kept on a second run.
for f in grant_signing_seed_a grant_signing_seed_b; do
  [ -s "$work/secrets/$f" ] || fail "secrets/$f was not made"
done
[ "$(cat "$work/secrets/grant_signing_seed_a")" != "$(cat "$work/secrets/grant_signing_seed_b")" ] || fail "the two grant keys are the same"
# Only root in the init container reads them, so they are not world-readable (mode 600).
for f in grant_signing_seed_a grant_signing_seed_b; do
  [ "$(stat -c %a "$work/secrets/$f")" = "600" ] || fail "secrets/$f is not mode 600"
done
# The core-trust signing seed (A445; LoadRing reads core-trust.ed25519.<version>.key holding the seed as 64 lower-case hexadecimal characters): made, distinct from the grant keys, mode 600 so only the
# one-shot step that will set its mode and owner reads it, and kept on a second run (a regenerated seed would orphan the public key C1's tenant-init registers).
[ -s "$work/secrets/core_trust_ed25519_seed_1" ] || fail "secrets/core_trust_ed25519_seed_1 was not made"
printf '%s' "$(cat "$work/secrets/core_trust_ed25519_seed_1")" | grep -Eq '^[0-9a-f]{64}$' || fail "the core-trust seed is not 64 lower-case hexadecimal characters"
[ "$(cat "$work/secrets/core_trust_ed25519_seed_1")" != "$(cat "$work/secrets/grant_signing_seed_a")" ] || fail "the core-trust seed is a grant key"
[ "$(stat -c %a "$work/secrets/core_trust_ed25519_seed_1")" = "600" ] || fail "secrets/core_trust_ed25519_seed_1 is not mode 600"
grep -q 'umask 077; python3 -c .*core_trust_ed25519_seed_1' "$here/secrets_local.sh" || fail "the core-trust seed is not written under umask 077 (SR on noema#790): it could be wider than 600 before the chmod"
cp "$work/secrets/core_trust_ed25519_seed_1" "$work/seed.first"
( cd "$work" && sh secrets_local.sh >/dev/null )
cmp -s "$work/seed.first" "$work/secrets/core_trust_ed25519_seed_1" || fail "a second run replaced the core-trust seed"
# The core's other key files (A506): the orchestrator's and the gateway's signing seeds and the input hash key, each 64 lower-case hexadecimal characters (the form the loaders read), mode 600 (a
# one-shot step sets 0400 and the core's owner), all different from each other and from the other keys, written under umask 077, and kept on a second run.
for f in core_workflows_ed25519_seed_1 core_edge_ed25519_seed_1 input_hash_key core_execution_ed25519_seed_1 core_outcome_ed25519_seed_1 core_evidence_ed25519_seed_1 core_explainer_ed25519_seed_1 core_qualification_hmac_1; do
  [ -s "$work/secrets/$f" ] || fail "secrets/$f was not made"
  printf '%s' "$(cat "$work/secrets/$f")" | grep -Eq '^[0-9a-f]{64}$' || fail "secrets/$f is not 64 lower-case hexadecimal characters"
  [ "$(stat -c %a "$work/secrets/$f")" = "600" ] || fail "secrets/$f is not mode 600"
  grep -q "umask 077; python3 -c .*$f" "$here/secrets_local.sh" || fail "secrets/$f is not written under umask 077"
  cp "$work/secrets/$f" "$work/$f.first"
done
[ "$(cat "$work"/secrets/core_workflows_ed25519_seed_1 "$work"/secrets/core_edge_ed25519_seed_1 "$work"/secrets/input_hash_key "$work"/secrets/core_trust_ed25519_seed_1 "$work"/secrets/grant_signing_seed_a "$work"/secrets/core_execution_ed25519_seed_1 "$work"/secrets/core_outcome_ed25519_seed_1 "$work"/secrets/core_evidence_ed25519_seed_1 "$work"/secrets/core_explainer_ed25519_seed_1 "$work"/secrets/core_qualification_hmac_1 | sort -u | wc -l)" = "10" ] || fail "two of the core's keys are the same"
( cd "$work" && sh secrets_local.sh >/dev/null )
for f in core_workflows_ed25519_seed_1 core_edge_ed25519_seed_1 input_hash_key core_execution_ed25519_seed_1 core_outcome_ed25519_seed_1 core_evidence_ed25519_seed_1 core_explainer_ed25519_seed_1 core_qualification_hmac_1; do
  cmp -s "$work/$f.first" "$work/secrets/$f" || fail "a second run replaced secrets/$f"
done
# The migration password's private copy (A536): migrate and tenants-provision hold it, run as the host user that made it, and read it as a regular file of that user at mode 0400 (cmd/migrate refuses
# anything else); postgres keeps reading the mode-644 original. The copy is the same value, made again whenever the original changes, and never printed.
[ -s "$work/secrets/migrator_password_file" ] || fail "secrets/migrator_password_file was not made"
[ "$(stat -c %a "$work/secrets/migrator_password_file")" = "400" ] || fail "secrets/migrator_password_file is not mode 400"
cmp -s "$work/secrets/noema_migrator_password" "$work/secrets/migrator_password_file" || fail "the private copy differs from the migration password"
[ "$(wc -l < "$work/secrets/migrator_password_file")" = "1" ] || fail "the private copy is not one line"
printf '%s\n' "synthetic-rotated-migrator-password-0123456789" > "$work/secrets/noema_migrator_password"
( cd "$work" && sh secrets_local.sh >/dev/null ) || fail "the second run failed"
cmp -s "$work/secrets/noema_migrator_password" "$work/secrets/migrator_password_file" || fail "the private copy was not made again after the original changed"
[ "$(stat -c %a "$work/secrets/migrator_password_file")" = "400" ] || fail "the private copy is not mode 400 after a second run"
# The mTLS material for the core and the model service (noema#555) is made too, kept on a second run, and leaves no CA key behind.
for f in ca.crt model.crt model.key core-client.crt core-client.key model-health.crt model-health.key temporal.crt temporal.key; do
  [ -s "$work/secrets/tls/$f" ] || fail "secrets/tls/$f was not made"
done
[ ! -e "$work/secrets/tls/ca.key" ] || fail "the CA's private key was left behind"
cp "$work/secrets/tls/model.key" "$work/model.key.first"
( cd "$work" && sh secrets_local.sh >/dev/null )
cmp -s "$work/model.key.first" "$work/secrets/tls/model.key" || fail "a second run replaced a complete mTLS set"
rm "$work/secrets/tls/model-health.key"
( cd "$work" && sh secrets_local.sh >/dev/null )
cmp -s "$work/model.key.first" "$work/secrets/tls/model.key" && fail "an incomplete mTLS set was not made again as a whole"
openssl verify -CAfile "$work/secrets/tls/ca.crt" "$work/secrets/tls/model.crt" "$work/secrets/tls/core-client.crt" "$work/secrets/tls/model-health.crt" >/dev/null 2>&1 || fail "the certificates are not signed by the CA"
# A relative target directory works (Codex P1 on noema#568): the files land under it, the CA key is not left behind and no work area remains.
rel="$(mktemp -d)"
( cd "$rel" && sh "$here/tls_local.sh" certs >/dev/null ) || fail "tls_local.sh failed with a relative directory"
for f in ca.crt model.crt model.key core-client.crt core-client.key model-health.crt model-health.key; do
  [ -s "$rel/certs/$f" ] || fail "a relative directory: certs/$f was not made"
done
[ ! -e "$rel/certs/ca.key" ] || fail "a relative directory: the CA's private key was left behind"
[ -z "$(find "$rel" -name 'ca.key' -o -name '.work.*' | head -n 1)" ] || fail "a relative directory: a work area or a CA key remains"
rm -rf "$rel"
# A799: the policy publisher's login secrets are made only when asked, one file per tenant, and kept on a second run; the folder always exists (postgres mounts it).
pw_work="$(mktemp -d)"; cp "$here/secrets_local.sh" "$here/tls_local.sh" "$pw_work/"
( cd "$pw_work" && NOEMA_TENANTS="ten_aa ten_bb" sh secrets_local.sh >/dev/null ) || fail "publisher: the script failed without the setting"
[ -d "$pw_work/secrets/policy_publisher_logins" ] && [ -z "$(ls "$pw_work/secrets/policy_publisher_logins")" ] || fail "publisher: files were made without NOEMA_POLICY_PUBLISHER, or the folder is missing"
( cd "$pw_work" && NOEMA_TENANTS="ten_aa ten_bb" NOEMA_POLICY_PUBLISHER=1 sh secrets_local.sh >/dev/null ) || fail "publisher: the script failed with the setting"
[ "$(ls "$pw_work/secrets/policy_publisher_logins" | tr '\n' ' ')" = "ten_aa ten_bb " ] || fail "publisher: one secret per tenant was not made"
[ "$(cat "$pw_work"/secrets/policy_publisher_logins/ten_aa "$pw_work"/secrets/policy_publisher_logins/ten_bb "$pw_work"/secrets/noema_tenant_login_password | sort -u | wc -l)" = "3" ] || fail "publisher: two of its secrets, or one and the tenant password, are equal"
first="$(cat "$pw_work/secrets/policy_publisher_logins/ten_aa")"
( cd "$pw_work" && NOEMA_TENANTS="ten_aa ten_bb" NOEMA_POLICY_PUBLISHER=1 sh secrets_local.sh >/dev/null )
[ "$(cat "$pw_work/secrets/policy_publisher_logins/ten_aa")" = "$first" ] || fail "publisher: an existing secret was replaced"
rm -rf "$pw_work"
# The ops process's anchor correction secrets (REC-07, A2390d; SYNTHETIC): the Record signing seed (identity core-record: 64 lower-case hexadecimal characters, its own value), and two store identity
# documents (the put-only writer and the read-only reader: the five members of record/anchor.LoadStoreSettings, two different key ids and secrets). Mode 600, kept on a second run, none of them real.
rec_work="$(mktemp -d)"
cp "$here/secrets_local.sh" "$here/tls_local.sh" "$rec_work/"
( cd "$rec_work" && sh secrets_local.sh >/dev/null && cp secrets/core_record_ed25519_seed_1 r1 && cp secrets/anchor_writer_settings w1 && cp secrets/anchor_verifier_settings v1 && sh secrets_local.sh >/dev/null )
for f in core_record_ed25519_seed_1 anchor_writer_settings anchor_verifier_settings; do
  [ -s "$rec_work/secrets/$f" ] || fail "secrets/$f was not made"
  [ "$(stat -c %a "$rec_work/secrets/$f")" = "600" ] || fail "secrets/$f is not mode 600"
done
printf '%s' "$(cat "$rec_work/secrets/core_record_ed25519_seed_1")" | grep -Eq '^[0-9a-f]{64}$' || fail "the Record seed is not 64 lower-case hexadecimal characters"
for other in core_admin_ed25519_seed_1 core_trust_ed25519_seed_1 core_workflows_ed25519_seed_1; do
  [ "$(cat "$rec_work/secrets/core_record_ed25519_seed_1")" != "$(cat "$rec_work/secrets/$other")" ] || fail "the Record seed equals $other"
done
cmp -s "$rec_work/r1" "$rec_work/secrets/core_record_ed25519_seed_1" || fail "a second run changed the Record seed"
cmp -s "$rec_work/w1" "$rec_work/secrets/anchor_writer_settings" || fail "a second run changed the writer identity"
cmp -s "$rec_work/v1" "$rec_work/secrets/anchor_verifier_settings" || fail "a second run changed the reader identity"
python3 -I - "$rec_work/secrets/anchor_writer_settings" "$rec_work/secrets/anchor_verifier_settings" <<'PY' || fail "the store identities are not two valid, different documents"
import json, re, sys
a, b = (json.load(open(p)) for p in sys.argv[1:])
members = {"schema_version", "region", "bucket", "key_id", "secret"}
for d in (a, b):
    assert set(d) == members and all(isinstance(v, str) and v for v in d.values())
    assert d["schema_version"] == "1.0" and re.fullmatch(r"[a-z]{2}(-[a-z]+)+-[0-9]", d["region"]) and re.fullmatch(r"[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]", d["bucket"])
assert a["key_id"] != b["key_id"] and a["secret"] != b["secret"]
PY
rm -rf "$rec_work"
echo "secrets_local.sh: ok"
