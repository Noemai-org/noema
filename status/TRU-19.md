# TRU-19 · N16 pack set per tenant

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · TRU-19

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/migrations/0054_tenant_pack_set.sql` (Tier 1 migration, number taken here), `services/core/cmd/core` composition, `services/core/orchestrator/portadapters/trustpack`, `services/core/cmd/tenantinit` (the provisioning command is the only writer).
- Tests first (seen failing before the code): DB tests against the real database (CI-only): a `fin` and an `acct` pack load in one tenant; an unverified pack in the set fails the load; the binding is written by the provisioning command only; another tenant is untouched (RLS); the cross-pack case: a recent contact change recorded by `acct` is readable by the `fin` profile.
- Faults: an unverified manifest in the set; a pack whose `pack_ref` collides.
- Record events asserted: `PACK_LOADED` per pack (check it exists in record-event v3; if not, an additive version is a CON-10 matter).
- Requirement IDs: REQ-TRU-016; SoT: INV-14, INV-12, AGENT-16.

## Blocker and input
- `pack.v2` and `record-event.v4` (CON-10 part 2, due Sun 13 Dec) for the exact set shape; until then the card builds against the plan row and REQ-TRU-016.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-TRU-016; the plan row of TRU-19 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

---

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

