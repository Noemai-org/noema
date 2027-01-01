# services/core/accounts/pgstore

Date: 2027-01-01 · Status: built, draft; migration 0240 is a placeholder number (the pull request to merge renumbers it, A34)

What it does: implements the accounts service's store ports (`AccountStore`, `FailureStore`, `SessionStore`, `SpentStore`, `ResetStore`) on PostgreSQL through the `accounts_*` SECURITY DEFINER functions of migration 0240 and nothing else. The login is `accounts_rw` (created in `deploy/compose/postgres/init.sh`); it holds no privilege on any table.

REQs: REQ-ACC-001, REQ-ACC-002, REQ-SEC-004. Decision: OD-P-402 (approved for a draft build, 1 Jan 2027).

Tests: `cd services/core && go test ./accounts/pgstore/` (starts a local PostgreSQL; needs PostgreSQL 16 on the machine). `go test ./platform/db -run 'TestEveryTenantTable|TestEverySecurityDefiner'` runs the tenant guards over the new tables.

Choices to know: an address is unique across every workspace (one account per address); the lookup compares the lower-case SHA-256 of the address, computed inside the function. A recovery decoy is a row with the reserved tenant `_decoy` and no account.
