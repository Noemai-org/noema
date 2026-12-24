# Session 2026-12-07 13:40 WAT · STM-01 (A916: the plan source forms the idempotency key fields)

## Session summary
- What changed (PR links): `formKeyFields` in `cmd/core/compose_plansource.go`. The plan source now forms the five key fields of PERD 27.2 that the plan and the grant supply, and the step facts reader no longer supplies them (`planStepFacts.KeyFields` is gone; `SubjectParam` replaces it):

  | Key field | Source |
  |---|---|
  | `transaction_id` (the key's subject) | the step parameter the descriptor names (`planStepFacts.SubjectParam`) |
  | `logical_action` | the grant's capability id |
  | `reason_code` | the step's `reason_code` parameter, which must be a case reason of the pack (`planSource.Reasons`) |
  | `policy_scope` | the decision's `policy_id` (`planInputs.PolicyID`), never its version |
  | `logical_resolution_epoch` | the investigation's persisted epoch (`planInputs.LogicalResolutionEpoch`), in decimal |

  A value the source does not hold refuses the step with no key fields. The stack is noema#1381 (A984), noema#1331 and noema#1224.
- Why: A916. The dispatcher and the revalidator must form the key from the same held values, and the key must be the one G1 uses today.
- Risks, and how they are contained: the production readers of `PolicyID`, `LogicalResolutionEpoch` and `SubjectParam` do not exist yet (the pins reader and the step-facts reader), so the source refuses every grant until they do, which is fail closed. `TransactionID` keeps its name here; noema#1173 renames it to `SubjectRef` byte-identically, and the rename is a mechanical merge.
- Tests added (REQ, INV, US or EC IDs): REQ-EXE-001, INV-17, PERD 27.2: `TestTheKeyFieldsGiveTheGoldenVectorsKeysByteForByte` (both `idempotency_key_vectors` of `contracts/fixtures/golden_vectors.json`, and a new policy version leaves the key unchanged), `TestAKeyFieldTheSourceDoesNotHoldRefusesTheStep` (twelve missing or malformed fields; epoch 0 is held), `TestThePlanSourceRefusesAStepWhoseSubjectTheDescriptorDoesNotName`. `TestThePlanSourceRecomputesTheStepTheGrantNames` now expects the key fields the source forms; its other expectations are unchanged. Red `049fa0b2` (does not compile). Six hand mutants killed.
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none. Open point (Architect): descriptor v3 has no member that names the subject parameter of a write that is not a governed write (`governed_write.slot_key.subject` is the only one), so the reader of `SubjectParam` has no source for the others yet.

## Pre-work for the next agent
- Exact next step: the pins reader fills `PolicyID` and `LogicalResolutionEpoch` (Execution's login; the epoch through the intent store's function, 0048), the step-facts reader fills `SubjectParam` from the descriptor, and `Reasons` is the pack's `case_reasons`.
- Open questions (owner): how a non-governed capability's descriptor names its subject parameter (Architect).
- Files to read first: `services/core/cmd/core/compose_plansource.go`, `contracts/fixtures/golden_vectors.json`.
- Do not touch: `services/core/platform/crypto/idempotency*` (the key's definition), noema#1173's rename.

# Session 2026-12-07 18:00 WAT · STM-01 (A1008 on the A916 slice)

## Session summary
- What changed (PR links): noema#1391. A1007 confirmed the reading; A1008 rules the subject of a write that is not governed: the admitted intent's resolved transaction. `keySubject` takes the id part of `planInputs.SubjectRef` (admitted_intent.subject_ref), split by `resourceref.Parse`, and the kind must be `transaction`; a governed write keeps the parameter its descriptor's `governed_write` names; `formKeyFields` takes the subject it is given. No step parameter stands in for the intent's subject.
- Why: no descriptor member names a subject parameter for a write that is not governed (the open point of the A916 slice).
- Risks, and how they are contained: a subject that is not a reference, or is of another kind, refuses the step with no key fields (fail closed); the golden vectors' keys are still reproduced byte for byte (`TestTheKeyFieldsGiveTheGoldenVectorsKeysByteForByte`). The reader that fills `SubjectRef` (admitted_intent.subject_ref) is the pins reader of noema#1395.
- Tests added (REQ, INV, US or EC IDs): REQ-EXE-001, INV-17: `TestTheSubjectOfANonGovernedWriteIsTheAdmittedIntentsResolvedTransaction`, `TestTheSubjectOfAGovernedWriteIsTheParameterTheDescriptorNames`, `TestThePlanSourceKeysAStepBySubjectOfItsKind`; the golden-vector test now takes the subject from the intent.
- Regression cases added: none beyond the above. Five hand mutants killed (any kind accepted; a governed write keyed by the intent; a non-governed write keyed by a parameter; the whole reference as the subject; an empty subject accepted).
- Debt entries: none.
- Conflicts raised: none. `resourceref` says the core names no kind word; A1008 names `transaction`, held in one constant (`subjectKindTransaction`), the one place it is named.

## Pre-work for the next agent
- Exact next step: the pins reader (noema#1395) selects `admitted_intent.subject_ref` into `planInputs.SubjectRef`.
- Open questions (owner): whether the kind word may live in the core or should come from the pack (Architect).
- Files to read first: `services/core/cmd/core/compose_plansource.go` (`keySubject`).
- Do not touch: the golden vectors.
