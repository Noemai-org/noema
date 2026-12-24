# STM-01 · the SSE emitter of clarification-view.v1

Updated 2026-12-07. All data is SYNTHETIC. Owner: EL. Order: A998 and A1004 (`DEC-2026-12-07-architect-rulings-a1000-a1018`): stack on #1376 (`sse-event.v2`), merge after G1.

## Task card
- Task: STM-01 (A998 emitter) · REQ-UI-001, REQ-UI-002, REQ-SEC-003 · SoT: INV-14, AGENT-13, AGENT-15 · Stacked on: #1069 (base `feat/AMB-04-question-resolver`), with #1376 merged in.
- Allowlist: `services/core/edge/events/{events.go,events_view_test.go}`, this file.
- Acceptance criteria: a view event is framed as a `clarification` event with its `view` and no card; the handler sets the event name and the schema version; a bad view is an error event and nothing of it is written; a card and a view together are refused.

## State
- Red `231f94c0` (the `ClarificationView` member exists as a stub); green pushed 20+ minutes later: the handler frames the view under the same rules as every event.
- Not done: the producer that fills `ClarificationView` from AMB-04's resolver (the Feed's side).

## Pre-work for the next agent
- Exact next step: a Feed that maps the resolver's output to `SseEventV2ClarificationView`.
- Do not touch: `sse-event.v1` bytes; the contract (C2's #1376).
