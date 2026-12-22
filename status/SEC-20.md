# Session 2026-12-22 19:00 WAT · SEC-20

Task: SEC-20, P2 slice 2: Ed25519 grants and confirmations, public-key verification in Execution, HMAC removed completely (plan v1.54 on docs#418; owner IO; REQ-SEC-005, REQ-EXE-001; SoT §47.4 v1.18, F-5, Interim until its record merges). Tier 1.

Branch `feat/SEC-20-ed25519-grants`, stacked on `feat/SEC-19-signer-interface-on-1586` (noema#1609), which is stacked on BEN-39 P5b (noema#1586). Merged into it, no rebase: `feat/SEC-18-version-aware-verifier` (#1604), `claude/ben-39-p4-reload` (#1584; one conflict in `cmd/core/execution_side.go`, both sides kept: `Metrics` and `Slots`) and `feat/TRU-15-approval-token` (#1556).

## 3a audit (done_when from `tasks.csv` on docs#418: "GW1 replay reported; Execution holds only Trust's public key; the CI rule for the private-key path and the no-handle test pass")

| done_when item | `main` / the base branches already satisfy | Missing (built here) |
|---|---|---|
| Ed25519 grants | Nothing: `grants.Keys` is an HMAC ring (`trust/grants/grants.go`); SEC-19 (`signer.go`, #1609) gave the `Signer` interface with HMAC the only implementation; SEC-18 (`platform/sigverify`, #1604) gave the verifier | `trust/grants/trustkey`, `trust/custody`, Ed25519-only `Signer`, `Verifier`, `SignRecordV2/V3`; `IsTrustKeyID` |
| Execution holds only Trust's public key | E1 verified with `crypto.KeyRing.VerifyWith` (HMAC secret in Execution's process) at `execution/controller/controller.go` | `Controller.Keys` is a `sigverify.Authoriser`; `platform/sigverify/keydir` (public directory + archive); the composition loads `keydir` for Execution and `custody` for Trust only |
| HMAC removed, completely | HMAC signing and verifying in `grants.Keys`, `keyfiles` HMAC loader, `grantKeyVerifier`, `NOEMA_GRANT_KEY_DIR`, `grant-keys-init`, `cmd/grantdrill` | All removed or ported; `NOEMA_GRANT_KEY_DIR` is refused at start. Left on purpose: `platform/sigverify` read-only HMAC replay; `platform/crypto` HMAC primitives (the connector qualification ring `qualsig` and the golden vectors use them) |
| The CI rule for the private-key path | none | `tools/lint` rules `signing-key-import` and `signer-test-import`, each with a canary that fires that rule and no other |
| The no-handle test | none | `cmd/core/execution_no_signer_test.go` (reflection), `trust/custody/boundary_test.go` (import graph), controller type test |
| Decision Records signed with the grant keys | `SignRecord`, `SignRecordV3` HMAC | Ed25519 with the same Trust key; old HMAC records replay through `platform/sigverify` |
| Key lifecycle, archive, procedures | `signing_key` table (migration 0013) holds only the identities it lists (no `trust`) | file archive in the public directory (justified below); `docs/security/key-management.md` |
| GW1 replay re-run | none for this change | see "GW1 replay" |

Confirmation requests: nothing in the live path signs one (the contract has a `sig`, `crypto` the label, `sigverify` the kind; no code creates a signed confirmation request and `confirmation_request` has no signature column). The approval token (TRU-15) is an identity provider's token verified with the provider's keys, not signed here. Intent objects: no live signing (the PERD names an HMAC for them; no code does it). So there was nothing to convert for either.

## 3b overlap check (REST file lists of every open PR at 18:20 WAT, re-read before the PR)

Stacked on or merged: #1609 (base), #1586, #1604, #1584, #1556. Open PRs that touch a path this PR touches:

| PR | Paths | What I did |
|---|---|---|
| #1588 (BEN-39 P6, on the #1586 stack) | `execution/controller/{controller,ports,types,sim_world_test}.go`, `cmd/core/{compose_writepath,execution_side,wire_worker_ports}.go` + tests | later in the stack than my base; the one that merges second changes. My controller edit is one function and the `Keys` field type |
| #1590 (P7) | `cmd/core/{wire_trust,wire_decisions,compose_trust_wiring}.go`, `orchestrator/portadapters/trust/recorder.go` + tests | same; `Keys` becomes `Signer` in those |
| #1548 (CAP-01), #1541 (EXE-12), #1464 (EVD-07) | `controller.go`, `compose_writepath.go`, `trust/recorder/recorder.go`, `wire_worker_ports.go` | one-line overlaps |
| #1610 (TRU-15 wiring) | `trust/confirm/*` | none of my paths |
| #1160, #1151, #1354, #1611 | `deploy/compose/netcheck/profiles.py`, `bench-*.yml` | my deploy edit is its own commit |

New behaviour is in new files (`trustkey`, `custody`, `keydir`, `sigtest`, `granttest`, `authorise.go`, `ed25519.go`). Edits to existing non-test files: `grants.go`, `signer.go`, `record.go`, `record_v3.go`, `issue_v2.go`, `keyfiles.go`, `sigverify.go`, `controller.go`, `ports.go`, `recorder.go` (2 lines), `payloadguard/guard.go` (one condition), `cmd/core/*` wiring, `cmd/grantdrill`, `tools/lint/golint/subpackages.go`.

## Session summary

- What changed: Trust signs grants and Decision Records with Ed25519 under `trust.ed25519.<N>`; `trust/custody` is the only place the private keys are opened; Execution verifies through an `Authoriser` over the public key directory and cannot sign; HMAC signing and live HMAC verification are gone; two lint rules, a no-handle test and an import-graph test; the rotation drill, deploy and procedures follow. (PR link in the PR body.)
- Why: Founder decision F-5, SoT §47.4. Execution and Outcome hold Trust's public keys only.
- Risks, and how they are contained: (1) a stack that still sets `NOEMA_GRANT_KEY_DIR` is refused at start (tests on Trust, the write path and the worker), so it never falls back; (2) rotation voids unspent grants signed under a retired key: the procedure waits one grant lifetime and `cmd/grantdrill` counts valid grants rejected (must be 0); (3) the payload guard (REQ-AUD-001) refused `trust.ed25519.2` in DECISION_MADE's `sig_key_id` (the algorithm name holds five digits): found by the wide run, fixed by a shape-limited exemption with its test first; (4) honest limit: Trust and Execution share a process and an OS user.
- Tests added: see QA below. Regression cases: the replay vectors are the permanent regression cases for old HMAC records (kept and now replay-only); `TestTheDecisionKeyMemberIsExemptInTheKeyIDShapeOnly`.
- Debt entries: none. Conflicts raised: see "CONFLICT blocks".

## Red first

Red commit `dd13378a8` (stubs; every new test fails on its assertion, except the controller package whose red is a build failure by design: `Controller.Keys` changes type). Failing then: sigverify 7 tests (`TestAuthorise*`, `TestAGrantKindSignedByAnotherIdentityIsRefused`, `TestTheTrustKeySignsNo...`, `TestDecisionRecordKindsAreDomainSeparated`, `TestTheTagsAreThoseTheSignersUse`), keydir 7, trustkey 5, custody 4, grants 7 (`TestAnEd25519SignerIssuesGrantsThatAreAuthorised`, `TestEveryMemberOfAGrantIsCoveredByTheSignature`, ...), the execution/signing pin 1, and both lint canaries (`rules fired none`). Red not observed in CI (A770): the local red is recorded here; CI cannot see the red commit's run if the runner cancels it.

The payload-guard fix has its own red: `TestTheDecisionKeyMemberIsExemptInTheKeyIDShapeOnly` failed with `payloadguard: a payload string holds a run of more than four digits: /sig_key_id`, then the fix.

## Design decisions (and where they differ from the brief)

- **Message form kept**: `crypto.SigningMessage(label, JCS)` (label, 0x00, JCS bytes) for grants and Decision Records. No reason to change: the label separates type and version; the algorithm is pinned per key ID by the registry; a grant's signed bytes do not include the key ID (as before), a Decision Record's do (ruling A13).
- **Identity `trust`, not `core-trust`**: the brief names `trust.ed25519.N`. `core-trust` already signs Record events; a separate key keeps a leaked grant key from forging Record events and the reverse. The identity pin in `sigverify` (`ErrIdentity`) makes it so: only `trust` signs grants, confirmation requests and Decision Records; only `core-execution` receipts; only `core-outcome` verdicts.
- **Archive: a file, not the `signing_key` table**: migration 0013's `signing_identity` list has no `trust` and may not be edited, and the brief says no database verification of grants. The archive is `archive.jsonl` in the public directory: append-only by construction (the loader refuses any rewrite of history: a key is retired once, may be revoked later with the same public key, nothing goes back) and read whole or refused whole.
- **Public key publication**: `custody.Open` writes `trust.ed25519.<N>.pub` for each private key (linked into place, never overwritten) and reads the directory back as Execution does, then signs and verifies a probe. So a mis-mounted directory, another key under the name, or a signing key that the archive has retired or revoked stops Trust at start. In a later split deployment the signing side still publishes, and Execution reads only `keydir`.
- **Tenant at E1**: the verifier binds the signed body to the tenant it names (`ErrTenant`), and E2 still compares it with the caller's, so a grant signed for another tenant is `BINDING_MISMATCH` (REQ-SEC-004, existing test), not a bad signature.
- **Env settings**: `NOEMA_GRANT_SIGNING_KEY_DIR` (Trust only), `NOEMA_GRANT_PUBLIC_KEY_DIR` (Execution, the worker, and Trust's publication), `NOEMA_GRANT_KEY_MAX_ACTIVE` unchanged. `NOEMA_GRANT_KEY_DIR` is refused.
- **`KEY_ROTATED`**: the existing event fits a registration (`record/keyannounce`, payload `{key_id}`, key ID shape `<identity>.ed25519.<N>`), but its source is the `signing_key` table (no `trust` identity there) and no caller wires the announcer in `cmd/core` at all. No kind was invented. [OPEN]: see below.

## CONFLICT blocks

CONFLICT DETECTED (1): `core-frozen-diff` (A1053, A1169) against this change.
- Affected: `services/core/adapters/outcome_e2e/{stack,crash,real_grant}_test.go` (three test files edited); `tools/ci/core_frozen_diff.py`.
- Evidence: `adapters/outcome_e2e` holds `README.md` and `doc.go`, so the check counts it a connector; a connector change may not also touch the core. The three files build a `controller.Controller` with the HMAC `crypto.KeyRing` as `Keys`. `Controller.Keys` is now a `sigverify.Authoriser` (the whole point of SEC-20), so the package does not compile without the edit.
- Alternatives: (a) an exemption entry for this pull request number in `tools/ci/core_frozen_exemptions.json` on the base branch (the file is the Founder's and the IO's, never mine; the rule reads the base's copy); (b) move those three files to a new `adapters/<name>_e2e` directory made only of `_test.go` files, and remove them from `outcome_e2e`: that also touches the connector directory; (c) none that leaves `outcome_e2e` compiling and untouched.
- Blast radius: the CI job `core-frozen-diff` fails on this pull request until an exemption exists. Nothing else.
- Decision required: the IO or the Founder, an exemption for this PR (ruling) or a different split. Applied meanwhile: the files are edited, the safer reading for build correctness; the edit is mechanical (an HMAC ring replaced by `sigtest`/`granttest` rings).

Open Founder questions recorded, not decided here: (1) whether migration 0013's in-database verification of receipts and Record events stays (the IO has this as a CONFLICT; not touched); (2) whether `KEY_ROTATED` is written for `trust.ed25519.<N>` and how (a `KeyRegistry` over the public directory fits `keyannounce.KeyRegistry`; nothing calls the announcer today); (3) the connector qualification record is still HMAC (`execution/connector/qualsig`, A1024, A1046): "HMAC removed completely" reads as grants and confirmations; say if it also covers this ring; (4) contract text: `record-event.v6` GRANT_VOIDED's description of `SIGNATURE_INVALID` says "the grant's HMAC"; a description edit is a Tier 1 contract change, so left.

## GW1 replay

GW1 has not passed (`status/GW1.md`: "No GW1 case has been run"). The G1 and GW1 evidence runs (`make bench-g1`, `benchmark/replay`) need the Compose stack and a Docker daemon; this sandbox has no Docker daemon (`docker ps`: cannot connect to the socket) and the runs call providers. So they were not run, and no IDENTICAL is claimed for them. The closest deterministic equivalent, run before (the base `origin/feat/SEC-19-signer-interface-on-1586` with the pgsodium shim) and after (this head with the shim): `go test -v ./execution/e2e ./adapters/outcome_e2e ./execution/ledger` (real PostgreSQL, the real writer, ledger and controller, the Execution protocol through the mock case, the crash matrix, the recovery and replay tests). Per-test result lists compared with `diff`: every test that passed before passes after; the only additions are 11 tests that come from the merged P4 branch (#1584); the only failure in both is `TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver` (the shim accepts every signature; it passes with the real extension in CI). Signatures differ by construction (HMAC against Ed25519); every other asserted value is the same.

## Performance (go benchmark, PERD §47 budgets are targets; no threshold changed)

Two Go benchmarks (`BenchmarkIssueGrant`: `Issuer.Issue` over a prepared decision and step; `BenchmarkVerifyGrant`: `Verifier.VerifyGrant`, canonical form plus signature), written as a temporary `_test.go` file in the base tree and in this tree and NOT committed: the architecture lint (`benchmark-branch`) refuses the word Benchmark in any identifier under `services/core`, tests included, and I do not weaken a rule. Method: `go test -run '^$' -bench . -benchmem -count 3 ./trust/grants`, a shared 4-core sandbox (noisy; ranges): issue a grant: HMAC base 153-218 µs/op (617 allocs), Ed25519 here 170-251 µs/op (612 allocs); verify a grant (canonical form plus signature check): HMAC 87-115 µs/op, Ed25519 229-231 µs/op (442 allocs). Ed25519 verification adds about 100 µs to E1 and signing about the same to issuance; both are small beside the database round trips of the spend and the decision.

## Adversarial QA checklist (what I ran)

- Hand mutants, 18, each killed by a named test: custody probe skipped (`TestTheArchiveStopsAStart`; the first try did not compile and was redone); E1 reads every major as v1 (`TestAV2GrantCarryingEveryOtherV2MemberRunsToAReceipt` and others); identity pin removed (`TestAGrantKindSignedByAnotherIdentityIsRefused`); Authorise replays (`TestAuthoriseRefusesHMACAndARetiredOrRevokedKey`); nil verifier passes E1 (`TestANilAuthoriserVoidsEverything`); archive does not override a mounted key (`TestTheArchiveOverridesAMountedActiveKey`); a key retired twice (`TestTheArchiveIsAppendOnlyInEffect`); no write-bit check (`TestAWritableOrLinkedFileIsRefused`); the oldest key signs (`TestTheNewestKeySignsAndBothVerify`); any identity loads (`TestOnlyAWellNamedKeyOfTheIdentityTrustLoads`); issuer takes any signer (`TestTheIssuerRefusesAnySignerButATrustEd25519One`); record v3 under the v2 label (`TestASignatureUnderOneVersionsLabelNeverVerifiesAsAnotherVersions`); guard exempts any member ending in `sig_key_id` (`TestTheDecisionKeyMemberIsExemptInTheKeyIDShapeOnly`); the retired HMAC setting not refused in Trust (`TestTheRetiredHMACGrantKeySettingIsRefusedOnEveryPath`); publish overwrites (`TestTwoStartsWithDifferentKeysOverOnePublicDirectoryNeverOverwriteEachOther`); retired key accepted (`TestARetiredKeyVerifiesOldMaterialButNeverAuthorises`); tenant not bound (`TestTheTenantIsBound`); E1 ignores the signature (`TestE1FailsClosedForEveryWrongSignature`). The script is `/tmp/.../sec20/mutant.py` (not committed: scratch).
- Boundary and fault cases: empty, huge (a 100,000-line archive, a 1 MiB public file), wrong tenant, tenant absent from the body, wrong identity, replay (a grant executed twice dispatches once), a crash point at each controller step (the existing crash matrix, unchanged and green), concurrent starts over one public directory, a public file that is a link, a world- or group-writable public file or archive, a private key file in the public directory, a stack that still sets `NOEMA_GRANT_KEY_DIR`.
- Try to break it: (a) algorithm confusion: an HMAC-length signature under an Ed25519 key ID fails on the signature; an HMAC key cannot be registered under `trust.ed25519.N`; the caller cannot name the algorithm; (b) a v1 signature as v2 and the reverse, a v2 record signature as v3, bare JCS, the confirmation-request label: each void; (c) a leaked grant key forges no receipt, verdict or Record event (identity pin); (d) a small-order public key is refused (keydir and registry); (e) a retired or revoked key authorises nothing, an unregistered key ID is `UNKNOWN`; (f) a forgotten `.pub` of a revoked key still mounted: the archive wins; (g) clock skew: not a verifier input except the compromise comparison, which fails closed on an object with no time; grant windows are E2's, unchanged. Not covered: a compromise of the whole core process (the honest limit); the in-database check of grants (none, by instruction).
- `git diff --stat` inside the allowlist: the paths are `services/core/{trust,platform,execution,cmd,orchestrator,record/payloadguard,adapters/outcome_e2e}`, `tools/lint`, `tools/ci/neutrality_baseline.json`, `deploy/compose`, `docs/security`, two as-built notes under `docs/`, `status/SEC-20.md`. The adapters path is the CONFLICT above. No `.github`, no `CODEOWNERS`, no migration, no contract.
- gitleaks, `check_pr_trace.py`, `golint`, `neutrality_guard.py`: see the PR body for what was run and its result.

## Index rows to add (for the IO; I did not edit the shared index files)

`docs/architecture.md`:

| Module | REQ | SoT | Note |
|---|---|---|---|
| `trust/grants/trustkey` | REQ-SEC-005, REQ-SEC-009 | §47.4, INV-29 | file backend of Trust's Ed25519 seeds; only package trust imports it |
| `trust/custody` | REQ-SEC-005, REQ-EXE-001 | §47.4, INV-03 | opens the keys, publishes the public halves, probes the round trip |
| `platform/sigverify/keydir` | REQ-SEC-005, REQ-AUD-006 | §47.4 | the public key directory and the append-only archive |
| `platform/sigverify/sigtest`, `trust/grants/granttest` | AGENT-25 | | synthetic keys for tests; test files only (lint `signer-test-import`) |

`services/core/platform/README.md`: `sigverify/keydir`, `sigverify/sigtest` rows. `services/core/README.md`: `trust/custody`. Lint README rule table (`tools/lint/README.md`, not a shared index; add the two rows): `signing-key-import`, `signer-test-import`.

## Pre-work for the next agent

- Exact next step: SEC-21 (the other signers: receipts, verdicts, Record events through the same `sigverify` kinds), and the Founder's answers above (exemption for core-frozen-diff; KEY_ROTATED; qualsig; migration 0013).
- Open questions (owner: Founder via IO): the four above.
- Files to read first: `docs/security/key-management.md`, `services/core/trust/custody/custody.go`, `services/core/platform/sigverify/keydir/keydir.go`.
- Do not touch: `migrations/0013*`; the HMAC replay half of `platform/sigverify` (deleted only when no HMAC material remains outside synthetic fixtures).
