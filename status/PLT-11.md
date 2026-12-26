# Status · PLT-11 · P3 database-enforced tenant isolation (closes DEBT-06 on evidence)

Updated 2026-12-22. Owner: slice owner under the Integration Owner (IO). Branch `feat/PLT-11-tenant-rls`, cut from `origin/main` (`f60475688`). Tier 1 (migrations, tenant isolation). REQ-SEC-004, REQ-DATA-001; SoT INV-11, INV-12; AGENT-11, AGENT-12.

## Audit (AGENTS §3a): done_when against `main`

`tasks.csv` row PLT-11 (plan v1.54): "P3 · Database-enforced isolation (DEBT-06): FORCE ROW LEVEL SECURITY driven by transaction-local session state, per-power roles, permanent cross-tenant tests (SEC-08). Per-login secrets stay as SEC-15 built them (DEBT-13)." Done when: "Cross-tenant tests run in CI; DEBT-06 closed with evidence".

Method: the audit below was read from the catalog of a database migrated by `db.Migrate` (both shapes: the superuser harness of `migrated(t)` and the non-superuser migration login of `nonSuperMigrated(t)`, A920), not from DEBT-06's text. 39 tables of `public` hold a `tenant_id`.

| done_when item | What `main` already satisfies | What is missing |
|---|---|---|
| FORCE ROW LEVEL SECURITY on every tenant table | 36 of 39 tables: enabled and forced, every policy keyed on `session_user` through the login-to-tenant mapping (`decision_login_tenant()`, `evidence_login_tenant()`, `policy_login_tenant()`, `admin_login_tenant()`, `record_login_tenant()`), each `FOR ALL`, `r`, `a` or `w` policy bound by `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant` (`platform/db/tenant_isolation_test.go:46`). Migrations 0008, 0012, 0015, 0018, 0020, 0021, 0025, 0026, 0028, 0030, 0032, 0049, 0050, 0052, 0053, 0055, 0058, 0064, 0068. | The 3 registry tables (`tenant_login`, `exposure_envelope`, `tenant_pack_set`) have no row security by Architect ruling A920 (migrations 0052, 0054 headers): no power role holds any privilege on them and only SECURITY DEFINER functions touch them. Retained; see CONFLICT 1 and the tests added. |
| "driven by transaction-local session state" | Not used. The existing mechanism is stronger: `session_user`, which no caller can change, looked up in `tenant_login` (DEBT-04, migration 0004). | Nothing to build; see CONFLICT 1. |
| Per-power roles | `trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_append`, `record_read`, `record_verify`, `evidence_verify`, `record_emitter`; privileges pinned by `TestOnlyTheReviewedRolesHoldAPrivilegeOnTheDecisionTables`, `TestTheVerificationLoginsCanOnlyReadAndThePowerLoginsCanOnlyReadTheRegistry`. | No all-tables privilege matrix (only the decision tables and the registries have one). |
| Permanent cross-tenant tests (SEC-08), per table | The catalog guard (above); behavioural refusals for `tenant`, evidence, decision tables, Record functions, receipts, confirmation spend, in the packages that own them (`status/SEC-08.md`). `status/SEC-08.md` says: "Not done: a behavioural cross-tenant matrix for every table in one place". | The matrix: for EACH of the 39 tables, with tenant A's login of every role that reaches it, read, insert, update, delete and truncate against tenant B refused or empty; an unscoped query returns A only; an unmapped login sees nothing; run in both migration shapes. Definer functions that take a tenant argument. |
| Repository-layer test that every query is tenant-scoped | None (DEBT-06: "no repository-layer test"). | An AST inventory of every SQL string in non-test `services/core` code that touches a tenant table: a new file or table fails until reviewed. |
| Latency cost of row security on the hot paths | Not measured. | Benchmark with row security on and, in a scratch database, off. |
| DEBT-06 closure text | DEBT-06 in `docs/poc/execution/debt.md` still says "no row-level security" and "no test exists yet for the other tables"; it is stale against `main`. | Closure text for the Steward (below), only after the tests are green at the final head. |

### Per-table audit (read from the catalog of the superuser-shape database; "policy keys" is what `pg_policy` prints)

| table | RLS | FORCE | policy keyed on | roles named by a policy | privileges held by roles other than the owner (information_schema) |
|---|---|---|---|---|---|
| `admitted_intent` | yes | yes | `decision_login_tenant` | execution_rw,orchestrator_rw,outcome_rw,trust_rw | execution_rw:SELECT; orchestrator_rw:INSERT,SELECT; trust_rw:SELECT |
| `approval_packet` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `confirmation_answer` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `confirmation_expiry` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `confirmation_request` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `confirmation_resolution` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `confirmation_spend` | yes | yes | `decision_login_tenant` | trust_rw | trust_rw:INSERT,SELECT |
| `connector_qualification` | yes | yes | `admin_login_tenant` (insert), `decision_login_tenant` (read) | record_append; execution_rw,trust_rw | execution_rw:SELECT; record_append:INSERT; trust_rw:SELECT |
| `context_snapshot` | yes | yes | `evidence_login_tenant`; `true` read for evidence_verify | trust_rw; evidence_verify | trust_rw:INSERT,SELECT; evidence_verify:SELECT |
| `decision_grant` | yes | yes | `decision_login_tenant` (status and expiry narrowed) | execution_rw,outcome_rw,trust_rw, migrating login | execution_rw,outcome_rw,trust_rw:SELECT; trust_rw:INSERT |
| `decision_plan_inputs` | yes | yes | `decision_login_tenant` | execution_rw,trust_rw | execution_rw:SELECT; trust_rw:INSERT,SELECT |
| `decision_record` | yes | yes | `decision_login_tenant`; `admin_login_tenant` (freeze read) | execution_rw,outcome_rw,trust_rw,record_append, migrating login | trust_rw:INSERT,SELECT; execution_rw,outcome_rw:SELECT |
| `effect_slot` | yes | yes | `decision_login_tenant` | execution_rw, migrating login | execution_rw:SELECT |
| `effect_slot_finding` | yes | yes | `decision_login_tenant` | execution_rw,outcome_rw, migrating login | execution_rw,outcome_rw:SELECT |
| `evidence_item` | yes | yes | `evidence_login_tenant`; `true` read for evidence_verify | evidence_rw,outcome_rw,trust_rw,evidence_verify | evidence_rw:INSERT,SELECT; outcome_rw,trust_rw,evidence_verify:SELECT |
| `evidence_payload` | yes | yes | `evidence_login_tenant` | evidence_rw,outcome_rw,trust_rw | evidence_rw:INSERT,SELECT; outcome_rw,trust_rw:SELECT |
| `execution_receipt` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | execution_rw,outcome_rw,trust_rw:SELECT |
| `exposure_entry` | yes | yes | `decision_login_tenant` | trust_rw, migrating login | trust_rw:SELECT |
| `exposure_envelope` | **no** | **no** | registry (A920) | none | none |
| `exposure_excess` | yes | yes | `decision_login_tenant` | trust_rw, migrating login | trust_rw:SELECT |
| `exposure_late_success` | yes | yes | `decision_login_tenant` | trust_rw, migrating login | trust_rw:SELECT |
| `exposure_release` | yes | yes | `decision_login_tenant` | trust_rw, migrating login | trust_rw:SELECT |
| `grant_spend` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | execution_rw:INSERT,SELECT; outcome_rw,trust_rw:SELECT |
| `idempotency_record` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | execution_rw:INSERT,SELECT; outcome_rw,trust_rw:SELECT |
| `incident` | yes | yes | `decision_login_tenant` | migrating login only | none (definer functions only) |
| `investigation` | yes | yes | `decision_login_tenant` | orchestrator_rw | orchestrator_rw:INSERT,SELECT |
| `kill_switch_scope` | yes | yes | `decision_login_tenant` (read), `admin_login_tenant` (control) | execution_rw; record_append | execution_rw:SELECT; record_append:INSERT,SELECT |
| `memory_observation` | yes | yes | `record_login_tenant('write')` (insert) | noema_migrator | none (definer function only) |
| `outbox_event` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | execution_rw,outcome_rw,trust_rw:INSERT,SELECT; orchestrator_rw:SELECT |
| `outcome_verdict` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | outcome_rw,trust_rw:SELECT |
| `outcome_watch` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | outcome_rw,trust_rw:SELECT |
| `policy_publication` | yes | yes | `policy_login_tenant` | execution_rw,trust_rw, migrating login | trust_rw:INSERT,SELECT; execution_rw:SELECT |
| `post_remedy_watch` | yes | yes | `decision_login_tenant` | migrating login only | none (definer functions only) |
| `record_chain_head` | yes | yes | `decision_login_tenant`; `true` read for record_verify | record_append; record_verify | record_append:INSERT,SELECT,UPDATE; record_verify:SELECT |
| `record_event` | yes | yes | `decision_login_tenant`; `true` read for record_verify | record_append; record_verify | record_append:INSERT,SELECT; record_verify:SELECT |
| `recovery_request` | yes | yes | `decision_login_tenant` | six power groups and noema_migrator | execution_rw:INSERT,SELECT; outcome_rw,trust_rw:SELECT |
| `tenant` | yes | yes | `decision_login_tenant`; `admin_login_tenant`; `true` read and `kill_switch` halt for record_verify | five power groups, record_append, record_verify | five power groups, record_verify:SELECT |
| `tenant_login` | **no** | **no** | registry (A920): owner `record_append`; read by `*_login_tenant()` definers by `session_user` | none | record_append (owner) only |
| `tenant_pack_set` | **no** | **no** | registry (A920) | none | none |

Tables with no `tenant_id` (reviewed in `TestEveryTableWithNoTenantIDHasBeenReviewed`): `emitter_registry`, `schema_migration`, `signing_key`. No views, materialised views, foreign tables, rules or partitions exist in `public` (read from `pg_class`, `pg_rules`, `pg_inherits`), so nothing bypasses a table policy through an owner-run view.

## Overlap check (AGENTS §3b)

`gh api repos/noemai-org/noema/pulls?state=open` read on 2026-12-22 (about 70 open PRs). PRs touching `migrations/`, `platform/db/` or tenant paths: #1541 (0072 kill_switch_scope_epoch), #1177 (0073), #1168 (0074), #1610 (0075 confirmation_answer_approval_jti), each with its own test file in `platform/db/` and the shared `migrations/README.md`. None creates a table (they alter `kill_switch_scope` and `confirmation_answer`, both already forced). I touch none of their paths: new test files only, no migration, no edit of `migrations/README.md`. Branch cut from `origin/main`. Migration numbers 0090 to 0099 are not used: the audit found no table that needs a migration (see "Plan" and CONFLICT 1). Open PRs that will change my lists when they merge: #1541, #1584 and #1588 touch `execution/ledger/spend.go` or `ledger.go` (the SQL inventory counts there), #1610 and the BEN-39 PRs may add grants or tables (`reviewedGrants`); the later PR to merge updates `tenant_matrix_spec_test.go` or `testdata/tenant_sql_inventory.txt` (a test says which line).

## Plan (written before the first edit)

1. The existing mechanism (the login mapping read with `session_user`) is kept. A second mechanism, a transaction-local GUC, is not added (CONFLICT 1).
2. Red first: `platform/db/tenant_matrix_test.go` and `tenant_definer_args_test.go` and `tenant_sql_inventory_test.go` are committed with empty specification and inventory maps, so the completeness checks fail (naming every table, definer and file that has no entry). Green: the specifications.
3. Matrix test (catalog-driven): for every table holding a `tenant_id`, seed one row for tenant A and one for tenant B as the superuser (triggers and constraints off in the throwaway database only); for every role of the roles that log in per tenant, derive its privileges from `has_table_privilege`; with tenant A's login of that role assert: a SELECT sees only A's rows and none of B's, an unscoped count equals A's; an INSERT, UPDATE and DELETE naming B are refused or touch zero rows; TRUNCATE is refused; roles without a privilege are refused with 42501; an unmapped login sees nothing; the verification roles read but never write. Run in both migration shapes.
4. Definer functions with a tenant argument: a catalog list of every SECURITY DEFINER function in `public` with a parameter named for a tenant that a non-owner role can execute; each must be named in a reviewed map with a behavioural refusal (outcome_record_verdict, receipt_insert).
5. AST inventory: every SQL string literal in non-test `services/core` code that names a tenant table, by file, against a reviewed inventory with the pool role it runs as; a new file fails, a stale entry fails.
6. Cost measurements (the repository lint bans the word "benchmark" in code, so they are tests with a clock, not `Benchmark*` functions) (grant spend path and a Record read path) with row security on and, in a scratch database, off.
7. Hand mutants (each must be caught): FORCE dropped on a table; policy `USING (true)`; policy without `WITH CHECK`; a table added with no policy; an unset or unmapped login treated as permissive (`decision_login_tenant()` falling back to a value).

## CONFLICT 1

```
CONFLICT DETECTED
Affected IDs: REQ-SEC-004, REQ-DATA-001, INV-11, INV-12, DEBT-06, DEBT-04, A920
Statements in conflict: "FORCE ROW LEVEL SECURITY driven by transaction-local session state" (plan v1.54, task PLT-11; the task brief of the IO "e.g. SET LOCAL of a namespaced setting") vs "The tenant of a row is the tenant of the login that connected: decision_login_tenant() ... reads tenant_login by session_user, which no caller can change" (migration 0018 header, the mechanism of 36 forced tables since migrations 0008 to 0068, A6) and "exposure_envelope is a registry like tenant_login (A920): no row security" (migration 0052 header; same in 0054).
Evidence: pg_policy of a migrated database (audit above): every policy on the 36 tables calls a `*_login_tenant()` function; no policy reads current_setting. A transaction-local setting is writable by the caller of the connection (SET LOCAL needs no privilege), so a policy keyed on one is weaker than session_user: any code path or injected statement in a power login's session could set it to another tenant. DEBT-04 chose the login mapping for exactly that reason.
Proposed alternatives: (1) keep the login mapping and add no GUC (blast radius: none; the plan's wording is met in effect, not by that mechanism); (2) add a GUC-based second mechanism (blast radius: every table's policy, the connection layer and the DEBT-13 secrets model; and it weakens the boundary as above); (3) add forced policies to the three registry tables (blast radius: A920's reasoning, the provisioning functions and `init.sh` flow; no runtime role holds a privilege on them, so the gain is defence in depth only).
Safer reading applied meanwhile (AGENT-20): (1). No migration is added; the three registry tables stay as A920 decided, and are covered by tests that no runtime role holds any privilege on them and that every definer reading them filters on `session_user`.
Decision required from: Architect (A920 owner) for the registry tables; founders if the plan's wording "transaction-local session state" is meant literally.
```

## What was built (summary)

No migration. Every table that needs row security already had it; the work is the proof, per table, and the locks that keep it true.

- `platform/db/tenant_matrix_test.go` (+ `tenant_matrix_spec_test.go`): the cross-tenant matrix (39 tables x 10 credentials x both migration shapes, two passes).
- `platform/db/tenant_reach_test.go`: grant lock for every tenant table and role, definer functions with a tenant argument, functions over the registries.
- `platform/db/tenant_session_state_test.go`: every session-level way to become another tenant, and a scan that no code sets one.
- `platform/db/tenant_sql_inventory_test.go` + `testdata/tenant_sql_inventory.txt`: the repository-layer test (AST scan of every non-test file under `services/core`), pool openers.
- `platform/db/rls_cost_test.go`: cost measurement. `platform/db/README.md`: mechanism and tests.

## Red first

Commit `3a5a605ea` (tests with empty reviewed lists). Failing set at it, run locally: `TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt` (both shapes), `TestEveryTenantTableHasOnlyTheReviewedGrants`, `TestNoRuntimePowerRoleCanTruncateDeleteReferenceOrTriggerATenantTable`, `TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed`, `TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed`, `TestEveryCoreStatementOverATenantTableIsInAReviewedFile`, `TestPoolsAreOpenedOnlyInTheReviewedFiles`, `TestNoRuntimeCodeAltersTheSessionsTenantBinding`. Not red: `TestEveryTenantTableIgnoresEverySessionSettingALoginCanMake` passed at once (the schema already conforms); its proof is the mutants M7 and M8. The red was seen locally, not in CI (no CI run of the red commit is claimed). Green: `fddbf56c5` and later.

## Hand mutants (each applied to the tree, run with `go test -run TestEveryTenantTable ./platform/db` or the named test, then reverted)

| # | Mutant | Result |
|---|---|---|
| M1 | drop FORCE on `investigation` (0025) | killed: catalog test (forced=false) and the matrix (non-superuser shape: the migration login sees both tenants) |
| M2 | `USING (true)` on `investigation_tenant` | killed: catalog test, matrix (both shapes: A's login reads B's row) |
| M3 | `WITH CHECK (true)` on `investigation_tenant` (a policy whose write check is open; PostgreSQL reuses USING when WITH CHECK is omitted from an ALL policy, and a FOR INSERT policy without one is a syntax error, so open-check is the constructible form) | killed: catalog test, matrix (insert naming B succeeded) |
| M4 | new tenant table with no row security and a grant (0099) | killed: catalog test, matrix (A reads B's row), grant lock |
| M4b | new table with correct row security but unreviewed | killed by the grant lock only (the matrix passes it from the catalog, as designed) |
| M5 | unmapped login treated as permissive: `OR decision_login_tenant() IS NULL` on the 0018 tables | killed: catalog test, matrix |
| M6 | `GRANT TRUNCATE ON grant_spend TO execution_rw` | killed: grant lock, matrix (TRUNCATE succeeded, and refused with 23000 not 42501) |
| M7 | `decision_login_tenant()` falls back to a tenant for an unmapped login | killed: matrix (unmapped sees rows), session-state test |
| M8 | `current_user` instead of `session_user` in `decision_login_tenant()` | killed: matrix, session-state test |
| M9 | new core file with SQL over `decision_grant` | killed: `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` |
| M10 | `SET LOCAL` and `set_config` in non-test code | killed: `TestNoRuntimeCodeAltersTheSessionsTenantBinding` |
| M11 | new definer function with a `p_tenant` argument; one over `tenant_login` | killed: the two review tests |
| M12 | new file calling `pgxpool.New` | killed: `TestPoolsAreOpenedOnlyInTheReviewedFiles` |

## Evidence

- Local results at head: `go test -count=1 -run 'TestEveryTenantTable|TestNoRuntimePowerRole|TestEverySecurityDefiner|TestEveryFunctionThatTouches|TestEveryCoreStatement|TestPoolsAreOpened|TestNoRuntimeCodeAlters|TestTheTenantSQL|TestEveryTableWithNoTenantID|TestTheBound|TestRowSecurityCost' ./platform/db` ok (about 45 s on a loaded machine).
- Wide run, `./platform/db/... ./record/... ./trust/... ./execution/... ./orchestrator/...` with the pgsodium sandbox shim (never committed), on this branch at `3a75ff882` and on `origin/main` (`f60475688`) in a second worktree: 75 packages `ok` on each, and the failing sets are IDENTICAL (24 lines each: 13 tests in 4 packages that fail only because the shim accepts every signature or pgsodium is absent, for example `TestAForgedEventIsRefusedBySignatureCheck`, `TestNoRuntimeRoleCanTouchTheControl`, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, plus `cmd/core`). Commits after `3a75ff882` changed only test files, the inventory data file and the README; the focused run above covers them.
- Not run: the CI run itself (the PR is not pushed when this is written; CI is read after the push and reported in the PR).

## Cost of row security (22 Dec 2026; shared 4-vCPU sandbox that other agents were using, so noisy; no threshold asserted or changed; pgsodium shim, so signature verification is cheaper than in CI)

`NOEMA_RLS_COST_N=1000 go test -v -run TestRowSecurityCostPerStatementIsMeasured ./platform/db`, three runs, medians, row security on vs off in a throwaway database: kill-switch read 192/353/174 us vs 118/195/81 us; policy-guarded insert 387/520/256 us vs 212/318/139 us. About +75 to +160 us per statement that evaluates a policy (the cost is one call of the SECURITY DEFINER `decision_login_tenant()` per statement, which carries `SET search_path`).
Whole grant execution (Controller and store on Postgres: revalidation, spend, dispatch to a fake target, receipt, four Record appends), `n=100`, two runs: 39.9 ms vs 28.9 ms and 23.0 ms vs 15.7 ms (about +7 to +11 ms, +38 to +47 %). That test lives in the Execution store's package, and the neutrality guard refuses a new file there (the package name is a term), so it is NOT committed; the harness text is in this section's method only. The statement-level test is committed. Findings for the Architect: the dominant cost is the per-statement definer call; `(SELECT decision_login_tenant())` would not help point lookups, and any change to the policy shape also changes the catalog guard's regexp. Nothing was changed.

## Adversarial QA checklist (what I ran)

- [x] Hand mutants of the change: table above, all killed.
- [x] Empty, huge, concurrent, replayed: empty = login with no mapping, and the migration login (matrix, "unmapped" and "migrator" actors, both passes); huge = 39 tables x 10 actors x 2 shapes x 2 passes, about 4000 statements; concurrent = not exercised (row security is per statement and holds no shared state; the concurrent spend tests of the Execution store exist and are unchanged); replayed = the same attacks run twice (triggers on, triggers off) in one database, B's rows byte-identical at the end (digest compared per table).
- [x] Wrong tenant, wrong identity: A's login against B in every table and role; another tenant's login by `SET ROLE` and `SET SESSION AUTHORIZATION`; higher roles; an unmapped login becoming a mapped one.
- [x] Try-to-break: set_config under five names, local and not; `row_security = off`; `session_replication_role`; a temporary `tenant_login` with `pg_temp` first; `RESET ALL`, `DISCARD ALL`; TRUNCATE (not restricted by row security) inside a rolled-back transaction; moving A's row to B; taking B's rows by UPDATE; clock skew is not a factor (no time in any policy).
- [x] `git diff --stat origin/main...HEAD` inside the slice (only `status/PLT-11.md`, `services/core/platform/db/` tests, `testdata/` and README). No path under `services/core/adapters/`, `.github/`, `deploy/`, `CODEOWNERS`, or the shared indexes (core-frozen-diff rule from the IO's message: checked by listing changed paths).
- [x] gofmt clean; `go vet ./platform/db`; golint prints `[]`; `neutrality_guard.py` exit 0 (after moving the inventory to testdata and rewording; the first draft failed it).
- [ ] gitleaks and `check_pr_trace.py`: recorded in the PR (run before opening).
- No test was weakened, skipped or deleted. One honest limit: the matrix drops CHECK and FOREIGN KEY constraints and switches triggers off in the throwaway database to place rows; the pass with triggers on proves the guards, the pass with triggers off proves the policy alone.

## Findings worth a person's attention

1. DEBT-06's text is stale: 36 of 39 tenant tables were already forced with bound policies; the register still said "no row-level security" and "no test exists yet".
2. The migration login (non-superuser) can read, rewrite and delete `tenant_login`, `exposure_envelope` and `tenant_pack_set` (the matrix showed it deleting every login mapping) and can TRUNCATE the tables it owns. It is the provisioning role by A920 and holds no runtime duty, but it is the one credential that can undo isolation: keep its secret out of the runtime (cmd/core uses per-tenant logins only; `TestPoolsAreOpenedOnlyInTheReviewedFiles` shows only `cmd/migrate` opens it).
3. TRUNCATE, REFERENCES and TRIGGER are not restricted by row security; no runtime role holds them (`TestNoRuntimePowerRoleCanTruncateDeleteReferenceOrTriggerATenantTable`).
4. Roles are cluster-wide: `nonSuperMigrated` (existing test helper) grants `record_append` to `noema_migrator` and never revokes it, which made catalog checks by inheritance order-dependent; my catalog tests read direct ACLs instead.

## Index rows to add (for the IO)

- `services/core/platform/README.md` (db row): tenant isolation matrix, grant lock, SQL inventory (PLT-11), see `platform/db/README.md`.
- `docs/architecture.md`: module platform/db, REQ-SEC-004, REQ-DATA-001: "database-enforced tenant isolation: row security forced on all 36 non-registry tenant tables, keyed on session_user; proof in platform/db tenant_*_test.go".
- `services/core/README.md`: none beyond the above.

## Text for the Steward: DEBT-06 Status (to replace "Open. Not resolved." only when the PR's CI is green at the final head and SR has validated)

"Closed on evidence, PLT-11 (noema#<this PR>, head <sha>). Row-level security is enabled and forced on every table that holds a tenant_id except the three registry tables (tenant_login, exposure_envelope, tenant_pack_set, ruling A920), with policies keyed on the tenant of the connecting login (session_user through tenant_login; no setting a caller can write is read). Closure tests, all in services/core/platform/db and run by the core CI job: TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant; TestEveryTenantTableRefusesCrossTenantAccessForEveryRoleThatReachesIt (every table, every role, tenant A's login against tenant B, both migration shapes, with and without triggers); TestEveryTenantTableIgnoresEverySessionSettingALoginCanMake; TestEveryTenantTableHasOnlyTheReviewedGrants; TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed; TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed; and the repository-layer tests TestEveryCoreStatementOverATenantTableIsInAReviewedFile, TestPoolsAreOpenedOnlyInTheReviewedFiles, TestNoRuntimeCodeAltersTheSessionsTenantBinding. Residual, accepted by A920: the migration login owns and writes the three registry tables and holds TRUNCATE on the tables it owns; it is not a runtime login. Cost: see status/PLT-11.md." Do not use this text before the final-head CI run is green.

## Pre-work for the next agent

- Exact next step: SR validation; after the PRs named in the overlap check merge, the later one updates the reviewed lists the failing test names.
- Open questions: Architect, forced policies on the three registry tables (CONFLICT 1, alternative 3); Founder, whether "transaction-local session state" in plan v1.54 PLT-11 may be read as "the connecting login's mapping" (alternative 1).
- Files to read first: `platform/db/README.md` (tenant isolation section), `tenant_matrix_test.go`.
- Do not touch: `testdata/tenant_sql_inventory.txt` counts without reading the statement that changed.

# Session 2026-12-24 · PLT-11 (IO, slice 3a of A2003)

## Session summary
- SR conditions of noema#1618 (READY WITH CONDITIONS, 23 Dec):
  - (1) A1981 re-run of the red `3a5a605ea`: run locally at that commit on 24 Dec 2026 (`go test -count=1 -run 'TestEveryTenantTable|TestNoRuntimePowerRole|TestEverySecurityDefiner|TestEveryFunctionThatTouches|TestEveryCoreStatement|TestPoolsAreOpened|TestNoRuntimeCodeAlters' ./platform/db`): 8 tests FAIL (the matrix in both shapes, the grant lock, the truncate/delete lock, both definer reviews, the session-binding scan, the SQL inventory, the pool openers). First failing assertion of the matrix: `evidence_verify on context_snapshot reads tenant B's rows (1) and is not a reviewed all-tenant reader of this table`. Posted as a PR comment.
  - (2) DONE: `platform/db/tenant_role_coverage_test.go`. Red `ccbb5c9c9` (exercised list empty: the check names `trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_verify`, `evidence_verify`, `record_append`, `noema_migrator`), green `6bf90f438`. The catalog (table ACLs, column ACLs, owner default) is read for every non-superuser role holding a privilege on a tenant table; each must be in `matrixExercisedRoles` or reviewed in `notExercisedByTheMatrix` (only `record_append`, the NOLOGIN owner of the Record tables and functions, A920; a reviewed exception that can log in is reported). `runMatrix` asserts that its actors are exactly `matrixExercisedRoles`, in both directions, so the list the catalog check trusts is the list the matrix runs.
  - (3) ACCEPTED and stated: the definer review keys on a parameter name containing "tenant" and the existence check confirms only that a name appears in a file. A definer function that crosses tenants through another argument is not enumerated. Not changed in this PR; a follow-up would list every runtime-executable definer function. (Owner for the follow-up: IO.)
  - (4) Stated by SR and unchanged: the migration login is a provisioning exception (A920); concurrency is not exercised.
- Limit of (2): a role that reaches a tenant table only through membership of an exercised role is covered by that role (the group role is the unit of review); roles with BYPASSRLS or membership of `pg_read_all_data` are not enumerated here because roles are cluster-wide and other tests create such roles on purpose (`emitter_provision_test.go`); they are covered where they matter by those tests.

## Hand mutants of the new check (24 Dec)
| # | Mutant | Killed by |
|---|---|---|
| M13 | `evidence_verify` removed from `matrixExercisedRoles` | `TestEveryRoleHoldingAPrivilegeOnATenantTableIsExercisedByTheMatrix` (`role evidence_verify ... no test exercises it`) and the matrix (`the matrix attacks role evidence_verify, which matrixExercisedRoles does not list`) |
| M14 | the `evidence_verify` actor removed from `runMatrix` | the matrix (`matrixExercisedRoles lists evidence_verify, which no actor of the matrix attacks`) |
| M15 | a throwaway migration `0999_mut.sql` creating role `mut_untested` and `GRANT SELECT ON investigation TO mut_untested` (deleted afterwards) | `TestEveryRoleHoldingAPrivilegeOnATenantTableIsExercisedByTheMatrix` (`role mut_untested (reaches investigation) ... no test exercises it`) |
| M16 | in-suite: a table grant and a column grant to a new role, a login-capable exception | `TestTheRoleCoverageCheckReportsAnUnexercisedRole`, `TestAReviewedNotExercisedRoleThatCanLogInIsReported` |

## Pre-work for the next agent
- Exact next step: SR re-read of the one added test file and the two-line wiring in `tenant_matrix_test.go` (test files only).
- Do not touch: `reviewedGrants` without reading the failing test.

# Session 2026-12-26 00:10 WAT · PLT-11 (HO: two entries that `main` needs)

## Session summary
- What changed: `reviewedGrants` and the SQL inventory name `outcome_receipt_refusal` and `outcome/store/receipt_refusal.go`.
- Why: noema#1618 (these lists) and noema#1636 (migration 0102, that table) were each green alone. On `main` together, `TestEveryTenantTableHasOnlyTheReviewedGrants` and `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` fail, on `main` and on every branch that takes it in.
- What was reviewed: migration 0102 forces row security on the table, bound to the login's tenant, and grants SELECT and INSERT to `outcome_rw` alone. The one statement runs on the Outcome store's own pool, a tenant's login. `TestTheRefusalTableIsInsertOnlyAndTenantBound` shows that another tenant's rows are neither read nor written.
- Risks, and how they are contained: test data only; no code, migration or grant changes.
- Tests added: none; the two locks are the red.
- Regression cases added: none needed, the locks are the regression.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge this first; branches that add a tenant table then add their own entries.
- Open questions (owner): none.
- Files to read first: `services/core/platform/db/tenant_matrix_spec_test.go`.
- Do not touch: the assertions of the locks.
