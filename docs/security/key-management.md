# Key management: Trust's signing keys

Date: 2026-12-22 · Status: as-built for SEC-20 (P2 slice 2). Derived and non-normative: the authority is SoT §47.4 (v1.18, F-5, Interim until its record merges), PERD REQ-SEC-005 and the code named below.

## What this covers

Trust signs Decision Grants, confirmation requests and Decision Records with **Ed25519**, under key IDs `trust.ed25519.<N>`. Execution and Outcome hold **Trust's public keys only** and verify. There is no HMAC signing and no live HMAC verification anywhere in the grant path (the old `grant.hmac.N` keys, `NOEMA_GRANT_KEY_DIR` and `grants.Keys` are removed). Old HMAC-signed material verifies read-only for replay and audit through `platform/sigverify` (`PurposeReplay`) and never to authorise or dispatch.

It does not cover the other signing identities: `core-execution` (receipts), `core-outcome` (verdicts), `core-trust`, `core-edge`, `core-workflows`, `core-evidence`, `core-explainer` and `admin` (Record events; migration 0013 verifies them in the database, which is unchanged by SEC-20). The connector qualification record is signed with Ed25519 by its own identity, `qualification` (A2010): see "The connector qualification signer" below. SEC-20 did not touch it.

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
| Connector qualification (`cmd/ops`) | `qualification.ed25519.<N>` (was `qualification.hmac.<N>`, HMAC; the old ring is read-only) | connector qualification records (`noema/connector-qualification/v2`, `signing.QualificationTag`), only the identity `qualification` | `cmd/ops` (`signing.LoadRing`, then `qualsig/sign`) | `qualsig` over `sigverify` kind `ConnectorQualificationV2` with public keys only; in replay, kind `ConnectorQualificationV1` for old HMAC records; no database check (migration 0050 ties columns, 0013 is unchanged) |

All of them sign through one interface, `platform/signer.Signer` (`grants.Signer` is that interface). `execution/signing.SignWith` is the one signing path for a ring's key and for a key service: it requires a key ID `<identity>.ed25519.<N>`, the Ed25519 algorithm, an identity that owns the kind (a receipt is `core-execution`'s, a verdict `core-outcome`'s; any emitter signs its own Record event) and a 128-character lower-case hex value back. A signer that errors, is wrong or returns anything else signs nothing, so there is no receipt, verdict or Record event. Each power opens only its own private key: no package outside `cmd/` calls `signing.LoadRing` (lint rule `signing-ring-load`, `execution/signing/ring_load_boundary_test.go`), and an identity cannot sign another's kind even if its ring is handed over (`cmd/core/own_key_only_test.go`).

The key IDs keep the `core-` identities that the signing keys already carry in `signing_key` (migration 0013) and in every stored Record event; renaming them to `execution.ed25519.<N>` would orphan every stored signature. Recorded as a CONFLICT in `status/SEC-21.md`.

## The connector qualification signer (SEC-21 qualsig, A2010)

Date: 2026-12-25 · as-built. A connector qualification record (the tier of a connector command) is signed with **Ed25519**, key IDs `qualification.ed25519.<N>`. The ring already followed the `<identity>.<algorithm>.<N>` convention (`qualification.hmac.<N>`), so the new IDs follow it too and no stored name is orphaned (A2011 keeps the `core-` names for Record events and receipts; it does not apply to this ring).

| What | Where | Who may read it |
|---|---|---|
| Private seeds | `NOEMA_QUALIFICATION_KEY_DIR`: `qualification.ed25519.<N>.key`, 64 lower-case hex, mode 0400, regular file, owned by the ops user | the ops process only (`cmd/ops` calls `signing.LoadRing`; `qualsig/sign` is importable only from `cmd/ops`; the core refuses to start if it is given this setting) |
| Active public keys | `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR`: `qualification.ed25519.<N>.pub`, 64 hex, not writable by group or world | the core (`qualsig` through `platform/sigverify/keydir`) |
| Archive of retired and revoked public keys | `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR/archive.jsonl`, the format of Trust's archive above | the same; replay and audit |
| The overlap | `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE`, both processes, no default | the composition |

The signed bytes name the tenant (`tenant_id` is signed, not stored), so a record sealed for one tenant verifies for no other. Only the identity `qualification` signs the kind; its key signs nothing else. An old HMAC-signed record (`qualification.hmac.<N>`) is verified only in the read-only replay path and authorises nothing; the live core treats it as no qualification, so the command is tier C until the kit's record is posted again (`qualified_at` later than the old row's; the table is insert-only).

**Rotation** (each step safe to stop after): (1) make a seed (`python3 -c 'import secrets; print(secrets.token_hex(32))'`, never printed or logged), write it as `qualification.ed25519.<N+1>.key`, mode 0400, in the ops signing directory, and its public half as `qualification.ed25519.<N+1>.pub` in the core's public directory; set `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE=2` for both; (2) restart the core, then the ops process (the core must see the new public key before ops signs with it); the newest key signs; (3) re-post records you want under the new key (a record under the old key stays valid until the old key retires); (4) append the old key to `archive.jsonl` as `RETIRED` and delete its `.key`; the overlap goes back to 1. A record under a retired key authorises nothing and replays.

**Revocation or compromise:** a key that may have been misused is appended to the archive as `REVOKED` with `compromised_since`; every record under it authorises nothing at once and the commands are tier C until they are posted again under a new key. Engage the kill switch first if a record may have raised a tier it should not have; list the rows signed under the key (`sig.key_id` is in the stored bytes) and re-qualify each from a fresh kit run. Never reuse a seed or a key ID.

**The drill:** `go test -race ./execution/connector/qualsig -run TestTheRotationDrillRejectsNoValidQualificationAndAcceptsNoForgery -v` runs the four states (two keys active in the overlap; older retired, authorise; older retired, replay; older revoked) over 20 records, half of them forged by another key: 0 valid records rejected, 0 forged or not-allowed records accepted.

## A managed key service (SEC-24, as built; no provider is chosen)

Date: 2026-12-24 · All values SYNTHETIC. Built and tested against an in-process double (`platform/signer/keyservicetest`); **not run against a real provider**. The design is `docs/design/managed-key-service.md` and its addendum `docs/design/managed-key-service-addendum.md`.

- **What signs:** `platform/signer/managed` is a `platform/signer.Signer` over plain HTTPS with an in-repo Signature Version 4 (standard library only; no SDK; no new dependency). One Signer is one provider key (one key version); it pins that key's public key and verifies every signature under it before returning it. Every deadline, retry, backoff, size limit and credential age is a required setting with no default (`managed.LoadSettings`); a missing or zero value refuses to build the Signer. A real tenant takes short-lived credentials only. Every failure (timeout, down, throttled, denied, key disabled, bad or wrong-key signature, oversize, cancelled) gives no signature and a typed error (`signer.Error`, all `errors.Is` `signer.ErrUnavailable`).
- **What starts it:** `platform/signer/managedcustody.Open` refuses to start a signer whose public key is not published to the verifiers and pinned, or that the service does not hold, or whose probe signature does not verify through the public-key directory. An unpublished key is never asked to sign.
- **Who may rotate (A2019):** `platform/signer/rotation`: one authorised operator with a fresh sign-in (a required setting). A refusal changes nothing.

**Rotate a managed key** (each step safe to stop after): (1) `Begin`: create the key version in the service, publish `<identity>.ed25519.<N+1>.pub`, confirm the verifiers see it; (2) restart so the newest version signs (`managedcustody.Open`); two keys verify during the overlap; (3) wait one grant lifetime plus the longest receipt-to-verdict window; (4) `Retire`: archive the old public half as `RETIRED`, unmount it, then disable the key in the service (never delete it). A failed archive leaves the key enabled.

**Revoke or respond to a compromise of a managed key:** engage the kill switch first; `Revoke` disables the key at once and then appends `REVOKED` with `compromised_since` whether or not the disable succeeded. Read the service's log from `compromised_since` for signing calls with no matching object in the Record. Never reuse a key ID.

**The drill:** `go test ./platform/signer/rotation -run TestTheRotationDrillForEveryIdentity -v` runs D1 to D7 of the design note for the nine identities against the double and prints the evidence block. A drill against a real provider is NOT RUN.

## Open (for the Founder)

- Whether `KEY_ROTATED` is to be written for `trust.ed25519.<N>` and how (a `KeyRegistry` over the public directory satisfies `keyannounce.KeyRegistry`; no caller wires the announcer today). No event kind was invented.
- Whether the in-database verification of migration 0013 stays (SoT §47.4: a Founder question, recorded as a CONFLICT by the Integration Owner). Grants and Decision Records are not verified in the database.
