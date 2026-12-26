# TRU-14 · the TRUST_REFUSED Record event

State: in progress. Two changes: the contract (record-event minor 4.11), then the writer, stacked on it. The files `status/TRU-14-*.md` carry this ID for other work (the plan evaluation and the hand-offs), not for this event.

# Session 2026-12-23 · TRU-14 · G2 (the contract, record-event.v4 minor 4.11)

## Session summary
- What changed: the event type `TRUST_REFUSED` and `TrustRefusedPayload` (`decision_id`, `reason_codes`) in `record-event.v4`, byte for byte in v5 and carried into v6; the version table gives the type 4.11; the chain writer admits it; the reconstruction serves its payload to the audit principal; the export gives it the step `DECIDE`; generated Go and Python types; the migration note in `contracts/README.md`. Stacked on noema#1668 (minor 4.10).
- Why: A205 (Q4) approves the event; the plan row asks for the contract with the version bump and the migration note of AGENT-15.
- Risks, and how they are contained: additive, no event of the type exists. A reader that checks a body without payloads against `reconstruction.v3` refuses the type, as it does every type only v4 has. If an earlier minor is dropped, 4.11 is renumbered.
- Tests added (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001, REQ-AUD-003, AGENT-15): `tools/contracts/test_tru14_record_event_v411.py`, `record/chain/trust_refused_test.go`, `record/export/trust_refused_test.go`, `record/reconstruct/payload_refused_test.go`, nine fixtures in v4 and the same in v6.
- Tests changed: the pins that count the types (74 to 75) or list the definitions; two goldens gain the one event. No check was removed.
- Regression cases added: none (no defect).
- Debt entries: none.
- Conflicts raised: the plan row against A680 and REQ-TRU-001; the block is in the writer's pull request.

### Audit
| done_when item | What `main` satisfies | What this adds | What is missing |
|---|---|---|---|
| a refusal appends one `TRUST_REFUSED` with its reason code | nothing: a REJECT writes `DECISION_MADE` only | nothing | the writer's own change |
| and nothing else | a REJECT has no plan, no grant and no dispatch | nothing | the Architect's reading (the conflict) |
| the event type is in the contract with a migration note | no | minor 4.11, the note in `contracts/README.md` | the PERD 32.2 table (a docs change, the Steward) |
| regenerated models | no | Go and Python, by `tools/codegen/generate.py` | nothing |

### Overlap
- No open pull request adds the type or claims 4.11 (checked over all 105 open pull requests on 23 December 2026).
- noema#1668 is the base. noema#1570, noema#1568 and noema#1548 edit the same lists: the version table, the three schemas, `drift.py`, the pins in `tools/contracts/`, `payload_allow.go`, its tests and the two goldens. A merge keeps both sides' entries, counts the types again and regenerates the types and the goldens.

### Adversarial QA (AGENTS §12)
- Red: `'TRUST_REFUSED' not found in` the event types of `record-event.v4`; `the writer refuses a Trust refusal (field "event_type"): record: event_type "TRUST_REFUSED" is not a Record event type (PERD 32.2)`. Seen locally; nothing was pushed.
- Hand mutants, sixteen, each caught: `minItems` or `uniqueItems` dropped; either member optional; the object opened; v5 without the type; v6 without the definition; the table at 4.10; the view bound to another definition; the chain without the type, or with one the schema has not; the export row gone, or at another step; the view's reasons optional; the view without the row; the event projected as a second decision.
- Boundary: no reason, a reason twice, text as a reason, a null, another kind of ID, a member the contract does not name: refused or omitted as the tests say.
- Huge: no limit on the list, as for minor 4.10 (AGENT-16); not run.
- Concurrent, replayed, a crash at each step, wrong tenant, wrong identity: not applicable, nothing here writes, and the payload names no principal and no tenant.
- Try to break: the export refuses a whole case that holds a type with no row, so a writer without this change would have made every refused case unexportable; the row is here, before the writer. The schema cannot check that the decision named is a REJECT: the writer does.

## Pre-work for the next agent
- Exact next step: the writer's branch merges this one and writes 4.11.
- Open questions (owner): whether the payload needs the gate step or another member (Architect).
- Files to read first: `contracts/README.md` (minor 4.11), `tools/contracts/test_tru14_record_event_v411.py`.
- Do not touch: `V5_SHA256`; the 4.9 and 4.10 entries.
