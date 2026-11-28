# Session 2026-11-28 · OUT-01 · A783 (C1, interim, relayed): SUBJECT yields the whole subject reference

## Session summary
- What changed: `outcome/request` gains `FromSubject` ("SUBJECT"), `Inputs.Subject` and `Facts.Subject`. The source yields the intent's resolved subject exactly as `<vertical>.<kind>:<id>`; the core checks only the shape (a non-empty vertical and kind joined by a dot, one colon, a non-empty id with no colon, space or control character) and names no vertical or kind (INV-14). A subject the reader did not find, one that is not a reference, and a SUBJECT source that names a param are `ErrBinding`. `GrantRequests.For` passes `Facts.Subject` to `Build`, and `SubjectOf` returns it, so the value the NextEpoch port is asked about (#1073) is the value bound to the pack's `subject_resource: SUBJECT`.
- Why: A783. The port (`evidence/epochport`) refuses any subject that is not `<this kind>:<id>`; with a bare id every EPOCH request was refused (the note in #1073).
- Risks: see the open question below. Nothing yet fills `Facts.Subject` (the store reader) or composes the port, so a pack that binds SUBJECT fails closed with `ErrBinding`.
- Tests added (REQ-VER-001; INV-04, INV-12, INV-14, INV-19): `subject_test.go` (five). Regression cases: the red at `9a1e00520`. Debt entries: none. Conflicts raised: none.

## Open question (listed, not decided)
`verifier.Request.TransactionRef` is the bound subject value. `outcome/verifier` queries the case list by `TransactionRef` (`CaseQuery{TransactionRef}`), compares each case's `TransactionRef` with it, and evaluates predicates over rows whose `subject` is `ip.Ref(c.TransactionRef)`, the case's own transaction id. If the cases carry the bare id (as `epochport` says: "the case list is keyed by the id"), a whole reference as the request's subject matches no case. Either the verifier request takes the id part for its lookup and predicate (and keeps the whole reference for the epoch read), or the case list is keyed by the reference. Not decided here.

## Pre-work for the next agent
- Exact next step: (1) `outcome/store` reads the subject of the decision's intent into `Facts.Subject` (the pack's `subject_slot`, `understanding.SubjectOf`); (2) the Architect rules on the question above; (3) `cmd/core` composes `epochport.New` as `outcomeRequestSeams.Epochs` (#1073's note, EL).
- Do not touch: `outcome/verifier`.
