# Migration review checklist (security)

**27 Dec 2026 (Core Engineer 1, C1).** Working practice for the independent migration read (A685) and for the author. Not authority: the SoT, the PERD and the rulings decide. It adds one rule from F-001; it changes no gate.

## The rule

**A migration that changes a role, a grant, row-security state or a SECURITY DEFINER function carries a reviewed delta to the schema security audit, in the same pull request.** The delta is one entry in [`schema-security-audit-deltas.md`](schema-security-audit-deltas.md), written by the author and checked by the independent reader. A pull request without the entry is not READY.

"Changes" means any of: `CREATE`, `ALTER` or `DROP ROLE`; `GRANT` or `REVOKE` (table, column, function, schema, role membership); `ENABLE`, `DISABLE`, `FORCE` or `NO FORCE ROW LEVEL SECURITY`; `CREATE`, `ALTER` or `DROP POLICY`; `CREATE`, `CREATE OR REPLACE`, `ALTER` or `DROP FUNCTION` for a function that is SECURITY DEFINER, or that becomes or stops being one, including a change of its owner, its `search_path` or its EXECUTE grantees; a trigger that is `ENABLE ALWAYS`, or a change from one kind to the other. A new table with a `tenant_id` counts: it brings a grant and a policy.

## The delta entry

One block per migration, newest last, with: the migration file; the pull request; each role, grant, row-security, policy, definer or trigger change in one line each; the test that fails if the change is reverted, or "none" with the owner and task that will add one; the reader (not the author) and the date. The entry for a migration that changes nothing in this list is not needed.

## The reader's list

1. Run the migration as the real migrating login (a `NOSUPERUSER` member of `noema_migrator`: `exposureNonSuperMigrated` in `platform/db/exposure_nonsuper_test.go`), not as a superuser. A superuser bypasses row security and hides a backfill that updates no row.
2. Every new SECURITY DEFINER function: owner named; `SET search_path` pinned to `pg_catalog, pg_temp` (`TestEverySecurityDefinerFunctionPinsItsSearchPathToCatalogAndTemp` fails otherwise); EXECUTE revoked from PUBLIC and granted to named roles only; the tenant read from the session (`*_login_tenant()`), never from an argument; and a test that names it and asserts who may execute it.
3. Every new table: `tenant_id`, row security enabled and forced, a policy per command, grants listed, and `go test -run TestEveryTenantTable ./platform/db` run locally (AGENTS section 15, 5 Dec 2026).
4. Every `UPDATE`, `INSERT` or `DELETE` in the migration itself (a backfill): it names the rows it must touch, and the test shows it touched them under the real migrating login. A table with forced row security binds its owner.
5. Every new role: created in `deploy/compose/postgres/init.sh` as well as in the test harness, or the difference is written in the delta entry.
6. Every new trigger: origin-only or `ENABLE ALWAYS`, named in the entry.
7. The pull request carries the migration file exactly once: a stale copy of the same number in another branch is a defect (27 Dec 2026, the two copies of `0219_agent_request_nonce.sql`).
8. Local runs that cannot pass here (for example the `pgsodium` tests) are named as not run.

## Where this should also appear

The pull request template (`.github/pull_request_template.md`) has no migration section. A line there, "Migration changes a role, grant, row security or a definer: delta entry added", is proposed and is not made here: `.github/` is a Tier 1 path and needs its own pull request and a Founder's approval.
