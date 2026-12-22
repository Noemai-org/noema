# services/core/cmd/migrate

Date: 2026-12-06 · Status: built one-shot command with tests

## What this is for

Brings a database to the migrated state once and exits. It builds a connection in process from a host, port, database, login and password file, opens one pool, and calls `platform/db.Migrate` on the `.sql` files of a directory. Migrations apply in file-name order, each in its own transaction, under one advisory lock, forward-only: an edited or missing applied file is refused. There is no shell, entrypoint script or image of its own; it is built into the core image.

## Tasks and requirements

- EXE-08 – database-side verification of receipts, trusted-key table (A484, A518, A521, A527, A528) – In progress, blocked=true (tasks.csv)
- PLT-09 – Static-analysis gates – In progress, blocked=true
- PERD: REQ-DATA-001, REQ-SEC-001. SoT: INV-12, INV-29, INV-30, AGENT-13.

## What is done

`main.go` with flags `--host`, `--port`, `--database`, `--user`, `--password-file`, `--sslmode` (`disable`, `prefer` default, `require`), `--migrations-dir`. The password comes only from a checked file (mode exactly 0400, owned by the user, at most 1 KiB, read through `trust/grants/keyfiles.ReadFile`); no `--password` or DSN flag; all `PG*` variables are removed from its environment. Output is one JSON line with PERD 44.2 fields and a fixed sentence on stderr for non-zero exit. Exit 0 migrated or up to date; 1 `migration_failed`; 2 could not run. 5-minute deadline. Tests: `migrate_test.go`, `passwordfile_test.go`, `diagnostic_write_test.go`.

## What is not done

It creates no role or database (the login must already be the migrating role; `deploy/compose/postgres/init.sh`). `verify-full` TLS is not offered (needs a root certificate argument).

## Blockers and constraints

Migrations are forward-only and Tier 1 for review (AGENTS section 11). Nothing secret in a log or error (AGENT-13). Not a protected CODEOWNERS path.

## What it needs

PostgreSQL with the migrating role; Compose wiring (IL, A484).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/db` | `Migrate` | [db](../../platform/db/) |
| `migrations` | the SQL files | [migrations](../../migrations/) |
| `trust/grants/keyfiles` | checked password-file reader | [keyfiles](../../trust/grants/) |
| Compose | one-shot service and Postgres init | [deploy/compose](../../../../deploy/compose/) |
| CI | `core` workflow (needs the test PostgreSQL) | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./cmd/migrate` (needs the PostgreSQL of `internal/testpg`).

## Sources and gaps

Read: old README (kept in condensed form), file list, Dockerfile. Not run: tests.
