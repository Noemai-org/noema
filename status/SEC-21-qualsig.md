# status/SEC-21-qualsig.md

Task: SEC-21 (qualsig slice) · Ruling: A2010 (Architect, Founder-approved; interim until the Steward commits it) · Owner: IO · Date: 2026-12-25 · Branch `feat/SEC-21-qualsig-ed25519` (cut from #1777's head) · Draft PR stacked on #1777
REQ: REQ-SEC-005, REQ-OPS-006, REQ-EXE-010, REQ-AUD-006 · SoT: INV-03, INV-29, INV-34, §47.4 · AGENT-15 (no contract change, see decision 3)

## Session 2026-12-25 · what changed

Connector qualification records are signed with **Ed25519** instead of HMAC. The identity `qualification` signs (key IDs `qualification.ed25519.<N>`) through `execution/signing.SignJCSWith` and the one `platform/signer.Signer` interface, under its own tag `noema/connector-qualification/v2\n`; the signed body is the record without `sig` plus the tenant it is stored for. The core holds public keys only. An HMAC-signed record authorises nothing: the live verifier refuses it, only a read-only `Replayer` verifies it.

## Audit (AGENTS §3a): where it was signed and verified on `main` (a743a5b28 and #1777's head dc1ac8775)

| Item | What `main` had (file:line) | What was missing | Now |
|---|---|---|---|
| Where a qualification record is signed | `execution/connector/qualsig/sign/sign.go` (HMAC-SHA-256, label `noema/connector-qualification/v1`, 0x00, JCS without sig, A1040); only `cmd/ops/qualifications.go` imports it; `cmd/ops/main.go:215` loaded the ring | Ed25519, its own tag, owner, tenant binding | `qualsig/sign/sign.go` (`New`, `Sign`, `Seal`); `cmd/ops/qualifications.go` `loadQualificationSigner` |
| Where it is verified (Go) | `qualsig/qualsig.go` (`Verifier.Verify(record)`, same HMAC ring as the signer, `internal/ring/ring.go`); `connector/signed.go` `FromSigned`; `qualstore/reader.go` (`Qualification`, `InFlightHorizon`); `cmd/core/compose_writepath.go` (`loadQualificationKeys`, `NOEMA_QUALIFICATION_KEY_DIR`); `cmd/core/execution_side.go` (the controller's tier gate gets `QualKeys`) | public keys only; tenant in the question; HMAC refused | `qualsig.go` `Verifier.Verify(tenant, record)`; `FromSigned(v, tenant, raw, …)`; the reader passes the tenant |
| Where it is verified (database) | **nowhere.** `migrations/0050_connector_qualification.sql` ties columns to the stored bytes and the hash (trigger `connector_qualification_bound`) and has no signature check (`grep -c "crypto_sign\|verify" 0050` = 0); `connector_qualification_provision` takes bytes. Migration 0013 verifies receipts and Record events only (A2014 keeps it) | nothing | **no migration needed**; 0013, 0050 and 0072 are not edited. Consequence (tested): the table stores an HMAC row as it always did; the reader refuses it |
| Contract | `contracts/schemas/connector-qualification-record.v1.json`: `sig` is `common.v1.json#/$defs/Sig` (`{key_id, value}`, no algorithm), `schema_version` `1.0`/`1.1` | see decision 3 | unchanged; migration note added to `contracts/README.md` |
| The tier cap readers | `trust/` and `execution/` do not read the record: the controller reaches it only through `qualstore.Reader` (`execution/controller/tiergate.go` → `Qualifier`), fed by `cmd/core` | an HMAC row must be "unqualified" | `qualstore/reader_test.go` `TestAnHMACSignedRowIsNoQualification` (tier C: the gate hands off) |
| The kit's post path | `benchmark/connector_kit/provision.py` posts an **unsigned** record to the ops route and holds no key; `cmd/ops/opslistener` refuses a record that carries `sig` | nothing to change in the kit | see "Kit and re-posting" |
| Which ring holds the key | `qualification.hmac.<N>.key` in `NOEMA_QUALIFICATION_KEY_DIR` (A1024), one shared HMAC secret read by ops (signs) and the core (verifies); deploy: `qualification_keys` volume, `core_qualification_hmac_1` | per-process halves | seeds `qualification.ed25519.<N>.key` in `NOEMA_QUALIFICATION_KEY_DIR` (ops only), `.pub` files in `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR` (ops writes, core reads); the core refuses to start if it is given the former |
| Docs | `docs/security/key-management.md` (line 9, "Open"), `qualsig/README.md`, `cmd/ops/README.md`; on `main` also `docs/connectors/guide.md:102` (not in #1777's older base) | rows and procedures | updated; the `#1613` lines and the guide sentence are listed below, not edited |

## Overlap check (AGENTS §3b; REST file lists of the 100 open PRs, read 25 Dec)

| Path I edit | Open PRs that touch it | Handling |
|---|---|---|
| `docs/security/key-management.md`, `execution/signing/signing.go`, `platform/sigverify/*` | #1777 (my base; also #1836, #1835 on the same stack) | stacked on #1777: my branch is cut from its head. If it moves, merge it in (no rebase) |
| `contracts/README.md` (appended at the end) | 28 PRs append to it | a trailing append; the later merge resolves by keeping both |
| `docs/connectors/guide.md` | not in my base (#1777 is older than `main`) | not edited here; see "For when the base merges main" |
| `cmd/core/compose_writepath.go` | #1794 (Release C) | my edit is the qualification function and one constant; resolve at merge |
| `cmd/core/rcv06_rig_test.go` | #1761, #1770, #1817, #1822 | `rcvQualKeys` and one `Seal` call only |
| `cmd/ops/README.md` | #1770 | one sentence |
| `qualsig/**`, `qualstore/**`, `connector/signed.go`, `cmd/ops/qualifications.go`, `cmd/ops/main.go` | none | |

## Decisions and why

1. **Stacked on #1777 (CONFLICT 1 below).** The brief says cut from `origin/main`; the interface the brief names (`platform/signer`, `SignWith` taking a ctx, A2013) exists only in #1777's chain (SEC-21-1/2/3, SEC-24). Applied: A769/A773, base `feat/SEC-24-managed-key-service`.
2. **Key IDs: `qualification.ed25519.<N>`.** The ring already followed `<identity>.<algorithm>.<N>` (`qualification.hmac.<N>`, `qualsig/internal/ring`), so the new IDs follow it and no stored name is orphaned. A2011 (keep the `core-` names) concerns Record-event and receipt keys, which this slice does not touch.
3. **No new contract major.** `sig` is the same `{key_id, value}`; `schema_version` is unchanged; the algorithm belongs to the key ID, as for grants in SEC-20. Every stored record still parses, and an HMAC record is refused by key ID under any version. The brief's condition ("if the signature member or version changes") is not met. If the Architect wants the algorithm bound to the version too, that is `connector-qualification-record.v2` plus regenerated models, and the signer would not change. Migration note in `contracts/README.md`.
4. **The tenant is signed, not stored.** The old record named no tenant, so a record signed for tenant A could be inserted by tenant B's admin login (`connector_qualification_provision` takes any bytes) and read as B's. The signed body now carries `tenant_id` (`qualsig.Canonical`); the stored bytes are unchanged. `sigverify` already binds every kind to a tenant (`boundTenant`); only the legacy HMAC kind is `tenantless`, and it is replay-only.
5. **Ops publishes the public keys.** The core needs `.pub` files and the deploy step has no Ed25519 tool (Python's standard library has none; a new dependency is refused). `loadQualificationSigner` writes `<keyID>.pub` (0444, never overwriting another key, as Trust's custody does), reads the directory back as the core does and signs and verifies a probe: ops does not start with a key the core would not trust (absent, archived, another key). New required ops setting `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR`, no default.
6. **Self-check before the bytes leave.** `sign.New(signer, pub)` verifies every signature against the key's own public half: a signer that errors, is slow past the deadline or lies gives no record (INV-03). `sign.New` refuses a key of another identity, another algorithm or an HMAC key ID.
7. **The core refuses `NOEMA_QUALIFICATION_KEY_DIR`** (as it refuses the retired `NOEMA_GRANT_KEY_DIR`): a stack that still hands the core the signing ring fails loudly.
8. **Old HMAC key files are read only by the Replayer** (`internal/ring.LoadSecrets`: mode 0400, regular file, owner, no link, bounded). Nothing signs with them.

## CONFLICT DETECTED

- **CONFLICT 1: the base.** Affected: the brief ("cut from origin/main, one Draft PR against main") against AGENTS §3b, A769, A773 (stack on an open PR that holds what you need) and A2013 (`Sign` takes ctx; one `platform/signer` interface). Evidence: `git ls-tree origin/main services/core/platform/signer` is empty; the interface is in #1777 (`platform/signer/signer.go`) on top of #1692 and the SEC-21-1/2 branches. Safer reading applied: stacked PR on #1777, first line of the body says so; it retargets to `main` when #1777's chain merges. Blast radius: none to `main`. Decision required: none unless IO wants the qualification slice to wait for #1777 instead.
- **CONFLICT 2: CI cannot be green before the deploy change.** Affected: `deploy/compose/bench-stack.yml` (the core's environment names `NOEMA_QUALIFICATION_KEY_DIR` and the one-shot writes `qualification.hmac.1.key`). Evidence: `cmd/core` `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` reads the bench stack's core environment and now stops: "NOEMA_QUALIFICATION_KEY_DIR is not a core setting" (observed locally; it passes on #1777's head). The brief and the common brief forbid editing `deploy/` here. Safer reading applied: no deploy edit; the test stays as it is (it is correct: the stack must change); the exact change is listed below. Blast radius: that one test and the bench stack until the deploy change lands in the same release. Decision required: IO adds the deploy change to the release that carries this PR.

## Red first (own commits; A1981: the red commits are re-run and the result posted as a PR comment)

| Commit | What it holds | What fails |
|---|---|---|
| `363315f30` | tests of every package touched, written against the new API | does not build: `undefined: sigverify.ConnectorQualificationV2`, `signing.QualificationTag`, `sign.New`, `qualsig.Canonical`, `qualsig.Identity`, … (`go vet`, 8 packages) |
| `7d8234ae9` | `TestTheCoreRefusesTheQualificationSigningDirectory` | on its assertion: `err <nil>, loader calls 1` |
| `e2ee36c15` | ops publishes the public key, starts only with a trusted key; slow-signer test without the wall clock | does not build: `too many arguments in call to loadQualificationSigner` |

## Evidence (what I ran; Go 1.24.13 first on PATH, `-race`, pgsodium shim applied only for the wide `cmd/core` run and removed before staging)

- `go test -race -count=1 ./cmd/core ./cmd/ops/... ./execution/connector/... ./execution/signing/... ./platform/sigverify/... ./platform/crypto/...` with the shim: every package `ok` except `cmd/core`, whose single failure is CONFLICT 2 (`TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap`). The same run on #1777's head (same shim) failed nothing.
- DB tests of `qualstore` (real table, tenant logins) pass without the shim (the qualification table does not need pgsodium): `TestAnOldHMACRowIsNoQualificationUntilThePostIsRepeatedLater`, `TestTheExecutionLoginReadsTheNewestRecordOfItsTenantsCommandOnly`.
- Tests added or rewritten, each naming A2010 and a REQ/INV: cross-kind (every other kind × signs-as-qualification and the reverse, ≥40 pairs in `platform/sigverify/qualification_test.go`, 50 in `qualsig_test.go`); ownership (`execution/signing/qualification_tag_test.go`, `sigverify`); wrong tenant (`qualsig`, `connector/signed_test.go`, `qualstore`, `cmd/ops`); wrong identity (`sign.New`, `sigverify`); replay of a stored record (`TestOneVerifierVerifiesConcurrentlyAndAReplayChangesNothing`, the Replayer); concurrency (64 goroutines signing and 64+64 verifying, `-race`); crash at each step of a provision (signer down, definer call fails, commit lost, then a retry with the same bytes); lying signer (7 variants); slow signer (stopped by the provisioner's own timeout); clock jump forward and back; HMAC row and HMAC record (live refuses, replay accepts, tampered replay refused); key hygiene of the old ring and the public directory (a private key in it, a group-writable `.pub`, another identity's key, too many keys); settings with no default.
- **Rotation drill for this identity** (`TestTheRotationDrillRejectsNoValidQualificationAndAcceptsNoForgery`, the receipt drill's harness): four states (overlap with two active keys; older retired, authorise; older retired, replay; older revoked), 20 records per state, half forged by another key under the same IDs: **0 valid records rejected, 0 forged or not-allowed records accepted** in all four. A fifth test runs revocation through the real loader and archive (`TestAnArchivedQualificationKeyAuthorisesNothingEvenIfItsFileIsMounted`), and ops refuses to start with the newest key archived (`TestOpsRefusesANewestKeyThatIsArchivedWhileAnOlderOneIsActive`).
- Not run: the managed-key-service drill for this identity (`platform/signer/rotation` drill table has nine identities; qualification signs from a key file, not a key service). Real-provider test: NOT RUN.

## Hand mutants (each: the edit, the test that killed it; observed first failing line)

All 22 killed. M1 V2 accepts HMAC keys (`TestTheOldHMACQualificationReplaysAndNeverAuthorises`); M2 V2 owned by no identity (`TestOnlyTheQualificationIdentitySignsAQualification`: "trust.ed25519.1 signed a qualification record"); M3 V2 uses the receipt tag (`TestTheQualificationKindsHaveTheirOwnLabels`); M4 V2 tenantless (`TestAQualificationIsBoundToItsTenant`: "another tenant: <nil>"); M5 HMAC may authorise (`TestAuthoriseRefusesHMACAndARetiredOrRevokedKey`); M6 tag has no owner (`TestOnlyTheQualificationIdentitySignsTheQualificationTag`: "core-execution signed a qualification record"); M7 tag equals the old label (`TestTheQualificationTagIsItsOwn`); M8 live verify uses the replay purpose (the drill: "older retired, authorise: 0 valid rejected, 5 accepted that must not be"); M9 tenant not signed (`TestARecordSignedForATenantVerifiesForThatTenantOnly`); M10 Replay skips the HMAC check (`TestAnHMACRecordAuthorisesNothingAndReplaysReadOnly`: "a tampered HMAC record replayed"); M11 live verify accepts an `qualification.hmac.` key ID (same test: "an HMAC record authorised"); M12 no self-check of the signer's signature (`TestOnlyAQualificationKeyBuildsASigner`: "a signer sealed under a public key that is not its key's"); M13 no identity probe in `sign.New` (same test: "a signer of core-execution.ed25519.1 was built"); M14 `FromSigned` verifies for the empty tenant (`TestASignedRecordBecomesAQualification`); M15 `InFlightHorizon` skips the signature (`TestTheInFlightHorizonIsReadOnlyFromARecordThatVerifies`: "a forged record: got 1"); M16 reader verifies for a fixed tenant (`TestARowSignedForAnotherTenantIsNoQualification`); M17 no duplicate-secret check in the old ring (`TestTheReplayerLoadsTheOldRingOnlyAsAMode0400RegularFile`: "two old keys with one secret were accepted"; first run SURVIVED because a test masked it by the overlap limit, fixed); M18 ops overwrites a published key (`TestAPublishedKeyIsNeverOverwrittenByAnotherUnderTheSameName`; first run SURVIVED because the probe caught the same case, so a direct test was added); M19 ops skips the probe verification (`TestOpsRefusesANewestKeyThatIsArchivedWhileAnOlderOneIsActive`; first run SURVIVED the same way); M20 ops seals for a fixed tenant (`TestTheBytesAreSignedForTheCallsTenantOnly`; first run SURVIVED because the test used the fixed tenant, fixed); M21 ops skips `connector.Check` (`TestARecordTheEvidenceDoesNotSupportIsNeverSignedOrStored`); M22 the core tolerates the signing directory (`TestTheCoreRefusesTheQualificationSigningDirectory`).

## Adversarial QA checklist

- [x] hand mutants, each caught by a test (above); four first runs survived and the tests were strengthened, then killed
- [x] boundary and fault cases: empty tenant, another tenant, another contract major, empty/short/upper-case signature, unknown/other-identity/HMAC key ID, a retired, revoked and archived key, a private key in the public directory, a group-writable public file, a link where a `.pub` goes, two keys with one secret, more keys than the overlap, a missing directory, no default setting
- [x] try-to-break: a signer of another identity (refused at `sign.New` and by the tag owner), a lying signer (refused before the bytes leave), a valid signature of another kind or over another message (refused), a record signed for tenant A inserted by tenant B (no qualification for B), an old HMAC row shadowing a newer one (cannot: the newest row is read, and the re-post must be newer), the old ring used live (refused by key ID and by purpose), a clock that jumps (the window is judged at each post)
- [x] `git diff --stat` inside the allowlist: `services/core` (qualsig, sign, ring, qualstore, connector/signed.go, cmd/ops, cmd/core, platform/sigverify, platform/crypto, execution/signing), `contracts/README.md`, `docs/`, `status/`; no pack, no `adapters/`, no `deploy/`, no `.github/`, no migration, no generated file
- [x] gitleaks and the neutrality guard: see the PR body for the commands and results
- [ ] CI green at the head: not claimed; see CONFLICT 2

## Kit and re-posting ("old records are posted again through the kit")

No change to the kit or to any connector file is needed: `benchmark/connector_kit/provision.py` posts an **unsigned** record to the ops route and the ops process signs it, so the same call now yields an Ed25519 record. What the operator must know (documented in `qualsig/README.md`, `key-management.md`): an old HMAC row stays and is no qualification; the new record needs a `qualified_at` later than the old row's (same `qualified_at` is refused as already stored; the table is insert-only and the newest row is read); run the kit again and post. Nothing was touched under `benchmark/` or `adapters/`.

## The deploy change this PR needs (NOT edited here; NOT tested: no Docker in this sandbox)

For the release that carries this PR (IO's `deploy/` change; SR reads it):
1. `deploy/compose/bench-stack.yml`: secret `core_qualification_hmac_1` becomes `core_qualification_ed25519_seed_1` (64 hex, SYNTHETIC) and `core-keys-init` writes it as `/out/qualification/qualification.ed25519.1.key` (mode 0400, owner of the **ops** process, not the core's: the core must not read it); a second volume `qualification_public_keys`, writable by ops and read-only for the core; the core's environment drops `NOEMA_QUALIFICATION_KEY_DIR`, gains `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR: /run/qualification-public-keys` and keeps `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE: "2"`; the core mounts `qualification_public_keys` read-only and no longer mounts `qualification_keys`.
2. `deploy/compose/bench-ops.yml`: keeps `NOEMA_QUALIFICATION_KEY_DIR` and `…_MAX_ACTIVE`, gains `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR: /run/qualification-public-keys` and mounts `qualification_public_keys` writable. Open point for whoever builds it: a new named volume is owned by root, so ops (non-root) cannot create files in it until an init step gives the directory to the ops user.
3. `deploy/compose/secrets_local.sh` and `test_secrets_local.sh`: the SYNTHETIC secret is now an Ed25519 seed (`python3 -c 'import secrets; print(secrets.token_hex(32))'`, the same form) under the new name.
4. `deploy/compose/netcheck/profiles.py`: the pins at lines 245-248, 446-449, 932 and the mutation cases at 1374-1385 follow: the private volume is read by ops only (no longer `("ops",)` as a second reader of the core's volume), the public volume is written by ops and read by the core, and the core must hold neither the seed secret nor the private volume. `qualsig/boundary_test.go` already lists these four files as allowed to name the settings; its needle now also matches `NOEMA_QUALIFICATION_PUBLIC_KEY` and `qualification.ed25519`.

## For when the base merges `main`

`docs/connectors/guide.md` line 102 (on `main`): after "the signer (`execution/connector/qualsig/sign`, only `cmd/ops` may import it) seals it" add "with Ed25519 under the identity `qualification` (A2010; the core holds public keys only; a record sealed with the old HMAC ring authorises nothing and is posted again)". The branch is cut from #1777's head, which does not yet hold that file; the edit was made and dropped when the branch was rebuilt on its base.

## `#1613` (docs/GOV-41, not edited; its owner changes these lines)

`docs/production/signed-qualification-records.md`: section 5 (line 35) says the connector record "is signed: `qualsig` verifies an HMAC-SHA-256 signature … with key files in a directory named by `NOEMA_QUALIFICATION_KEY_DIR` … Its README says no process loads the key ring yet. Whether the HMAC removal of SoT §47.4 reaches connector records is not stated … flagged for the Founder." Replace with: Ed25519 since A2010 (`qualification.ed25519.<N>`, tag `noema/connector-qualification/v2`, public keys only in the core, `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR`; the ops process holds the seeds); an HMAC record authorises nothing; the question for the Founder is answered by A2010; DEBT-112's key-file reader is now `internal/ring` (replay only). Line 43 (Sources) names the same README. Also line 29 (question 1) can cite A2010 for connector records. `docs/production/go-live-checklist.md` row 8 (line 20) says "the signed-record verifier (`…/qualsig`, no process loads its key ring yet)": the process now loads public keys through `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR`.

## Index rows to add (for the IO's one change to the shared index files)

- `docs/architecture.md`: `execution/connector/qualsig` → REQ-OPS-006, REQ-SEC-005 → SoT §47.4, INV-34: Ed25519 (A2010), identity `qualification`, public keys in the core; `qualsig/sign` ops only; `Replayer` read-only; `platform/sigverify` kinds `ConnectorQualificationV1` (HMAC, replay only) and `ConnectorQualificationV2`.
- `services/core/platform/README.md`: `sigverify` gains the two qualification kinds and `IdentityQualification`; `crypto` gains `ConnectorQualificationLabel` (old label, replay only).
- `services/core/README.md`: `cmd/ops` publishes the qualification public keys and requires `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR`; `cmd/core` refuses `NOEMA_QUALIFICATION_KEY_DIR`.

## What is not done

- The deploy change (CONFLICT 2) and the `#1613` lines are listed, not made. The bench stack does not start until the deploy change lands.
- No digest (fixed-size) signing form for this kind: the managed signer refuses an oversize message until A2130's slice; the file-key signer has no limit; the ops route accepts a body of up to 8192 bytes.
- No `CONNECTOR_QUALIFIED` Record event (unchanged: the chain writer's gap is EXE-15's).
- The managed-key-service (KMS) path for this identity and a real-provider drill: NOT RUN.
- The stale description of `common.v1.json#/$defs/Sig` ("HMAC-SHA-256 in the POC") is not edited (shared frozen definition).

## Pre-work for the next agent

- Exact next step: carry the deploy change with this PR's release; run the bench stack once (`bench-gw1-stack`) and post the first qualification through the kit.
- Open questions: should the algorithm also be bound to the contract version (a `connector-qualification-record.v2`)? (Architect) Where does the ops user's public directory ownership come from in compose? (IO)
- Files to read first: `execution/connector/qualsig/qualsig.go`, `qualsig/sign/sign.go`, `cmd/ops/qualifications.go`, `docs/security/key-management.md` ("The connector qualification signer").
- Do not touch: migrations 0013, 0050, 0072; `connector-qualification-record.v1.json`.
