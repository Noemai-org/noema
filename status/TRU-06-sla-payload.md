# Session 2026-11-25 · TRU-06 (C1: the SLA_EVALUATED payload schema, A681)

## Session summary
- What changed (PR links): noema#984. One additive contract file, `contracts/schemas/sla-evaluated-payload.v1.json`, with fixtures (4 valid, 20 invalid), an INVENTORY row, a migration note in `contracts/README.md`, the regenerated Go and Pydantic models, and `tools/contracts/test_sla_evaluated_payload.py`.
- Why: A681 approves the `SLA_EVALUATED` payload schema as one additive contract file (OD-P-116: the ruling states no members, so they are proposed here from `Evaluation.EventPayload` in noema#977). The event type existed in `record-event` v1 to v3; its payload was pinned by a Go test only.
- Risks, and how they are contained: a member name drifts between the evaluation and the schema. The generated type lets noema#977's test read the member names from the contract instead of repeating them. No existing schema changed, so no reader changed meaning.
- Tests added (REQ-TRU-006, REQ-AUD-001; INV-21, AGENT-15): the Python test file and the 24 fixtures. Each invalid fixture names the failing keyword in `expectations.json`, so a rule that stops firing is caught.
- Regression cases added: the fixtures above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after both Founders approve and this merges, change noema#977's payload test to read `contracts.SlaEvaluatedPayloadV1` (no change to the payload code is needed).
- Open questions (Architect): the member list and the two conditional rules (OD-P-116).
- Files to read first: `contracts/schemas/sla-evaluated-payload.v1.json`, `services/core/trust/clocks/routing.go` (noema#977).
- Do not touch: `record-event.v1` to `v3` and `enums.v1.json`.

# Session 2026-12-24 12:00 WAT · TRU-06 (G2: sla-evaluated-payload.v2 and record-event.v4 minor 4.12, A1862, A1887)

## Audit and overlap
| Item of the order (A1887) | On `main` | Built here |
|---|---|---|
| A payload without the queue, the priority, `priority_raised` and the re-route | No: `sla-evaluated-payload.v1` requires three of the four | `sla-evaluated-payload.v2.json` |
| A compatibility note | No | `contracts/README.md`, with the matrix A1863 asks for |
| The next free record-event minor | 4.7 to 4.11 are held by open pull requests | 4.12 |
| Copied to v5 and v6 (A1828) | No | Both, with tests |
| The producer writes version 2 only | `AppendSLAEvaluated` writes version 1 and has no caller | `AppendSLAEvaluated` and `Evaluation.EventPayload` write version 2 at 4.12, here: `writer_versions_test.go` refuses a table that moves without its writer. noema#1674, stacked on this, is the first caller |

Overlap: `record-event.v4`, `v5`, `v6`, `reconstruction.v4`, `record-event-versions.json`, `payload_allow.go`, the goldens and the pins are also changed by noema#1677, so this is stacked on it.

## Session summary
- What changed (PR links): the contract pull request of this branch (`feat/TRU-06-sla-payload-v2`).
- Why: an event in the Record is permanent. The queue and the priority leave its payload before the first one is written.
- Risks, and how they are contained: a reader of version 1 cannot read version 2 (none exists on `main`); two copies of one shape could part (a test holds them equal); an old payload could put a queue in the view (it is dropped, and a test says so).
- Tests added (REQ-TRU-006, REQ-AUD-001, REQ-AUD-003, INV-16, AGENT-15): `TestNoSLAEvaluatedEventHoldsAQueueOrAPriority` (real PostgreSQL), `tools/contracts/test_tru06_record_event_v412.py`, `record/reconstruct/payload_sla_test.go`, and the fixtures.
- Regression cases added: the fixtures `carries_a_priority`, `carries_an_owner_queue`, `carries_priority_raised` and `carries_reroute`. Debt entries: none. Conflicts raised: none.
- Kept on purpose: `started_at` and `elapsed`. The order lists what to keep as "clock, phase, deadline, remaining time and SYNTHETIC label" and lists what to remove; these two are in neither list, and nothing says to drop them.

## Adversarial QA
- Hand mutants, thirteen, each caught: the v4 definition altered; version 2 left open; version 2 naming a priority; the v6 copy altered; the table at 4.11; the view's inverse rule ignored; the zero rule ignored; the view serving a priority; the table without the zero rule; an unknown phase admitted; the event payload with a priority; the writer at 4.11; a clock not started with an elapsed time.
- Boundary cases: a negative, fractional, text, null, boolean and over-large time; each phase with each time missing; a clock not started with each time present and with a non-zero elapsed time; each required member missing.
- Try to break it: an event of the older form with a queue and a priority is read by the audit view. Its chain still verifies, the clock is served and the routing is dropped and counted. A retry, two writers and a crash belong to the decision's writer (noema#1674).
- Wrong tenant and wrong identity: no route, grant or role changes; the view's own checks are unchanged.

## Pre-work for the next agent
- Exact next step: noema#1674 merges this branch and so every clock of a decision is recorded with version 2.
- Open questions (Architect): none new. A1891 gives `HANDOFF_OPENED` "the next free minor" as well: it is 4.13 if this merges first.
- Files to read first: `contracts/README.md` (minor 4.12), `services/core/record/reconstruct/payload.go`.
- Do not touch: `sla-evaluated-payload.v1.json`.
