# services/core/record/reconstruct

Date: 2026-12-06 · Status: built and tested; the route is mounted by `cmd/core` when a Record reader is configured

## What this is for

Given one correlation (one customer request and everything that happened to it), this package rebuilds the story from the Record alone and serves it at `GET /v1/reconstructions/{correlation_id}`. An auditor reads it to see what was decided, on what evidence, who acted and what happened. It never calls a model and never serves a fact that is not in a Record payload.

## Tasks and requirements

- REC-03 – Reconstruction endpoint v1 – Done (tasks.csv)
- REC-04 – payload schemas the projection reads – Done
- EDG-01 – Core edge (session check, role gate) – In progress, blocked=true
- STM-01 – Investigation projection (Record access log, `status/STM-01-wire-audit.md`) – Done
- PERD REQs: REQ-AUD-003 (primary), REQ-API-002, REQ-API-004, REQ-SEC-003, REQ-SEC-004, REQ-EXP-004, REQ-TRU-010, REQ-UI-001. SoT: INV-10, INV-11, INV-12, US-01, US-06.
- DEBT-04 (the database binds the tenant) and DEBT-03 are debt entries.

## What is done

- `Build(ctx, db, tenant, correlation)` reads the tenant's whole chain in one read-only REPEATABLE READ transaction as `record_read`, verifies it with `chain.VerifyRows`, and builds the body from those same rows. A chain that does not verify gives `ErrIntegrity` and the handler answers 409 `RECORD_INTEGRITY_FAILURE` with no events.
- The body follows `contracts/schemas/reconstruction.v5.json` (BEN-39 P11, A1681; `schema_version` major 5; its events are record-event.v3, v4 or v6, the majors the chain writes): twelve sections in REQ-AUD-003 order, every event of the correlation in chain order, a timeline, canonical JSON (RFC 8785). Same Record gives the same bytes.
- `project.go` is the one table mapping event type to section, basis and the payload keys that may become facts. A fact outside its contract type makes the build fail (`ErrUnprojectable`, 500), never a partial body.
- REC-14 (A1752): a `POLICY_EVALUATED` event is one POLICY item for each policy version the decision applied: `policy_id`, `policy_version`, `rule_ids` (the rules of that version) and `reason_codes` when stated. An older event without `rule_ids` shows none. An empty list, or an item that is not a rule ID of the contract, makes the build fail (`rule_ids.go`). A `POLICY_NO_RULE_MATCHED` event (A2303) is one POLICY item too, with `policy_id` and `policy_version`: the version was evaluated and no rule of it matched. No payload, disclosure or export gains the member.
- PCK-06 (A1958): after a policy item, one POLICY item for each applied rule whose policy document carries control references: `control_refs_of` (the rule ID), `control_refs` and `control_refs_label`, always "reference, not a claim". Shown only when a document the core holds has the same policy ID, version and hash as a `POLICY_PUBLISHED` event of the tenant's own verified chain, written before the decision (`control_refs.go`). Otherwise nothing is shown: an absent item means "none, or not held". A run of five or more digits in a reference is masked like any other. No export carries them.
- REC-16 (A1090): the remedy, the approval packet, the work order and the qualification a write relied on are shown from the Record alone: the five `EFFECT_SLOT_*` events and `WORK_ORDER_ISSUED` are ACTION items (the slot's state is the event's own type; a work order must name tier C), `APPROVAL_PACKET_ISSUED`, `APPROVAL_GRANTED`, `APPROVAL_EXPIRED` and `CONNECTOR_QUALIFIED` are AUTHORITY items. A packet is shown by the hash of what the approver saw (see the next line for its form); no packet text, instruction or signature is in the Record or served. The payloads are record-event.v4 minor 4.3 and the slot payloads of 4.1. No writer produces the new events yet.
- A question (`CLARIFICATION_REQUESTED`) serves `offered_refs`: the resource behind each option that was shown (A2318, SoT 38.3). Trust stores them masked, and they are masked again here. An explanation's `disclosed_refs` are stored whole and served with their last four digits only.
- A digest fact (`approval_packet_hash`, `qualification_hash`, `evidence_set_hash`) is checked as a digest and then masked like any other string: the contract refuses a fact with five digits in a row (A278), and nearly every digest holds one. The whole digest is in the Record and in the exported bundle.
- ACTION items come from `RECEIPT` events; `grant_state` is derived from Record events alone (`VALID`, `MISSING`, `SPENT`, `EXPIRED`, `UNMATCHED`). A dispatch with no receipt is `DISPATCHED`, outcome unknown (INV-07).
- Handler: only the `audit` role and a staff principal are served; a wrong role, an absent correlation and another tenant's correlation return the same 404 `NOT_FOUND_OR_NOT_AUTHORIZED`. Status codes: 401, 404, 400, 409, 500, 503. Each request that reaches the handler writes one `RECORD_ACCESSED` log line (no Record content). Tenant isolation is the database's: `record_read_chain_t()` takes the tenant from the login.
- `SessionAuthorizer` builds the caller from the session principal only. Facts are masked with `payloadguard.Mask` / `MaskText`.
- `cmd/core` mounts the route when `NOEMA_RECORD_READ_DSN_DIR` is set (`recordpools.go`, `compose.go`); a served tenant with no Record login makes `/readyz` fail (A434).
- REC-19 (A1110, A1114): the audit principal (principal kind `auditor`, role `audit`) is served, in a `payloads` member (`contracts/schemas/reconstruction.v4.json`), the contract-defined payload of each event that has one in `record-event.v4.json` (20 event types). `payload.go` builds it member by member from the allow-list `payload_allow.go`, which restates each definition of the contract and is checked against the schema in both directions (`payload_allow_test.go`); the stored JSON is never returned. A stored member the contract does not list is not served; a listed member whose value is not of the contract's shape (or holds a digit run over four that is not a typed value) is dropped, never masked; a payload whose required member is lost is left out whole. Both are counted in a `RECONSTRUCTION_PAYLOAD_DROPPED` log line without a value. The body has no `payloads` member for any other reader or when no event has a payload. The payload hash is checked with the chain before anything is served.
- Minor 4.14 (A1956, A1957, TRU-15): the payloads of PLAN_CREATED, CONFIRMATION_RECEIVED (its signed approval included) and EXPLANATION_RENDERED (`payload_allow_414.go`), which makes 30 event types. `payload_text.go` holds the rules for the texts and for the public signature; a text or a signature outside its rule is dropped, never masked.
- Minor 4.15 (A2156, A2157): TRUST_REFUSED has two more forms and EXPLANATION_RENDERED one (`payload_allow_415.go`). The form is chosen by a member the others do not have (`reference_hash`, `refused_count`, `decision_id`). An explanation with no claim adds no item to the EXPLANATION section.
- REC-19, the access write (`sink.go`): a served read writes its `RECORD_ACCESSED` line through an `AccessSink` first, and when the write fails nothing is served (503 `DEPENDENCY_UNAVAILABLE`, retryable). `Handler.Access` takes a sink; without one `Handler.Log` is wrapped in `LogSink`, which returns the error of the logger's handler and an error when the logger dropped the line (its level is above Info). With neither, there are no payloads and no line. A refusal writes its line and ignores a failure of the write: it serves nothing either way.
- Tests: US-01 and US-06 golden files in `testdata/` (data only), seven kinds of tampering refused, tenant isolation, handler refusals, P95 budget. The old README records P95 38.5 ms for a 200-event case on PostgreSQL 17.11; that figure is not re-measured here.

## What is not done

- Bit-for-bit decision replay (REQ-EXP-004) (`doc.go`).
- A Mode 2 correlation's REQUEST is its `PROPOSAL_RECEIVED`, by identifiers only; `agent_id`, `kid` and `delegation_ref` are in `idShapes` with their common.v3 patterns and are served as written exactly as every other ID is (A1681). Its body is validated against reconstruction.v5 by `tools/contracts/test_ben39_p11.py` (`testdata/mode2_body.v5.json`: `go test ./record/reconstruct/ -run Mode2Body -update`).
- The UI's evidence panel parses `reconstruction.v5` (A1681). The UI parsers of `reconstruction.v3` are closed and do not read `payloads`; the benchmark runner's reconstruction reader does not either (other owners). v4-only event types cannot be in a served chain until the chain writer writes record-event 4.x; they are tested in memory.
- A verified-head checkpoint for long chains (the whole chain is read per request; REC-05 would help).
- A reconstruction is "consistent, not authenticated" (ruling A40): signatures are checked by `record/verify`, not here.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- INV-12: tenant from the session only. INV-11: never serve from a chain that fails verification. A model call is forbidden here.
- A 409 on this route can mean a pool wired to the wrong tenant, not tampering.
- A `sub` longer than 64 characters is answered 404 (fail closed; limits not changed, AGENT-16).

## What it needs

The per-tenant `record_read` login files; the `audit` role in the session; an access logger.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | verified rows | [../chain](../chain/README.md) |
| `record/payloadguard` | masking of served facts | [../payloadguard](../payloadguard/README.md) |
| `cmd/core` | mounts the route | [../../cmd/core](../../cmd/core/) |
| `edge/session` | session and role gate in front | [../../edge/session](../../edge/session/README.md) |
| Contracts | `reconstruction.v5` (served), `reconstruction.v3`, `reconstruction.v4` (payloads), `record-event.v4`, `record-event.v6` | [../../../../contracts](../../../../contracts/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/reconstruct/...`. Needs PostgreSQL. The payloads: `payload_allow_test.go` (the allow-list equals the contract), `payload_build_test.go` (in-memory chains, every event type, `testdata/payloads_served.json`: `go test ./record/reconstruct/ -run Payloads -update`, validated by `tools/contracts/test_rec19_reconstruction_v4.py`), `payload_handler_test.go` (real PostgreSQL: audit principal only, tenant scope, failing sink, access line). Update the golden files only for an intended change: `go test ./record/reconstruct/ -run US0 -update`. `tools/contracts/test_reconstruction_golden.py` validates them.

## Sources and gaps

Read: old README, `doc.go`, `cmd/core/compose.go`, `cmd/core/recordpools.go`, tasks.csv. The old note "no Record reader is set in main yet" is stale: `buildRecordReader` exists. Not recorded: whether production sets the DSN directory.

## Version served (EXP-01, 1 Jan 2027)
The body says `schema_version` `6.0` and is valid under `contracts/schemas/reconstruction.v6.json`. The `timeline` holds one entry for each event except POLICY_EVALUATED (its payload holds core reason codes; v5 and v6 refuse such an entry). Tests: `version6_test.go`.
