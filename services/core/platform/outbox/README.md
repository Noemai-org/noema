# services/core/platform/outbox

Date: 2026-12-06 · Status: built enqueue and one-pass dispatcher with crash tests; no production caller

## What this is for

The transactional outbox: an event is written in the same database transaction as the state change that caused it, so both commit or neither does (no dual writes). A dispatcher later delivers pending events at least once and marks each dispatched only after its handler succeeds. The delivery key is the outbox ID, so a receiver can ignore a repeat.

## Tasks and requirements

- PLT-08 – Transactional outbox table and dispatcher – Done (tasks.csv)
- OUT-03 – Temporal workflows (the scheduler) – Backlog; TST-05 – Crash-point matrix – In progress, blocked=true; DATA-01 – retention – Backlog
- DEBT-04 – cited in tests; not in tasks.csv.
- PERD: REQ-VER-005 (outbox part), PERD 56, EC-E16. SoT: INV-11, INV-12, INV-30.

## What is done

- `event.go`, `Enqueue(ctx, tx, Event)`: joins the caller's `pgx.Tx`, validates ID (`obx_<ULID>`), tenant, topic, JSON object payload; never begins or commits.
- `dispatcher.go`, `Dispatcher.RunOnce`: `FOR UPDATE SKIP LOCKED`, handler call, mark `dispatched_at` from the clock only on success; a failure leaves the event pending. Config has no defaults.
- Migration `0031_outbox_lifecycle.sql` makes the lifecycle one-way (see `../../migrations/`).
- Tests: unit, DB-backed (`enqueue_db_test`, `dispatch_db_test`, `lifecycle_db_test`), `crash_test.go` (Linux, SIGKILL at named points), `static_test.go` (AST check that `Enqueue` never commits).

## What is not done

- Callback delivery of REQ-VER-005 (HMAC, backoff, `CALLBACK_*` events): depends on OUT-05 (Backlog, blocked).
- Retry counter, backoff or dead-letter state: undecided (`status/PLT-08.md`).
- The scheduler that calls `RunOnce` and the Temporal start from an outbox entry (STM-04, OUT-03).
- Moving `execution/ledger` and `outcome/store` from their own `INSERT INTO outbox_event` to `Enqueue` (a separate refactor PR).
- The 30-day retention delete (DATA-01).
- No non-test importer of this package was found.

## Blockers and constraints

Postgres is authoritative; Temporal is not (INV-30). Faults come from real process kills, no mocked failures. Dispatcher runs on the tenant's own `orchestrator_rw` login with row security.

## What it needs

OUT-05, STM-04 and OUT-03; a decision on retry and dead-letter (PLT-08 open question 2).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `execution/ledger`, `outcome/store` | write their own outbox rows today | [execution](../../execution/), [outcome](../../outcome/) |
| `platform/db` | role and trigger behaviour | [db](../db/) |
| `migrations` | `outbox_event` table, 0031 trigger | [migrations](../../migrations/) |
| `internal/testpg` | test database | [testpg](../../internal/testpg/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/outbox/...` (database tests start a throwaway PostgreSQL or use `NOEMA_TEST_DATABASE_URL`).

## Sources and gaps

Read: file list, `dispatcher.go` signatures, old README, import grep. Not run: tests. The old README's claim about `pgsodium` for real producers was not re-checked.
