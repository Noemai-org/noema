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

# Session 2026-12-06 06:00 WAT · CON-07 (A947, Codex P2)

## Session summary
- What changed (PR links): noema#1294. A947 settles the two open points of the first session: `accepted_input` holds `TEXT` only (already the case: one-value enum), and the projection has no `request_id`. Its one ID stays `clarification_id` (the member FE's "request ID" became; no `request_id` member exists or is accepted). The schema is NOT edited. Two invalid fixtures (`request_id_shown`, `question_comma_grouped`) and three test cases pin both, and a test that the question pattern starts with the canonical `digit_run` rules.
- Why: the order of 6 Dec 2026 item 5 (A947). Codex's P2 on the question pattern ("comma-grouped identifiers are accepted") is not real: the pattern holds both canonical rules (five digits joined by separators, ten joined by separators or commas), and `4111,1111,1111,1111` and `1,234,567,890` are refused. The fixture and test it asked for are added anyway.
- Risks, and how they are contained: none; tests and fixtures only. `shape_refusals.json` regenerated.
- Tests added (REQ-UI-002, REQ-AMB-004, REQ-SEC-003, AGENT-15): `test_clarification_view.py` (three).
- Regression cases added: `request_id_shown`, `question_comma_grouped`.
- Debt entries: none. Conflicts raised: none. The A942 to A977 record is not yet in the docs repository's main; this follows the order as relayed.

## Pre-work for the next agent
- Exact next step: the core builds the view (an EDG task); FE integrates the generated parser.
- Open questions (Architect): if A947's "no `request_id`" means no ID at all (the answer then binds to the session's open clarification, INV-12), `clarification_id` leaves the contract (an in-place edit while it is unmerged, a new version once merged); I kept it because FE asked for an ID.
- Files to read first: `contracts/schemas/clarification-view.v1.json`, `tools/contracts/test_clarification_view.py`.
- Do not touch: `clarification.v1.json`, `overlay-card.v1.json`.
