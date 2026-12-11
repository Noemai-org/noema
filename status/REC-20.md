# REC-20 · record-event.v4 minor 4.5: reason and capability on a refused write (A1154, A1182, A1187, [REC], OD-P-191)

State: In review (PR below).

# Session 2026-12-11 14:00 WAT · REC-20

## Session summary
- What changed (PR link: see the pull request that carries this file): `record-event` minor 4.5 (REVALIDATION_FAILED gains the required `capability_id`; `GrantVoidedPayload` is new; EXPOSURE_RELEASED may carry GRANT_VOIDED); both Execution writers (`execution/ledger`, `execution/controller`); every connector non-dispatch reason maps to `CONNECTOR_TIER_INSUFFICIENT`.
- Why: A1154 (one reason on both refusal paths, no new error code, C2 owns the contract and both writers in one PR), A1182 (GRANT_VOIDED as its own release reason; 4.5 carries `capability_id`).
- Risks, and how they are contained: contract and Execution paths (Tier 1). The definition of REVALIDATION_FAILED in the merged 4.4 gains a required member; no conforming 4.4 payload was ever written (the old writer was a `knownDisagreements` entry), so no stored event is invalidated. The changed-fact reason at E7 is `EVIDENCE_STALE` (no ruling names the code): flagged for the Architect.
- Tests added (REQ-AUD-001, REQ-EXE-003, REQ-EXE-010, REQ-CAP-007; INV-14, INV-34; AGENT-15): `tools/contracts/test_rec20_record_event_v45.py`; `execution/ledger/refusal_reason_test.go`; three tests in `execution/controller/tier_gate_test.go`.
- Regression cases added: the same, committed red first (red commit `4baefb9b3`; local failure `undefined: controller.Refusal`, and 6 of 7 contract tests failing against main's contract).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: noema#1489 merges this branch and restates its allow-list (`record/reconstruct/payload_allow.go`); noema#1488 adds the GRANT_VOIDED release reason to 0065 and Trust's release of a VOID grant, then merges this branch.
- Open questions (owner): the `errors.v4` code for a changed fact at E7 (Architect); OD-P-191.
- Files to read first: `contracts/README.md` (the 4.5 section), `execution/controller/tiergate.go`, `execution/ledger/complete.go`.
- Do not touch: the definitions of 4.0 to 4.4 other than the three named.
