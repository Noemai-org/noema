# Status · SEC-24 · the managed key service

Updated 2026-12-24. All data is SYNTHETIC. Two phases: the design note (#1686, merged into this branch) and the build (this PR, release 4, stacked on #1692). Rulings A1894 to A1897 and A2009 to A2020 are Interim until the Steward commits them (AGENTS §2.3). No provider is chosen; **the real-provider test is NOT RUN**.

## Audit (AGENTS §3a): done-when against what exists

| Done-when item (release 4 assignment) | What the base satisfies | What this PR built | Not done |
|---|---|---|---|
| A2013: `Sign` takes a ctx on the one interface, propagated to every caller | `platform/signer.Signer` (SEC-21-2, #1692): `Sign(msg)` | `Sign(ctx, msg)`; `trustkey`, `signing.Key`, `sigtest`, `grantdrill` implement it and refuse a done context; ports: `chain.Signer.SignRecordEvent`, `controller.ReceiptSigner.SignReceipt`, `verifier.Signer.Sign`, `grants.Issue/IssueV2/IssueStepV2`, `SignRecordV2/V3`, `SignConfirmationRequest`, `signing.Ring.*`/`SignWith`/`SignJCSWith`, `custody.Open`, the sweeper (`recover.go`) | `cmd/core/wire_trust.go` and `cmd/grantdrill` pass `context.Background()` to `custody.Open` at start-up (the file backend cannot block; a managed signer carries its own required call deadline) |
| A2016: largest object per signed kind from `/contracts`; fixed-size digest form under a new label where it can exceed 4096 | nothing | the bound is computed from the schemas (`platform/sigverify/contractbound_test.go`); five kinds can exceed it (grants, confirmation request, Decision Records, receipt, verdict); each has a digest form (`crypto.DigestSigningMessage`, `sigverify` `…Digest` kinds, `signing.ReceiptDigestTag`, `OutcomeVerdictDigestTag`); old signatures verify; both forms tested; the managed signer refuses an oversize message | **no live path selects the digest form**: that needs a new contract version per kind and, for receipts, the in-database check of migration 0013 (A2014): a contract and migration decision for the Architect (see CONFLICT below) |
| Test double of the provider (A2018) | nothing | `platform/signer/keyservicetest`: in process, TLS on loopback, derived SYNTHETIC keys, no mock library, independent SigV4 check, faults: slow, dropped connection, throttled, internal, denied, disabled, short signature, not base64, not JSON, wrong key, wrong message, wrong algorithm, huge answer, other public key, redirect; plus latency, per-power principals, a guard that no non-test file imports it | |
| A2015: managed signer, plain HTTPS, in-repo SigV4, no SDK, one key per key version, one identity per power, short-lived credentials for a real tenant, every deadline/retry/tolerance a required setting | the pattern in `record/anchor/s3.go` | `platform/signer/managed` (Signer, Pin, Settings with no default, `LoadSettings`, SigV4 pinned to the published vector, no redirect, typed failures, observer), `platform/signer/managedcustody` (start-up: published and pinned key, service holds it, probe verifies through the directory) | not run against a real provider (NOT RUN); the credential source for the core's principals (Founder/EL, Q6) is a port with no implementation |
| A2018 failure semantics | `controller.Recover` (sweeper) writes `OUTCOME_UNKNOWN` | E8 failure is a refusal (grant unspent, nothing sent); E11 failure leaves the attempt open, nothing re-sent, sweeper closes it as UNKNOWN after recovery, one alert (`controller.RecoveryAlerter`); service down at every `controller.Point` never causes a second dispatch | the alert port is not wired to a real alert sink in `cmd/core` (the console/health release) |
| A2017: key + anchoring check at grant issuance in the existing modes check | `trust/modes` is not in this branch (it is in #1622, #1628, #1637) | `trust/keycustody` (`Refusal(synthetic, Inputs)`): managed, rotation in force, anchors current; each missing part is a refusal naming the part and no value; no waiver | **not wired into `modes.CheckGoverned` and `AuthorizeStep`**: merging the TRU-24 stack conflicts in generated and composition files (`registry_gen.go`, `compose.go`, `wire_worker_ports.go`, `execution_side.go`, `recorder.go`). The wiring is a small change, written out in `docs/design/managed-key-service-addendum.md` §2.4. The anchor status source does not exist (REC-07), so `AnchorFound` is false: GOVERNED is refused on a real tenant, the safe state |
| Custody + A2019 rotation by one authorised operator with a fresh sign-in; revocation and compromise procedures; RUN the drill against the double | `cmd/grantdrill` (file backend) | `platform/signer/rotation` (`Begin`, `Retire`, `Revoke`, `DirPublisher` over `keydir`), procedures in `docs/security/key-management.md`, the drill for all nine identities against the double: **PASS, evidence below** | wiring the operator's verified session to `rotation.Actor` (console release); a command (`cmd/keydrill`): the drill is a Go test |
| Measure how signing delay slows a tenant's Record append | the lock-then-sign order in `chain.Append` | `record/chain/signing_delay_test.go`, table in the addendum §2.2; no setting proposed from it | the real provider's figure (NOT RUN) |
| Update the design note with corrections | #1686 | `docs/design/managed-key-service-addendum.md` (this branch; #1686's branch is not edited): SEC-21 exists; AWS message limit 4096 bytes; shared ECC quota 1,000 requests per second; $1 per key per month; ECC example $0.15 per 10,000 requests | |
| REC-07 | | not started (separate later slice, as instructed) | everything |

## Overlap check (§3b)

Stacked on #1692 (`feat/SEC-21-3-record-signers-custody`, base of this PR) with `origin/docs/SEC-24-managed-key-service` merged (no rebase). Touched non-test paths and the open branches that also touch them: `trust/grants`, `execution/signing`, `execution/controller`, `record/chain`, `outcome/verifier`, `trust/recorder`, `trust/custody`, `cmd/core` (`compose_verifier.go`, `wire_trust.go`) and `platform/sigverify`/`platform/crypto` are also edited by the open stacks #1622/#1628/#1637, #1623 and the release-1 and release-2 PRs. The `Sign(ctx, …)` signature change is a one-line change at each call site there; whichever merges first wins and the later one takes the new signature (A771; AGENTS §3b). New behaviour is in new files (`platform/signer/managed`, `keyservicetest`, `managedcustody`, `rotation`, `trust/keycustody`, `execution/signing/service.go`).

## Red-first evidence (AGENTS §8): the red commits and what failed

Every red commit builds nothing in the package it names, observed with `go vet` at that commit (Go 1.24.13):

| Red commit | Slice | Observed |
|---|---|---|
| `27e06d128` | A2013 ctx | `vet: execution/signing/signer_ctx_test.go:41:88: too many arguments in call to signing.SignWith`; `record/chain`: `too many arguments in call to s.inner.SignRecordEvent` |
| `14a0dda66` | A2016 digest | `undefined: sigverify.GrantV1Digest`; `undefined: signing.ReceiptDigestTag` |
| `3d50b276b` | managed signer, settings, SigV4 | `no required module provides package …/platform/signer/keyservicetest` (and `managed` has no non-test files) |
| `31db85bc2` | E8 and E11 | same, `execution/ledger` (the tests were later moved into `scope_spend_test.go` because the neutrality baseline admits no new file with the word of the package name; history is not rewritten) |
| `4390753f0` | `trust/keycustody` | `no non-test Go files in …/trust/keycustody` |
| `943879907` | rotation, managedcustody, drill | `no non-test Go files in …/rotation` and `…/managedcustody` |

The red is a build failure, not an assertion failure: the tests name APIs that did not exist. The assertions were then seen to fail under hand mutants (below).

## Test evidence (what I ran, with Go 1.24.13 first on PATH, `-race -count=1`, the sandbox pgsodium shim applied for DB tests and never committed)

- `go vet ./...`, `go build ./...`, `gofmt -l .` (empty), the repo's `golint` (`[]`: clean; an earlier run flagged my tests for `time.Now`, floats in `record` and a `record/chain` import of `execution/signing`, all fixed), `python3 tools/ci/neutrality_guard.py` (exit 0).
- Touched packages and the new ones, wide run, with the shim: result in the PR body (read from the final run, not assumed).
- The 13 tests that fail under the shim on the base (`platform/db` 6, `record/chain` 4, `record/keyannounce` 2, `trust/policystore` 1: forged-signature tests, since the shim accepts every signature, and four that need the extension itself) fail identically on this branch; the two failing sets are equal by name (base run and final run of this branch, `-race`). Every other touched or new package passed: `adapters/outcome_e2e`, `cmd/core`, `cmd/grantdrill`, `execution/controller`, `execution/ledger`, `execution/signing`, `internal/recordsig`, `outcome/store`, `outcome/verifier`, `platform/crypto`, `platform/sigverify` (and `keydir`, `sigtest`), `platform/signer/keyservicetest`, `managed`, `managedcustody`, `rotation`, `trust/custody`, `trust/grants` (and `trustkey`), `trust/keycustody`, `trust/recorder`.

## Rotation drill (D1 to D7), against the double. NOT a real provider.

```
ROTATION DRILL 2026-12-24 clock=SYNTHETIC backend=synthetic-double provider=NOT RUN (no real provider was called)
identity=<each of the nine>   from=<id>.ed25519.1 to=<id>.ed25519.2
D1 valid_rejected=0 of 27   D2 forged_accepted=0 of 10 (a..f)   D3 replay_old=ok authorise_old=refused
D4 revoked: before=ok at=refused after=refused no_time=refused   D5 unpublished_key_signs=0
D6 fallback_signed=0 unsigned_accepted=0 (faults: disabled, down, error, malformed, slow, throttled, wrong_key)
D7 service_calls=19 record_objects=19 diff=0
result=PASS
```

All nine identities (`trust`, `core-trust`, `core-execution`, `core-outcome`, `core-workflows`, `core-edge`, `core-evidence`, `core-explainer`, `admin`) printed the same counts and `result=PASS`. Reproduce: `cd services/core && go test -race -count=1 -v -run TestTheRotationDrillForEveryIdentity ./platform/signer/rotation`. The drill uses the real verifier (`sigverify`) over the real public-key directory loader (`keydir`), the real managed signer over real HTTPS to the double.

## Hand mutants (each edit, the test that kills it)

Each mutant was applied to the file named, the named test run, and the file restored. M8, M12 and M16 first SURVIVED or did not apply; the tests were strengthened and re-run (M8: a missing member was tested by renaming it, which the strict decoder refused for another reason; M12: no test pinned the digest message bytes independently; M16: the first edit did not compile).

| # | Mutant | Killed by |
|---|---|---|
| M1 | `signCanon` drops the context check | `TestACancelledContextSignsNothing` |
| M2 | managed signer returns a signature without verifying it under the pinned key | `TestEveryFailureOfTheServiceGivesNoSignature` |
| M3 | managed signer does not refuse an oversize message | `TestAMessageOverTheLimitIsRefusedAndNeverSent` |
| M4 | managed signer retries a denied call | `TestAFailureARetryCannotFixIsNotRetried` |
| M5 | managed signer follows redirects | `TestARedirectIsNeverFollowed` |
| M6 | one attempt more than the setting | `TestTheRetryBudgetIsSpentAndThenThereIsNoSignature` |
| M7 | a real tenant accepts a long-lived credential | `TestARealTenantUsesShortLivedCredentialsOnly` |
| M8 | `attempts` has a default | `TestEverySettingIsRequiredAndHasNoDefault` (after the fix) |
| M9 | keycustody accepts a key dated in the future | `TestARealTenantIsAllowedGOVERNEDOnlyWithAllThreeParts` |
| M10 | anchor boundary off by one | `TestTheBoundariesOfRotationAndAnchoringAreExact` |
| M11 | a file signer reads as managed | `TestTheBackendIsTheTypeOfTheComposedSigner` |
| M12 | digest message drops the suffix | `TestTheDigestMessagesAreExactlyTheirSpecification` (after the fix) |
| M13 | digest message carries the body, not its hash | `TestTheDigestMessageIsFixedSizeAndCoversTheDigestOfTheBody` |
| M14 | rotation accepts a sign-in from the future | `TestOnlyAnAuthorisedOperatorWithAFreshSignInMayRotate` |
| M15 | retire disables before it archives | `TestRetireArchivesBeforeItDisables` |
| M16 | rotation hands out a key that is not visible | `TestAKeyNotVisibleToTheVerifiersIsNeverHandedOut` (after the fix) |
| M17 | managedcustody skips the published check | `TestAnUnpublishedKeyIsNeverGivenASignerAndNeverSigns` |
| M18 | the issuer ignores a cancelled context | `TestACancelledContextIssuesNoGrant` |
| M19 | `chain.Append` hands the signer `context.Background()` | `TestAppendPassesTheCallersContextToTheSigner` |
| M20 | the sweeper raises no alert | `TestASigningFailureAtE11LeavesTheAttemptOpenAndIsClosedAsUnknown` |

## Adversarial QA checklist

- [x] Hand mutants of the change, each caught by a test (above).
- [x] Boundary and fault cases: empty settings, zero values, huge answer, oversize message at the limit and one over, concurrent signing (16 goroutines under `-race`), replayed grant after an E11 failure, a crash or outage at each `controller.Point`, wrong identity (another principal's credential, another identity's signature under this key ID), wrong tenant (`ten_other`), clock edges (sign-in exactly at and one nanosecond past the freshness limit, key exactly one interval old, anchor at the limit, a key or anchor dated in the future), no `compromised_since` time.
- [x] Try to break: a re-pointed key reference is caught by Pin and by start-up; an unpublished key is never asked to sign; a retry cannot change the bytes or the key reference; a redirect cannot carry a credential to another host (`NewForTest`, the only constructor that names an endpoint, is guarded against production use); a provider's text never reaches an error, a log field or a metric label (enum failures only); a signature of the wrong key, the wrong message or the wrong size never leaves the signer.
- [x] `git diff --stat` inside the allowlist: this slice's paths and the signature-change call sites; `.github/`, `deploy/`, `CODEOWNERS`, `tools/ci` untouched; the shared index files untouched (rows below).
- [x] gitleaks over `origin/feat/SEC-21-3-record-signers-custody..HEAD`, run locally: see the PR body.
- [ ] CI green at the head: read from `check-runs` after the push (the PR body says what was seen).

## CONFLICT DETECTED (template `docs/poc/perd/templates/conflict-block.md`)

- **Affected IDs:** A2016 (a fixed-size digest form "for new versions"), A2014 (the in-database signature check stays), REQ-SEC-005, REQ-AUD-006, AGENT-15.
- **Evidence:** five signed kinds can exceed 4096 bytes by their contracts (addendum §2.1). A new version of each is a new contract major; receipts and Record events are verified in the database from the full tag (migration 0013 and 0072), which A2014 keeps.
- **Safer reading applied meanwhile:** the digest form exists and verifies; no live path selects it; the managed signer refuses any message over its configured limit (a typed failure), so an oversize object gets no signature rather than a hashed or split one.
- **Alternatives:** (a) new majors for grant, confirmation request, Decision Record, receipt and verdict signing the digest form, with a migration that teaches the database check the digest tag; (b) keep the full form and bound the contracts (`maxItems`, `maxLength`) so no kind can exceed the limit; (c) accept the oversize refusal as the control.
- **Blast radius:** (a) contracts, generated models, migration 0013/0072 verification, every verifier; (b) contracts and packs; (c) none, but an unusually large object stops signing.
- **Decision required:** the Architect (and the Founder for the contract change).

## Index rows to add (the IO adds them in one change)

- `services/core/platform/README.md`: `platform/signer` (the one signer interface, `Failure`, `Error`, `Observer`); `platform/signer/managed` (the managed key-service signer: SEC-24, REQ-SEC-005); `platform/signer/keyservicetest` (SYNTHETIC test double of a key service: tests only); `platform/signer/managedcustody` (start-up of a managed signer); `platform/signer/rotation` (rotation, retirement, revocation by an authorised operator: A2019).
- `services/core/README.md` / trust: `trust/keycustody` (the key-custody part of the GOVERNED check: A1894, A2017).
- `docs/architecture.md`: `docs/design/managed-key-service-addendum.md` | SEC-24 corrections, measurements and procedures | REQ-SEC-005, REQ-AUD-006, SoT §47.4; `docs/security/key-management.md` section "A managed key service".

## Pre-work for the next agent

- Exact next steps: (1) wire `keycustody.Refusal` into `modes.CheckGoverned` and `AuthorizeStep` when the TRU-24 stack lands (addendum §2.4); (2) the Architect's decision on the digest form (CONFLICT above); (3) REC-07 (a command that runs anchoring, the verifier's check, a stored result and a status the console can read), which gives `AnchorFound`; (4) when the Founder chooses a provider and the settings, run the drill and the measurement against a labelled non-production account in a protected CI Environment.
- Open questions (owner): the credential source for each power's principal (Founder/EL, Q6); the provider, rotation interval, per-call deadline, attempts, backoff, credential age, sign-in freshness, anchor interval and tolerance (Founder, no default exists); whether a summary Record event is written after an outage (Architect, Q9).
- Files to read first: `docs/design/managed-key-service-addendum.md`, `platform/signer/managed/doc.go`, `platform/signer/rotation/rotation.go`, `trust/keycustody/keycustody.go`.
- Do not touch: #1625, #1637 branches; no real key, credential or provider account in any file.

---

# Session 2026-12-25 · SEC-24 · A2130 the fixed-size signing form, live-ready (its own Tier 1 slice; stacked on #1777)

All data is SYNTHETIC. Rulings A2127 to A2133 are Interim until the Steward commits them (AGENTS §2.3). The migration number 0105 is a placeholder (A2008).

## Audit (AGENTS §3a): done-when against what exists

| A2130 item | What the base (#1777) satisfies | What this slice built | Not done |
|---|---|---|---|
| a new contract major for each signed kind that can exceed the limit (AGENT-15: version bump, migration note, regenerated models, fixtures valid and invalid) | the digest message and the `…Digest` kinds exist (`platform/crypto`, `platform/sigverify`, `signing.ReceiptDigestTag`, `OutcomeVerdictDigestTag`); no contract major | `decision-grant.v3`, `confirmation-request.v2`, `decision-record.v4`, `execution-receipt.v2`, `outcome-verdict.v2` (each is its predecessor with the new `schema_version` major and `sig` over the fixed-size message), INVENTORY rows, a dated section in `contracts/README.md`, valid and invalid fixtures (the predecessor's, re-versioned, plus one invalid for the old major), generated Go and Pydantic models, `legacy-versions.json` excuses for the five old majors, shape refusals regenerated; the new schemas reference current `common.v2/v3` and `enums.v3` only (A1383) | |
| old majors and old signatures keep verifying | `sigverify` kinds of the full forms | none of them touched; `sigverify.KindForVersion` / `SigningMessageForVersion` map each old major to its old kind | |
| the in-database check gains the form through a NEW migration (0013 and 0072 never edited, A2014) | 0013 checks a receipt in the full form | `0105_receipt_digest_signing_form.sql` (placeholder): `noema_sig.receipt_message` and a body of `execution_receipt_verify` that differs in one statement; `platform/db/receipt_digest_test.go`. Only receipts are verified in the database; grants, requests, records and verdicts have no in-database check, and Record events (0072) are bounded below the limit | |
| writers select the digest form when the active signer is managed or the kind can exceed the limit | none | **receipt and verdict writers**: `signing.ReceiptTagFor/OutcomeVerdictTagFor`, both signers (`Ring`, `ServiceSigner`), the Controller flag `ReceiptDigestForm`, the Verifier flag `VerdictDigestForm`, the verdict signer of `cmd/core`, the receipt checker of Outcome (`receiptsig`) | the **grant, confirmation request and Decision Record writers and every reader of them** (typed generated structs: `trust/grants`, `trust/recorder`, `execution/controller/decode.go`, `execution/ledger`, `trust/confirm`, the record export): each needs the new generated type and a reader that accepts both majors. The two flags are not set in `cmd/core`: no managed signer is composed there yet (the credential source of each power is a port with no implementation), so nothing writes a major 2 document live |
| until the slice is complete the managed signer keeps refusing an oversize message | `managed.Signer` refuses a message over its limit with a typed failure | unchanged, and this PR must not merge as "complete": the "Not done" section below | |

## Overlap check (§3b)

Stacked on #1777 (`feat/SEC-24-managed-key-service`, head `dc1ac8775` when cut). New non-test paths: new files under `contracts/`, generated files, `migrations/0105_…` (the number may collide with any open migration: A2008, renumber at merge), `platform/sigverify/sigverify.go` (additions at the end), `execution/signing/{signing,service}.go`, `execution/controller/{controller,types}.go`, `outcome/receiptsig/receiptsig.go`, `outcome/verifier/{types,verdict,verifier}.go`, `cmd/core/compose_verifier.go`. Open PRs that touch the same files: #1790 and its stack (`cmd/core`), #1625 (the signing release), G2's #1745 (Record events, no overlap). The changes are additions; whichever merges first wins.

## Red-first evidence

| Red commit | Slice | Observed (local, Go 1.24.13) |
|---|---|---|
| `9603a6b9f` | new majors, `KindForVersion` | build failure: `undefined: sigverify.Family` |
| `665a99a5e` | database accepts major 2 in the digest form | the positive cases cannot fail under the sandbox shim (it accepts every signature); **red not observed in CI: queue** for this commit; its negatives fail under the shim by design and run in CI where pgsodium exists |
| `0680c3927` | `receipt_message` | `ERROR: function noema_sig.receipt_message(unknown, unknown) does not exist (SQLSTATE 42883)` |
| `f3cc9a1b2` | receipt and verdict tags, the Controller flag, the receipt checker | build failures `undefined: signing.ReceiptTagFor`, `c.ReceiptDigestForm undefined`; `receiptsig`: `version 2.0, digest form true: INVALID <nil>, want VALID` (assertion failure) |
| `0ba7672bc` | the verifier flag | `cfg.VerdictDigestForm undefined` |

## Test evidence

`go vet ./...`, `go build ./...`, `gofmt -l .` (empty, Go 1.24.13), the repo's `golint` (`[]`), `python3 -I tools/codegen/generate.py --check` (OK), `python3 tools/contracts/validate.py` (all PASS), `python3 -m unittest discover -s tools/contracts` (859 tests OK), `tools/codegen` unit tests (52 OK), `services/model` `test_contracts_generated.py` (4 passed), `-race` on `platform/sigverify`, `execution/signing`, `execution/controller`, `outcome/receiptsig`, `outcome/verifier` (all ok), `TestEveryTenantTable` (ok). `platform/db` under the shim: the six tests that fail on the base fail identically, plus `TestAReceiptSignedInTheWrongFormOrByAStrangerIsRefused`, which expects forgeries to be refused and cannot under the shim; it runs in CI.

## Hand mutants (each edit, the test that kills it)

| # | Mutant | Killed by |
|---|---|---|
| N1 | grant major 3 reads as the full-form kind | `TestTheKindOfADocumentFollowsItsSchemaVersionAndNothingElse` |
| N2 | `ReceiptTagFor` ignores the version | `TestTheTagOfAReceiptAndAVerdictFollowsTheirSchemaVersion`, `TestAReceiptIsSignedInTheFormOfItsVersionByBothSigners` |
| N3 | the major-2 pattern is `^2` (accepts 20.0, 2.x) | `TestTheTagOfAReceiptAndAVerdictFollowsTheirSchemaVersion` |
| N4 | `receiptsig` ignores the version | `TestAReceiptIsCheckedInTheFormOfItsOwnVersion` |
| N5 | the Controller ignores `ReceiptDigestForm` | `TestAReceiptIsWrittenAsMajorTwoOnlyWhenTheCompositionSaysSo` |
| N6 | the Verifier ignores `VerdictDigestForm` | `TestAVerdictIsWrittenAsMajorTwoOnlyWhenTheCompositionSaysSo` |
| N7 | the migration reads major 3 as the digest form | `TestTheReceiptMessageIsChosenByTheDocumentsSchemaVersion` |
| N8 | the migration signs the digest form over the bytes, not their hash | `TestTheReceiptMessageIsChosenByTheDocumentsSchemaVersion` |

## Adversarial QA checklist

- [x] Hand mutants, each caught (above).
- [x] Boundary cases: versions `""`, `2`, `2.`, `2.x`, `20.0`, `02.0`, ` 2.0`, `2.0.1`, `-2.0`; a 1 MiB document gives a message of the same fixed size; a signature of one form never verifies as the other, in each direction (signing, receiptsig, database).
- [x] Try to break: a writer cannot choose the form apart from the signed document's version (the version is inside the signed bytes, and the database reads it from the stored document that it checked equal to the signed one); an old major is never read as a digest kind.
- [x] `git diff --stat` inside the allowlist (contracts, generated models, one migration, the signing and verification code of the five kinds); `.github/`, `deploy/`, `CODEOWNERS` untouched.
- [ ] CI green at the head: see the PR body for what was read.

## Not done (A2130 is not complete)

The grant, confirmation request and Decision Record writers and readers (above), the composition setting `ReceiptDigestForm` and `VerdictDigestForm` when a managed signer is composed, and the real-provider test (NOT RUN). **This PR must merge before the managed key service signs anything live, and the managed signer must keep refusing an oversize message until the three remaining writers are done.**

## Index rows to add

- `docs/architecture.md`: `contracts/schemas/{decision-grant.v3, confirmation-request.v2, decision-record.v4, execution-receipt.v2, outcome-verdict.v2}.json` | the fixed-size signing form | REQ-SEC-005, AGENT-15; `services/core/migrations/0105_receipt_digest_signing_form.sql` (placeholder).

---

# Session 2026-12-25 (second) · SEC-24 · A2130 the live writers and readers of the three remaining kinds (same slice, same PR #1835; stacked on #1777)

All data is SYNTHETIC. Rulings A2127 to A2133 are Interim until the Steward commits them (AGENTS §2.3). No migration is added: only receipts (0013, 0105) and Record events (0019, 0072) are checked in the database (`grep` of `migrations/` for `noema_sig.` and `pgsodium`: those files and nothing else), and `decision_grant`/`decision_record` hold their document as `jsonb` that only the structural checks read.

## Audit (AGENTS §3a): what the head `53eb6d38` left, what this session built

| A2130 item | At `53eb6d38` | Built now (red SHA → green SHA) | Where it is proven |
|---|---|---|---|
| (d) the writer chooses the form from the ACTIVE signer | nothing; the two flags were set by hand | `platform/signer/form.go`: `DigestFormFor(signer, fullMessageLen)` (managed, or the full-form message over the signer's limit), `IsManaged`, `HasManagedBackend`; `managed.Signer.MessageLimit()` (`d90a7ba33` → `48acb92bf`) | `platform/signer/form_test.go`, `managed/form_test.go` |
| (a) decision-grant.v3 writer | none | `grants.Issuer.IssueV3`, `IssueStep` (the one place the form is chosen), `Verifier.VerifyGrantV3` (`95f45a5db` → `166edabaa`) | `trust/grants/digest_grant_test.go` |
| (a) Execution reader | `DecodeGrant` refused major 3 | `grantKind` is `sigverify.KindForVersion`; `decodeV3`; the slot rule accepts major 3 (`1eac07270` → `5ed779eed`) | `execution/controller/digest_grant_test.go` |
| (a) the Writer and its replay | v1 and v2 only | `recorder.issue` uses `IssueStep`; `Result.GrantsV3`; `lookup` reads major 3; `sameGrants` knows v3 (`c03b26bae` → `cac88bc31`) | `trust/recorder/digest_grant_test.go` |
| (b) confirmation-request.v2 | none | `ConfirmationRequestV2Of`, `SignConfirmationRequestV2`, `SignConfirmationRequestFor`, `VerifyConfirmationRequestV2` (`87838d5eb` → `cbd518d84`) | `trust/grants/digest_request_test.go` |
| (c) decision-record.v4 | none | `RecordV4Of`, `SignRecordV4`, `SignRecordFor`, `VerifyRecordV4`, `VerifyRecordV4At` (`c31b692f7` → `b051763f8`); the Writer signs, stores and replays it, `Result.RecordV4`, `Result.DecisionID()` (`54de4bdab` → `1b9d88852`) | `trust/grants/digest_record_test.go`, `trust/recorder/digest_record_test.go` |
| (e) the flags in `cmd/core` | not set | `ReceiptDigestForm` at the two Controller sites and `VerdictDigestForm` at the Verifier site are `signer.HasManagedBackend(<the composed signer>)`; `ServiceSigner.Backend()` (`c3a52e4c5` → `e8d35d063`) | `cmd/core/compose_digest_form_test.go`, `execution/signing/backend_test.go` |
| oversize grant through the managed double | not testable | grants, Writer and Execution each sign, store and run an oversize grant through the double; the key service saw only the fixed-size message | `TestAnOversizeGrantIsSignedThroughTheManagedSignerInTheDigestForm`, `TestAnOversizeGrantIsWrittenThroughTheManagedSigner`, `TestAnOversizeV3GrantSignedThroughTheManagedSignerRunsInExecution` |

Readers that need no change (they read `json ->> member`, not a typed struct, so they read any major): `orchestrator/portadapters/trustpg`, `explanation/factsource/rowreader`, `outcome/store`, `execution/ledger` (the grant is read through `controller.DecodeGrant`), `cmd/core/compose_governed_outcome_build.go`. `record/` and `trust/confirm` hold no typed Decision Record, grant or confirmation-request document (grep of `DecisionRecord|DecisionGrant|ConfirmationRequestV` in them: none outside comments). A confirmation request is not signed or stored by any live path on this base (A2009 is elsewhere); `SignConfirmationRequestFor` is the function that path will call.

## Decisions taken (the safer reading, each testable)

- Under a managed signer EVERY step is issued a decision-grant.v3 (a person's plain step too), and the Record is a decision-record.v4: one form per active signer, never a mix inside one decision, and no size test on the live path. A signer with a limit that is not managed takes the digest form only for a message over its limit (tested with a limited ring).
- `v3` and `v4` documents are built as the v2 document of the same step carried over member for member and read back through the strict generated type (`v3Of`, `RecordV4Of`, `ConfirmationRequestV2Of`), so no member can be dropped or added silently (`TestARecordV4CarriesEveryMemberOfTheV2RecordItWasMadeFrom`).
- A version is read in one place (`sigverify.KindForVersion`); every verifier also refuses a major that is not its own, so a document signed by Trust under a version no kind reads is refused by the guard and not only by the signature (hand mutant M4 survived the first tests; `TestADocumentSignedByTrustUnderAVersionNoKindReadsIsRefused` kills it).
- `recorder.Result.Record` is zero when the record is a v4; callers read `Result.DecisionID()` (the one caller outside tests, the orchestrator's recorder adapter, is changed).

## Red-first evidence (every red was re-run at its SHA in a clean `git archive` of that commit, shim applied, Go 1.24.13; PR comment has the output)

`9603a6b9f` `undefined: sigverify.Family`; `665a99a5e` `a genuine major 1 receipt in the full form was refused` and `digest of other bytes: got <nil>, want an error with code NS001*` (under the shim); `0680c3927` `function noema_sig.receipt_message(unknown, unknown) does not exist`; `f3cc9a1b2` `undefined: signing.ReceiptTagFor`, `c.ReceiptDigestForm undefined`, `version 2.0, digest form true: INVALID <nil>, want VALID`; `0ba7672bc` `cfg.VerdictDigestForm undefined`; `d90a7ba33` `undefined: signer.DigestFormFor`; `95f45a5db` `IssueV3 undefined`; `1eac07270` four assertion failures (`Void:SIGNATURE_INVALID` for a v3 grant; `DecodeGrant` refuses major 3); `c03b26bae` `res.GrantsV3 undefined`; `87838d5eb` `grants.ConfirmationRequestV2Of undefined` (and a type slip of mine in the red, fixed in `cbd518d84`); `c31b692f7` `undefined: grants.SignRecordV4`; `54de4bdab` `res.RecordV4 undefined`; `c3a52e4c5` `undefined: signer.HasManagedBackend`. Reds that fail by a build error are failing tests by the repository's rule (a test that does not compile cannot pass); the red of `1eac07270` and the guard of `c3a52e4c5` fail by assertion.

## Test evidence (what I ran; Go 1.24.13 first on PATH, `-race -count=1`; the sandbox pgsodium shim applied for the DB tests and never staged)

`gofmt -l .` empty; `go vet ./...` clean; `go build ./...`; the repo's `golint` `[]`; `python3 tools/ci/neutrality_guard.py` exit 0; `python3 -I tools/codegen/generate.py --check` OK (no contract or generated file touched this session); `tools/ci/core_frozen_diff.py scope --base origin/feat/SEC-24-managed-key-service` ok; gitleaks `origin/feat/SEC-24-managed-key-service..HEAD`: no leaks. `-race` ok: `platform/signer/...`, `trust/...` except `trust/policystore` (below), `orchestrator/portadapters/trust/...`, `execution/...` except `execution/e2e` (below), `outcome/...`, `cmd/core`. Two tests fail under the shim and fail identically on the base `origin/feat/SEC-24-managed-key-service` (run in a clean archive of it): `trust/policystore TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause` and `execution/e2e TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver`; both expect the database to refuse a signature, which the shim accepts, and both run in CI where pgsodium exists.

## Hand mutants (each edit, the test that kills it; every one applied, run and restored)

| # | Mutant | Killed by |
|---|---|---|
| M1 | `IssueStep` never takes the digest form | `TestTheIssuerChoosesTheFormFromTheActiveSignerAndFromNothingElse` |
| M2 | `VerifyGrantV3` verifies as the full-form kind | `TestADigestGrantIsMajorThree…`, `TestTheFullAndTheDigestFormsNeverCrossVerify` |
| M3 | `IssueV3` signs the full-form message | `TestADigestGrantIsMajorThreeSignedOverTheDigestMessageAndVerifies` |
| M4 | the version guard of `VerifyGrantV3` removed | SURVIVED the first tests; killed by `TestADocumentSignedByTrustUnderAVersionNoKindReadsIsRefused` (added) |
| M5 | `DigestFormFor` ignores a managed signer | `TestTheFormFollowsTheActiveSigner` |
| M6 | `>=` for `>` at the limit | `TestTheFormFollowsTheActiveSigner` |
| M7 | `sameGrants` ignores the slot of a v3 grant | `TestARetryOfAStoredV3DecisionReturnsTheStoredGrantsAndAChangedStepIsAConflict` |
| M8 | the stored major 3 is not read as v3 | the same, `TestAStoredDecisionOfEitherFormIsReturnedWhicheverSignerIsActiveNow` |
| M9 | Execution reads major 3 as the full-form kind | `TestAV3GrantRunsToAReceiptAndOldMajorsStillRun`, `TestAV3GrantSignedInTheWrongFormOrReadAsAnotherMajorIsVoid` |
| M10 | the slot rule refuses major 3 | `TestAV3GrantCarriesTheSlotOfAGovernedWrite` |
| M11 | `SignRecordFor` never takes the digest form | `TestTheRecordFormIsChosenFromTheActiveSigner…` |
| M12 | `SignedRecordV4` names the full-form kind | `TestADecisionRecordV4IsSignedOverTheDigestMessageAndVerifies`, `TestRecordsOfEveryMajorVerifyForReplayThroughTheOneRegistry` |
| M13 | `DecodeGrant` accepts a version of no minor | `TestAStoredV3GrantLoadsWithEveryMemberAndIsWhatTheSignatureCovers` |
| M14 | `SignConfirmationRequestFor` never takes the digest form | `TestTheRequestFormIsChosenFromTheActiveSigner` |
| M15 | the verdict flag is not set from the composed signer | `TestEverySiteThatBuildsAControllerOrAVerifierSetsTheFormFromItsSigner` |
| M16 | `ServiceSigner.Backend` says nothing | `TestAServiceSignerIsManagedExactlyWhenTheSignerItWrapsIs` |
| M17 | the limit of a non-managed signer is ignored | `TestTheIssuerChoosesTheFormFromTheActiveSignerAndFromNothingElse` |
| M19 | the stored major 4 record is not read as v4 | `TestARetryOfAStoredV4RecordReturnsItAndAChangedDecisionIsAConflict`, `TestAStoredRecordOfEitherMajorIsReturnedWhicheverSignerIsActiveNow` |
| M20 | `Result.RecordV4` not set | `TestTheRecordOfAManagedWriterIsAV4RecordThatVerifiesAndIsStored` |
| M21 | the Writer ignores a v3 grant from the issuer | `TestEveryStepOfAManagedWriterIsIssuedAV3GrantThatVerifiesAndIsStored` |

M9, M11, M13, M14 and M15 did not compile at first (an unused import); they were rewritten to keep the import and re-run, and are killed by assertion as listed. A mutant that did not build is not counted.

## Adversarial QA checklist

- [x] Hand mutants, each caught (above); one survivor found and killed.
- [x] Boundary and fault cases: the form at the limit and one over, a negative size, a limit of zero; versions `4.0`, `30.0`, `3`, `3.`, `.0`, `03.0`, `3.0.1`, ` 3.0`, `""` signed by a genuine key; a v3 in the full form, a v2 in the digest form, a v1 in the digest form, a wrong label; a wrong tenant (`ten_other`, at the verifier and at E1); a replay of a stored decision under either signer (no new signature asked of the key service); a decision stored under one form read under the other; an oversize grant, record and request through the managed double; a failing, slow-dropped, denied, disabled, lying (another message, another key, short signature) and cancelled managed signer gives no grant, no request, no record and writes nothing (record, grant and event counts zero at the record, at the first and at the second grant); 16 goroutines verifying v3 and v4 under `-race`; the window of a v4 record at each nanosecond edge on the caller's clock (a clock jump cannot move it, the window is read from a signed document).
- [x] Try to break: a managed signer cannot be made to sign the full form of an oversize document (typed oversize failure, nothing sent: `len(Requests()) == 0`); a version cannot move a document between forms (the version is inside the signed bytes and every verifier checks its own major); `ServiceSigner` over a signer that says nothing is not managed; a Controller built at a new place without the flag is caught by the guard test.
- [x] `git diff --stat 53eb6d387..HEAD` is 30 files, all under `services/core` (non-test: `platform/signer`, `trust/grants`, `trust/recorder`, `execution/controller`, `execution/signing`, `orchestrator/portadapters/trust/recorder.go`, three lines in `cmd/core`); no `.github/`, `deploy/`, `CODEOWNERS`, `tools/ci`, contract or generated file; shim not staged; no `testdata/rapid`.
- [ ] CI green at the head: see the PR comment for what was read.

## Not done

- The real-provider test: NOT RUN (no provider is chosen).
- No managed signer is composed in `cmd/core`: Trust's Issuer and Writer take whatever signer the composition gives them and now follow it; Execution's `parts.Receipts` and Outcome's `ring` are key-file rings, so the three flags read false and nothing changes on any live path today. The credential source of each power is still a port with no implementation. The managed signer itself keeps refusing an oversize message (unchanged); what changed is that no writer sends it one.
- `ConfirmationRequest` v2 has no live caller (no live path signs a request on this base).
- The in-database check of nothing but receipts and Record events is unchanged: no migration was needed or added.
- The migration number 0105 of the earlier slice is still a placeholder (A2008).

## Index rows to add

- `services/core/platform/README.md`: `platform/signer` gains `form.go` (`DigestFormFor`, `IsManaged`, `HasManagedBackend`, `Backended`, `Limited`).
- `services/core/README.md` / trust: `trust/grants` gains `issue_v3.go`, `confirmation_request_v2.go`, `record_v4.go` (the digest-form writers and verifiers); `trust/recorder` stores and replays decision-grant.v3 and decision-record.v4.
## 2026-12-25 · a timing assertion replaced by a count (CI flake on #1863, `tests (1)`)
- **What flaked:** `TestASlowKeyServiceSerialisesOneTenantsAppendsAndNotAnotherTenants` asserted `two > four*17/10` (a ratio of two wall-clock run times) and failed once in CI at 25 ms and 50 ms (2.3 s against 1.07 s) on a loaded shared runner; it had passed on every other run. A flaky test is a bug (plan §12), and the ratio measured the machine as much as the lock.
- **Fix:** the property is now counted at the service double: `keyservicetest.Service` gains `PeakSigning` and `ResetPeakSigning` (the most Sign requests answered at once). With four writers on one tenant the peak must be exactly 1 (the tenant's lock); with two tenants it must be at least 2 (their signings overlap, so neither holds the other's chain). The wall-clock table stays as the MEASURED log; the lower bound (`four >= n*2*lat`, a sleep cannot be shorter than itself) stays as it was.
- **Evidence:** passes quiet and under `GOMAXPROCS=1` with four busy loops; hand mutant (one global lock around `SignRecordEvent`) fails at 25 ms and 50 ms with "peak 1", deterministically. The red is CI's own failure (not re-observed locally: a ratio does not fail on demand).
- **Not done:** the fix reaches #1835, #1836, #1847, #1853, #1854 and #1863 when each next merges this branch; I am not pushing six branches only for it (A2207).

## 2026-12-28 · fold of the Signing stack into the SEC-21-2 branch (IO, by the Founder's order of 28 Dec)

- **What was folded, in merge order, into `feat/SEC-21-2-receipts-verdicts` ([#1691](https://github.com/Noemai-org/noema/pull/1691), now based on `main`):** `origin/main` (`384f4df58`, clean); [#1692](https://github.com/Noemai-org/noema/pull/1692) (`ed2cc275b`, clean); [#1777](https://github.com/Noemai-org/noema/pull/1777) (`e9de54357`, conflicts resolved, below); [#1847](https://github.com/Noemai-org/noema/pull/1847) (`1d2696562`, clean) with its flaky-test fix `fd8a998d8`.
- **Left out, with the reason:** [#1835](https://github.com/Noemai-org/noema/pull/1835) (nine conflicts, among them `trust/recorder/recorder.go`, `inputkey.go`, `orchestrator/portadapters/trust/recorder.go`: `main` removed the disposition column and `dispositionOf` with the case system (A2309) and added `Result.Unopenable` and the plan-created append where the digest form's `RecordV4` and `storedRecord.disposition` sit; plus the generated `registry_gen.go`, `migrations/README.md`, `contracts/README.md`, `execution_side.go`); [#1836](https://github.com/Noemai-org/noema/pull/1836) (six files in meaning: `modegate/trustgate.go:124`, `modesource/sources.go` (3 hunks: 14, 92, 159), `modesource/sources_test.go`, `trust/modes/evidence.go:20` (`GovernedBasis.PacksBound` against `Declaring`, `SetUnread`, `HandoffDeclared`, `HandoffDestination`), `evidence_test.go`, `modestore/store_test.go`); [#1853](https://github.com/Noemai-org/noema/pull/1853) and so [#1854](https://github.com/Noemai-org/noema/pull/1854), [#1863](https://github.com/Noemai-org/noema/pull/1863) (text conflicts were a union and `deploy/compose/netcheck` passes 61 tests with them, but the build fails in about twelve places: the key-hiding `Key` of #1691 is no longer a `signer.Signer`, which `qualsig/sign.New` and `cmd/ops/qualifications.go:44` take, so the Ring needs a tag-bound signer for `QualificationTag`, a design call on a key path; and main's tests `stack_test.go:428`, `qualification_race_test.go`, `step_capabilities_test.go`, `exe13_tripwire_world_test.go`, `mem01_world_test.go`, `compose_qualkeys_test.go` call the HMAC API (`sign.Load`, `Seal(rec)`, `qualsig.EnvKeyDir`) that #1853 replaces and that now needs the tenant).
- **Resolution of the #1777 conflicts (a union, nothing dropped):** `execution/signing/signing.go` keeps main's `AnchorCorrectionTag`, SEC-24's two digest tags and owners, and #1691's unexported `ringSigner`, which now takes the context SEC-24 added to `Signer.Sign`; the two test files `main` deleted (A2309) stay deleted; main's new callers of `Signer.Sign` (`SignApprovalEvidence`, `SignConfirmationRequestBody`, `anchorcorrect`) take a context; `scope_spend_test.go` carries both sides' tests. No migration changed, so none was renumbered.
- **Attack (what I tried, and what caught it):** (1) `go vet`-level build of every package and test (`go test -run NONE ./...`) after each merge; (2) hand mutant, `AnchorCorrectionTag` dropped from `Tag.known`: 8 test failures in `execution/signing` and `record/anchorcorrect`; (3) mutant, `ReceiptDigestTag` left out of `tagOwners`: **survived**, so I added `TestADigestReceiptIsSignedByTheExecutionIdentityAlone`, and the mutant now fails it; (4) mutant, `ringSigner.Sign` ignores a cancelled context: equivalent, `signCanon` checks the context first, and `ringSigner` cannot be reached any other way (it is unexported); (5) the flaky assertion of #1847: `go test -count=40` failed at `build_test.go:99` before (requests `[exec, trust]`), 200 of 200 pass after, and a mutant that swaps the slice fails 3 of 3; (6) wrong identity and tag: the ring of `core-trust`, `core-outcome` and `core-record` cannot sign a digest receipt; a Key has no `Sign` (`TestAKeyTheRingHandsOutCannotSignARawMessage`); (7) retry and replay: unchanged paths, covered by the packages' own tests, all run (below); (8) `tools/lint/run.py` and its canaries, `codegen --check`, `neutrality_guard.py` (exit 0), `check_no_rapid_files.py`, gitleaks over `origin/main..HEAD`: clean.
- **Tests run locally** (Go 1.24.13; the database tests with the sandbox pgsodium shim, never committed): `execution/signing`, `platform/signer/...`, `platform/sigverify/...`, `platform/crypto`, `trust/...` (except below), `execution/controller`, `execution/ledger`, `record/anchorcorrect`, `orchestrator/portadapters/trustpg2`, `cmd/core`, `cmd/grantdrill`, `adapters/outcome_e2e`: pass, with two failures that are the shim's (it accepts every signature, so a test that wants the database to refuse one cannot pass): `TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver` and `TestEveryErrorOfPublishHasAFixedPublicTextAndKeepsItsCause/append:_the_database_refuses_the_signature`. CI with pgsodium decides those two.
- **Not done:** the real-provider drill (needs the Founder's account and credentials); the GW1 replay (needs Docker); the SR2 items marked "before wiring" (`rotation.Audit` required and first, explicit tenant class, `Alerts` nil): owner, the wiring PR.

## 2026-12-29 · the red "address already in use" on #1691, and the A2402 pieces (IO)

- **Red read:** [#1691](https://github.com/Noemai-org/noema/pull/1691) at `e853e76d5`, run 52354975888, job `tests (0)`: `TestEXE05A2310EachWedgeWriteIsVerifiedOnItsTarget/place_hold/clean` and `TestRCV02ALyingTargetAnAllowingTrustAndEveryRestartNeverSendTheWriteAgain` failed with `listen tcp 127.0.0.1:40889: bind: address already in use` (the `core` job only summarises the shards).
- **Root cause:** `rcvFreeAddr` (`cmd/core/rcv06_target_test.go`) listened on port 0, closed, and returned the address; the target is a separate process that binds it later, and the tests run with `t.Parallel()`. The kernel hands a just-closed port to the next caller, so two parallel targets were given one address. Worse, the start loop polled `/healthz`, which the OTHER process answered, so the failure could also be masked until the loser's log showed it. Not a listener left open; not a fixed port.
- **Red first** (`948c9679f`, run locally, red not observed in CI: queue, A770): `TestRCV06ParallelTestsAreNeverHandedTheSameAddress` FAIL `the address 127.0.0.1:40847 was handed out twice (calls 117 and 120)` (3 of 3 runs, 400 concurrent calls); `TestRCV06ABindFailureIsRecognisedInTheTargetLog` FAIL on the two log lines.
- **Fix** (`e4348d1c1`): the allocator remembers every address it handed out in the test binary and never repeats one; `rcvStartTarget` stops at once when the target's log says `address already in use` (it no longer trusts a healthz answer then), kills that process, and starts again on new addresses, at most three starts; every other failure is still fatal at once. Both tests pass, 3 of 3 runs. Mutants: allocator without the set (red above); retry without the log check (a healthz from the other process passes the start); start retried without a limit (not caught by a unit test: the limit is the `attempt == 3` line).
- **A2402, rotation policy:** the 60-day interval and the 90-day ceiling arrive by configuration. The code has the ceiling (`MaxRotationInterval`, A2146) and no interval default: `LoadRotationPolicy` refuses a document without the interval; the 60 is only in `deploy/compose/bench-key-rotation.json`, labelled SYNTHETIC. Existing tests: `TestEveryMemberOfTheRotationPolicyIsRequired`, `TestTheRotationIntervalIsAboveZeroAndAtMostTheCeiling` (89, 90 pass; 91, 0, -1, fractional refused), `TestTheFoundersSixtyDaysIsNotInCode`. Added: `TestAnAbsentOrEmptyRotationPolicyIsRefused` (empty, `{}`, `null`, `[]`, a document with the interval only, a zero policy). The ceiling stays a code constant as A2146 recorded it; a ruling that moves it to configuration is the Founder's.
- **A2402, drill:** `awskms/realprovider_signverify_test.go` (tag `realprovider`; refuses with NOT RUN without its inputs, checked) and `docs/runbooks/kms-real-provider-drill.md`: a separate throwaway account, one KMS key, an IAM user limited to Sign and Verify, a budget alarm. The existing rotation drill `TestRealProviderDrill` creates keys, so it cannot run under those limits: it stays NOT RUN. The dispatch workflow is outside the card's allowlist (`.github`), so it is its own pull request, branch `chore/SEC-24-kms-drill-dispatch`. No real credential anywhere.
- **Merged:** `origin/main` (`979438bbe`, clean); `go vet ./...` clean after the merge.
- **Not done:** the real run (no account); the budget value (the Founder's); the Environment `kms-drill` and its secrets (the Founder's).

## 2026-12-28 · noema#1835 · findings of EL, SR and SR2 (IO)
- **Merged** #1777's branch (`9de8f6945`, 131 commits ahead of this head's base) in `main`-ward order, clean.
- **Migration renumbered** `0105` → `0233_receipt_digest_signing_form.sql` (above `main`'s 0229 and the 0230, 0231 and 0232 that open branches claim; the number is still taken at merge, in merge order, A2249). `0105_…` is the name in the older sections of this file. A renumber needs no new read; SQL changed only as below. On 1 Jan 2027 it was renumbered again to `0245_receipt_digest_signing_form.sql` (A2237: 0233 is main's console health, and the highest claimed number is 0244).
- **Database version check made strict (EL P2 1; SR2 condition 3):** `noema_sig.receipt_message` takes `^1\.[0-9]+$` to the full form, `^2\.[0-9]+$` to the digest form, and raises NS001 for anything else (it used to read any other version, `3.0`, `2`, an empty string, as major 1). Red `a4ffe28cb` (`TestTheReceiptMessageIsChosenByTheDocumentsSchemaVersion`, first failing assertion `receipt_digest_test.go:145: version 3.0: got <nil>, want an error with code NS001*`; the assertion for the old fall-through is replaced by the strict one, not removed), green `bc15f37cb`. "Red not observed in CI: queue" (A770), run against PostgreSQL 16 with the sandbox pgsodium shim (never committed). Under the shim `TestAReceiptSignedInTheWrongFormOrByAStrangerIsRefused`, `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused` and `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard` fail before and after, because the shim accepts every signature; CI with pgsodium decides them.
- **SR's survivors:** the leading-zero mutant of `plainNumber` is now killed (`newmajor_test.go`, minors `01`, `00`, `007`; test only, no red). The `hasMajor(g.SchemaVersion, "3.")` mutant of `VerifyGrantV3` is equivalent: `KindForVersion` returns the digest kind only for major `3`, so with the check removed `go test ./trust/grants` still passes and no input reaches it.
- **Not done by IO:** the independent migration read (A685; EL, C1 or C2, not the author), SR's read of the unread contract and Trust parts, Codex's migration matrix and mixed-version replay on the final head, and #1777 merging first.

## 2026-12-29 · noema#1835 · the digest-form Decision Record becomes decision-record.v5 (A2382); the base and `main` re-seated (IO)
- **Why v5:** major 4 of the Decision Record is [#1940](https://github.com/Noemai-org/noema/pull/1940)'s (A2315, OD-P-326; reason codes of `enums.v6`, signed as v3 is). The fixed-size form, never on `main`, is renamed `decision-record.v5.json` (same members and rules, `schema_version` major 5, label `noema/decision-record/v3+sha256` unchanged). AGENT-15: v1 to v3 untouched, no published file edited, models regenerated (`generate.py --write`, `shape_refusals.py --write`), `validate.py` all PASS, `generate.py --check` OK, 1069 contract tests OK. Renames: `DecisionRecordV5`, `grants.RecordV5Of`, `SignRecordV5`, `SignedRecordV5`, `VerifyRecordV5(At)`, `Result.RecordV5`, `SignedRecord.V5`; `sigverify` reads major 5 only.
- **Red first:** `ea2dcfe12` (tests name v5 and major 5; build fails: `undefined: contracts.DecisionRecordV5`; plus `TestMajorFourOfTheDecisionRecordIsNotTheDigestForm`). Not observed in CI (A770): local run, first failing assertion is the build error above.
- **Merges, no rebase:** the base (`feat/SEC-21-2-receipts-verdicts`, [#1691](https://github.com/Noemai-org/noema/pull/1691)) then `origin/main`. The nine conflicts were against the base, which already holds `main`'s A2309 design: the disposition column is gone (`storedRecord.disposition` is read from the document's own `disposition_decision_id`, as `main`'s `dispositionOf` does; **main's deletion wins**: the insert has no `disposition_decision_id` column and `Request.DispositionDecisionID` is not used), `Result.Unopenable` and the plan-created append are kept, the signature of the insert comes from the signed form (`recSig`), `wire_worker_ports.go` stays deleted (the case system's escalate ports went with A2309; the base's `execution_side.go` carries `ReceiptDigestForm`). Kept from this PR: everything that does not depend on disposition (RecordV5, GrantsV3, `DecisionID()`, the replay check).
- **Fixes the merge forced:** `execution/signing/version_form_test.go` (the base's `Key` no longer signs raw bytes: the service path uses its own SYNTHETIC `signer.Signer`); `trust/recorder/recorder_test.go` keeps `Signer: active`; the event-count assertion of `digest_grant_test.go` now names POLICY_EVALUATED, DECISION_MADE and the grants (the base writes POLICY_EVALUATED).
- **Attack:** hand mutants of the change, each killed: (1) `sigverify` reads major 4 instead of 5 (`TestTheKindOfADocumentFollowsItsSchemaVersionAndNothingElse`, `TestADecisionRecordV5IsSignedOverTheDigestMessageAndVerifies`); (2) it reads 4 and 5 (`TestMajorFourOfTheDecisionRecordIsNotTheDigestForm`); (3) the canonical-form guard accepts 4.x instead of 5.x (three tests). Also: a v5 record relabelled 4.0 and a v3 relabelled 5.0 do not verify; wrong tenant is refused by the verifier; a stranger's key and a signature of other bytes are refused (existing `TestEveryFaultOfAV5RecordIsRefused`); replay of a stored v5 and a v2 record in both directions (`digest_record_test.go`, run against PostgreSQL with the sandbox shim: `trust/recorder` ok, 43 s; `platform/db` `TestEveryTenantTable` and the receipt-message tests ok).
- **Not carried, and why:** `enums.v6` (`EVALUATION_FAILED`) and `enums.v5` (`CAPABILITY_MODE_NOT_SET`) reason codes: the form reads the list of v3, as it did. A decision that carries a code outside it is not written in this form (the strict read refuses, fail closed). Following both needs a version after [#1940](https://github.com/Noemai-org/noema/pull/1940) merges; recorded here as the blocker for live use of the Decision Record in the digest form.
