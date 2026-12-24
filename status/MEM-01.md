# Status · MEM-01 (Core Engineer 1) · operational memory

Updated 2026-11-07. Plan task MEM-01: owner C1; REQ-MEM-001; needs REC-01; done when "lint and test prove Trust never reads memory tables; the EC-X15 poisoning case changes no permission, policy or action".

## State: step 2a in review (draft). MEM-01 is not Done.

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
