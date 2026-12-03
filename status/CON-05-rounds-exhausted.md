# Session 2026-12-02 11:30 WAT · CON-05 (A814 items 2 and 4: ROUNDS_EXHAUSTED and SlotName maxLength 64)

## Session summary
- What changed: `CoreReasonCode` gains `ROUNDS_EXHAUSTED` (22 to 23, additive) and `common.v1#SlotName` gains `maxLength: 64`; Trust's `decide.Core` accepts the code; the vendored `contracts/state-registry.md` carries it so the drift check holds (the docs registry takes it from the Steward); Go, Pydantic and TypeScript types and `shape_refusals.json` regenerated.
- Why: A814 item 2 (no PERD reason names exhausted rounds, so C1 adds one) and item 4 (a slot name had no length bound).
- Tests added (REQ-AMB-005; INV-14): the closed-list test (23, listed and accepted), three fixtures (a 64-character slot name valid, a 65-character one refused). Red `CoreReasonCode` list test failed and two fixtures failed. Shipped pack slot names are at most 20 characters; packcheck is green.
- Risks, debt, conflicts: both Founders (AGENT-15). A pack with a slot name above 64 characters stops validating.

## Pre-work for the next agent
- Exact next step: the intake PR (stacked on this one) reaches ESCALATE with `ROUNDS_EXHAUSTED` before the round check (A814 item 2).
