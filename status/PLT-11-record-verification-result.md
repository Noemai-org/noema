# Status · PLT-11 follow-up · main red: the tenant guards do not know record_verification_result (REC-07)

Updated 2026-12-26 (Repo Steward, at the Founder's order to investigate the red merges).

## State
- #1793 (REC-07) added the table `record_verification_result` (migration 0199) and three files that run SQL over tenant tables. The PLT-11 guards had not been told about them, so `tests (0)` and `core` failed on #1793's merge (c559b6a72) and on the merges after it that ran the core tests (#1870, #1803, #1821).
- Three things were wrong, all in test files and a test data file:
  1. The seeding harness (`tableColumns`) skipped stored generated columns only; the table's `id` is `GENERATED ALWAYS AS IDENTITY`, the first in the repo, so it tried to insert `id` ("cannot insert a non-DEFAULT value into column id"). It now treats an identity column as generated too.
  2. `reviewedGrants`: `record_verification_result` is reached by `record_verify` (SELECT, INSERT) and `trust_rw` (SELECT), read from migration 0199. `allTenantReaders` lists the table for `record_verify`.
  3. `tenant_sql_inventory.txt`: `record/anchorstatus/pg.go`, `record/verify/anchors.go` and `cmd/record-anchor/pg.go`, 0 unfiltered statements, pool class read from each file.
- A point for SR: `record_verify` now holds INSERT on a table whose policy is `WITH CHECK (true)`, so it can write a result row for any tenant. That is by design in 0199 ("it verifies every tenant"), and the matrix passes, but `allTenantReaders` says its roles hold no write privilege. This PR lists the table without changing that comment. SR to read.
- Local: `TestEveryTenantTableHasOnlyTheReviewedGrants`, `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` and `TestEveryTenantTableRefusesCrossTenantAccess...` pass. Other tests in `platform/db` fail locally on `pgsodium` (the local Postgres lacks it), unchanged by this PR. CI decides.
