# Session 2026-12-05 09:45 WAT · TRU-19

## Session summary
- What changed (PR noema#1188): `trust/packset` (`Resolve`, `Set`), migration `0054_tenant_pack_set.sql` (`tenant_pack_set`, `bind_tenant_pack`), README paragraphs, tests. Red `51aa4229` is the two test files alone and failed (no non-test Go file; relation and function missing); the green adds the package and the migration and two assertions the mutants asked for (the returned signals are copies; `bound_by` is the calling login).
- Why: REQ-TRU-016; two packs must run in one tenant, each verified, keyed by pack_ref, with no cross-pack leakage.
- Risks, and how they are contained: additive migration, no role created, no existing table touched; the number 0054 is a claim (A34). Packs that are not bound are never loaded; an unverified pack fails the whole load; no default set. The database holds shape and hash only; verification stays in the loader.
- Tests added (REQ-TRU-016, REQ-SEC-004, REQ-AUD-001, INV-14, INV-16): 8 packset tests and 4 database tests; 15 of 15 hand mutants of `packset.go` killed (the first run left two: a redundant duplicate-ref check, removed, and an uncovered copy of the signals, now tested); 12 of 15 hand mutants of the SQL killed (the first run left `bound_by`, now asserted), the three survivors are redundant layers (the primary key beside the vertical key; the INSERT grant beside the missing INSERT policy; the `bound_by <> ''` check beside the function that always writes `session_user`).
- Regression cases added: the unverified, ambiguous, malformed and leakage tables.
- Debt entries: none. Conflicts raised: none (the noema copy of AGENTS.md carries stale dates, see noema#1179; the docs original wins).

## Pre-work for the next agent
- Exact next step (EL, composition): read the bindings as the tenant's Trust login, load each pack with `platform/packload`, build `packset.Verified`, call `Resolve`, append `PACK_LOADED` for each of `Loaded()`, and add the cross-pack evidence case with a second pack.
- Open questions (Founders): the shared risk-signal vocabulary; how a binding is retired (insert-only today).
- Files to read first: `trust/packset/README.md`, `migrations/0054_tenant_pack_set.sql`, `cmd/core/compose.go` (one verified pack today).
- Do not touch: `platform/packload` (the loader is unchanged).

# Session 2026-12-05 13:20 WAT · TRU-19 (CI fix)

## Session summary
- What changed (PR noema#1188): the green head `49ee38e5` failed `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`: 0054's insert policy `tenant_pack_set_provision` (`WITH CHECK (true)`) is not bound to a login's tenant. Reproduced locally first, then removed the policy (a provisioning write names any tenant and cannot be bound; the migrating role is a superuser, as the migrations README states, and is not subject to row security; a migrating role that is not one is refused, which fails closed). The guard test is untouched.
- Why: the failing guard is the red; my earlier local run named only my own tests and missed it.
- Tests added: none (the existing guard is the regression case). Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Lesson proposed for AGENTS section 15: before pushing a migration, run `go test -run TestEveryTenantTable ./platform/db` as well as the new tests.

