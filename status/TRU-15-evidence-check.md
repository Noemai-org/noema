# Session 2026-12-05 05:45 WAT · TRU-15 (slice 1: the evidence check)

## Session summary
- What changed (PR noema#1175, stacked on noema#1163): `trust/confirm/evidence.go`: `EvidencePolicy` (maximum age, allowed factors, possession factors; all pack data, no default), `VerifiedApproval` (only what Trust read from a token it verified) and `CheckEvidence`, which returns `STEP_UP` or the first cause (policy, binding, token id, login time, age, factors); every cause wraps `ErrEvidence`, which maps to NOT_AUTHORIZED (A828.2).
- Why: N2 (OD-P-150, A828.4). A confirmation an agent can complete through an open session is a self-approval.
- Tests added (REQ-TRU-009; INV-25, INV-12, AGENT-16): `evidence_test.go`, the N13 cases that belong to the check. Hand mutants: 9 run, 9 killed (three first attempts did not compile and were redone).
- Not done in this slice (named, not hidden): (1) the token verifier (signature, expiry, audience `approver`, the `auth_time`, `amr`, `jti` and `binding_hash` claims): it belongs next to `edge/session`, which parses six claims today, and Trust must verify it itself (A828.4); (2) the migration `approval_jti` with the unique index (A832); (3) the confirmation event's `sig` and the optional members in the writer; (4) the pack rule `approval_evidence` and its packcheck; (5) wiring `CheckEvidence` into `Resolve`; (6) the IL bench issuer claims and the negative test (the bench agent cannot obtain the token).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the verifier, then the migration, then `Resolve` takes the evidence.
- Files to read first: `docs/open-decisions.md` OD-P-150 (the design), `trust/confirm/evidence.go`.
- Do not touch: `BindingHash` (the packet hash joins it in TRU-17).
