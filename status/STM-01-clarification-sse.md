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

# Session 2026-12-24 · STM-01 · G2

## Session summary
- What changed: `main` is merged, so this pull request holds only its own work: `edge/events/events.go`, `edge/events/events_view_test.go` and this file. It targets `main` now; #1376 (the contract) is already there.
- Why the frozen-core check is red on the pushed head: that run compared the branch with its old base, which did not have the same frozen files. The base was changed later and the check was not run again. Against `main` it passes locally: `core_frozen_diff.py scope --base origin/main` says "scope ok".
- Tests: the package's own, unchanged. Conflicts raised: none. Debt entries: none.

## Pre-work for the next agent
- Exact next step: the feed that fills the view is noema#1676 (EDG-02), which has this branch merged in. Merge this one first.
- Do not touch: the bytes of `sse-event.v1`.
