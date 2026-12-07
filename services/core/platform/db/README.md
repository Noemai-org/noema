# services/core/platform/db

Date: 2026-12-06 · Status: built (pool opening, per-power roles, forward-only migration runner) with a large database test suite

## What this is for

Postgres is the only authoritative store. This package opens connection pools, applies the SQL migrations, and, more importantly, hosts the tests that prove the database itself enforces the rules: which power may write which table, tenant isolation, immutability triggers, single-use constraints and signed Record writes. `OpenAsRole` runs `SET ROLE <power>` on every connection so the database, not the Go code, decides what a power may do. The core, the migrate one-shot and tests call it.

## Tasks and requirements

- PLT-06 – Postgres migrations, tenant_id on every row, per-power roles – Done (tasks.csv)
- SEC-08 – Tenant isolation – In progress, blocked=true
- REC-05 – Chain verification – In progress, blocked=true; REC-08 – Authenticated Record writers – Done
- EXE-08 – Database-side receipt verification, trusted-key table – In progress, blocked=true; EXE-06 – tenant kill switch – Backlog
- DEBT-01, DEBT-04 – cited in tests; not in tasks.csv (debt register ids, not checked here)
- PERD: REQ-DATA-001, REQ-DATA-002, REQ-SEC-004, REQ-AUD-005, REQ-AUD-006. SoT: INV-30.

## What is done

- `db.go`: `Open`, `OpenAsRole`, `Migrate` (file-name order, one transaction per file, checksums, one advisory lock; refuses an edited, removed or misnamed file; refuses an enabled extension event trigger).
- About 40 test files (`go test` finds 169 test functions) covering role permissions, row security (`rls_*`), tenant isolation, ownership, function privileges and search path, grant spend and void, kill switch, record paths and hardening, signature malleability, migration order.
- The tables and migrations are described in `../../migrations/README.md`; 45 `.sql` files exist in `migrations/` (numbers run to 0048; three numbers have no file, per the migrations README).

## What is not done

- No query helpers or repositories: each store (`trust/policystore`, `outcome/store`, ...) owns its queries.
- Retention deletes (DATA-01, Backlog) are not here.

## Blockers and constraints

- Forward-only migrations, never edited after merge; `tenant_id` on every row; no `ON DELETE CASCADE`; no Temporal database access (INV-30). May import `platform/{config,telemetry}` per `doc.go`. Migrations are Tier 1 and need an independent role read (AGENTS section 11).
- Before pushing a migration run `go test -run TestEveryTenantTable ./platform/db` (AGENTS section 15, 2026-12-05).

## What it needs

PostgreSQL server binaries or `NOEMA_TEST_DATABASE_URL`; the pgsodium extension for tests that append Record events (stated in `cmd/record-verify`); SEC-08 and EXE-08 to finish.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `migrations` | the SQL this package applies | [migrations](../../migrations/) |
| `cmd/migrate` | one-shot that calls `Migrate` | [cmd/migrate](../../cmd/migrate/) |
| `internal/testpg` | throwaway Postgres for tests | [testpg](../../internal/testpg/) |
| `record`, `trust`, `outcome`, `execution` stores | callers of `OpenAsRole` | [record](../../record/) |
| Compose Postgres init | creates roles and logins | [deploy/compose/postgres](../../../../deploy/compose/postgres/) |
| CI | `core` workflow (sharded `go test -race`) | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/db/...`.

## Sources and gaps

Read: `db.go`, `doc.go`, test file names, task grep, old README, git log. Counts are from grep of `func Test`, not from a run. I did not run the tests.
