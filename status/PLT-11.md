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

`gh api repos/noemai-org/noema/pulls?state=open` read on 2026-12-22 (about 70 open PRs). PRs touching `migrations/`, `platform/db/` or tenant paths: #1541 (0072 kill_switch_scope_epoch), #1177 (0073), #1168 (0074), #1610 (0075 confirmation_answer_approval_jti), each with its own test file in `platform/db/` and the shared `migrations/README.md`. None creates a table (they alter `kill_switch_scope` and `confirmation_answer`, both already forced). I touch none of their paths: new test files only, no migration, no edit of `migrations/README.md`. Branch cut from `origin/main`. Migration numbers 0090 to 0099 are not used (see "Plan").

## Plan (written before the first edit)

1. The existing mechanism (the login mapping read with `session_user`) is kept. A second mechanism, a transaction-local GUC, is not added (CONFLICT 1).
2. Red first: `platform/db/tenant_matrix_test.go` and `tenant_definer_args_test.go` and `tenant_sql_inventory_test.go` are committed with empty specification and inventory maps, so the completeness checks fail (naming every table, definer and file that has no entry). Green: the specifications.
3. Matrix test (catalog-driven): for every table holding a `tenant_id`, seed one row for tenant A and one for tenant B as the superuser (triggers and constraints off in the throwaway database only); for every role of the roles that log in per tenant, derive its privileges from `has_table_privilege`; with tenant A's login of that role assert: a SELECT sees only A's rows and none of B's, an unscoped count equals A's; an INSERT, UPDATE and DELETE naming B are refused or touch zero rows; TRUNCATE is refused; roles without a privilege are refused with 42501; an unmapped login sees nothing; the verification roles read but never write. Run in both migration shapes.
4. Definer functions with a tenant argument: a catalog list of every SECURITY DEFINER function in `public` with a parameter named for a tenant that a non-owner role can execute; each must be named in a reviewed map with a behavioural refusal (outcome_record_verdict, receipt_insert).
5. AST inventory: every SQL string literal in non-test `services/core` code that names a tenant table, by file, against a reviewed inventory with the pool role it runs as; a new file fails, a stale entry fails.
6. Benchmarks `BenchmarkRowSecurity*` (grant spend path and a Record read path) with row security on and, in a scratch database, off.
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
