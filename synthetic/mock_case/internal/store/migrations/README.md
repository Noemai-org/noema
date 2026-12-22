# synthetic/mock_case/internal/store/migrations

Date: 2026-12-06 · Status: five forward-only SQL files (schema of mock-case's own database)

## What this is for

The schema of mock-case's database, as numbered SQL files. They are run by the `mock_case_admin` role, which owns every object; the service itself serves traffic as `mock_case_app`, which can do no DDL. The database itself refuses closing a case, deleting evidence and rewriting the command log.

## Tasks and requirements

- ENV-08 – Build mock-case – Done (tasks.csv)
- ENV-17 – conditional complaint create, migration `0004` – Done
- UND-15 – keyed route, migration `0005` (A1316)
- PERD REQs: REQ-ENV-008

## What is done

- `0001_init.sql` base tables, immutability triggers (`mock_case_forbid`); `0002_intent_epoch_routed.sql` stores intent and epoch, adds status ROUTED; `0003_create_if_absent.sql` unique partial index `cases_subject_epoch_uq`; `0004_conditional_complaint.sql` backstop for the conditional complaint create; `0005_route_idempotency_key.sql` (A1316) the key and request hash of a case's latest route, so a route is keyed like a create.

## What is not done

- Nothing recorded as missing.

## Blockers and constraints

- Forward-only: a merged file is never edited; a change is a new numbered file (header of `0001_init.sql`).

## What it needs

- Nothing.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| internal/store | the code that runs against this schema | [synthetic/mock_case/internal/store](..) |
| deploy/compose/services/mock-case | database role bootstrap (`db-init.sh`) | [deploy/compose/services/mock-case](../../../../../deploy/compose/services/mock-case) |

## How to run its tests

Exercised by `internal/store/store_test.go` and the `internal/api` tests via `make env-mock-case-test`.

## Sources and gaps

- Read: file list and the header of `0001_init.sql`. Data-only folders have no README by rule; this one holds SQL, so it has a short one.
