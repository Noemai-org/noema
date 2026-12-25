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

# IO QA re-run (A1794), 2026-12-23

Head tested: `37523b572` (base `feat/SEC-19-signer-interface-on-1586`). `GOTOOLCHAIN=go1.24.13 go version` printed `go version go1.24.13 linux/amd64`; CI gofmt first on PATH. The pgsodium shim was applied temporarily (never committed) because several packages append signed Record events. Baseline before any mutant, `go test -race -count=1` on each mutated package with the shim: custody ok, execution/controller ok (166 s), platform/sigverify (+keydir, sigtest) ok, trust/grants (+keyfiles, trustkey) ok, record/payloadguard ok, cmd/core ok (234 s).

The mutant edits are the ones in the author's scratch script (`mutant.py`, one exact text replacement each, count checked); I re-ran them myself with `-race` under go1.24.13, one at a time, reverting after each. For the three slow packages the author's named test was run alone with `-run` (`execution/controller` takes 166 s a run, `cmd/core` 234 s).

| # | Mutant | File and edit | Killing test observed | Result |
|---|---|---|---|---|
| 1 | custody skips the probe | `trust/custody/custody.go`: the probe's `return fmt.Errorf("what Trust signs does not verify...` -> `return nil // ...` | `TestTheArchiveStopsAStart` | KILLED |
| 2 | E1 reads every major as v1 | `execution/controller/controller.go`: `case "2": return sigverify.GrantV2, true` -> `GrantV1` | `TestAV2GrantCarryingEveryOtherV2MemberRunsToAReceipt` | KILLED |
| 3 | no identity pin | `platform/sigverify/sigverify.go`: the `k.Algorithm == Ed25519 && rl.edIdentity != "" && identityOf(...)` condition -> `false` | `TestAGrantKindSignedByAnotherIdentityIsRefused`, `TestTheTrustKeySignsNoReceiptVerdictOrRecordEvent` | KILLED |
| 4 | Authorise replays | `platform/sigverify/authorise.go`: `PurposeAuthorise` -> `PurposeReplay` | `TestAuthoriseRefusesHMACAndARetiredOrRevokedKey`, `TestARetiredKeyReplaysButNeverAuthorises`, `TestARevokedKeyIsUntrustedFromTheCompromise` | KILLED |
| 5 | nil verifier passes E1 | `controller.go`: `if !ok \|\| c.Keys == nil { return false` -> `if !ok { return true` | `TestANilAuthoriserVoidsEverything` | KILLED |
| 6 | archive does not override a mounted key | `keydir/keydir.go`: `delete(active, id) // the archive wins` -> comment | `TestTheArchiveOverridesAMountedActiveKey` | KILLED |
| 7 | a key retired twice | `keydir/keydir.go`: the `if seen { return errors.New("a key is retired once...") }` -> `_ = seen` | `TestTheArchiveIsAppendOnlyInEffect` | KILLED |
| 8 | no write-bit check | `keydir/read_unix.go`: `info.Mode().Perm()&0o022 != 0` -> `false` | `TestAWritableOrLinkedFileIsRefused` | KILLED |
| 9 | the oldest key signs | `trustkey/trustkey.go`: `r.keys[0].priv` -> `r.keys[len(r.keys)-1].priv` | `TestTheNewestKeySignsAndBothVerify` | KILLED |
| 10 | any identity loads | `trustkey/trustkey.go`: file regexp `^trust\.ed25519...` -> `^[a-z-]+\.ed25519...` | `TestOnlyAWellNamedKeyOfTheIdentityTrustLoads` | KILLED |
| 11 | issuer takes any signer | `trust/grants/grants.go`: `!IsTrustKeyID(signer.KeyID()) \|\|` -> `false \|\|` | `TestTheIssuerRefusesAnySignerButATrustEd25519One`, `TestASignerWithNoKeyIDDoesNotStartAnIssuer` | KILLED |
| 12 | record v3 under the v2 label | `trust/grants/record_v3.go`: `DecisionRecordLabelV3` -> `DecisionRecordLabelV2` | `TestARecordIsSignedWithTheTrustKeyAndVerifies`, `TestASignatureUnderOneVersionsLabelNeverVerifiesAsAnotherVersions` | KILLED |
| 13 | guard exempts any member ending in sig_key_id | `record/payloadguard/guard.go`: `HasSuffix(path, "/sig_key_id")` -> `HasSuffix(path, "sig_key_id")` | `TestTheDecisionKeyMemberIsExemptInTheKeyIDShapeOnly` | KILLED |
| 14 | retired HMAC setting not refused in Trust | `cmd/core/wire_trust.go`: delete the `refuseRetiredGrantSetting(env)` check | `TestTheRetiredHMACGrantKeySettingIsRefusedOnEveryPath` | KILLED |
| 15 | publish overwrites | `trust/custody/custody.go`: add `_ = os.Remove(path)` before `os.Link(tmpName, path)` | `TestTwoStartsWithDifferentKeysOverOnePublicDirectoryNeverOverwriteEachOther` | KILLED ONLY SOMETIMES: see finding 1 |
| 16 | verifier accepts a retired key | `sigverify.go` `allows`: retired branch `if p == PurposeAuthorise {` -> `if false {` | `TestAuthoriseRefusesHMACAndARetiredOrRevokedKey`, `TestARetiredKeyVerifiesOldMaterialButNeverAuthorises` | KILLED |
| 17 | tenant not bound | `sigverify.go`: the `boundTenant` call -> `error(nil)` | `TestAuthoriseFailsClosed`, `TestTheTenantIsBound` | KILLED |
| 18 | E1 ignores the signature | `controller.go`: `return c.Keys.Authorise(...` -> `return error(nil) == nil \|\| c.Keys.Authorise(...` | `TestE1FailsClosedForEveryWrongSignature` | KILLED |

17 killed on every run, 1 (#15) killed only some of the time, 0 never killed.

## Findings

1. **Mutant #15 is detected by a race, not by an assertion.** The named test runs two `custody.Open` calls at once and passes only if the file-exists check and the link do not interleave with the mutant's `os.Remove`. Run alone: in the full-package run of the mutant it PASSED (survived) once; in six more full-package runs it failed in 2 of 6; with `-count=15` of that one test it failed in 3 of 3 batches (for example `custody_test.go:244: round 3: 2 starts won (<nil>, <nil>)`). The unmutated head passed every time. So the guarantee "the public file is linked, never replaced" is only probabilistically pinned. A deterministic test is missing: pre-create a public file with a different key between the existence check and the link is not reachable without a hook, but a test that makes the existing-file branch and `os.Remove` observable (for example a directory whose `Remove` would succeed while the file is read-only and held) would pin it. Not fixed here; for SR to weigh.
2. The status file says the deploy python tests are those in the `deploy/compose` commit; it does not list their commands. I ran all of them (below).
3. `execution/e2e` `TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver` fails with the shim here and on the base `e215a5df6` with the shim (same test, run alone on the base). It is the known shim environment failure (the shim accepts every signature). Not a finding on this PR; it needs the real extension in CI.

## Red commit (A1737)

`dd13378a8` checked out detached with the shim, `go test -race -count=1` on each package:
- `platform/sigverify`: FAIL, 7 tests (`TestAuthoriseAcceptsATrustGrantOfBothMajors`, `TestAuthoriseRefusesHMACAndARetiredOrRevokedKey`, `TestAGrantKindSignedByAnotherIdentityIsRefused`, `TestTheTrustKeySignsNoReceiptVerdictOrRecordEvent`, `TestDecisionRecordKindsAreDomainSeparated`, `TestAuthoriseFailsClosed`, `TestTheTagsAreThoseTheSignersUse`); first line `authorise_test.go:111: bad signature: got sigverify: this material may not be used for this purpose, want sigverify: the signature does not verify`.
- `platform/sigverify/keydir`: FAIL, 5 tests (the status says 7; I counted the first five lines of output and cut the list at 14 lines, so the count of 7 is not contradicted) including `TestAnActivePublicKeyAuthorises`, `TestTheArchiveOverridesAMountedActiveKey`.
- `trust/custody`: FAIL, 4 tests; first line `custody_test.go:138: custody: not built`.
- `trust/grants`: FAIL, 7 tests shown (`TestAnEd25519SignerIssuesGrantsThatAreAuthorised`, `TestEveryMemberOfAGrantIsCoveredByTheSignature`, ...); `trust/grants/trustkey`: FAIL, 4 tests.
- `execution/signing`: FAIL, `TestARecordEventThisRingSignsVerifiesThroughTheRegistry`.
- `execution/controller`: `[build failed]` (the by-design red: `Controller.Keys` changes type).
- Lint canaries: `python3 -I tools/lint/run.py --canaries` printed `[FAIL] canary 'signer-test-import': rules fired none` and `[FAIL] canary 'signing-key-import': rules fired none`. At the head both print `[PASS] ... rules fired ['...']`.
All reds are real failures (assertion or the stated build failure), none passes.

## Toolchain checks at `37523b572`

- `gofmt -l .` (services/core, CI gofmt): empty.
- `go vet ./...` (services/core, go1.24.13): no output, exit 0.
- `python3 -I tools/codegen/generate.py --check`: `codegen OK: the committed types are exactly what contracts/schemas generate`.
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1` with the shim on the 19 packages with changed Go files (`adapters/outcome_e2e`, `cmd/core`, `cmd/grantdrill`, `execution/controller`, `execution/e2e`, `execution/ledger`, `execution/signing`, `orchestrator/portadapters/trust`, `orchestrator/portadapters/trustpg`, `platform/crypto`, `platform/sigverify/...`, `record/payloadguard`, `trust/custody`, `trust/grants/...`, `trust/recorder`): all `ok` except `execution/e2e`, whose one failure is the known shim set (finding 3).
- `tools/lint`: `python3 -I tools/lint/run.py` prints `lint OK`; `--canaries` all PASS; `golint -root ../../..` prints `[]`; `go test` in `tools/lint/golint` ok. `python3 tools/ci/neutrality_guard.py` exit 0.

## Deploy / compose python and shell tests (the Tier 1 deploy commit `ecde6abea`)

- `deploy/compose/grant-keys/test_init.py`: run as `nobody` (`setpriv --reuid=nobody --regid=nogroup --clear-groups python3 -m unittest test_init`): `Ran 6 tests ... OK`.
- `deploy/compose/netcheck`: `python3 -m unittest discover -s . -p 'test_*.py'` (includes `test_ten01.py`): `Ran 34 tests ... OK`.
- `deploy/compose/test_secrets_local.sh`: `secrets_local.sh: ok`.

## Not run

CI and the GW1 replay (no Docker; the author did not claim it either; A1786 keeps the PR Draft until the EL's run). No `make bench-up`. The compose files were not started.

# Session 2026-12-23 · SEC-20c

## Session summary
- Why: IO's independent QA found hand mutant 15 (`_ = os.Remove(path)` immediately before `os.Link(tmpName, path)` in `trust/custody/custody.go`) was killed only through a goroutine race (about 2 of 6 full runs) in `TestTwoStartsWithDifferentKeysOverOnePublicDirectoryNeverOverwriteEachOther`. The property "a public key file is linked, never replaced" had no deterministic pin.
- Seam (AGENT-19, no behaviour change): the last step of `publish` (`os.Link` and its error handling, moved verbatim) is now the unexported function `putInPlace(tmpName, path, id, want)`. No hook, no global state. `publish` calls it with `return putInPlace(...)`.
- Tests added (REQ-SEC-005, INV-03, INV-29), file `trust/custody/link_internal_test.go`, SYNTHETIC content, no goroutines: `TestPutInPlaceNeverReplacesAFileHoldingAnotherKey` (the destination already holds key A; linking key B fails closed, the file is byte-identical and the same inode), `TestPutInPlaceAcceptsTheSameKeyWithoutReplacingTheFile` (same key accepted, same inode), `TestPutInPlaceLinksIntoAFreeName`. The race test is kept.
- Red seen (the new tests against mutant 15): 30 separate runs of `go test -count=1 -run PutInPlace ./trust/custody/` with the mutant: 30/30 FAIL. Failure lines: `link_internal_test.go:32: a public file holding another key was accepted` and `link_internal_test.go:59: the public file was replaced by a new file`. Unmutated: `go test -race -count=30 -run PutInPlace`: ok. Note: the test and the seam are one commit; the red is the mutant run, not a separate red commit (the seam is a pure move).
- Unmutated full package: `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./trust/custody/...` ok, four runs in a row. `gofmt -l trust/custody` empty, `go vet` clean, golint `[]`.

# Session 2026-12-23 · SEC-20d

## Session summary
- Why: after noema#1633, #1636 and #1623 landed and main was merged into this branch (113af880e), CI job `static` failed at `go vet ./...`: `cmd/core/rcv04_g2_partial_test.go:287:97: cannot use keys (*crypto.KeyRing) as controller.KeyVerifier ... does not implement sigverify.Authoriser (missing method Authorise)`.
- Root cause: RCV-04's test (G2 partial failure ends ESCALATED with no further write, A1550) landed on main after SEC-20 changed `executionSeams.Keys` from the HMAC `KeyRing` to the `sigverify.Authoriser` seam. Both sides were correct alone; the merge combined them.
- Red (seen locally, CI's Go 1.24.13): `go vet ./...` on 113af880e printed the line above.
- Fix (test only, one file `services/core/cmd/core/rcv04_g2_partial_test.go`): the stand-in Trust (`g2pTrust`) holds a `sigtest.Ring` (SYNTHETIC Ed25519, key id `trust.ed25519.1`, as `rcv06_rig_test.go` does) and signs each grant as Trust does; `executionSeams.Keys` is `keys.Authoriser()` (public keys only). Grants stay decision-grant 1.0 and use `crypto.GrantSigningMessage`. No assertion was changed, weakened or removed; no HMAC reintroduced.
- Concurrent push: another session pushed 9c4c8bcca (same conversion) while this ran; it was merged, not overwritten. Its one difference was signing the decision-grant 1.0 grants with `GrantV2SigningMessage` (the v2 label); that fails `TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite` under the Authoriser (observed FAIL with the v2 label, PASS with `GrantSigningMessage`, the label of schema 1.0), so the label is restored to `GrantSigningMessage`.
- Tests: `TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite` (REQ-SEC-005, A1550) now runs real Ed25519 grants through Execution's Authoriser.
- Regression cases added: none (the existing test is the case). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR/EL read; GW1 replay by the EL keeps the PR Draft (A1786, A1813).
- Do not touch: the HMAC replay verifier in `platform/sigverify` (read-only by design).

## SEC-20d (continued): key ID form and the duplicate-seed finding (Codex P2, #1625)
- Key ID: the head 9c4c8bcca (another session's push) used `k_g2p`, which the registry refuses (`sigverify: the key ID is not in a form this registry accepts`). This branch's RCV-04 test uses `trust.ed25519.1` (commit 2431b04ad).
- Codex P2 (`trust/grants/trustkey/trustkey.go`, Load): a rotation overlap whose new file held the old seed was accepted and published one public key under two IDs. Fixed: `Load` refuses a seed or a derived public key already held by another file, before the ring is built, with the typed `trustkey.ErrDuplicateKey` (wraps `ErrKeys`; names the key ID, never a seed).
- Red (commit 7c11fbde0, before the fix): `TestTheSameSeedUnderTwoKeyIDsIsRefused` FAIL: `trustkey_test.go:263: ring trustkey.Ring{trust.ed25519.2, trust.ed25519.1; key material redacted} err <nil>: a duplicate seed must fail closed with ErrDuplicateKey`. Also added `TestTwoDifferentSeedsStillLoadWithTwoDifferentPublicKeys` (passes before and after).
- Hand mutants (edit of the `if seeds[sd] || pubs[string(pub)] {` line; `go test ./trust/grants/trustkey`): A `if false {` killed by `TestTheSameSeedUnderTwoKeyIDsIsRefused` (line 263 above). B `if seeds[sd] && false {` (a check that never fires, standing for a check on IDs) killed by the same test, same line. C `if len(found) > 1 {` (rejects every overlap) killed by `TestTheNewestKeySignsAndBothVerify` (`trustkey_test.go:79: ... one key under two key IDs`) and `TestNothingPrintsAKey`. D (`pubs` only) and E (`seeds` only) SURVIVE: they are equivalent mutants, because an Ed25519 public key is a function of the seed, so either map alone catches every case; both are kept as defence in depth, as the Codex finding asked.
- Finding, not fixed (outside this finding's code, reported to IO): `platform/sigverify/keydir.Load` and `sigverify.NewRegistry` do not refuse one Ed25519 public key under two key IDs. In the public directory (two `.pub` files with equal content) or in the archive (a key RETIRED or REVOKED under one ID and the same public key ACTIVE or mounted under another), a revoked or retired key's holder keeps a valid ACTIVE ID. Trust's own loader now cannot publish such a pair, but a hand-edited public directory or archive can. Suggested follow-up: refuse a duplicate Ed25519 public key across all IDs in `NewRegistry` (typed error), with a test in `sigverify` and `keydir`. `custody.publish` writes by ID and compares per file, so it adds no duplicate by itself.

## SEC-20e, 23 Dec
- Finding (SEC-20d QA): `keydir.Load` accepted one Ed25519 public key under two key IDs (two equal `.pub` files, or an archive RETIRED/REVOKED record under one ID beside the same key mounted ACTIVE under another), so a holder of a revoked key kept a valid active ID.
- Fix (only `services/core/platform/sigverify/keydir/keydir.go`): `refuseSharedPublicKey` runs over the final key list (archived and active, any state) before `sigverify.NewRegistry`, and fails closed with the typed `keydir.ErrDuplicatePublicKey` (wraps `ErrKeyDir`; names the two key IDs in sorted order, never key bytes). A key archived and mounted under the SAME ID is one entry and loads as before.
- Red (commit 544e290ba, sentinel only, no check): `TestOnePublicKeyUnderTwoKeyIDsIsRefused` FAIL on all six cases, e.g. `keydir_test.go:352: retired under 1, active under 2: err <nil>: a public key under two key IDs must fail closed with ErrDuplicatePublicKey`. `TestDistinctKeysAndASameIDArchiveStillLoad` (distinct keys, rotation overlap, retired key archived and mounted under the same ID, retired then revoked under the same ID) passes before and after.
- Hand mutants (edit in `refuseSharedPublicKey` or its call; `go test ./platform/sigverify/keydir`), all killed: M1 call removed (line 352, `retired under 1, active under 2: err <nil>`); M2 compares IDs only, not bytes (line 352, `two mounted files, equal content: err <nil>`); M3 skips archived keys, compares non-archived only (line 352, `two archived IDs, one key` and `retired under 1, active under 2`); M4 skips REVOKED (line 352, `revoked under 1, active under 2`); M5 skips RETIRED (line 352, `retired under 1, active under 2`); M6 active vs active only (line 352, `retired under 1, active under 2`); M7 refuses any two keys (`keydir_test.go:81`, `:182`, `:202`, `:224`: a good case refused); M8 error leaks key hex (line 362, `the error holds key bytes`); M9 untyped error (line 352, `err ... share a key`).
- NOT done, for the follow-up: `sigverify.NewRegistry` (#1604, SEC-18, not edited) has the same gap: it registers one public key under two key IDs. Proposed follow-up after #1604 merges: refuse a duplicate Ed25519 public key across all IDs in `NewRegistry` with a typed error wrapping `ErrRegistry`, with a test in `sigverify`; `keydir` then keeps its own check (it names the key IDs and fails before the registry is built).
