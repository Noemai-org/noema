# PLT-11: review of `record_verification_result` (REC-07, #1793) and its three files

## State
Done in this PR; draft until its head is green.

## Session 2026-12-26 · IO
- **What happened:** #1793 (REC-07) merged to `main` with migration 0199 (`record_verification_result`) and three files that run SQL over it, after PLT-11's guards (#1618) and without being listed in them. Five guard tests fail on `main`'s own tree and on every PR that merges `main` (seen on #1790 at `46305a175`, run 51929237655): the grants test, the SQL inventory test, the pool-opener test and the cross-tenant matrix (twice: its seeding, and the all-tenant reader review).
- **Red:** those CI failures, and the local run on `origin/main`'s tree with the pgsodium shim (not committed).
- **Review:**
  - Grants (migration 0199): `SELECT, INSERT` to `record_verify` and `SELECT` to `trust_rw`, nothing else, `REVOKE ALL FROM PUBLIC`; row security forced. Entry: `{"record_verify": "SI", "trust_rw": "S"}`, exactly the migration's grants.
  - `record_verify` is an all-tenant role on purpose (the verifier checks every tenant: `FOR SELECT ... USING (true)` and `FOR INSERT ... WITH CHECK (true)`); `trust_rw` is bound to its own tenant by `decision_login_tenant()`. So `record_verification_result` is added to `allTenantReaders["record_verify"]`, the same reviewed exception as `record_event` and `record_chain_head`. The matrix still checks that `record_verify` sees both tenants and that `trust_rw` sees only its own.
  - Files, all through a pool handed in by the composition: `record/verify/anchors.go` (INSERT of one result row) and `record/anchorstatus/pg.go` (one SELECT with a tenant predicate) use the verification login (class `verify`; `PGSource` may also be given a tenant's trust login, whose row security binds it to its own tenant); `cmd/record-anchor/pg.go` opens the pool and refuses any login but the restricted verification login (`preflight`: not a superuser, a member of `record_verify`, no write privilege on the Record tables, OD-06). Added to `reviewedPoolOpeners` with that reason.
  - The matrix seeding: `tableColumns` treated an identity column (`id GENERATED ALWAYS AS IDENTITY`) as a plain NOT NULL column without a default, so the seeded INSERT named it and failed (SQLSTATE 428C9). It now treats `attidentity` like `attgenerated` (the database supplies the value). No guard is loosened: every other column is seeded as before.
- **Green:** `go test ./platform/db -run 'TestEveryTenant|TestEveryCoreStatement|TestPoolsAreOpenedOnly|TestEverySecurityDefiner|TestEveryFunctionThatTouches'` ok with the shim.
- **Hand mutant:** removing the `allTenantReaders` entry fails the matrix ("is not a reviewed all-tenant reader"); removing an inventory line or the pool-opener entry fails its test (this is how each was found).
- **Not done:** a separate verifier-write login (EL's P2 on #1793) is an Architect ruling.
