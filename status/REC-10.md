# REC-10 · the Record's append guard

# Session 2026-12-25 09:00 WAT · REC-10 (A2159, OD-P-314)

## Session summary
- What changed (branch `fix/REC-10-resolved-target-reference`, cut from `release/G2-core`): `payloadguard.CheckEvent(eventType, payload)` is what the Record appends through (`record/chain`) and what the scan of every test Record uses. In a `CANDIDATES_RESOLVED` event it accepts a reference the target minted, in A193's own shape, at `resolved_target`, `resolved_candidate_id` and the `candidate_id` of each item of `candidates`. `Check`, with no event type, is as strict as before.
- Why: the resolution is written in the decision's transaction. For a payment such as `TX88213` the guard refused the event and the decision was lost with it.
- What was already there: the reader masks `resolved_target` to its last four digits (A331) and serves neither the candidate IDs nor, for this event type, a payload. `record/export` and `record/disclosure` carry no payload member of this event. So no reader changed; two tests now hold it on PostgreSQL.
- Risks, and how they are contained: a bare number passes at the three places, as it does at A193's two (accepted knowingly there, DEBT-30). It is not refused here, because the ruling asks for the same shape.
- Tests added (REQ-AUD-003, REQ-SEC-003, REQ-AMB-002, REQ-AMB-005, INV-22, INV-25): `payloadguard/resolution_path_test.go` (the three places, 5 other event types, 18 refusals), `trust/recorder/resolution_reference_test.go` (Trust's writer), `cmd/core/resolved_reference_test.go` (a message over the mounted HTTP route), `reconstruct/resolution_reference_test.go`, `export/resolution_reference_test.go`. The last four use PostgreSQL 17.
- Regression cases added: no benchmark case. For the pull request body (`tools/ci/check_regression_link.py`): `Regression case: services/core/trust/recorder/resolution_reference_test.go`, which this change adds.
- Hand mutants, 9 of 9 caught: any event type; no shape; each of the three places taken out; one more member let through; the scan without the type; the append without the type; the reader serving the reference whole.
- Faults tried: a space, a trailing space and new line, 65 characters, digits of another script, the members nested, `candidates` that is no list, a member name with a slash, an object key. Each is refused and the refusal never quotes the value.
- Local runs on PostgreSQL 17 with `-race`: `record/...`, `internal/...`, `orchestrator/portadapters/trust/...`, `inputgateway`, `explanation/...`, `trust/recorder` and the whole of `cmd/core` pass. The first run of `trust/recorder` and `internal/testpg` was cut off by a restart of the database server and was repeated.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read (Tier 1, `record/`).
- Open questions (Architect):
  1. The five `EFFECT_SLOT_*` events name the slot as `<family>:<reference>` at `slot_key`. A193 and A2159 do not name that member, so a governed write on a payment with five or more digits is refused at the append (`WORK_ORDER_ISSUED` and the watch events too). It fails closed. It is the same defect at another path and is not changed here.
  2. `record/bundle` (the auditor's offline bundle) holds every payload whole, because its hashes are checked over it. A reference is in it unmasked, as `target_ref` already is. Nothing can be masked there without breaking INV-11.
- Do not touch: `Limit`, and A193's shape.
