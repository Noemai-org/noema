# Session 2026-12-02 14:35 UTC · INP-01 composition (EL), STACKED ON noema#1076

## Session summary
- What changed (PR links): noema#1145. `cmd/core/wire_understanding.go`: `buildUnderstandingWith` builds, for each tenant with an orchestrator login, a `resume.Resolver` (the intent store's `Reader`, `resumestate.States` over the tenant's `investigations.Store` and the real transition table, and the Interpreter's `RecordRecorder` for a denial), kept in `UnderstandingParts` and read by `ResumeResolver(tenant)`. A tenant with no login gets `ErrNoInterpreterForTenant`, never another tenant's resolver (INV-12).
- Why: instruction A826 (INP-01 composition). The resume event needs no wiring: `intentstore.Store`, already the Saver, appends `INVESTIGATION_RESUMED` in the save transaction (A816, #1076).
- Risks, and how they are contained: the existing store bound (`EnvStoreTimeoutMS`) is reused for the reader and the state read; no new setting (AGENT-16). Nothing calls the resolver yet, so no customer path changes.
- Tests added (REQ, INV, US or EC IDs): `wire_understanding_resume_test.go` (REQ-INP-004, EC-C03; INV-12, AGENT-13), two tests, CI only (they need the real stack).
- Regression cases added: `TestAFollowUpOnAnotherPrincipalsInvestigationIsNotFoundAndRecordsASecurityEvent`.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: slice 6, the edge call (C2 with EL's read): the conversation route resolves `conversation_ref` through `UnderstandingParts.ResumeResolver(tenant).Open` and passes the prior as `interpreter.Input.Prior`; `orchestrator.Turn` has no conversation reference yet.
- Open questions (owner): where the edge route lives and how a follow-up reuses the investigation's correlation (C2).
- Files to read first: `understanding/resume/README.md`, `orchestrator/portadapters/resumestate/resumestate.go`, `cmd/core/wire_understanding.go`.
- Do not touch: `understanding/interpreter` (#1076).
