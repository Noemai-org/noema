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
- The body follows `contracts/schemas/reconstruction.v3.json`: twelve sections in REQ-AUD-003 order, every event of the correlation in chain order, a timeline, canonical JSON (RFC 8785). Same Record gives the same bytes.
- `project.go` is the one table mapping event type to section, basis and the payload keys that may become facts. A fact outside its contract type makes the build fail (`ErrUnprojectable`, 500), never a partial body.
- REC-16 (A1090): the remedy, the approval packet, the work order and the qualification a write relied on are shown from the Record alone: the five `EFFECT_SLOT_*` events and `WORK_ORDER_ISSUED` are ACTION items (the slot's state is the event's own type; a work order must name tier C), `APPROVAL_PACKET_ISSUED`, `APPROVAL_GRANTED`, `APPROVAL_EXPIRED` and `CONNECTOR_QUALIFIED` are AUTHORITY items. A packet is shown by the hash of what the approver saw, served as written (a digest is not masked); no packet text, instruction or signature is in the Record or served. The payloads are record-event.v4 minor 4.3 and the slot payloads of 4.1. No writer produces the new events yet.
- ACTION items come from `RECEIPT` events; `grant_state` is derived from Record events alone (`VALID`, `MISSING`, `SPENT`, `EXPIRED`, `UNMATCHED`). A dispatch with no receipt is `DISPATCHED`, outcome unknown (INV-07).
- Handler: only the `audit` role and a staff principal are served; a wrong role, an absent correlation and another tenant's correlation return the same 404 `NOT_FOUND_OR_NOT_AUTHORIZED`. Status codes: 401, 404, 400, 409, 500, 503. Each request that reaches the handler writes one `RECORD_ACCESSED` log line (no Record content). Tenant isolation is the database's: `record_read_chain_t()` takes the tenant from the login.
- `SessionAuthorizer` builds the caller from the session principal only. Facts are masked with `payloadguard.Mask` / `MaskText`.
- `cmd/core` mounts the route when `NOEMA_RECORD_READ_DSN_DIR` is set (`recordpools.go`, `compose.go`); a served tenant with no Record login makes `/readyz` fail (A434).
- Tests: US-01 and US-06 golden files in `testdata/` (data only), seven kinds of tampering refused, tenant isolation, handler refusals, P95 budget. The old README records P95 38.5 ms for a 200-event case on PostgreSQL 17.11; that figure is not re-measured here.

## What is not done

- Bit-for-bit decision replay (REQ-EXP-004) (`doc.go`).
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
| Contracts | `reconstruction.v3` | [../../../../contracts](../../../../contracts/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/reconstruct/...`. Needs PostgreSQL. Update the golden files only for an intended change: `go test ./record/reconstruct/ -run US0 -update`. `tools/contracts/test_reconstruction_golden.py` validates them.

## Sources and gaps

Read: old README, `doc.go`, `cmd/core/compose.go`, `cmd/core/recordpools.go`, tasks.csv. The old note "no Record reader is set in main yet" is stale: `buildRecordReader` exists. Not recorded: whether production sets the DSN directory.
