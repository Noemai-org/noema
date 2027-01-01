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

# Session 2026-12-29 · SEC-24 · the key custody at the set-time, re-cut from the old [#1836](https://github.com/Noemai-org/noema/pull/1836) (A2017, A2131; IO)

Slice A of three. The old [#1836](https://github.com/Noemai-org/noema/pull/1836) was cut before `main` took A2116 (`Declaring`, `SetUnread`, `HandoffDeclared`, `HandoffDestination`) and carried stale copies of migrations. Nothing is carried from it but its eight own commits, re-applied one by one on [#1691](https://github.com/Noemai-org/noema/pull/1691)'s branch (which holds `main`): the custody input and check (`trust/keycustody`) is not on `main`, so the slices stack on that branch, not on `main`.

| done-when | satisfied by | missing |
|---|---|---|
| one GOVERNED check judges the custody, no second check (A2017) | `modes.GovernedBasis.Custody`, `modes.CustodyRefusal`, `CheckGoverned` ends in it; `trust/modes/custody_test.go` | |
| the set-time source carries the custody into that check | `modesource.Config.Custody`, read before any early return of `Sources.Governed`; `modesource/custody_test.go` | the composition supplies none yet: a real tenant's GOVERNED stays refused (the safe state, A2131) |
| a lapse treats GOVERNED as ASSISTED at grant issuance | `modes.AuthorizeStep(…, custody error)`, `Binding.CustodyLapse` (the function only: `TrustGate` passes nil here) | the gate's custody facts and the alert: slice B |

**What changed against `main`'s design.** `GovernedBasis` is no longer comparable (it holds `keycustody.Inputs`, with maps), so two tests of `modesource` compare with `reflect.DeepEqual`. The custody is read first in `Sources.Governed`, so the basis returned for none or two declaring packs carries it too (those refuse anyway, on `CheckDeclaring`). `main`'s `PacksBound` is gone and not restored. The old branch's `CheckGoverned` order is kept: evidence, then custody last.

**Red:** `ce740bdd9` (`b.Custody undefined`), `a0fa5c2c1` (`undefined: modesource.Custody`); not observed in CI (A770): local builds.

**Attack.** Hand mutants, each killed: custody check dropped from `CheckGoverned` (`TestGovernedOnARealTenantNeedsTheKeyCustodyAsWell`); the downgrade tests `eff == Assisted` instead of `Governed` (`TestACustodyLapseTreatsGovernedAsAssistedAtIssuance`, `TestACustodyLapseNeverRaisesAMode`); the source never reads the custody (`TestGovernedOnARealTenantAlsoNeedsTheKeyCustodyAtTheSetTime`); the source asks for another tenant (`TestTheKeyCustodyOfAnotherTenantDoesNotCount`, new: a custody held for tenant B does not let tenant A in, and the refusal writes no version). Custody missing (none supplied, a failing source, a key-file signer, no rotation, anchors not current): each is `GOVERNED_EVIDENCE`, no version written. Stale evidence: the three keycustody parts are `trust/keycustody`'s own boundary tests; the anchor status read at issuance is slice B. Not tried: a concurrent set with a custody that changes between the read and the write (the set-time check is a read at the moment of the set; issuance asks again, A2017).

**Tests run** (Go 1.24.13, the sandbox signature shim for database tests, never committed): `trust/modes/...`, `orchestrator/portadapters/modesource/...`, `modegate`, `cmd/core -run Mode|Governed|Compose`, `cmd/modeinit`, `cmd/ops`; `go vet ./...` and `gofmt -l` clean.

## Pre-work for the next agent
- Slice B: the Trust gate asks the custody at grant issuance and raises the alert (`modegate`). Then the composition in `cmd/core/compose_modes.go` once a managed signer is composed.
- Do not touch: `trust/keycustody` (it is [#1691](https://github.com/Noemai-org/noema/pull/1691)'s).

# Session 2026-12-29 · SEC-24 · the key custody at grant issuance, slice B of the re-cut of [#1836](https://github.com/Noemai-org/noema/pull/1836) (A2017, A2131; IO)

Stacked on slice A. The Trust gate asks the custody again at grant issuance, on `main`'s `Authorize` (after its recorded-hold check `g.recorded`, so the order is: the pack and tier caps, the recorded hold, then the custody, then `AuthorizeStep`): `TrustGate.WithCustody(facts, alerter)`, `modegate.KeyCustody` (the composition's signers and intervals, the keys' creation times and REC-07's `anchorstatus.Reader` over the Trust login's own rows), `modegate.LapseAlerter`. A lapse makes GOVERNED ASSISTED for that grant (`Binding.CustodyLapse`) and raises one alert that names the missing part and no value. A gate built with no facts is a lapse, never a pass; a facts source that fails is a lapse.

**Red:** `98a566f11` (`undefined: modegate.KeyCustodyConfig`); not observed in CI (A770): local build.

**Attack** (the tests of `modegate/custody_test.go`, plus these mutants, each killed): the gate asks another tenant (`TestKeyCustodyHeldLetsGovernedStandAndRaisesNoAlert`); no alert is raised (`TestAKeyCustodyLapseTreatsGovernedAsAssistedAtGrantIssuance`, `TestAGateWithNoCustodyFactsOrAFailingSourceTreatsGovernedAsAssisted`); the lapse is ignored by `AuthorizeStep` (three tests). Cases the tests run: anchors UNKNOWN (no result; the anchor check failed), STALE (a finding; the newest anchor too old; exactly the allowed age passes, one second past does not), another tenant's result is no anchor of this tenant, a signer on a key file, a key past the rotation interval, a key whose creation cannot be read, a synthetic tenant and an ASSISTED capability (not downgraded, no alert), no facts and a failing source.

**What changed against `main`'s design, and one open question.** `main` has a second path that reads the mode in force: `TrustGate.ModeInForce` (the mode a handoff names, A1855, A2121), documented as "by the same rules as Authorize". This slice does **not** apply the custody lapse there. I built it, and three tests of `cmd/core` (`TestA2121AStoredGovernedWithNoDestinationRunsInAssistedAndTheRecordSaysSoOnce`, `TestA2037AHandoffIsNeitherBlockedByAnHourlyLimitNorCountedByOne`, `TestAHandoffAboutNothingIsRefusedWhenOnePackOfTheTenantCannotBeDecoded`) then fail, because the composition in `cmd/core` supplies no custody yet and so every real tenant's GOVERNED reads as lapsed. That is a change to what handoffs say on `main`, outside this PR's allowlist, so it is left out and the PR does not claim it. **Needs ruling:** should a handoff name ASSISTED while the custody has lapsed? If yes, it follows the composition of `KeyCustody` in `cmd/core` (so the three tests are updated with it, not before).

## Pre-work for the next agent
- Compose `modegate.NewKeyCustody` and the alerter in `cmd/core/compose_modes.go` once a managed signer is composed; decide the `ModeInForce` question above in the same PR.
- Do not touch: `trust/keycustody`, `record/anchorstatus`.

# Session 2026-12-29 16:45 WAT · SEC-24 (custody composition, [#2034](https://github.com/Noemai-org/noema/pull/2034))

Written by IO from the building agent's report; IO did not re-run the tests named here. Where a line says "reported", the agent ran it locally and IO has not seen it pass in CI.

## What was built (stacked on [#2019](https://github.com/Noemai-org/noema/pull/2019))
- `TrustGate.ModeInForce` answers ASSISTED while the key custody has lapsed, including when the facts source fails and when the gate has no facts. It raises no alert: the grant does. (Reported: failing test first.)
- `KeyCustodyConfig.KeyCreatedIn` reads on the caller's transaction; `signingKeyCreatedIn` takes the newest ACTIVE `registered_at` from `signing_key`.
- `cmd/core/compose_custody.go`: six settings with no default in code (identities, rotation days, key ceiling days, anchor interval and tolerance in seconds, status timeout in ms). Nothing set composes no custody, so a real tenant's GOVERNED reads ASSISTED; partly set is an error that names the missing ones; a rotation above the ceiling is refused.
- `custodyAlerts` writes one `OPS_ALERT_RAISED` (`KEY_CUSTODY_LAPSED`) on the tenant's own chain, signed as `core-trust`; it names the missing part and no value.
- `managedSignerOf` and `trustWiringIn.CustodySigners`, tested against the key-service double.
- Seven tests that needed a custody now receive a held one from the composition; no assertion was changed. Four of them (`TestEXE10...`, `TestEXE12...` two scenarios, `TestECX15...` two) already failed at [#2019](https://github.com/Noemai-org/noema/pull/2019)'s head `d48027a66`, which the agent reported confirming on a clean worktree.

## Attacks tried (reported)
A lapsed custody; a key at exactly the ceiling and one second past it, through the composition and `signing_key`; another tenant's anchor; a clock jump; partly-set and over-ceiling settings. Three hand mutants, each caught by one test. Four red commits, seen failing locally only ("red not observed in CI: queue", A770). gitleaks reported clean.

## Not done, and why
1. The final whole-package `cmd/core` run was not read: the sandbox disk filled mid-run and every database test then failed at `initdb`. An earlier whole-package run failed only the four tests above (fixed at this head) plus `trust/policystore`, which this PR does not touch and which fails only because the local pgsodium shim accepts every signature. CI is the real check.
2. Process start-up for managed signers: nothing reads the key-service settings document or the public-key directory at start-up yet, so a real tenant still reads ASSISTED. Blocker: the deployment's settings document and the throwaway account (A2402).
3. Founder values, set nowhere: the 60-day rotation, the 90-day ceiling, the anchor interval and tolerance, the status deadline.
4. Debt for the Steward: a payload contract for `KEY_CUSTODY_LAPSED` (AGENT-15), and a rate for the alert, which fires on every lapsing grant.

## Pre-work for the next agent
- Exact next step: read CI at this head and fix any red at its root; then compose the start-up reader for the key-service settings document.
- Do not touch: the branches of [#2018](https://github.com/Noemai-org/noema/pull/2018) and [#2019](https://github.com/Noemai-org/noema/pull/2019).

# Session 2026-12-30 · SEC-24 (IO, red cleared)

arch-lint was red at head 5e0f93f77: [clock] two custody tests called time.Now outside platform/clock (INV-21). Both now read the time through clock.System. Nothing else changed. Merged the base branch (one commit) into this branch.

# Session 2026-12-31 · SEC-24 (IO, the 60-day rotation alert; the Architect's ruling of 31 Dec 2026, item 4)

- Ruling: 60 days is the alert and 90 days is the hard lapse; both are configuration with no default in code (the approved values are injected by tests).
- Built: `keycustody.Inputs.RotationAlertAfter` (zero: no alert, none guessed) and `keycustody.RotationDue`; the gate asks it at grant issuance only when the custody holds, and tells an alerter that also implements the new `modegate.RotationAlerter`; `cmd/core` sets it from the rotation-days setting (`NOEMA_CUSTODY_ROTATION_DAYS`) and writes `OPS_ALERT_RAISED` with alert `KEY_ROTATION_DUE`, part `ROTATION_DUE`, no value. The ceiling (`NOEMA_CUSTODY_KEY_CEILING_DAYS`, 90) stays the one hard lapse: a key past it lapses the custody as before.
- Red first: `custody_rotation_alert_test.go` (did not compile), then the compose test (did not compile); green: both pass (`go test ./orchestrator/portadapters/modegate/ ./cmd/core/ -run ...`, local database with the pgsodium shim, never committed).
- Tests: a key at 61 days alerts and GOVERNED stands; exactly 60 days does not alert; 91 days lapses; interval 0 raises none; an alerter without the new method still works.
- Hand mutant: `>` to `>=` in `RotationDue` fails the exact-interval test; dropping `RotationAlertAfter: s.Rotation` fails the facts test.
- De-duplication (the Architect's ruling of 31 Dec 2026, items 26 and 7): the alert is written once, then once for each UTC day while the rotation is still due, for each tenant and capability (process memory, the Appender's clock; a write that fails is not remembered). A restart may repeat one alert. Test: `TestARotationDueIsAlertedOnceAndThenOnceForEachUTCDayWhileItIsStillDue` (red commit first).

## Session 2027-01-01 · SEC-24 (persistent rotation-alert dedupe)
- What changed: the once-for-each-UTC-day rotation alert is kept in the database (`0246_rotation_alert_day.sql`), claimed in the same transaction as the alert; the process-memory map stays as the fast path only.
- Why: the Architect's rule of 31 Dec 2026 (item 26) held only inside one process; a restart repeated the day's alert.
- Tests: red first (`TestARestartDoesNotRepeatTodaysRotationAlertButTheNextUTCDayDoes`, 2 alerts where 1 was wanted), then green; the tenant matrix and the reviewed-grants test cover the new table (trust_rw: SI).
- Risks: a claimed day whose append then failed is rolled back with it, so a lost alert is not possible. The rotation interval itself stays a setting (no default in code).
- Do not touch: the rotation interval and the key ceiling (the Founder's).
