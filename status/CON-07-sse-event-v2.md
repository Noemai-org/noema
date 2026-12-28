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

## Session 2026-12-22 11:30 WAT · CON-07 · stale PR noema#1376 retargeted to main and brought up to date (EL, A1693)

### Session summary
- What changed (noema#1376): checked first whether `main` already holds the work (A1697): it does not. `main` has `sse-event.v1.json` and `clarification-view.v1.json` but no `sse-event.v2.json`, and the events route still emits `sse-event.v1` (`services/core/edge/events`, `cmd/core/wire_events.go`). Merged `origin/main` in (no rebase). Conflicts: `contracts/INVENTORY.md` and `contracts/README.md` keep both sides (the sse-event.v2 migration note sits after the clarification-view note; the sse-event.v2 README section sits before main's sections); `registry_gen.go` taken from main and regenerated (`tools/codegen/generate.py --write`, `--check` OK).
- Semantic conflict found after the merge (main's legacy-versions rule, A1383, `tools/contracts/legacy_versions.py`): `test_legacy_versions` failed locally on the merge commit with two problems: `sse-event.v1.json` is superseded and neither marked legacy nor excused; `sse-event.v2.json` makes a new reference to legacy `common.v1.json`. Fix, no meaning change: (1) `sse-event.v2` references `SchemaVersion` and `Timestamp` from `common.v2.json`, whose two definitions are byte-for-byte the same as in `common.v1` (checked); models regenerated (`CommonV2SchemaVersion`, `CommonV2Timestamp`). (2) `sse-event.v1.json` goes into `not_legacy` with its reason: the core still emits v1 and v2 carries v1's five shapes by `$ref`, so v1 cannot be legacy while v2 references it. `sse-event.v1.json` itself is not edited (its SHA-256 pin holds).
- Why: A1693 (a PR not shown superseded is retargeted, gets main merged in and goes to SR's queue); AGENT-15; A1383.
- Second main-side rule found after the merge (the blocking neutrality guard, INV-14, A1051, `tools/ci/neutrality_guard.py`): `sse-event.v2.json` held the term `customer` 3 times above a baseline of 0. Its descriptions now say `end-user-safe projection` and `the end user` (wording only; no member, type or pattern changed); models regenerated; the guard passes locally.
- Risks, and how they are contained: the `not_legacy` entry is EL's reading, named for SR (the alternative, marking v1 legacy, would make v2's `$ref` into v1 a forbidden new reference). Contract test suite (770 tests) green locally.
- Tests added: none (no behaviour change; the existing `test_legacy_versions` and `test_sse_event_v2` cover both edits). Regression cases: none. Debt: none. Conflicts raised: none.

### Adversarial QA (AGENTS §12)
- Hand mutants: removing the `not_legacy` entry, or pointing either `$ref` back to `common.v1`, makes `test_legacy_versions` fail (that is the observed red of the merge commit). Making `view` and `card` overlap is refused by `test_sse_event_v2`.
- `git diff --stat origin/main...HEAD`: only `contracts/`, the generated models, `tools/contracts/test_sse_event_v2.py` and this status file.
- gitleaks over `origin/main..HEAD`: run before the push (see the PR comment).
- CI: read at the pushed head by EL.

## Pre-work for the next agent
- Exact next step: SR reads once (Tier 1, contracts); the A998 reading question above (one clarification kind with two shapes) is still open for the Architect.
- Do not touch: `sse-event.v1.json` (pinned).
