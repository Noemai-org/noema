# services/core/inputgateway

Date: 2026-12-06 · Status: built and tested; composed per tenant in `cmd/core/wire_gateway.go`

## What this is for

This is the core's front door for a customer's request. One request body plus the authenticated session identity go in. On a valid, new input it appends `INPUT_RECEIVED` to the Record as `core-edge` and only then hands the orchestrator the turn. A repeat of the same `request_id` with the same body returns the original result; the same `request_id` with a different body is refused with 409. The edge mounts it at `POST /v1/conversations`.

## Tasks and requirements

- UND-02 – Input Gateway: canonical input (NFC, 2,000-character limit, unknown fields rejected) – Done (tasks.csv). Note: `status/UND-02.md` describes model-service work, not this gateway (its own note says the plan ID is the authority).
- EDG-03 – The edge response cap on `POST /v1/conversations` – Done; STM-01 – Investigation projection (`Start` is idempotent per input) – Done
- UND-17 – `source.raw_ref` from `INPUT_RECEIVED` – Done
- PERD REQs: REQ-INP-001, REQ-INP-002, REQ-INP-003, REQ-AUD-001, REQ-VOI-004, REQ-SEC-003. SoT: INV-11, INV-12, INV-30. Rulings A161, A168, A184.

## What is done

- `gateway.go`: `Gateway.Accept(ctx, Identity, body)` checks identity, then the closed body (only `request_id`, `channel`, `text`, `locale_hint`, `voice`, `conversation_ref`; no repeated, unknown or null member; `request_id` a lower-case UUID containing at least one of a to f, so a digits-only UUID is refused as an invalid body, A184; `channel` `text` or `voice`; non-empty `text`). It computes a keyed hash of the canonical body, looks for an earlier input, appends once, then starts the turn. Constructor: `New(Config)` only.
- `follow.go` (A1973, REQ-INP-004): a body with `conversation_ref` is a follow-up. The core binds it to the open investigation of the same person and tenant; one that has spent a grant or ended gives a new investigation, named with the old one in `linked_investigation_id`. Anything else is one same "not found", and no turn starts.
- `record.go`: `RecordRecorder` appends three events through `chain.Appender` on the tenant's `core-edge` login: `INPUT_RECEIVED` (`channel`, `request_id`, `locale`, and `input_hash`, an HMAC under a per-tenant key from `Config.HashKey`, never the text), `INPUT_DEDUPLICATED`, and `SECURITY_EVENT REQUEST_ID_REUSED`. Object references are core-minted `req_` plus a ULID, never derived from client input. `RecordIndex` finds an earlier input by reading the tenant's chain as `record_read`.
- `handler.go`: 202 for a new input, 200 for a retry, 400 `INPUT_INVALID`, 401, 409 `REQUEST_ID_REUSED`, 413, 503 `DEPENDENCY_UNAVAILABLE`, in the errors envelope (the file says errors.v3; the old README said v2). Error bodies carry the request's correlation ID from the edge, or `corr_NONE`.
- Voice: any `voice.audio_ref` other than null is refused before anything is read or written (no retention path in the POC; REQ-VOI-004). The hashed and forwarded body omits `audio_ref`.
- Tests: Postgres-backed tests with a `core-edge` login and a `record_read` login, plus pure tests (`parse_test.go`, `objectref_pure_test.go`, `requestid_digits_test.go`, `errors_v3_test.go`, `handler_correlation_test.go`). The old README records 19 hand mutations, each killed (not re-run here).

## What is not done

- `RecordIndex` reads the tenant's whole chain per lookup (no keyed lookup; a migration is needed). The one-input-per-request-id guarantee across concurrent requests is an in-process lock, valid for one core process; a database unique key would close it.
- Idempotency scope is the principal, not the session (the Record carries the actor only).
- The text rules (NFC, trim, 2,000 characters, `is_final`) live in the model service's gateway, not here.
- `Start` must be idempotent per `Turn.Input` because a retry calls it again.

## Blockers and constraints

- INV-12: identity only from the authenticated session. EC-E16: if any append fails the input is refused. `HashKey` is at least 32 bytes, file-mounted, never defaulted; rotating it makes older inputs look new for up to the window.

## What it needs

`HashKey`, the `core-edge` and `record_read` login pools per tenant, the dedup window from configuration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge` | mounts and gates the route | [../edge](../edge/README.md) |
| `cmd/core` | composition | [../cmd/core](../cmd/core/) |
| `record/chain` | event append | [../record/chain](../record/chain/README.md) |
| Orchestrator | receives the turn | [../orchestrator](../orchestrator/) |
| CI | core workflow | [core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./inputgateway/`. Most need PostgreSQL.

## Sources and gaps

Read: old README, `handler.go` and `gateway.go` header lines, cmd/core grep, tasks.csv. The old "For EL" composition instructions are dropped because `cmd/core/wire_gateway.go` now does it. Not recorded: whether a keyed lookup migration is planned.
