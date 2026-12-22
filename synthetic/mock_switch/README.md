# synthetic/mock_switch

**Implements:** REQ-ENV-012 (task ENV-24, Vellum Bank payment rail, A861), REQ-ENV-011 (the control FaultPlan v3 will drive), INV-22; the `mock_case` pattern (REQ-ENV-008).
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Mock-Switch-Synthetic: true`, the clock is a SYNTHETIC clock kept in the database (it moves only when the bench control moves it), every transfer is invented. Results from it are "deterministic synthetic verification".

A separate Go module with its own Dockerfile, its own PostgreSQL database and its own read and bench credentials (file-mounted, `MOCK_SWITCH_READ_CREDENTIAL_FILE`, `MOCK_SWITCH_BENCH_CREDENTIAL_FILE`, `MOCK_SWITCH_DSN_FILE`; they must differ). Ports 8102 (runtime), 8103 (bench). It holds no Noema logic, no decision, grant, Record, provider or core-database credential, and is not a Noema deployable (DEC-2026-10-16 E5).

The rail is **read-only to Noema's runtime**: there is no write route and no write credential. A transfer's status is never stored; it is derived from the append-only event log (database triggers refuse update and delete), among the events visible at the clock's time, by event time. It reports the transfer's status as the switch reports it: `PENDING`, then `SETTLED` or `FAILED` (final).

| Listener | Credential | Route | What |
|---|---|---|---|
| runtime | read | `GET /v1/records/{subject_ref}` | `read_state` of `action-connector.v1`: `facts` (`amount_minor`, `currency`, `status`, `final`, `status_effective_at`), `version_token` (count of distinct visible events), `applied_corrections` always empty |
| runtime | read | `GET /v1/events/{ref}` | the visible deliveries in delivery order, each with `delivery_seq`, `event_id`, `effective_at`, `visible_at` |
| bench | bench | `POST /control/v1/events` | add one delivery: `ref`, `event_id`, `kind` (`STATUS`), `status`, `effective_at` (when it happened), `visible_at` (when a read can first see it) |
| bench | bench | `POST /control/v1/clock` | `advance_seconds` (never negative) |
| bench | bench | `GET /truth/v1/state` | the clock and every event, visible or not |

How the faults of REQ-ENV-012 are driven, from outside, through the control: **late settlement** is an event whose `visible_at` is after its `effective_at`; **duplicate events** are the same `event_id` added twice (the status and the version token do not change); **out-of-order events** are events whose delivery order differs from their event-time order (the later event time wins, nothing rolls back); **conflicting status reads** arise between the two services, each holding its own log for the same transfer reference; **finality** is the `final` fact. Nothing in the core switches any of this.

**Not in this slice.** FaultPlan v3 (ENV-21): the control above is the smallest default (AGENT-02) and its shape is open until FaultPlan v3 exists (status file). No Record emitter (`mock-switch`, `mock-destination`): no committed document says how a mock appends to the Record. No Compose profile, network, netcheck rule or CI job (`deploy/` and `.github/` are Tier 1). No adapter read contract beyond the `read_state` shape and no `describe` (the contract's `describe` requires at least one command, and the rail has none).

Tests: `make env-mock-switch-test` (real PostgreSQL, throwaway server via `scripts/test.sh`; race detector), and `make env-rail-conformance` (runs both binaries and validates live responses against the contract schema).

## Bench listener (A959)

It never defaults. Set exactly one of `MOCK_SWITCH_BENCH_LISTEN` or `MOCK_SWITCH_BENCH_ADDR` (an address), or `MOCK_SWITCH_BENCH_BIND_VIA` (a host on `bench_net` only: the listener binds the local address that shares its subnet, on `MOCK_SWITCH_BENCH_PORT`, default 8103). The logic is copied from `synthetic/mock_case/internal/listen`.

The rail has no new fault route (A960): `status_lag` and `contradictory_settlement` are made through `POST /control/v1/events`.

## Loading a case (A927, A1043; bench listener and bench credential only)

`POST /control/v1/load` replaces the transfers with `{id: {status, final, switch_ref, raw_code, raw_code_label, destination_ack, received_at}}`, the shape of `benchmark/fixtures/vellum.py`. A loaded transfer has one event, visible at once, and no `amount_minor` or `currency`. The given `switch_ref`, code and finality are served until a later event wins, which derives its own code and finality. An unknown or missing member refuses the whole load with 400. Load before a case runs, not during it. A restart adds the seed rows back beside the loaded ones.

The event feed needs `tenant_id` like `read_state` does: missing or malformed is 400, and another tenant's is 404 (A1043).
