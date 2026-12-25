# services/core/platform/db

Date: 2026-12-06 · Status: built (pool opening, per-power roles, forward-only migration runner) with a large database test suite

## What this is for

Postgres is the only authoritative store. This package opens connection pools, applies the SQL migrations, and, more importantly, hosts the tests that prove the database itself enforces the rules: which power may write which table, tenant isolation, immutability triggers, single-use constraints and signed Record writes. `OpenAsRole` runs `SET ROLE <power>` on every connection so the database, not the Go code, decides what a power may do. The core, the migrate one-shot and tests call it.

## Tasks and requirements

- PLT-06 – Postgres migrations, tenant_id on every row, per-power roles – Done (tasks.csv)
- SEC-08 – Tenant isolation – In progress, blocked=true; PLT-11 – database-enforced isolation (DEBT-06) – this slice
- REC-05 – Chain verification – In progress, blocked=true; REC-08 – Authenticated Record writers – Done
- EXE-08 – Database-side receipt verification, trusted-key table – In progress, blocked=true; EXE-06 – tenant kill switch – Backlog
- DEBT-01, DEBT-04 – cited in tests; not in tasks.csv (debt register ids, not checked here)
- PERD: REQ-DATA-001, REQ-DATA-002, REQ-SEC-004, REQ-AUD-005, REQ-AUD-006. SoT: INV-30.

## What is done

- `db.go`: `Open`, `OpenAsRole`, `Migrate` (file-name order, one transaction per file, checksums, one advisory lock; refuses an edited, removed or misnamed file; refuses an enabled extension event trigger).
- About 40 test files (`go test` finds 169 test functions) covering role permissions, row security (`rls_*`), tenant isolation, ownership, function privileges and search path, grant spend and void, kill switch, record paths and hardening, signature malleability, migration order.
- The tables and migrations are described in `../../migrations/README.md`; 45 `.sql` files exist in `migrations/` (numbers run to 0048; three numbers have no file, per the migrations README).

## Tenant isolation, as built and as tested (PLT-11, 22 Dec 2026; REQ-SEC-004; closes DEBT-06 on the evidence below)

**Mechanism (one, not two).** Every table that holds a `tenant_id` has row-level security enabled AND forced, with policies keyed on the tenant of the login that connected: `decision_login_tenant()`, `evidence_login_tenant()`, `policy_login_tenant()`, `admin_login_tenant()` or `record_login_tenant()`, each a SECURITY DEFINER function that reads `tenant_login` by `session_user` (DEBT-04, migration 0004). `session_user` is the authenticated login; `SET ROLE` and `SET LOCAL` do not change it, and `SET SESSION AUTHORIZATION` needs a superuser. There is no setting a connected login can write that a policy reads, so the plan's "transaction-local session state" is not used (CONFLICT 1, `status/PLT-11.md`). A login with no mapping gets NULL, every policy compares with NULL, and it sees and writes nothing.

**Who is not bound.** A superuser bypasses row security in PostgreSQL; no runtime login is one. The migration login (`noema_migration_login`, a member of `noema_migrator`) is subject to FORCE on every table that has a policy, and holds no tenant mapping, so it reads and writes no tenant row; what it can do outside row security is what ownership gives it: TRUNCATE, REFERENCES and TRIGGER, and the three registry tables below. It is the provisioning role and the migration runner, never a runtime login (A920). The all-tenant readers are exactly two, both SELECT-only by policy and by grant: `record_verify` (`record_event`, `record_chain_head`, `tenant`) and `evidence_verify` (`context_snapshot`, `evidence_item`).

**The three registry tables** (`tenant_login`, `exposure_envelope`, `tenant_pack_set`) have no row security by ruling A920: no runtime role holds a privilege on them (`reviewedGrants`), and every function that reads or writes one is reviewed and takes the tenant from the login (`reviewedRegistryTouches`).

**What proves it (all in this package, all run in CI).**

| Test | What it proves |
|---|---|
| `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant` (`tenant_isolation_test.go`) | every tenant table: enabled, forced, every policy exactly the bound shape |
| `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt` (`tenant_matrix_test.go`) | for every table and every role, with tenant A's login: reads return no B row (and an unfiltered read returns only A's), an insert naming B is refused (by the policy alone in the second pass, with every trigger off, where the control insert for A must succeed), updates and deletes of B touch nothing, A's row cannot be moved to B, TRUNCATE is refused, a role without a privilege gets 42501, an unmapped login and the migration login see and write nothing. Run on the superuser-migrated database and on the one migrated by the non-superuser migration login (where the definer functions are owned by a role FORCE binds) |
| `TestEveryTenantTableIgnoresEverySessionSettingALoginCanMake` (`tenant_session_state_test.go`) | `set_config` under any name, `SET ROLE` and `SET SESSION AUTHORIZATION` to another tenant's login or a higher role, `row_security = off`, `session_replication_role`, a temporary table that shadows `tenant_login`, `RESET ALL`, `DISCARD ALL`: the login's tenant and view do not move |
| `TestEveryTenantTableHasOnlyTheReviewedGrants`, `TestNoRuntimePowerRoleCanTruncateDeleteReferenceOrTriggerATenantTable` (`tenant_reach_test.go`) | the privileges of every role on every tenant table; PUBLIC holds none |
| `TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed`, `TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed` | the definer functions handed a tenant, and every function over a registry table |
| `TestEveryCoreStatementOverATenantTableIsInAReviewedFile`, `TestPoolsAreOpenedOnlyInTheReviewedFiles`, `TestNoRuntimeCodeAltersTheSessionsTenantBinding` (`tenant_sql_inventory_test.go`) | the repository-layer test: the Go syntax tree of every non-test file under `services/core` is scanned; SQL over a tenant table exists only in reviewed files, a connection is opened only in reviewed files, and no code sets a role, authorization, setting or row_security |

The reviewed lists are in `tenant_matrix_spec_test.go`. A new tenant table needs: row security forced with a bound policy, an entry in `reviewedGrants`, and nothing else; the matrix reads it from the catalog (a column type the seeding does not know fails with a message). Before pushing a migration: `go test -run TestEveryTenantTable ./platform/db`.

**Cost.** `go test -run '^$' -bench BenchmarkStatementRowSecurity ./platform/db` and `go test -run '^$' -bench BenchmarkExecuteGrantRowSecurity ./execution/ledger` measure the policies with row security on and, in a throwaway database, off. Figures from 22 Dec 2026 are in `status/PLT-11.md`; no threshold is asserted or changed.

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
