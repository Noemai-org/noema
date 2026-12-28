# Key management: Trust's signing keys

Date: 2026-12-22 · Status: as-built for SEC-20 (P2 slice 2). Derived and non-normative: the authority is SoT §47.4 (v1.18, F-5, Interim until its record merges), PERD REQ-SEC-005 and the code named below.

## What this covers

Trust signs Decision Grants, confirmation requests and Decision Records with **Ed25519**, under key IDs `trust.ed25519.<N>`. Execution and Outcome hold **Trust's public keys only** and verify. There is no HMAC signing and no live HMAC verification anywhere in the grant path (the old `grant.hmac.N` keys, `NOEMA_GRANT_KEY_DIR` and `grants.Keys` are removed). Old HMAC-signed material verifies read-only for replay and audit through `platform/sigverify` (`PurposeReplay`) and never to authorise or dispatch.

It does not cover the other signing identities: `core-execution` (receipts), `core-outcome` (verdicts), `core-trust`, `core-edge`, `core-workflows`, `core-evidence`, `core-explainer` and `admin` (Record events; migration 0013 verifies them in the database, which is unchanged by SEC-20). The connector qualification record is signed with its own HMAC ring (`qualsig`, A1024); SEC-20 does not touch it (open question for the Founder in `status/SEC-20.md`).

## The honest limit

Trust and Execution share a process and an OS user in the POC. Per-power signing guards against bugs, miswiring and a compromised module, and gives attribution (a grant is Trust's and nobody else's). It does **not** defend against a full compromise of the core process: code in that process can read what Trust's code can read. Real isolation (separate processes or a signing service) is a later decision. The interface is KMS-shaped (`grants.Signer`: key ID, algorithm, sign), so a managed key service replaces the file backend without a change above it.

## What is where

| What | Where | Who may read it |
|---|---|---|
| Private seeds | `NOEMA_GRANT_SIGNING_KEY_DIR`: `trust.ed25519.<N>.key`, 64 lower-case hex characters, mode 0400, regular file, owned by the core's user | `trust/custody` only (it is the only importer of `trust/grants/trustkey`; lint rule `signing-key-import`; `trust/custody/boundary_test.go`) |
| Active public keys | `NOEMA_GRANT_PUBLIC_KEY_DIR`: `trust.ed25519.<N>.pub`, 64 hex characters, not writable by group or world | Execution and Outcome (`platform/sigverify/keydir`) |
| Archive of retired and revoked public keys | `NOEMA_GRANT_PUBLIC_KEY_DIR/archive.jsonl`, one JSON object per line | the same; replay and audit |
| The overlap | `NOEMA_GRANT_KEY_MAX_ACTIVE`: 1 or 2 | the composition |

`custody.Open` loads the private keys, writes the `.pub` file of each into the public directory (never overwriting: another key under the same name stops the start), reads the directory back as Execution does and signs and verifies a probe. If the signing key is absent from the directory, is in the archive, or is another key, **Trust does not start**. A private key file in the public directory is refused, not skipped. `NOEMA_GRANT_KEY_DIR` (the retired HMAC setting) makes the core refuse to start, so a stack that was not migrated fails loudly.

There is one signing key and, during a rotation, one more verifying key. The newest version signs.

The archive format, one line per event, never rewritten:

```
{"key_id":"trust.ed25519.1","public_key":"<64 hex>","status":"RETIRED","retired_at":"2026-12-22T10:00:00Z"}
{"key_id":"trust.ed25519.1","public_key":"<64 hex>","status":"REVOKED","compromised_since":"2026-12-22T08:30:00Z"}
```

A key is retired once and may later be revoked with the same public key; nothing goes back; a `REVOKED` line carries `compromised_since` in UTC with the `Z`; any other member, a repeated member, a blank line or a missing final newline refuses the whole file and the core does not start. A key named in the archive is never active, even if its `.pub` file is still mounted (the archive wins). Append only: add a line with `printf '%s\n' '<line>' >> archive.jsonl`; keep the file mode 0444 or 0644 owned by the core user; never edit or delete a line. The loader enforces the transitions, not the file system.

## Rotation (planned)

Do the steps in this order; each is safe to stop after. A grant lives 10 minutes by default (`NOEMA_TRUST_GRANT_LIFETIME_MS` is the setting); the old key may be retired only after the last grant it signed has expired, or valid unspent grants are voided (`SIGNATURE_INVALID`). `cmd/grantdrill` runs this order on a simulated clock and counts valid grants rejected (must be 0) and forgeries accepted (must be 0).

1. Make the new seed: `python3 -c 'import secrets; print(secrets.token_hex(32))'`, never printed to a log. Write it as `trust.ed25519.<N+1>.key`, mode 0400, owned by the core's user, in the signing directory. Set `NOEMA_GRANT_KEY_MAX_ACTIVE=2`.
2. Restart the core. The newest key now signs; both public keys are active. Check `/readyz` and that the Record shows grants under `trust.ed25519.<N+1>`.
3. Wait one grant lifetime after the restart (the last grant under the old key has expired).
4. Append the old key to the archive as `RETIRED` (with its public key from `trust.ed25519.<N>.pub` and the time), delete the old `.key` file from the signing directory, set the overlap back to 1 and restart. The old `.pub` file may stay or go; the archive wins.
5. Old grants and records under the old key still verify in replay (`PurposeReplay`); under the old key nothing authorises.

`KEY_ROTATED`: the existing Record event type fits a registration (payload `{"key_id"}`, written by `admin`, `record/keyannounce`). It is driven by the `signing_key` table, which cannot hold the identity `trust` (migration 0013 lists the identities and is not changed here), and `keyannounce` is not called by `cmd/core` today. So no `KEY_ROTATED` is written for `trust.ed25519.<N>` yet: see "Open" below. The archive file and the git history of the deployment are the record of a rotation until then.

## Revocation (a key is no longer trusted from a time)

Use when a key must stop authorising now, and its material since some time is suspect.

1. Do the rotation steps 1 and 2 first if the key to revoke is the signing key: a signing key cannot be revoked while it is the only one (Trust refuses to start with its own signing key in the archive).
2. Append a `REVOKED` line with `compromised_since` (the earliest time the key may have been misused, UTC). Restart. The key authorises nothing from that moment; replay of its material before `compromised_since` still verifies, and from that time on it is refused (and an object with no time is refused: it is not given the benefit of the doubt).
3. Remove the `.key` file from the signing directory.

## Compromise of a signing key

1. Treat every grant and record signed since the suspected time as suspect. Engage the kill switch for the affected tenants first (INV-09; `docs/runbooks` has the kill-switch runbook when it exists), so nothing is dispatched while keys are changed.
2. Rotation steps 1 and 2 with a new seed, **without** waiting.
3. Revoke the old key (above) with `compromised_since` set to the earliest suspect time. Unspent grants under it are void at once (the key is not active).
4. List the Record events and grants under the old key after `compromised_since` (the key ID is on every grant and Decision Record) and reconcile each: a write whose grant is not Trust's is a security incident (SECURITY_EVENT), not a silent fix.
5. Never reuse a seed or a key ID. Record the incident in the decision log.

A compromised Execution or Outcome process leaks no signing material (it holds public keys only); a compromised core process can read the private seed (see the limit above), so the response is the same.

## The other signers (SEC-21)

Date: 2026-12-24 · as-built for SEC-21-1 to SEC-21-3.

| Signer | Key IDs | Signs | Loaded by | Verified by |
|---|---|---|---|---|
| Trust | `trust.ed25519.<N>` | grants, confirmation requests (`grants.SignConfirmationRequest`), Decision Records | `trust/custody` | `grants.Verifier` over `sigverify` |
| Execution | `core-execution.ed25519.<N>` | receipts (`noema/receipt/v1`) and its own Record events | `cmd/core` (`signing.LoadRing`) | `sigverify` kind `ReceiptV1`; the database (migration 0013, unchanged) |
| Outcome | `core-outcome.ed25519.<N>` | verdicts (`noema/outcome-verdict/v1`) and its own Record events | `cmd/core` | `sigverify` kind `OutcomeVerdictV1` |
| Each Record emitter | `<emitter>.ed25519.<N>` (`core-trust`, `core-edge`, `core-workflows`, `core-evidence`, `core-explainer`, `admin`) | its own Record events (`RecordEventV1`; major 6 is `RecordEventV6`, A1680) | `cmd/core`, `cmd/ops` | `record/verify` (the key belongs to the emitter that wrote the event) and the database |

All of them sign through one interface, `platform/signer.Signer` (`grants.Signer` is that interface). `execution/signing.SignWith` is the one signing path for a ring's key and for a key service: it requires a key ID `<identity>.ed25519.<N>`, the Ed25519 algorithm, an identity that owns the kind (a receipt is `core-execution`'s, a verdict `core-outcome`'s; any emitter signs its own Record event) and a 128-character lower-case hex value back. A signer that errors, is wrong or returns anything else signs nothing, so there is no receipt, verdict or Record event. Each power opens only its own private key: no package outside `cmd/` calls `signing.LoadRing` (lint rule `signing-ring-load`, `execution/signing/ring_load_boundary_test.go`), and an identity cannot sign another's kind even if its ring is handed over (`cmd/core/own_key_only_test.go`).

The key IDs keep the `core-` identities that the signing keys already carry in `signing_key` (migration 0013) and in every stored Record event; renaming them to `execution.ed25519.<N>` would orphan every stored signature. Recorded as a CONFLICT in `status/SEC-21.md`.

## Open (for the Founder)

- Whether `KEY_ROTATED` is to be written for `trust.ed25519.<N>` and how (a `KeyRegistry` over the public directory satisfies `keyannounce.KeyRegistry`; no caller wires the announcer today). No event kind was invented.
- Whether the in-database verification of migration 0013 stays (SoT §47.4: a Founder question, recorded as a CONFLICT by the Integration Owner). Grants and Decision Records are not verified in the database.
- The connector qualification HMAC ring (`qualsig`) is outside this change.
