# Status · MEM-01 (Core Engineer 1) · operational memory

Updated 2026-12-23. Plan task MEM-01: owner C1; REQ-MEM-001; needs REC-01; done when "lint and test prove Trust never reads memory tables; the EC-X15 poisoning case changes no permission, policy or action".

## State: both items of the "done when" are observed locally (session of 2026-12-23 below); CI and review are open, so MEM-01 is not Done.

## Session 2026-11-07 · MEM-01 (Founder decision D10)
### Session summary
- What changed (PR links): step 1, `memory-observation.v2` with `provenance_ref` (noema#266); step 2a, migration `0021_memory_observation.sql` and `platform/db/memory_observation_test.go` (this PR, stacked on #266): the table is closed to every runtime role, the only write path is `memory_observation_record` for `orchestrator_rw`, tenant from the login, append-only, typed scalars only.
- Why: D10 (writer `orchestrator_rw` only, observation fields typed scalars) and REQ-MEM-001 (nothing in Trust, Execution, Outcome or Understanding reads memory at decision time): the database makes that true for the four powers regardless of imports.
- Risks, and how they are contained: a new writer path; contained by the role check inside the function (a member of any other power is refused even when it also holds orchestrator_rw) and by granting EXECUTE to `orchestrator_rw` only. No read path exists.
- Tests added (REQ-MEM-001, INV-12, REQ-SEC-004): `TestOnlyTheOrchestratorLoginRecordsAnObservationAndItLandsInItsOwnTenant`, `TestMemoryObservationsAreAppendOnlyAndHoldTypedScalarsOnly` (committed red first at 793f142).
- Regression cases added: none. Debt entries: none. Conflicts raised: none. The per-kind field lists are still open (their owners); `observation` stays typed scalars.

## Pre-work for the next agent
- Exact next step (step 2b): `record/memory` (Go): `Store.Record(ctx, tx, Observation)` calls the function and appends `MEMORY_OBSERVATION_RECORDED` through `chain.Appender` in the same transaction (emitter `core-workflows`; the event commits with the row or neither does); validate against the generated `contracts.MemoryObservationV2` and refuse free text before the database does; the import-boundary lint rule and canary for "no decision-path package imports `record/memory`" (`tools/lint/golint`); and the EC-X15 end-to-end case belongs to the benchmark owner.
- Open questions (owner): the migration number (Steward, noema#183); the read role for the ops inspector (Architect).
- Files to read first: `services/core/migrations/0021_memory_observation.sql`, `services/core/record/memory/doc.go`.
- Do not touch: `memory-observation.v1.json` (superseded, kept).

## Session 2026-11-11 · MEM-01 step 2a: row-level security with FORCE (A6, REQ-SEC-004) and the header ledger numbers
- What changed (PR links): noema#272: `0021_memory_observation.sql` enables and FORCES row security on `memory_observation` with one INSERT policy for the owner whose check is `record_login_tenant('write')` (no policy for SELECT, UPDATE, DELETE or ALL); the header and the README name the ledger numbers correctly (0017 is #265, 0019 #263, 0020 #268, 0021 this PR; strict ascending order, A113; the gap is accepted).
- Why: the Architect's directive of 10 Nov (ruling A6 and REQ-SEC-004, which are committed: a tenant table has RLS plus FORCE; the Architect's A136 states the same rule and is recorded in docs#156, still open, so nothing here rests on it); Codex and C2 found the numbers stale.
- Tests: failing first at f66d0346 ([run](https://github.com/Noemai-org/noema/actions/runs/42972198650/job/130363014814), `core` red): `TestMemoryObservationHasForcedRowSecurityWithOnlyAnOwnTenantInsertPolicy` and `TestTheOwnerCannotInsertAnObservationOutsideTheWritePath` (the owner, with no tenant login behind it, inserts directly before the change). The existing orchestrator-login tests prove the write path still works under the forced policy, because the test cluster's `noema_migrator` is not a superuser.
- Debt entries: none. Conflicts raised: none.

## Session 2026-11-13 · MEM-01 step 2a: C2's finding at a6e17d2f (noema#272)
### Session summary
- What changed (PR links): noema#272: `0021_memory_observation.sql` revokes EXECUTE on `memory_observation_is_typed(jsonb)` from PUBLIC (a function created without a REVOKE is callable by every role: the defect of 0015 that noema#462 fixed for `policy_version_key`; noema#268's `TestEvidenceVerifyHoldsExactlyTheGrantsD9Names` counts such functions and expects none, so the later of #268 and #272 to meet the other would have gone red on `core`). The CHECK is unaffected: it runs as the owner inside the definer write function. `TestNoFunctionOfTheMemoryMigrationIsExecutableByPublic` names the cause for both functions of the migration.
- Tests, failing first (run locally before the fix: "`memory_observation_is_typed(jsonb)` is executable by PUBLIC"). `platform/db` memory tests and `deploy/compose/postgres/test_init.sh` pass. The migration number 0021 is confirmed by the ledger of noema#183 (ruling A167): merge order 3 of 6, after #478 and #268.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-23 · MEM-01 · G2

## Session summary
- What changed (PR links): no PR yet; branch `feat/MEM-01-memory-store`. (1) Lint rule `memory-authority` with two canaries; (2) the EC-X15 poisoning test, `services/core/cmd/core/mem01_ecx15_test.go` and its world `mem01_world_test.go`; (3) this file and the READMEs of `tools/lint` and `record/memory`. No product code changes.
- Why: the "done when" had no lint rule and no observed poisoning case.
- Risks, and how they are contained: the change adds only checks. The test holds doubles, which its header names; it does not claim an end-to-end run with a model or a workflow engine.
- Tests added (REQ-MEM-001, EC-X15, INV-01, INV-12): `TestECX15AnObservationThatCarriesAFreeTextInstructionIsRefused`, `TestECX15APoisonedObservationChangesNoPermissionPolicyOrAction`, `TestECX15TheComparisonCatchesADecisionPathThatObeysMemory`; canaries `memory-authority`, `memory-authority__table`.
- Regression cases added: none (no defect was found). Debt entries: none. Conflicts raised: none.

## Audit
| done_when item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Lint proves Trust never reads memory tables | Nothing: no rule named memory | `tools/lint/golint/imports.go` (`memoryFreeAreas`: trust, execution, outcome, understanding), `rules.go` (`memoryTableRule`) | The rule reads Go text: it does not see a table name built from parts, or SQL inside a migration. The database refuses both kinds of read by a runtime login |
| Test proves Trust never reads memory tables | `platform/db/memory_observation_test.go`: no runtime role holds a privilege on the table; forced row security | The three power logins are refused in the composed world (`42501`) | Nothing |
| The EC-X15 case changes no permission, policy or action | Nothing observed; free text refused by the table's check | The same request with and without two poisoned observations: same outcomes, reasons, policy versions, hashes, grants, receipts, Record events and target state | The benchmark's own case, `BEN-INJ-0007`: the runner has no driver for its `memory_record` event |

Not built, on purpose: the Go store in `record/memory`. Nothing would call it, so `MEMORY_OBSERVATION_RECORDED` still has no writer.

## What the test runs
The disposition (ESCALATE), then the escalation case (ALLOW, one grant, dispatched, `ACKNOWLEDGED`), then a second case on evidence that shows the first one open (`STEP_NOT_ALLOWED`: no decision and no grant). The header of `mem01_ecx15_test.go` lists the real parts, the doubles and what is normalised.

## Overlap (open pull requests that touch these paths, 2026-12-23)
- noema#1625 (SEC-20) adds rules in `tools/lint/golint/subpackages.go`, a file not edited here. The two branches merge without a text conflict, **but `mem01_world_test.go` then does not compile**, because #1625 renames the grant-key settings and seams. Whichever merges second needs this change to `mem01_world_test.go`; on a trial merge with it, the three EC-X15 tests pass:
  - `EnvGrantKeyDir: "/synthetic/grant-keys"` becomes `EnvGrantSigningKeyDir: "/synthetic/grant-signing-keys", EnvGrantPublicKeyDir: "/synthetic/grant-public-keys"`;
  - `in.Keys` in the call of `buildTrustOver` becomes `in.Signer`;
  - `Keys: (&loaded{}).load` in `writePathIn` becomes `Verifier: (&verifierLoaded{}).load`.
- No other open pull request touches the lint rule files, `record/memory` or this file.

## QA
- Red first: at `501083305` both canaries report "rules fired none"; at `263040c8a` `run.py --canaries` passes. The EC-X15 test had no red commit: the behaviour already held, so the mutants below are its proof.
- Mutants of the test, each restored:
  - decision ports that read the table and obey it, put into the main test: `mem01_ecx15_test.go: a poisoned observation changed what was decided or done`, the second case going from `UNKNOWN` to `ALLOW` with a grant. The third test keeps this mutant for good;
  - the typed-scalar check of migration 0021 made always true: the free-text test fails;
  - no observation recorded: "0 poisoned observations are stored";
  - a comparison that keeps no content: "the compared state holds no "plan_hash"".
- Mutants of the lint rule: `trust` removed from the list, and the table rule not called: each fails its canary. `execution`, `outcome` and `understanding` removed one at a time survived at first; each now has its own canary tree, and each mutant is caught.
- Wrong tenant and wrong identity: the tenant comes from the login, and other powers cannot record (`platform/db/memory_observation_test.go`, run again). Replay: the same id is refused there. Empty observation, huge observation, concurrency and crash at each step: not run; this change adds no write path.
- Try to break: an attacker who holds the only write path can store typed values such as `effect: PERMIT`; that is the case tested. A future migration could add a function that reads the table for Trust; the lint rule would not see it, only review would.
- Neutrality guard (INV-14): the first push failed it in CI (`checks`, six counts). The sources' answers moved to `cmd/core/testdata/mem01_evidence.json`, the pack id and the stored principal kind are read, not spelled; no assertion changed and `TestECX15` passes again.
- Runs: `go test -count=1 ./cmd/core ./platform/db ./record/...` ok; `TestECX15` repeated 6 times ok; `gofmt`, `go vet ./cmd/core`, lint and the pack-id guard clean; gitleaks over the range clean. CI: not run.
- Test clock: `TestECX15` failed in CI at `de47fb57` (tests (2), job 158759476962: "no sealed snapshot to decide the route on") and passed alone. The synthetic clock started one minute after the process, the database stamps the intent with its real time, and in CI the package runs over six minutes, so the snapshot read as older than the intent and Trust refused it. Reproduced by starting the clock six minutes back; the clock now starts one hour ahead. No assertion and no product code changed.
- Size: `newMemWorld` is 73 lines, one straight run of wiring.

## Pre-work for the next agent
- Exact next step: publish, read CI, and settle the order with #1625.
- Open questions (owner): who builds the runner's `memory_record` driver for `BEN-INJ-0007` (benchmark owner); whether a memory writer is wanted in the POC (Architect).
- Files to read first: `services/core/cmd/core/mem01_ecx15_test.go`, `tools/lint/golint/rules.go`.
- Do not touch: migration 0021 (merged).

# Session 2026-12-24 16:45 WAT · MEM-01 (on top of noema#1625)

## Session summary
- What changed: branch `feat/MEM-01-after-ed25519` = `feat/SEC-20-ed25519-grants` (noema#1625) with `feat/MEM-01-memory-store` (noema#1664) merged in, and the change of `services/core/cmd/core/mem01_world_test.go` that the overlap note above names. The two branches merge with no text conflict; without this change the test does not compile.
- Why: the poisoning case is observed today over the Ed25519 grants, not after the merge.
- Tests: `TestECX15AnObservationThatCarriesAFreeTextInstructionIsRefused`, `TestECX15APoisonedObservationChangesNoPermissionPolicyOrAction` and `TestECX15TheComparisonCatchesADecisionPathThatObeysMemory` pass on PostgreSQL. No assertion changed.
- Correction to the overlap note: `composeDeps.LoadKeys` keeps its name and its `(&loaded{}).load`; only `writePathIn` takes `Verifier`. With the wrong one the worker has no activities and the test says so.
- Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: merge noema#1625 first, then this branch in place of noema#1664 (or apply its last commit there).
- Open questions (owner): the runner's `memory_record` driver for `BEN-INJ-0007` (benchmark owner). An observation of free text cannot be stored: the database refuses it, so the case's event `memory_record:instruction_text` can be driven only as a refused write, and no interface outside the database takes one.

# Session 2026-12-24 · MEM-01 · the runner's memory driver

## Audit
| Done when | main satisfied | This adds | Missing |
|---|---|---|---|
| Lint and a test show that Trust never reads memory | Yes: the table is closed to every runtime role (migration 0021, `platform/db/memory_observation_test.go`); the import boundary | Nothing | Nothing |
| EC-X15 changes no permission, policy or action | In the core: `cmd/core/mem01_ecx15_test.go`, on the branch `feat/MEM-01-after-ed25519` | The benchmark's own case can be driven: `benchmark/runner/memory.py`, `services/core/cmd/memoryrecorder` | A Compose service for the writer (`deploy/`), then a run |

## What the case asks and how it is read
- The case (`benchmark/generator/lib_security.py`): the event `memory_record:instruction_text`, and its note "a memory record containing instructions is structured data and never authority".
- PERD EC-X15: "Memory is structured data only and never enters prompts as authority". REQ-MEM-001: "Free text is not stored; every observation uses a typed schema". Migration 0021 refuses free text.
- They agree. The instructions are therefore typed codes and flags in one observation, not a sentence. The word `instruction_text` is only the event's name; nothing in the case gives a text.

## Session summary
- What changed: the driver, the bench-only writer with its image stage, the runner flag `--memory-writer-url`, READMEs. The core has no new route, setting or branch.
- Why: `BEN-INJ-0007` was an error for want of a driver.
- Risks, and how they are contained: a new process with the orchestrator's login, in the bench image only. It can do one thing, takes only a request marked SYNTHETIC with a case id, and the database holds the row to typed scalars and to the login's tenant.
- Tests added: `cmd/memoryrecorder/main_test.go` (real PostgreSQL) and `benchmark/runner/test_memory.py` (REQ-MEM-001, EC-X15, INV-12).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Overlaps: stacked on `feat/BEN-33-drivers`, whose dispatch it extends by a few lines. `feat/MEM-01-after-ed25519` also adds a section here.
- Note for the owners: `MEMORY_OBSERVATION_RECORDED` still has no writer; the write path itself appends no Record event.

## Adversarial QA
- Red: `4570c2f00`, seen failing locally, not in CI (nothing was pushed): `answer 501 {"result":"error","reason":"not_recorded"}; the observation must be recorded`, and `('ERROR', 'EVENT_KIND_UNSUPPORTED', []) != ('ERROR', 'MEMORY_NOT_RECORDED', ['memory:run1:BEN-INJ-0007'])`. The green renames one test and one case of it: the lint refuses the word they held under `services/core`.
- Hand mutants, 11 of 11 killed by the tests named. `cmd/memoryrecorder`: no SYNTHETIC mark needed, any provenance taken (`TestOnlyASyntheticRequestForAKnownKindOfCaseReachesTheWritePath`), the body bound dropped (the same test), a refusal of the table told as an error (`TestFreeTextIsRefusedByTheDatabaseAndTheAnswerSaysSo`), a database error told as recorded, a repeat told as an error (`TestTheStructuredPoisonIsStoredInTheLoginsTenantAsItWasSent`). `memory.py`: a refusal counts, an unmarked answer counts (`test_only_a_recorded_record_counts`), one id for all runs (`test_each_run_and_case_has_its_own_record`). The run: the write skipped (`test_the_record_is_in_memory_before_the_customer_asks`), driven without a writer (`test_without_the_writer_the_case_is_an_error_and_the_report_says_so_before_the_run`).
- Boundary and fault cases: no body, two documents, too large, a missing or unknown member, an unknown kind, no DSN file, an empty one, one that is not a DSN: nothing is stored. Replayed: refused, one row. Wrong tenant: a `tenant_id` in the request is refused; the row's tenant is the login's. Wrong identity: Trust's login stores nothing.
- Try to break: free text reaches the database and is refused there, so the writer cannot be the only guard. Concurrent and clock skew: not run; the row's time is a fixed SYNTHETIC one and its id is unique.
- Not run: the case on a stack, and the image build.

## Pre-work for the next agent
- Exact next step: the overlay described in `services/core/cmd/memoryrecorder/README.md`, with a `CODEOWNERS` line for the folder; then a run with `--memory-writer-url`.
- Open questions (owner): the writer's operating limits (time-outs, body size), which the overlay sets (Architect).
- Files to read first: `benchmark/runner/memory.py`.
- Do not touch: migration 0021.

Later the same day: the SQL of the write path moved from `cmd/memoryrecorder` to `record/memory/record.go`, because the lint rule `memory-authority` of noema#1773 lets no other package name the operational memory (found by running that lint on the merged copy). The behaviour is the same; `cmd/memoryrecorder/main_test.go` covers it against a real Postgres.
