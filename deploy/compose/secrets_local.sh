#!/bin/sh
# Creates local-only secret files if they are missing. The folder is git-ignored (OD-P-22).
# Values are random and never printed.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
dir="$here/secrets"
mkdir -p "$dir"
chmod 700 "$dir"
for name in postgres_superuser_password noema_core_password temporal_password noema_migrator_password noema_verify_password noema_verify_result_password evidence_verify_password noema_tenant_login_password; do
  if [ ! -s "$dir/$name" ]; then
    python3 -c 'import secrets; print(secrets.token_hex(24))' > "$dir/$name"
  fi
  chmod 644 "$dir/$name"
done

# The migration password's private copy (A536). migrate and tenants-provision hold the migration password, run as the host user that makes these files, and read it as a regular file of that user at
# mode 0400 (cmd/migrate refuses any other mode or owner). The mode-644 original stays for postgres, which reads it as its own user. Same value, made again on every run so the two cannot differ, never printed.
rm -f "$dir/migrator_password_file"
( umask 077; cp "$dir/noema_migrator_password" "$dir/migrator_password_file" )
chmod 400 "$dir/migrator_password_file"

# The value of NAME in the .env next to this script, by Compose's rules: KEY=value, matching quotes removed, a " #" comment ends an unquoted value.
# The last line wins. Nothing in the file is executed.
dotenv() {
  [ -f "$here/.env" ] || return 0
  val="$(sed -n "s/^$1=//p" "$here/.env" | tail -n 1)"
  case "$val" in
    \"*) val="${val#\"}"; val="${val%%\"*}" ;;
    \'*) val="${val#\'}"; val="${val%%\'*}" ;;
    *) val="$(printf '%s' "$val" | sed 's/[[:space:]]*#.*$//')" ;;
  esac
  printf '%s' "$val"
}
# Compose's rule: a variable set in the shell wins over .env. These are the values Compose will give the postgres service.
NOEMA_TENANTS="${NOEMA_TENANTS-$(dotenv NOEMA_TENANTS)}"
NOEMA_EMITTERS="${NOEMA_EMITTERS-$(dotenv NOEMA_EMITTERS)}"

# Trust's two Ed25519 signing seeds (SEC-09, SEC-20): random, distinct, kept if present, never printed. A seed is 32 random bytes in hex (the form trust/grants/trustkey reads as trust.ed25519.<version>.key); a rotation adds the new seed beside the old one.
for name in grant_signing_seed_a grant_signing_seed_b; do
  if [ ! -s "$dir/$name" ]; then
    python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/$name"
  fi
  chmod 600 "$dir/$name"
done

# The core-trust signing seed (A445, interim): the Ed25519 seed of the identity `core-trust`, 32 random bytes as 64 lower-case hexadecimal characters, the form execution/signing.LoadRing reads from
# core-trust.ed25519.<version>.key (mode 0400, owned by the reading process: a one-shot step sets that, as for the grant keys). Version 1 only; a rotation adds version 2 beside it. Kept if present, never
# printed. C1's tenant-init registers the PUBLIC key in signing_key; nothing here derives or prints it.
if [ ! -s "$dir/core_trust_ed25519_seed_1" ]; then
  # umask 077 in a subshell: the file is created at 0600 and is never wider, not even before the chmod below (SR on noema#790).
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_trust_ed25519_seed_1" )
fi
chmod 600 "$dir/core_trust_ed25519_seed_1"
# The ops listener's admin signing seed (A775; identity admin), the same form; held by ops-keys-init only, and only when the ops overlay is started.
if [ ! -s "$dir/core_admin_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_admin_ed25519_seed_1" )
fi
chmod 600 "$dir/core_admin_ed25519_seed_1"

# The ops process's anchor correction secrets (REC-07, A2390d; SYNTHETIC; held by the ops overlay's one-shots only, and only when that overlay is started): the Record signing seed (identity core-record, 64
# lower-case hexadecimal characters, its own value) and the two identities of the anchor store, the put-only writer and the read-only reader, each the five-member document record/anchor.LoadStoreSettings
# reads. The values are made up and name no real bucket, key or account (the real ones are the Founder's, SEC-16, and never go in a file of the repository). Kept if present, never printed.
if [ ! -s "$dir/core_record_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_record_ed25519_seed_1" )
fi
for who in writer verifier; do
  if [ ! -s "$dir/anchor_${who}_settings" ]; then
    ( umask 077; python3 -c 'import json, secrets, sys; who = sys.argv[1]; print(json.dumps({"schema_version": "1.0", "region": "us-east-1", "bucket": "noema-synthetic-anchor", "key_id": "SYNTHETIC" + who.upper() + secrets.token_hex(4).upper(), "secret": "synthetic-" + who + "-" + secrets.token_hex(16)}))' "$who" > "$dir/anchor_${who}_settings" )
  fi
  chmod 600 "$dir/anchor_${who}_settings"
done
chmod 600 "$dir/core_record_ed25519_seed_1"

# The core's other key files (A506, interim): the orchestrator's (`core-workflows`) and the gateway's (`core-edge`) Ed25519 seeds and the input hash key, each 32 random bytes as 64 lower-case hexadecimal
# characters (the form the loaders read: the seeds as core-workflows.ed25519.1.key and core-edge.ed25519.1.key, the hash key as one file of at least 32 bytes), kept if present, never printed. A
# one-shot step (deploy/compose/core-keys) gives them the mode 0400 and the owner the loaders require.
if [ ! -s "$dir/core_workflows_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_workflows_ed25519_seed_1" )
fi
if [ ! -s "$dir/core_edge_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_edge_ed25519_seed_1" )
fi
if [ ! -s "$dir/input_hash_key" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/input_hash_key" )
fi
# The Execution side's receipt signer and the Outcome verdict signer (A554, A564), each its own seed so the two never share a key: identities core-execution and core-outcome, the same form.
if [ ! -s "$dir/core_execution_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_execution_ed25519_seed_1" )
fi
if [ ! -s "$dir/core_outcome_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_outcome_ed25519_seed_1" )
fi
# The Evidence Layer's signer (A722; identity core-evidence), its own seed, the same form.
if [ ! -s "$dir/core_evidence_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_evidence_ed25519_seed_1" )
fi
# The explainer's signer (A787; identity core-explainer), its own seed, the same form.
if [ ! -s "$dir/core_explainer_ed25519_seed_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_explainer_ed25519_seed_1" )
fi
# The connector qualification HMAC key (A1024, A1046; REQ-OPS-006; SYNTHETIC): 32 random bytes as 64 lower-case hexadecimal characters, the form the ring reads (qualification.hmac.1.key). The ops
# process signs a qualification record with it and the core verifies with it; core-keys-init gives it mode 0400 and the owner the ring requires. Kept if present, never printed.
if [ ! -s "$dir/core_qualification_hmac_1" ]; then
  ( umask 077; python3 -c 'import secrets; print(secrets.token_hex(32))' > "$dir/core_qualification_hmac_1" )
fi
chmod 600 "$dir/core_workflows_ed25519_seed_1" "$dir/core_edge_ed25519_seed_1" "$dir/input_hash_key" "$dir/core_execution_ed25519_seed_1" "$dir/core_outcome_ed25519_seed_1" "$dir/core_evidence_ed25519_seed_1" "$dir/core_explainer_ed25519_seed_1" "$dir/core_qualification_hmac_1"

# One secret file per emitter login (ruling A4): NOEMA_TENANTS x NOEMA_EMITTERS (default core-edge). Missing files are made with a random value;
# existing files are kept. The folder is mounted read-only into postgres only; init.sh refuses a missing, empty or duplicated secret.
mkdir -p "$dir/emitter_logins"
chmod 755 "$dir/emitter_logins"
for tenant in ${NOEMA_TENANTS:-}; do
  for emitter in ${NOEMA_EMITTERS:-core-edge}; do
    f="$dir/emitter_logins/${tenant}__${emitter}"
    if [ ! -s "$f" ]; then
      python3 -c 'import secrets; print(secrets.token_hex(24))' > "$f"
    fi
    chmod 644 "$f"
  done
done

# The bench policy publisher's login secrets (A799): one file per tenant, only when NOEMA_POLICY_PUBLISHER is set. Missing files are made with a random value; existing files are kept.
mkdir -p "$dir/policy_publisher_logins"
chmod 755 "$dir/policy_publisher_logins"
if [ -n "${NOEMA_POLICY_PUBLISHER:-}" ]; then
  for tenant in ${NOEMA_TENANTS:-}; do
    f="$dir/policy_publisher_logins/${tenant}"
    if [ ! -s "$f" ]; then
      python3 -c 'import secrets; print(secrets.token_hex(24))' > "$f"
    fi
    chmod 644 "$f"
  done
fi

# The local mTLS material between the core and the model service (noema#555): a throwaway CA, the model's server certificate and the core's client certificate. Kept if complete.
sh "$here/tls_local.sh"
