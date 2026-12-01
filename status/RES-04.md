# RES-04 · reversal precedence

Updated 2026-11-28. All data is SYNTHETIC. Owner: C2 (plan row RES-04; order A777 to A783, "Start G2", relayed; the committed record `DEC-2026-11-28-architect-rulings-a777-a783` names no detail, so the plan row, PERD REQ-RES-004 and US-13 are the specification).

## Task card
- Task: RES-04 · REQ-RES-004 (US-13, EC-S07, EC-K02; depends on REQ-EXE-003) · SoT: INV-03, INV-16, INV-20, §35.5 · Needs: RES-02.
- Done when (plan): US-13 passes. **Not met by this PR.** US-13 is an end-to-end story (a reversal lands mid-investigation, classification REVERSED_CONFIRMED, zero new writes, the explanation cites the reversal) and needs the composition and the Trust side below.
- Allowlist: `services/core/execution/controller/{precedence.go,precedence_test.go}`, this file.
- Acceptance criteria for this slice: at E7 a grant whose target's reversal is observed is void as `STATE_CHANGED` and reaches nothing (no spend, no dispatch, no receipt); a capability the pack allows after a reversal is not stopped; a reversal read that cannot be made voids the grant as `REVALIDATION_UNAVAILABLE`, never "not reversed".

## State
- **Built:** `controller.Precedence` (a `Revalidator` in front of an inner one), `ReversalReader` (the port: `Reversed(ctx, tenantID, targetRef) (bool, error)`) and `FactReversal`. The controller names no classification (the reader answers a boolean); the existing E7 path records `REVALIDATION_FAILED` with the changed fact and `GRANT_VOIDED` (`STATE_CHANGED`). The void is at presentation (E7), as the Founders' D8 and A312 have it for a superseded version: no eager void of open grants.
- **Not built, and why:**
  1. The reader's implementation and the composition (`cmd/core`: `Precedence{Inner: bridge.CaseRevalidator…, Reversals: …}`): a fresh reconciliation of the target through Trust's reconciler answers `Classification == REVERSED_CONFIRMED`. It crosses execution and trust, so it lives in the composition (EL's list), not in `execution`.
  2. `AllowedAfterReversal` as pack data ("escalation or evidence actions required by policy"): the pack has no member for it (the same kind of decision as the freeze allow-list, `trust_limits.json`). Decision needed (AGENT-02): **default** the list is empty, so every write capability is stopped after a reversal (the safer reading); an additive pack member listing the capabilities that stay allowed. **Invalidated by** the Architect placing the list in `trust_limits.json`.
  3. The Trust side, "no new writes after the reversal": at T10 a REVERSED_CONFIRMED classification with no pack escalation goes on (`goesOnUnmapped`), so a new write decision on a reversed target is not refused. The result and reason code for it (ESCALATE with which code, or a REJECT) are not specified by PERD §23.3; this PR does not choose one. Decision needed (Architect).
  4. "The explanation cites the verified reversal": the REVERSED_CONFIRMED explanation text exists (`status_explained/REVERSED_CONFIRMED`); US-13's whole story is not run.
  5. R4: "a reversal that conflicts with other facts falls to R4": already RES-01 and the reconciler's rules.

## Session 2026-11-28 · C2 · RES-04

### Session summary
- What changed (PR links): the E7 reversal precedence (this PR).
- Why: REQ-RES-004 voids open grants of a reversed transaction as STATE_CHANGED.
- Risks, and how they are contained: a new wrapper; nothing is wired, so no behaviour changes until the composition uses it. It fails closed: no inner, no reader or an unreadable reversal voids the grant (INV-16).
- Tests added (REQ-RES-004, INV-03, INV-16): seven in `precedence_test.go`, through the real controller over the deterministic simulation. Red at `5d2a5a0e5` (assertions; CI red not observed: queue). Hand mutants: 6 run, 1 survived (the changed fact was not asserted) and was killed by `TestAnObservedReversalIsNamedAsTheChangedFact`; 6 of 6 killed after.
- Regression cases added: none beyond the tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL composes `Precedence` and the reader (a fresh reconciliation) in `cmd/core`; the Architect rules items 2 and 3 above; then US-13 end to end.
- Files to read first: `services/core/execution/controller/precedence.go`, `trust/intake/steps_t10_t12.go` (`goesOnUnmapped`).
- Do not touch: the controller's E-steps.
