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

# Session 2026-12-05 21:05 WAT · TRU-15 (SR finding: the evidence was not tied to the approver)

## Session summary
- What changed (PR noema#1175): red `0a182a32` (the tests call the new `CheckEvidence(pol, req, requestedAt, exp, ap, now)` and name `Expected`, the new `VerifiedApproval` members and four new causes; the package did not build); the green adds `TenantID`, `SubjectID`, `DecisionID` and `PacketHash` to `VerifiedApproval`, `Expected{TenantID, ApproverID, DecisionID, PacketHash}` for what the session and the stored request say, and the causes `ErrEvidenceSubject`, `ErrEvidenceSelf`, `ErrEvidenceDecision`, `ErrEvidencePacket`.
- Why: SR's finding: a fresh strong token of anyone carrying the right binding hash returned STEP_UP. A token for another person or tenant is now refused; the requester never approves their own request unless the requirement is SELF (which then takes only the requester); the token must name this decision and the packet the approver was shown. An empty value on both sides is no match.
- Risks, and how they are contained: `CheckEvidence` has no caller yet (the verifier and the route are TRU-15's later slices), so no live path changes. The packet hash is required and non-empty: until TRU-17 builds the packet, no approval passes (fail closed). 14 mutants run by hand, 14 killed (three survivors were closed by `TestEmptyOnBothSidesIsNotAMatch`).
- Tests added: REQ-TRU-009, INV-25, INV-12. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the verifier builds `VerifiedApproval` from the signed token (A828.4); the route builds `Expected` from the session and the stored request (TRU-12's route, `cmd/core/confirmations_route_test.go`).
- Do not touch: the token's key and audience handling (SR path).
