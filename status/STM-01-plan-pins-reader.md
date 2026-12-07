# Session 2026-12-07 13:55 WAT · STM-01 (the pins reader of the plan source)

## Session summary
- What changed (PR links): `storePlanInputs` in `cmd/core/compose_planinputs.go`, the production `planInputsReader`: one statement, read as the tenant's own Execution login, joins the decision (`decision_record`), the admitted intent whose hash the decision names (`admitted_intent`: id, version, node and the persisted epoch) and the inputs Trust stored with it (`decision_plan_inputs`, migration 0058). `PolicyID` is the id of the pinned policy version (`id@version`), never its version (A916). The stack is noema#1331, #1381 and the A916 slice.
- Why: A868 and A917. The plan source's `Inputs` had no implementation, so it refused every grant; A916 needs the policy id and the epoch from the same read.
- Risks, and how they are contained: the statement is exercised against Postgres only as a smoke (the same SQL on ad hoc tables on a local PostgreSQL 16, joined by hash, tenant b's row ignored); the tests use a fake row as `compose_intentsource_test.go` does, and no test runs it against the migrated schema or its row security. A Testcontainers read test is the gap, and it needs a runner with the pgsodium extension (CI). Nothing composes the reader yet.
- Tests added (REQ, INV, US or EC IDs): REQ-STM-001, REQ-EXE-001, INV-12, INV-17: `TestThePinsAreReadForTheTenantsOwnDecisionAsItsOwnLogin`, `TestWhatIsNotStoredIsLeftEmptyAndNeverInvented`, `TestAPinsReadThatCannotBeTrustedIsAnErrorAndNeverInputs` (twelve cases), `TestNoExecutionPoolIsNoPinsReader`. Six hand mutants killed.
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none. To confirm (Architect): that the key's policy id is the id part of the decision's pinned policy version (the record carries no separate `policy_id`), and that the intent the decision names is found by its hash, since the decision stores the intent id and hash and no version.

## Pre-work for the next agent
- Exact next step: a Testcontainers read test of `planInputsSQL` over the migrated schema (CI is the runner); the step-facts reader (descriptor: `SubjectParam`, `Governed`, `AdapterExists`, `TimeoutMS`, `Conditional`) and the pack's case reasons as `Reasons`; then compose the plan source.
- Open questions (owner): as above (Architect).
- Files to read first: `services/core/cmd/core/compose_planinputs.go`, `services/core/migrations/0058_decision_plan_inputs.sql`.
- Do not touch: `services/core/migrations/**`.
