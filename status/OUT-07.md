# Status · OUT-07 · Outcome reads a generic target record (Core Engineer 2)

Updated 2026-12-05. All data is SYNTHETIC. State: red head pushed (tests and a stub); green built (the conversion at the read, `consistent` and `env` on `TargetRecord`), pushed 20 minutes or more after the red. Merges after G1 (A860: READY by Sun 6 Dec, merge on Mon 7 Dec after G1 passes).

# Session 2026-12-05 04:30 WAT · OUT-07

## Session summary
- What changed: tests first for `verifier.TargetRecord` (core keys plus pack-typed attributes), `Case.Target()`, `TargetRecord.Row()` and `Equal`, and a neutrality guard (the verifier's decision files name no vertical attribute). PR link: in the PR body (`feat/OUT-07-generic-target-record`).
- Why: plan v1.36 OUT-07 (N9), A859, A860; REQ-VER-001, REQ-VER-002; INV-04, INV-14, INV-19. A refactor of code the G1 path composes: no behaviour change, the verdict tests stay unchanged, merge after G1.
- Risks, and how they are contained: `consistent()` compares records field by field; `Equal` must cover every field and the attributes (a test). A row built from a converted case must equal the row built before (a test with the old construction copied in).
- Tests added (REQ-VER-001, INV-14): `outcome/verifier/target_test.go`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a `TargetReader` port beside `CaseReader`, for a pack whose target is not a case (PCK-08, the `tel` conformance pack), and pack-typed attribute kinds (today every attribute is an opaque reference). Neither is in this slice.
- Open questions (owner): how the pack types an attribute (Architect; the evidence descriptor lists field types for the case entity today).
- Files to read first: `outcome/verifier/target.go`, `verifier.go` (`env`, `consistent`).
- Do not touch: the verdict tests (`verifier_test.go`, `ten02_test.go`).

# Session 2026-12-10 08:30 WAT · OUT-07 (A7)

## Session summary
- What changed: A7 (neutrality register, PCK-07): `CaseReader`, `CaseQuery`, `CasePage` and the `Case` type become `TargetReader` (`FindRecords`), `TargetQuery`, `TargetPage` and `TargetRecord`; `caseEntity` becomes `Config.TargetEntity`, required, no default; `queryByTransaction` becomes `queryBySubject` with the stored value `BY_TRANSACTION` kept. The adapter converts: the case system's reader in `adapters/outcome_e2e` makes the owner queue an attribute. main merged (README conflict: main's version). Red commit first: the tests read target records and a test fails on any case term in the verifier's non-test code.
- Why: A1052, A1077; the register's A7 row. Behaviour is unchanged: the verifier, store and e2e tests keep their assertions.
- Risks, and how they are contained: callers outside this PR (the #1292 branch: `caseread.Reader`, `compose_verifier.go`) name `Cases`, `FindCases` and `verifier.Case`; they change in the same way when main merges into #1292 (named in the PR body).
- Tests added (REQ-VER-001, INV-14): the case-term guard and `TestNewRequiresTheTargetEntityFromConfig` in `target_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: on the integration branch (#1292) change `evidence/caseread` to return `verifier.TargetPage` from `FindRecords` and make `compose_verifier.go` pass `Targets` and `TargetEntity` (the pack's entity name).
- Open questions (owner): where the pack names the entity the reader serves (Architect; today the scope may hold more than one).
- Files to read first: `outcome/verifier/types.go`, `verifier.go` (`New`).
- Do not touch: the verdict tests' assertions.
