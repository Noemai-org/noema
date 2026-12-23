# Session 2026-12-23 · OBS-06b (Architect ruling A1790(a): a forged stored receipt raises one SECURITY_EVENT SIGNATURE_INVALID)

Task: OBS-06 (second pull request of the same task; the first is noema#1630). The notes of this PR are in this file, not in `status/OBS-06.md`, because that file lives on #1630's branch and a second file of the same name would conflict at merge; #1630's `status/OBS-06.md` carries Finding 1 and the PARTIAL state this PR ends. Branch `fix/OBS-06-forged-stored-receipt-event` from `origin/main` `ef305b191`. Tier 1 (`outcome/`, a migration, `cmd/core` composition). Owner: IO slice agent (Claude). Ruling: A1790(a) of the Architect, 23 Dec 2026, interim until the Steward commits it (AGENTS §2.3). PERD REQs: REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-AUD-001, REQ-DATA-001. SoT: INV-04, INV-11, INV-12, AGENT-21, SoT 38.3 and 49.

## Session summary
- What changed (this PR): in the composed core a stored receipt tampered with after it was written is refused by `outcome/request.GrantRequests` with `ErrReceiptNotVerified` before the verifier sees it, so the verifier's `SECURITY_EVENT SIGNATURE_INVALID` never existed for it. `GrantRequests` now reports a receipt whose check says INVALID to a required `StoredReceiptAlarm` port; `outcome/store.Store.RaiseStoredReceiptInvalid` implements it: one transaction that inserts a row in the new table `outcome_receipt_refusal` (migration 0102; primary key tenant and receipt) and appends ONE `SECURITY_EVENT` of kind `SIGNATURE_INVALID` (written by `core-outcome`, object the receipt, payload `cause` = "stored receipt failed re-verification", `receipt_id`, `attempt`). A second or concurrent refusal of the same receipt finds the row and appends nothing. A failed append rolls the row back, so the next refusal writes the event. `cmd/core/wire_outcome_alarms.go` makes one alarm per tenant on that tenant's own outcome login; `buildOutcomeRequests` refuses to build (a named gap) without an alarm for every tenant.
- Why: A1790(a); until this merges the signature gate on #1630 is PARTIAL, never zero.
- Risks, and how they are contained: (1) a new table and a new write path in Outcome: insert-only, `outcome_rw` alone, row security forced and bound to the login's tenant (the catalog guard `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant` passes and was shown to fail when FORCE is removed, S21). (2) A forged receipt could flood the Record: the row makes the event once per receipt, and the row key is the receipt id of a receipt that exists (the check ran on a stored receipt). (3) The alarm must never decide an outcome: it runs after the refusal is known to be INVALID, never changes the refusal, never dispatches anything, and a failed alarm is returned beside the refusal (`errors.Join`), never swallowed.
- Tests added (REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-AUD-001, REQ-DATA-001; INV-04, INV-11, INV-12; EC-E16; AGENT-13, AGENT-21): `outcome/request/refusal_test.go` (8 tests), `outcome/store/receipt_refusal_test.go` (9 tests, real database), `outcome/store/receipt_refusal_real_test.go` (the real checker, the real reader and the real store, a really tampered row), `cmd/core/obs06b_alarm_test.go` (5 tests).
- Regression cases added: the tests above; a regression case ID (`BEN-...`) does not exist for this defect. Regression case: services/core/outcome/store/receipt_refusal_real_test.go (path form, accepted while REGRESSION_ALLOW_TEST_FILE=1, ruling A156; SR may want a case ID instead).
- Debt entries: none.
- Conflicts raised: none (see Readings below).

## Audit (AGENTS §3a) and overlap (§3b)
| done_when item (A1790(a)) | what `origin/main` `ef305b191` satisfies | what is missing |
|---|---|---|
| the request source that refuses with `ErrReceiptNotVerified` also appends one SECURITY_EVENT SIGNATURE_INVALID, cause "stored receipt failed re-verification" | `outcome/request/request.go:178` refuses; `outcome/request/reader.go` `GrantRequests.For` calls `Signatures.Check`; `outcome/store/store.go:write` appends the same event only inside a verdict (verifier path) | the append from the request source: built here |
| once per receipt, idempotent | nothing | the dedup row and the concurrency test: built here |
| Record append fails: the refusal stands, nothing dispatched, error surfaced | `For` returns a zero `verifier.Request` on any refusal | the join of the append error: built here |
| red test first, own PR from main, tests outside `adapters/outcome_e2e` | n/a | red commits below |

Overlap check (open PRs, `gh api repos/noemai-org/noema/pulls/N/files`, 88 open at 23 Dec 2026 05:30 UTC): no open PR touches `services/core/outcome/request/`, `services/core/outcome/store/`, `wire_outcome_requests.go`, `wire_outcome_alarms.go` or `rcv06_rig_test.go`. Touching paths nearby: #1630 (`cmd/core/compose_verifier.go`: it changes the `verifierIn`/`buildVerifier` lines around mine; whichever merges second merges main in, A1795), #1625 and #1617 and #1464 (`adapters/outcome_e2e/*_test.go`: not touched here), #1607, #1601, #1594, #1570, #1568 (`record/reconstruct`, `record/chain/types.go`: not touched). Migration numbers: this PR takes 0100 (the free block, COMMON.md); open PRs hold 0073, 0074, 0075, 0080 to 0084.

## Readings I applied (no CONFLICT block: the safer reading, written down)
1. The alarm is raised when the check says INVALID, whichever refusal Build then gives (`ErrReceiptNotVerified`, or `ErrReceiptUnsigned` for a receipt whose signature columns were blanked: that receipt is INVALID too, and blanking a signature must not be a way to stay silent). The ruling names `ErrReceiptNotVerified`; this is the same condition plus the unsigned case. A receipt whose check could not tell (an error) or was not run (`NOT_CHECKED`) raises nothing: it is not found forged. Tests `TestOnlyAnInvalidCheckRaisesTheAlarm`, `TestAStoredReceiptWithItsSignatureBlankedRaisesTheAlarm`. SR to confirm.
2. The alarm is raised before the pack's outcome is read, so a failure of the pack or the id source does not hide a forged receipt (`TestAForgedReceiptRaisesTheAlarmEvenWhenTheRestOfTheBuildFails`).
3. `Alarm` is required on `GrantRequests` (a nil one is `ErrIncomplete`, nothing is read): an optional alarm would be a silent skip, which is the defect. This changed the three test builders that make the seams (`reqSeams`, `rwWorld.seams`, the rcv06 rig) and the `rig` of `outcome/request/reader_test.go` by adding the alarm; no assertion of an existing test changed.
4. The cause text is the one in the ruling, in the ruling's case ("stored receipt failed re-verification"). The existing controller causes are upper-case constants (`RECEIPT_SIGNATURE_NOT_VERIFIED`). The payload has no schema for `cause` (`record-event` v3 to v6 define the kind only), so no contract change is needed; EL may prefer an upper-case constant, a one-line change of `CauseStoredReceiptFailedReverification` and its test.
5. Dedup is on (tenant, receipt) for every cause: if the verifier path had already written a SIGNATURE_INVALID for the same receipt in a verdict transaction, this path would still write its own once; the two paths are exclusive in the composed core (a receipt that is not VALID never reaches the verifier) and the event counts are not de-duplicated across them. Stated, not built.
6. The event's correlation id is the grant's (`Receipt.CorrelationID`, read from the grant's JSON by `LoadReceipt`/`Reader`), as for every Outcome event; a receipt whose correlation is not of the contract's shape makes the append fail, the error is surfaced and no row is kept.

## Red first
- Red 1: `8434bb068` (tests plus two compile-only stubs that do nothing: the port and field in `outcome/request/reader.go` and `Store.RaiseStoredReceiptInvalid`, which returned nil). Observed locally before the green: `go test ./outcome/request/`: FAIL `TestAForgedStoredReceiptRaisesTheAlarmOnceAndIsStillRefused` (`the alarm was raised 0 times; want once`), `TestAStoredReceiptWithItsSignatureBlankedRaisesTheAlarm`, `TestAFailedAlarmKeepsTheRefusalAndIsReturned`, `TestAForgedReceiptRaisesTheAlarmEvenWhenTheRestOfTheBuildFails`, `TestASourceWithNoAlarmIsUnusable` (`err <nil>, reads 1; want ErrIncomplete and no read`); `go test -run 'Refus|Forged|Dedup|Incomplete' ./outcome/store/` (sandbox shim): FAIL `TestAForgedStoredReceiptWritesOneSignatureInvalidEvent` (`events = []`), `TestTheSameReceiptRefusedAgainAppendsNothingMore` (`events = 0 ... want 1`), `TestConcurrentRefusalsOfOneReceiptWriteExactlyOneEvent` (`= 0 after 16 ... want 1`), `TestTheDedupKeyIsTheTenantAndTheReceipt` and `TestTheRefusalTableIsInsertOnlyAndTenantBound` (`relation "outcome_receipt_refusal" does not exist`), `TestAnIncompleteReceiptWritesNothing` (`accepted`).
- Red 2: `a97bc7fed` (`cmd/core/obs06b_alarm_test.go`): a compile failure by design (`outcomeRequestSeams.Alarms` and `outcomeAlarms` do not exist yet). I did NOT run it before the green; it cannot build, which is its red.
- Green: `55566c6a8` (request source, store, migration 0102), `8e00a9640` (composition). Not observed in CI (the queue, A770); the red commits' own CI runs are what the PR shows.
- Test added after the green (the real path, `receipt_refusal_real_test.go`) and the tests that the mutants S16, S18, S19 and C5 asked for were written after those mutants survived: stated in the mutant table.

## Hand mutants (each applied alone, the named tests run, the edit reverted with `git checkout`; the IO re-runs)
Store (`services/core/outcome/store/receipt_refusal.go`; run `go test -count=1 -run 'Refus|Forged|Dedup|Incomplete|TwoDifferent|RealPath|Concurrent|FailedAppend|CannotAppend' ./outcome/store/`, sandbox shim):
| # | edit | observed failure (first lines) |
|---|---|---|
| S1 | the `s.record(...)` call of the event replaced by `_ = payload; _ = v` (event not written) | `TestAForgedStoredReceiptWritesOneSignatureInvalidEvent`: `events = []`; `...ThroughTheRealPath`: `events = 0 after three refusals ... want 1` |
| S2 | the event appended twice | `...WritesOneSignatureInvalidEvent`: `events = [SECURITY_EVENT SECURITY_EVENT]` |
| S3 | `"cause": request.CauseStored...` to `"cause": "other"` | `...WritesOneSignatureInvalidEvent`: `cause "other"`; `...RealPath`: `events naming the receipt and the cause = 0` |
| S4 | kind `securityKind` to `"CROSS_SCOPE_ATTEMPT"` | `...WritesOneSignatureInvalidEvent`: `kind "CROSS_SCOPE_ATTEMPT"` |
| S5 | dedup key's receipt id replaced by the constant `"rcp_const"` | `TestTheSameReceiptRefusedAgainAppendsNothingMore`: `refusal rows = 0; want 1`; `TestTwoDifferentReceiptsEachRaiseTheirOwnEvent`: `events = 1 for two receipts ... want 2` |
| S7 | event written with no `TenantID` | `...WritesOneSignatureInvalidEvent`: `append SECURITY_EVENT: record: tenant_id "" does not match the contract` |
| S8 | an append failure returned as `true, nil` (swallowed) | `TestAFailedAppendKeepsNothingAndTheRetryWritesTheEvent`: `a failed append was reported as success` |
| S9 | the row inserted on the pool, outside the transaction | `TestConcurrentRefusalsOfOneReceiptWriteExactlyOneEvent`: `remember the refusal ...: context deadline exceeded` (60 s) |
| S10 | commit replaced by rollback | `...WritesOneSignatureInvalidEvent`: `events = []` |
| S11 | the event appended before the dedup insert | `...RealPath`: `events = 2 after three refusals ... want 1` |
| S12 | correlation id replaced by `corr_zzzz99` | `...WritesOneSignatureInvalidEvent`: `corr "corr_zzzz99"` |
| S14 | `"sig_value": r.SigValue` added to the payload | `...WritesOneSignatureInvalidEvent`: `payloadguard: a payload string holds a run of more than four digits` (the Record's own guard refuses it) |
| S15 | `object_ref` the grant id instead of the receipt id | `...WritesOneSignatureInvalidEvent`: `object "grt_0001"` |
| S16 | `if s.RollbackTimeout <= 0 {` to `if false {` | SURVIVED the first run; killed after `TestAStoreThatCannotAppendOrRollBackRefusesAndWritesNothing` was added: `a store with no rollback bound wrote` |
Migration (`migrations/0102_outcome_receipt_refusal.sql`):
| S17 | policy `USING (true) WITH CHECK (true)` | `TestTheDedupKeyIsTheTenantAndTheReceipt`: `a receipt of another tenant than the login's was accepted`; `TestTheRefusalTableIsInsertOnlyAndTenantBound`: `outcome_rw wrote a row of another tenant` |
| S18 | the update trigger removed | SURVIVED (outcome_rw has no UPDATE privilege, so the old test could not tell); killed after the superuser checks were added: `the superuser could update a refusal row: the immutability trigger is missing` |
| S19 | `GRANT SELECT, INSERT ... TO outcome_rw, execution_rw` | SURVIVED (the row policy refuses execution_rw too); killed after `has_table_privilege` checks were added: `execution_rw INSERT on the refusal table = true; want false` |
| S20 | `PRIMARY KEY (receipt_id)` (tenant dropped) | `...WritesOneSignatureInvalidEvent`: `there is no unique or exclusion constraint matching the ON CONFLICT specification` |
| S21 | `FORCE ROW LEVEL SECURITY` removed (run `go test -run TestEveryTenantTable ./platform/db/`) | `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`: `outcome_receipt_refusal ... enabled=true forced=false` |
Request source (`services/core/outcome/request/reader.go`; run `go test -count=1 ./outcome/request/`):
| R1 | the alarm call replaced by `error(nil)` | `TestAForgedStoredReceiptRaisesTheAlarmOnceAndIsStillRefused`: `the alarm was raised 0 times; want once` |
| R2 | the alarm called twice | same test: `raised 2 times; want once` |
| R3 | the early return for a receipt that is not INVALID disabled (`if false {`): every receipt, a VALID one too, takes the alarm branch | `TestOnlyAnInvalidCheckRaisesTheAlarm` (a VALID receipt raised the alarm); also existing tests that build a request, e.g. `TestTheEpochStoredWithTheIntentIsTheEpochBound`: `refused: request: the receipt signature was not verified` |
| R4 | `auth == verifier.AuthValid` instead of `!= AuthInvalid` (the alarm for NOT_CHECKED too) | `TestOnlyAnInvalidCheckRaisesTheAlarm`: `a check that was not run: ... alarms 1` |
| R5 | the alarm's error dropped | `TestAFailedAlarmKeepsTheRefusalAndIsReturned` |
| R6 | the alarm's error replaces the refusal | same test (`errors.Is(ErrReceiptNotVerified)` false) |
| R7 | the tenant and grant mismatch check removed (the check, and so the alarm, runs on another tenant's facts) | `TestARefusalBeforeTheSignatureCheckRaisesNothing`: `err ... alarms 1; want ErrMismatch and none` |
| R8 | the alarm only when the build's error is `ErrReceiptNotVerified` | `TestAStoredReceiptWithItsSignatureBlankedRaisesTheAlarm`; `TestAForgedReceiptRaisesTheAlarmEvenWhenTheRestOfTheBuildFails`: `alarms 0` |
| R9 | `s.Alarm == nil` check removed | `TestASourceWithNoAlarmIsUnusable`: `err <nil>, reads 1; want ErrIncomplete and no read` |
| R11 | the alarm is given a receipt without its document | `TestAForgedStoredReceiptRaisesTheAlarmOnceAndIsStillRefused`: `the alarm was given {...}` |
Not killable (stated): the guard `if _, err = s.build(...); err == nil { err = ErrReceiptNotVerified }` is unreachable while `Build` refuses a receipt not found VALID; it is kept so an INVALID receipt can never come back with a request.
Composition (`services/core/cmd/core/`; run `go test -count=1 -run 'Alarm|OutcomeRequest|TheRouter|NoPartsOr' .`):
| C1 | `compose_verifier.go`: `Alarms:` not passed | `TestTheVerifierSeamWiresTheAlarmForEveryTenant`: `the Outcome request source is not built (outcome requests: stored receipt alarm missing)` |
| C2 | `wire_outcome_alarms.go`: the alarm on `parts.ExecutionPools[tenant]` | `TestTheCompositionsAlarmsAreOutcomeStoresOnEachTenantsOwnLogin`, `TestTheVerifierSeamWiresTheAlarmForEveryTenant` |
| C3 | `wire_outcome_requests.go`: `Alarm:` a stub instead of the tenant's | `TestEachTenantsRequestSourceCarriesThatTenantsOwnAlarm`: `carries the alarm main.alarmStub{tenant:""}` |
| C4 | `Alarm: s.Alarms["ten_aa"]` for every tenant | same test: `tenant ten_bb carries the alarm ... "ten_aa"` |
| C5 | `|| s.Alarms[tenant] == nil` removed from `newOutcomeRequests` | SURVIVED the first run (the source's own `ErrIncomplete` hid it); killed after `TestARouterIsNotBuiltOverATenantWithNoAlarm`: `a router was built over a tenant with no alarm` |
| C6 | the missing-alarm gap made unreachable (`&& false`) | `TestAnOutcomeRequestSourceWithoutAnAlarmForEveryTenantIsANamedGap`: `gaps [outcome requests: no tenant has an outcome login]; want ... "outcome requests: stored receipt alarm missing"` |
| C7 | the Record appender made with no signer | `TestTheVerifierSeamWiresTheAlarmForEveryTenant`: `the request source's alarm is &store.Store{...}` |
Count: 14 store, 7 migration, 10 request, 7 composition = 38 distinct mutants, 4 of which survived first and were killed by tests added after (S16, S18, S19, C5). Two attempts at a mutant that did not build (R10, an earlier C6) are build failures, not kills, and are not counted.

## Verification run (this session; Go 1.24.13 toolchain first on PATH, `GOTOOLCHAIN=go1.24.13`, sandbox pgsodium shim applied for the database tests and never staged)
- `gofmt -l services/core`: empty. `go vet ./outcome/... ./cmd/core/ ./migrations/`: no output.
- `go test -race -count=1 ./outcome/... ./cmd/core/ ./migrations/...` on the head before the last test edit: every package ok (`outcome/store` 81 s, `outcome/request`, `outcome/verifier`, `outcome/postremedy`, `cmd/core` 288 s); `./migrations/` has no test files. `go test -race -count=1 -run TestEveryTenantTable ./platform/db/`: ok. The last commit (a float scan in one store test, golint `money-float-area`) was re-run with `-run ForgedStoredReceiptWritesOne ./outcome/store/`: ok; the whole `outcome/store` package was not re-run after it.
- A wide `./platform/db/` run (with the shim, before the last commits) failed the same six tests as the same run on #1630's head, which does not contain migration 0102: `TestAForgedReceiptIsRefusedByEveryPath`, `TestAReplayedReceiptIsRefused`, `TestWhenVerificationIsUnavailableTheInsertFailsClosed`, `TestNoRuntimeRoleCanTouchTheControl`, `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`. They are the shim's (forged signatures accepted; no event-trigger extension), not compared against a base run of `origin/main` itself.
- `cd tools/lint/golint && go run . -root ../../..`: `[]` (after fixing one finding: a float scan in my test). `python3 tools/ci/neutrality_guard.py`: exit 0. `python3 -m unittest tools.packcheck.test_manifest -k hard_code`: OK. `check_pr_trace.py` on the PR body: `pr-trace OK`. `gitleaks_range.py` over `origin/main..HEAD`: no leaks found.
- Not run: CI; `mypy` (no Python touched); the Playwright and Compose suites.

## QA: adversarial checklist
- [x] Hand mutants: 38 above, each killed (four after a test was added).
- [x] Boundary and fault cases: empty or malformed receipt id, tenant, correlation (`TestAnIncompleteReceiptWritesNothing`); a failed Record append rolls everything back and the retry writes once (`TestAFailedAppendKeepsNothingAndTheRetryWritesTheEvent`); 16 concurrent refusals write one event (`TestConcurrentRefusalsOfOneReceiptWriteExactlyOneEvent`); the same receipt four times writes one; two receipts write two; wrong tenant (another tenant's receipt on this login, the other tenant's row with the same receipt id); a store with no rollback bound, no appender or a context with no deadline; a forged receipt with its signature columns blanked; a pack or id failure while the receipt is forged; a check that could not tell, one not run.
- [x] Try-to-break: (1) an attacker who can tamper with a stored receipt (superuser only) cannot make the Record loud more than once per receipt, nor silent: the refusal and the event do not depend on the tamperer; (2) a tampered receipt whose tenant column was changed is refused as a mismatch before the check, and raises nothing: the receipt is not this tenant's, and the other tenant's own request source would see it; (3) a clock skew changes no part of this path (no time is compared); (4) a replayed `outcome.verify` redelivery is the intended repeat: one event; (5) the payload carries no signature, key id or document (`TestAForgedStoredReceiptWritesOneSignatureInvalidEvent` pins the three member names; S14 shows the Record's own guard refuses a signature value in a payload).
- [x] `git diff --stat origin/main...HEAD`: 16 files, all under `services/core/{outcome/request,outcome/store,migrations,cmd/core}` and this status file; nothing in `adapters/`, `.github/`, `deploy/`, `contracts/`, `packs/`.
- [x] No `testdata/rapid` file staged; nothing over 1 MB; the sandbox shim (`internal/testpg/testpg.go`) never staged (`git diff --cached --name-only | grep testpg` empty before each commit).
- [ ] Full CI green at the head: not observable from the sandbox; read the check runs on the PR head.

## What CI covers that the sandbox could not
The sandbox has no `pgsodium`; the shim makes the database accept every Record signature. So locally the Record's in-database signature check was NOT exercised for the new event (the CI database does); what refused the tampered receipt locally is the Ed25519 checker, which is the point of the test. The migrations run on the CI database's real roles; locally they ran on the test cluster's.

## Index rows to add (the IO adds them; I did not edit the shared indexes)
- `docs/architecture.md`: `outcome/store/receipt_refusal.go` (and `cmd/core/wire_outcome_alarms.go`) -> REQ-SEC-005, REQ-AUD-006, REQ-OBS-001 -> SoT 13.1, 38.3, 49; AGENT-21; migration 0102 `outcome_receipt_refusal`.
- `services/core/migrations/README.md`: `0102_outcome_receipt_refusal.sql` (OBS-06; A1790(a); REQ-SEC-005, REQ-OBS-001, REQ-DATA-001; INV-04, INV-11, INV-12; Tier 1, SR reads it and one independent read of the migration is needed, A685): the table `outcome_receipt_refusal`, insert-only, forced row security, `outcome_rw` alone.
- `services/core/README.md`: no new folder.
- After this PR merges: #1630's `platform/alerting/sources.json` `partial` member of `noema_signature_invalid_total` and the test that pins it are removed, and its HELP note stops naming a branch.

## Open items
1. The independent migration read (A685) is still to come: EL, C1 or C2, not the author.
2. The cause text case (reading 4).
3. SR to confirm reading 1 (the unsigned case).
4. A Founder or EL value is not involved: no threshold, TTL, retry budget or margin was set or changed.

## Pre-work for the next agent
- Exact next step: read the check runs at the PR head; SR reads; the IO edits #1630's PARTIAL note once this merges (see Index rows).
- Files to read first: `outcome/request/reader.go`, `outcome/store/receipt_refusal.go`, `migrations/0102_outcome_receipt_refusal.sql`, `cmd/core/wire_outcome_alarms.go`.
- Do not touch: the unique key of `outcome_receipt_refusal`; the order in `For` (the alarm before the pack is read).
