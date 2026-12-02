# STM-01 · the verification binds the stored epoch

Updated 2026-11-29. All data is SYNTHETIC. Owner: C2. Order: A798 (committed in `DEC-2026-11-29-architect-rulings-a794-a798`): "#1073: binds verification to the stored epoch (the one recorded in the grant or receipt), not a live read, so it replays deterministically (INV-21). C2 follows up."

## Task card
- Task: STM-01 (follow-up of noema#1073) · REQ-VER-001, REQ-OUT-001 · SoT: INV-04, INV-12, INV-19, INV-21, A740, A776 · Needs: noema#1073 (merged).
- Allowlist: `services/core/outcome/request/{reader.go,epoch_test.go,epoch_stored_test.go}`, `services/core/outcome/store/{reader.go,reader_test.go}`, `services/core/migrations/{0048_outcome_reads_intent_epoch.sql,README.md}`, `services/core/cmd/core/{wire_outcome_requests.go,wire_outcome_requests_test.go}`, this file.
- Acceptance criteria: the EPOCH value of a verification request is the epoch stored with the admitted intent the grant's decision was made on; the same stored facts give the same request whatever the case system holds now; a missing stored epoch refuses the request (never 1); the outcome login reads only the four columns the lookup needs.

## State
- **Where "the stored epoch" lives (reading taken, AGENT-20):** A798 says "recorded in the grant or receipt". Neither the grant nor the receipt row holds the epoch as a column: the receipt's idempotency key is built from it (a hash), and the plan step's key fields carry it in memory (`controller.PlanStep.KeyFields`, C1's write path, not built). The one stored place is `admitted_intent.logical_resolution_epoch`, written in the same transaction as the intent's Record event and never edited, and it is the very value the key's epoch comes from. The reader joins it by the decision's intent id and intent hash. **If the Architect meant a column on the receipt or the grant, that is a different (larger) change; this one is the stored epoch that exists.**
- **Built:** `Facts.Epoch`; the outcome reader's join (`LEFT JOIN admitted_intent`, the tenant in the join); `GrantRequests` binds `Facts.Epoch` for an EPOCH binding and refuses a missing one (`ErrBinding` from the builder); the `Epochs` port, its seam in `cmd/core` and the tests of the live read are removed (disclosed below); migration 0048 (a four-column grant and the row policy widened to `outcome_rw`).
- **Existing tests changed, by the ruling (disclosed):** `epoch_test.go` lost the five tests of the live port (`TestAGrantWithAnEpochBinding…ThePortGave…`, `TestTheEpochPortIsNotAsked…`, `TestAnEpochBindingWithNoPort…`, `TestAPortThatFailsOrNamesNoEpoch…`, `TestNoEpochIsReadForAGrantThatIsRefusedBefore…`) and their fake; the three builder tests stay. `cmd/core/wire_outcome_requests_test.go` lost the test that the port reaches every tenant's request source. Their replacements are `epoch_stored_test.go` (4) and the reader's four DB tests.
- **Not done:** `SubjectOf` stays exported (C1's #1088 uses the reference for the case lookup; nothing here calls it now). The migration number is a claim (0044 is #1084's). The DB tests need pgsodium: CI is their first run.

## Session 2026-11-29 · C2 · STM-01
### Session summary
- What changed (PR links): see this pull request.
- Why: a live read made a verification depend on the case system's state at that moment (INV-21).
- Risks, and how they are contained: a migration widens `outcome_rw` by four read-only columns of an insert-only table, tenant-scoped by the same row policy as the other readers; a missing stored epoch refuses and is never 1.
- Tests added (REQ-VER-001, INV-19, INV-21, INV-12): `epoch_stored_test.go` (4); DB: the reader gives the stored epoch, none when the intent has no row, none from another tenant's intent, and the outcome login's column privileges. Red at `91ea0c725` (assertions; CI red not observed: queue). Hand mutants: 3 run, 1 killed, 2 equivalent (the builder refuses a non-positive epoch and ignores a non-EPOCH binding whatever the reader gave).
- Regression cases added: none beyond the tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: Voice's independent read of 0048; the Architect confirms the reading above (or names the column of the receipt or grant).
- Files to read first: `outcome/store/reader.go`, `migrations/0048_outcome_reads_intent_epoch.sql`.
- Do not touch: `outcome/request/request.go` (the builder's EPOCH source).
