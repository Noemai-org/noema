# PLT-11: review of `outcome_receipt_refusal` (main's own tenant guard red)

## State
Done in this PR; draft until its head is green.

## Session 2026-12-25 · IO
- **What happened:** `main` carries migration `0102_outcome_receipt_refusal.sql` and `outcome/store/receipt_refusal.go` (an earlier merge). PLT-11's guards (#1618, merged later) were written before them and list neither, so two guards fail on `main`'s own tree: `TestEveryTenantTableHasOnlyTheReviewedGrants` ("outcome_receipt_refusal holds a tenant_id and has no reviewed grants") and `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` (the file is not reviewed). They also failed on #1748 at `7ccfb6e18` (run 51860407309) where the table is not that PR's.
- **Red:** both tests, run on `origin/main`'s tree with the pgsodium shim (not committed): the two lines above. Also CI's own run on #1748.
- **Review (the work these entries stand for):**
  - Grants: the migration grants `SELECT, INSERT` on the table to `outcome_rw` and nothing else; the triggers of 0001 refuse update, delete and truncate; row security is enabled and forced with the policy `outcome_receipt_refusal_own` (the login's tenant only, as `effect_slot_finding`). The entry is `{"outcome_rw": "SI"}`, exactly the migration's grant. No other role, PUBLIC included, holds a privilege (the guard reads the catalog and passes).
  - Code: `outcome/store/receipt_refusal.go` runs one statement over the table, an `INSERT ... (tenant_id, receipt_id)` with a tenant value and `ON CONFLICT DO NOTHING`, through the store's `Pool`, which the composition root hands in from the tenant's own outcome login (the same pool class as `outcome/store/store.go`, `login`). It names no admin or migration pool. Statements without a tenant predicate: 0.
- **Green:** `reviewedGrants` gains `"outcome_receipt_refusal": {"outcome_rw": "SI"}`; `testdata/tenant_sql_inventory.txt` gains `outcome/store/receipt_refusal.go|outcome_receipt_refusal|0|login`. The two guards and `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt` pass on `platform/db` locally with the shim.
- **Not done:** the other guards' failures on the Release 2 chain (#1790, tables of migrations 0080 to 0102 there) are that chain's own review (separate work).
- **Hand mutant:** granting `U` on the table in the entry's place of the migration (or widening the migration's grant) fails `TestEveryTenantTableHasOnlyTheReviewedGrants`; removing the inventory line fails the inventory test (this is how both were found).
