# Status · CON-07 · clarification-view.v1 (Core Engineer 2)

Updated 2026-12-06. All data is SYNTHETIC. State: red head pushed; green built locally and pushed 20 minutes or more after the red's CI.

# Session 2026-12-06 04:00 WAT · CON-07 (clarification-view.v1)

## Session summary
- What changed (PR links): noema#1294. New contract `clarification-view.v1.json` (the customer-safe projection of the SLOT mode of a clarification step), 2 valid and 12 invalid fixtures with `expectations.json`, the INVENTORY row and migration note, a README section, regenerated models, `tools/contracts/test_clarification_view.py`.
- Why: the founder's order of 6 Dec 2026 item 6, FE's request on noema#1078 (the safe projection of the SLOT question); A905 says `intent-slot` carries confidence, so it is not the customer event.
- Risks, and how they are contained: additive, no producer or consumer yet. `additionalProperties` is false and a test refuses twenty internal members by name; the question carries no run of five digits of any script (A154, AGENT-13).
- Tests added (REQ-UI-002, REQ-AMB-004, REQ-SEC-003, AGENT-15): `test_clarification_view.py`.
- Regression cases added: the 12 invalid fixtures. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the core builds the view from the clarification and the pack's template (an EDG task), and the public SSE event carries it; FE integrates the generated parser.
- Open questions (Architect): `accepted_input` holds `TEXT` only; the ID is `clarification_id`; the slot type moves to `intent-slot.v3` after noema#1215.
- Files to read first: `contracts/schemas/clarification-view.v1.json`, `tools/contracts/test_clarification_view.py`.
- Do not touch: `clarification.v1.json`, `overlay-card.v1.json` (not edited).
