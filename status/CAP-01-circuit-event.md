# CAP-01, the CIRCUIT_STATE_CHANGED contract (record-event.v4 minor 4.8)

Date: 2026-12-19 · Owner: Voice Engineer (V) · Status: in review, stacked on `integ/gw1` (noema#1516)

The separate AGENT-15 contract pull request that ruling A1548 orders before CAP-01's parts 4 to 6 (noema#1548). The payload of a circuit's change of state, and nothing that writes it.

# Session 2026-12-19 09:20 WAT · CAP-01 (contract slice, A1548)

## Session summary
- What changed (PR links): this pull request, branch `feat/CAP-01-circuit-event-contract`.
  - Red, `e770e9569`: `tools/contracts/test_cap01_record_event_v48.py` (new), and one expected row each in `test_rec18_record_event_versions.py` and `internal/contracts/record_event_versions_test.go`.
  - Green:
    - `record-event.v4.json` and `record-event.v5.json` (the same bytes, A1062) gain `CircuitState`, `CircuitChangeReason` and `CircuitStateChangedPayload`.
    - `record-event-versions.json` gives CIRCUIT_STATE_CHANGED 4.8.
    - `reconstruction.v4.json` binds the payload, and the view's allow-list (`record/reconstruct/payload_allow.go`) serves it.
    - Regenerated Go and Python types, fixtures, `drift.py`, `shape_refusals.json`, the two goldens, `contracts/README.md` and `INVENTORY.md`.
- Why: A1548. A breaker's change of state is recorded before it takes effect, and the type had no payload (AGENT-15).
- The payload:
  - `capability_id`, `from_state`, `to_state` and `reason` (a closed enum: ERROR_RATE_REACHED, COOLDOWN_ELAPSED, PROBE_SUCCEEDED, PROBE_FAILED, CHANGE_NOT_RECORDED), plus `window_calls` and `window_failures`.
  - A rule per reason admits only that reason's change and counts.
  - No target data, no free text, no amount.
- **AGENT-20 reading, for the Architect to confirm (the tenant):**
  - A1548 lists "tenant" among the members.
  - Every Record event already requires `tenant_id` in its signed body (`RecordEvent.required`).
  - A `tenant_id` inside a served payload is never served: SR's condition 2 of A1110, enforced by `TestAStoredMemberThatTheContractDoesNotListIsNeverServed` (`record/reconstruct/payload_allow_test.go:434`).
  - A payload member `tenant_id` would therefore mean weakening that test, which is not done.
  - So the tenant is the event's own `tenant_id`, and the payload does not repeat it. A test pins this (`test_the_tenant_is_the_events_own`).
  - If the Architect wants it in the payload as well, SR's condition 2 has to be changed first.
- **Reconstruction (not in A1548's text, required by the repository):**
  - A1110 makes the view's allow-list equal the contract in both directions: every payload definition is served (`TestTheAllowListEqualsTheContractDefinitionsOfEveryEventType`).
  - So this pull request also binds the payload in `reconstruction.v4.json` and serves it, in the pattern of 4.5 (`725b2d997`).
  - The event goes into no section of the view.
- Golden files (A752): `payloads_served.json` and `governed_body.v4.json` gain the one event. The DECISION_MADE event after it moves from `recev_mem0024` to `recev_mem0025` (an identifier only). No assertion is edited.
- Pinned name lists: `test_con10_record_event_v41.py` (LATER_DEFS, HELPER_DEFS), `test_rec18_record_event_v44.py` (ALL_NEW) and `test_rec19_reconstruction_v4.py` (BOUND) gain the new names, as REC-20 did for 4.5; no assertion is changed. `payload_allow_test.go` counts 23 served types instead of 22, as REC-19 did for GRANT_VOIDED.
- State: the breaker's state is in memory and is protection, not a fact (INV-30). After a restart every breaker starts as the write side's does today: CLOSED, with an empty window. The event is the history, never the source.
- Risks, and how they are contained:
  - No writer exists yet, so no stored event changes.
  - A reader of a 4.5 event is untouched; minor 4.8 only adds definitions.
  - The view serves six members with no value from the target.
- Tests added: `test_cap01_record_event_v48.py` (13 tests: every change the breaker makes is valid; each reason refuses every other change and other counts; refusals; no target data; the tenant is the event's own). Fixtures: 4 valid and 6 invalid `CircuitStateChangedPayload__*`, and `reconstruction.v4/circuit_state_changed_with_payload.json`. One reconstruction sample payload.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none. The tenant reading is above.

## Adversarial QA
- Mutants, each applied alone to the schema and then reverted (`test_cap01_record_event_v48`); all six are caught:

  | # | Mutant | Failures |
  |---|---|---|
  | M1 | drop the COOLDOWN rule | 10 |
  | M2 | add `tenant_id` back | 15 |
  | M3 | add a sixth reason | 1 |
  | M4 | v5 not copied | 2 |
  | M5 | `additionalProperties` true | 12 |
  | M6 | error-rate minimum 0 | 1 |

- Boundary: window counts 0 and 2^53-1; CHANGE_NOT_RECORDED from both CLOSED and HALF_OPEN.
- Not expressible in JSON Schema: `window_failures <= window_calls`. The writer (CAP-01 part 5) guarantees it and its test checks it.

## Pre-work for the next agent
- Exact next step: after both Founders approve this pull request, merge its branch into noema#1548 (no rebase). Part 5's recorder writes the event with `contracts.EventMinor("CIRCUIT_STATE_CHANGED")`, maps each breaker change to its reason, and counts calls and failures as above.
- Open questions (owner): the tenant reading (Architect).
- Files to read first: `contracts/README.md` § minor 4.8; `execution/breaker/breaker.go` (`move`, `finish`).
- Do not touch: thresholds, timeouts, limits (AGENT-16); `NOEMA_READ_TIMEOUT_MS`.

# Session 2026-12-23 · CAP-01 (A1828: minor 4.8 carried into v6, main merged)

## Session summary
- What changed (PR noema#1568): `main` merged (no rebase; record-event.v6 and the versions table v2 had landed), then #1570's branch merged. Conflicts were in `status/EXE-13.md` (both sessions kept), `contracts/INVENTORY.md`, `contracts/record-event-versions.json` (main's v2 description, minors 4.1 to 4.8) and `tools/contracts/drift.py` (main's v6 checks, minors 4.1 to 4.8). Per A1828 (option a) the minors 4.7 (`principal_ref`, EL's #1570) and 4.8 (CIRCUIT_STATE_CHANGED) are copied byte for byte into `record-event.v6` in this PR (`GrantVoidedPayload`, `CircuitState`, `CircuitChangeReason`, `CircuitStateChangedPayload`, references read from common.v3); generated Go and Python regenerated by `make codegen`.
- Test shapes changed, none weakened: `test_ben39_p1d.test_v5_is_not_edited` removes exactly the reviewed list `ADDITIVE_MINORS` (each listed piece must be present exactly once) and compares the rest with the same old hash; `test_pck07_neutral_versions` compares v5's type count with v4's own count; `test_cap01_record_event_v48` also covers v6 and adds a v6 byte-for-byte test. The writer's version of these types stays 4.x (A1768).
- Why: A1828. Red seen locally on the merge head: `test_v5_is_not_edited` (hash differs) and `test_v6_carries_every_v5_definition_unchanged` (GrantVoidedPayload differs). Not observed in CI.
- Risks: #1570 (EL) adds its own entry to the same list when it merges main; the entry for 4.7 here is the one EL will meet, and the first PR to merge wins (A771: I did not touch #1570's branch).
- Mutants (each caught, then restored): a value dropped from `CircuitChangeReason` in v6 (3 failures); an unreviewed change to the text of v5 (hash); an unlisted change to v5 (hash).
- Checks run: `python3 -m unittest discover -s tools/contracts` (881 tests OK), `tools/contracts/validate.py`, `make codegen-check`.
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads once (Tier 1: contracts); EL files the [OPEN] on closing v4 and v5 to new types once v6 is the writer's version (A1828).
- Do not touch: #1570's branch.
