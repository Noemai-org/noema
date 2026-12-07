# Status · CON-07 · sse-event.v2 carrying clarification-view.v1 (Core Engineer 2)

Updated 2026-12-07. Plan task CON-07 (REQ-UI-001, REQ-UI-002, REQ-SEC-003); ruling A998 (`docs/decisions/DEC-2026-12-07-architect-rulings-a978-a999.md`, committed in docs main). Stacked on #1294 (`clarification-view.v1` is on its branch; A936). No emitter is built: it is EL's, stacked on #1069, and merges after G1.

## State: in review (PR on `feat/CON-07-sse-event-v2`)

Built: `contracts/schemas/sse-event.v2.json` (new, beside `sse-event.v1.json`, which is not edited and whose bytes a test pins), INVENTORY row and migration note, README section, fixtures under `contracts/fixtures/{valid,invalid}/sse-event.v2`, `tools/contracts/test_sse_event_v2.py`, regenerated models (Go and Python).

## Session 2026-12-07 13:30 WAT · CON-07 · sse-event.v2 (Core Engineer 2)

### Session summary
- What changed: `sse-event.v2` carries the five event shapes of v1 by `$ref` (so every valid v1 event is a valid v2 event) and adds `ClarificationView` (`event` `clarification`, `schema_version`, `at`, `view`), where `view` is a `clarification-view.v1` object by reference, not copied.
- Why: A998.
- Risks, and how they are contained: a data-only contract, no producer and no consumer yet. The view carries only what `clarification-view.v1` carries (additionalProperties false at both levels; a test refuses twenty internal members by name at each level).
- Tests added (REQ-UI-001, REQ-UI-002, REQ-SEC-003; PERD §40.1): `tools/contracts/test_sse_event_v2.py` (v1 bytes pinned; every v1 valid fixture is valid as v2; every v1 invalid fixture stays invalid; the five kinds of PERD §39.2 stay five; exactly one of `card` and `view`; no new event name; the view's own rules hold inside the event).
- Regression cases added: none (a new contract, no bug fix).
- Debt entries: none. Conflicts raised: none.

### Points for the Architect (AGENT-02)
- **Reading of A998.** A998 says "sse-event.v2 carrying clarification-view.v1; v1 is untouched". PERD §39.2 names five event kinds, and v1's `clarification` event already carries a `card` (a question with options). I kept the five kinds and gave the `clarification` event a second shape with a `view` member. A payload carries exactly one of `card` and `view`. If A998 meant the view to replace the card in v2, v1's card shape has to leave v2 (one `$ref` removed; every v1 clarification fixture would then be refused by v2). Say which.
- **Event name.** No sixth event name was added.

## Pre-work for the next agent
- Exact next step: EL wires the emitter (stacked on #1069, after G1). The core builds the `view` from verified state.
- Files to read first: `contracts/schemas/sse-event.v2.json`, `contracts/schemas/clarification-view.v1.json`, `tools/contracts/test_sse_event_v2.py`.
- Do not touch: `sse-event.v1.json` (pinned).
