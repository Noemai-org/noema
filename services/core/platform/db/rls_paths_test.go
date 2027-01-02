package db_test

// Track 3 (rulings A6 and A13's sibling): every path that can read or write decision_record or decision_grant, found in the catalog and not by
// asking the author, must be on a reviewed list. A new function, view, rule, policy, publication or grant on either table fails this test until a
// person has read it for a row-security bypass (SECURITY DEFINER, owner access, search_path). The list is also the audit handed to the Security
// Reviewer (docs/security/decision-tables-row-security-audit.md): SR should test what is NOT on it, and try to add something to it.

import (
	"sort"
	"strings"
	"testing"
)

// reviewed names every catalog object that mentions one of the two tables, with the reason it cannot bypass tenant scoping.
var reviewedPaths = map[string]string{
	"function decision_grant_requires_allow":       "trigger on decision_grant; SECURITY INVOKER, so it reads public.decision_record as the inserting login and row security applies to it (a foreign tenant's ALLOW is invisible); search_path = pg_catalog, pg_temp so a temporary table cannot stand in for it",
	"function confirmation_spend_requires_allow":   "trigger on confirmation_spend (migration 0028); SECURITY INVOKER, so it reads public.decision_record as the inserting Trust login and row security applies to it (a foreign tenant's ALLOW is invisible); search_path = pg_catalog, pg_temp so a temporary table cannot stand in for it",
	"function decision_plan_inputs_requires_allow": "trigger on decision_plan_inputs (migration 0058, A917); SECURITY INVOKER, so it reads public.decision_record as the inserting Trust login and row security applies to it (a foreign tenant's ALLOW is invisible); it first refuses a row whose tenant is not the login's own; search_path = pg_catalog, pg_temp so a temporary table cannot stand in for it",
	"function decision_grant_guard":                "trigger on decision_grant (migration 0001); compares columns of OLD and NEW only; reads no other table",
	"function decision_record_tenant_guard":        "trigger on decision_record; SECURITY DEFINER with search_path = pg_catalog, pg_temp; reads public.tenant_login and pg_roles, never decision_record",
	"function outcome_record_verdict":              "Outcome (migration 0007); SECURITY DEFINER, reads decision_grant to check a verdict's correlation; its policy sees only the caller's tenant because the policy keys on session_user, and its search_path pins pg_temp last since migration 0012",
	"function grant_spend_budget_guard":            "trigger on grant_spend (migration 0023); SECURITY INVOKER, so it reads public.decision_grant as the spending login and row security applies to it (a foreign tenant's grant is invisible); a superuser skips it; the record count is made by dispatch_budget_count, which counts only the calling login's tenant",
	"function freeze_clearing_decision_t":          "migration 0047 (A802); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append; reads decision_record for the calling admin login's own tenant only (v_tenant is admin_login_tenant(), and the SELECT policy matches the same value), returns three members and no other, and is refused inside for any login that is not a tenant's admin login",
	"function effect_slot_reserve":                 "migration 0049 (EXE-14, Codex P2 on noema#1181); SECURITY DEFINER with search_path = pg_catalog, pg_temp; reads decision_record only for the decision named by an Execution login, only for that login's own tenant (v_tenant is effect_slot_login_tenant(), taken from tenant_login by session_user; the query filters on it and decision_record's own policy keys on session_user too), and only to learn whether it is a recorded ALLOW; it reads decision_grant and grant_spend for the named grant of that tenant only (to check the grant is the decision's, names this slot's key and was spent in this transaction); it returns nothing from them, and writes only effect_slot rows of that tenant (A888)",
	"function effect_slot_release":                 "migration 0049 (EXE-14), replaced by migration 0059 (A985, A945: same reads, a stricter test of the finding); SECURITY DEFINER with search_path = pg_catalog, pg_temp; reads decision_record only for a decision named by an Execution login, and only for that login's own tenant (v_tenant is effect_slot_login_tenant(), taken from tenant_login by session_user; the query filters on it and decision_record's own policy keys on session_user too), and only to learn whether it is a recorded ALLOW and when it was recorded; it reads decision_grant and grant_spend for the named grant of that tenant only (to check the grant is the decision's, names this slot's key and epoch, is not the slot's last grant and was spent in this transaction) and effect_slot_finding for that tenant's finding; it returns nothing from them, and writes only effect_slot rows of that tenant (A888)",
	"function exposure_decision_is_allow":          "migration 0061 (A1010, P2 8); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append; reads decision_record for the calling login's own tenant only (its WHERE and the SELECT policy decision_record_exposure_read both match decision_login_tenant()), returns one boolean and no member of the record; EXECUTE for the migrating role alone, which is the owner of exposure_reserve",
	"function exposure_release_expired_grant":      "migration 0068 (A1130); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by the migrating role and executable by trust_rw only; reads and moves decision_grant for the calling login's own tenant only (v_tenant is decision_login_tenant(), its WHERE names it, and the policies decision_grant_read_definer and decision_grant_expire both key on it); the UPDATE policy's WITH CHECK admits only the status EXPIRED, and the guard trigger of 0014 still refuses any other change; reads decision_record by no path",
	"function console_capability_pending_t":        "migration 0231 (UI-08 slice 2); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append and executable by console_read only; reads the column-listed status and expiry of decision_grant for the calling console login's own tenant only (v_tenant is console_login_tenant(), its WHERE names it and the policy decision_grant_console_read keys on the same value), returns two counts and no member of a grant; reads decision_record by no path",
	"function console_action_attrs":                "migration 0235 (UI-08 CONSOLE-5); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append and executable by no login (only the functions below call it); reads decision_record, decision_grant, grant_mode_binding, confirmation_request, decision_plan_inputs and admitted_intent for the one tenant of the connecting login (it takes no argument: it calls console_tenant_required(), which is console_login_tenant() and a refusal when there is none); the row policies of record_append on those tables name console_login_tenant() too",
	"function console_analytics_actions_t":         "migration 0235 (UI-08 CONSOLE-5); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append and executable by console_read only; reads decision_record and decision_grant (column-listed: ids, outcome, json, created_at) for the console login's own tenant only (v_tenant is console_tenant_required(), the tenant of session_user; the owner's policies key on console_login_tenant()); returns facts of an action, no document",
	"function console_decisions_t":                 "migration 0235 (UI-08 CONSOLE-5); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append and executable by console_read only; reads decision_record for the console login's own tenant only (console_tenant_required()); returns the outcome, the reason codes and the pack version of each decision in a window, never the document",
	"function console_exposure_t":                  "migration 0235 (UI-08 CONSOLE-5); SECURITY DEFINER with search_path = pg_catalog, pg_temp, owned by record_append and executable by console_read only; reads decision_record, decision_grant and the exposure tables for the console login's own tenant only (console_tenant_required()); returns the unit, the magnitude and whether it is released and verified, per reservation, for currency units only",
	"function handoff_verified_bound":              "trigger on handoff_verified (migration 0207, EXE-18); SECURITY INVOKER, so it reads public.decision_record and public.decision_grant as the inserting Outcome login and row security applies to both (a foreign tenant's rows are invisible), and its WHERE names the row's tenant; it returns nothing of them, only refuses; search_path = pg_catalog, pg_temp so a temporary table cannot stand in for either",
	"function reject_mutation":                     "trigger function that always raises; reads no table",
}

func TestEveryPathThatTouchesTheDecisionTablesHasBeenReviewed(t *testing.T) {
	pool := migrated(t)
	found := map[string]bool{}
	// functions whose source names either table, and every trigger function attached to either table
	rows, err := pool.Query(ctx(t), `
		SELECT 'function ' || p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND (p.prosrc ~ 'decision_record|decision_grant')
		UNION
		SELECT 'function ' || p.proname FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
		 WHERE NOT tg.tgisinternal AND tg.tgrelid IN ('decision_record'::regclass, 'decision_grant'::regclass)
		UNION
		SELECT 'view ' || c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm') AND pg_get_viewdef(c.oid) ~ 'decision_record|decision_grant'
		UNION
		SELECT 'rule ' || r.rulename FROM pg_rewrite r JOIN pg_class c ON c.oid = r.ev_class
		 WHERE c.relname IN ('decision_record', 'decision_grant') AND r.rulename <> '_RETURN'
		UNION
		SELECT 'publication ' || p.pubname FROM pg_publication p`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		found[s] = true
	}
	rows.Close()
	var unreviewed []string
	for s := range found {
		if _, ok := reviewedPaths[s]; !ok {
			unreviewed = append(unreviewed, s)
		}
	}
	sort.Strings(unreviewed)
	if len(unreviewed) > 0 {
		t.Fatalf("catalog objects that touch decision_record or decision_grant and have not been reviewed for a row-security bypass: %s", strings.Join(unreviewed, ", "))
	}
	for s := range reviewedPaths {
		if !found[s] {
			t.Errorf("the reviewed list names %q, which the catalog no longer has: remove it or find where it went", s)
		}
	}
}

// A SECURITY DEFINER function that reads either table must pin its search_path with pg_temp LAST. Without it PostgreSQL searches the session's
// temporary schema first for tables, so a login with the TEMPORARY privilege could create pg_temp.decision_grant and have the function read the
// caller's forged rows instead of the real, row-secured table. Functions of the decision tables themselves must also not read them as definers.
func TestEveryDefinerThatReadsTheDecisionTablesPinsItsSearchPathWithTempLast(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `
		SELECT p.proname, coalesce(array_to_string(p.proconfig, ','), ''),
		       p.prosrc ~* '(from|join|update|into)\s+(public\.)?decision_(record|grant)\y'
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND p.prosecdef`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n, readers := 0, 0
	for rows.Next() {
		var name, cfg string
		var reads bool
		if err := rows.Scan(&name, &cfg, &reads); err != nil {
			t.Fatal(err)
		}
		n++
		if !reads {
			continue
		}
		readers++
		if !strings.HasPrefix(cfg, "search_path=") || !strings.HasSuffix(cfg, ", pg_temp") {
			t.Errorf("SECURITY DEFINER function %s reads a decision table and its search_path is %q: pg_temp must be last", name, cfg)
		}
		if strings.HasPrefix(name, "decision_") {
			t.Errorf("%s belongs to the decision tables and must not read them as a definer", name)
		}
	}
	if n == 0 || readers == 0 {
		t.Fatalf("found %d definer functions, %d of them readers of the decision tables: the query is not looking at the schema", n, readers)
	}
}

// The definer functions that do NOT read the decision tables and still leave pg_temp unpinned were not Core Engineer 1's to change under ruling A6 at the time; migration
// 0016 (noema#234, EXE-08) pins every Record and Outcome definer, so the list is now empty. It stays so that a NEW unpinned definer function fails this test at once;
// the list can only shrink, and this is its end.
var definersWithoutTempPinned = map[string]string{}

func TestTheListOfDefinersWithoutPgTempPinnedOnlyShrinks(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `
		SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND p.prosecdef AND NOT (coalesce(array_to_string(p.proconfig, ','), '') ~ 'search_path=.*, pg_temp$')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		if _, ok := definersWithoutTempPinned[name]; !ok {
			t.Errorf("SECURITY DEFINER function %s does not pin pg_temp last and is not on the known list", name)
		}
	}
	for name := range definersWithoutTempPinned {
		if !seen[name] {
			t.Errorf("%s now pins pg_temp last: remove it from the known list", name)
		}
	}
}

// Who can reach the tables at all: the privileges, the owner and the forced policies, read from the catalog.
func TestOnlyTheReviewedRolesHoldAPrivilegeOnTheDecisionTables(t *testing.T) {
	pool := migrated(t)
	want := map[string]string{ // table.role -> privileges (the sorted letters)
		"decision_record.trust_rw": "ar", "decision_record.execution_rw": "r", "decision_record.outcome_rw": "r",
		"decision_grant.trust_rw": "ar", "decision_grant.execution_rw": "r", "decision_grant.outcome_rw": "r",
	}
	got := map[string]string{}
	rows, err := pool.Query(ctx(t), `
		SELECT c.relname || '.' || r.rolname,
		       (CASE WHEN has_table_privilege(r.oid, c.oid, 'INSERT') THEN 'a' ELSE '' END) ||
		       (CASE WHEN has_table_privilege(r.oid, c.oid, 'SELECT') THEN 'r' ELSE '' END) ||
		       (CASE WHEN has_table_privilege(r.oid, c.oid, 'UPDATE') THEN 'w' ELSE '' END) ||
		       (CASE WHEN has_table_privilege(r.oid, c.oid, 'DELETE') THEN 'd' ELSE '' END) ||
		       (CASE WHEN has_table_privilege(r.oid, c.oid, 'TRUNCATE') THEN 't' ELSE '' END)
		  FROM pg_class c, pg_roles r
		 WHERE c.relname IN ('decision_record', 'decision_grant') AND c.relnamespace = 'public'::regnamespace
		   AND NOT r.rolsuper AND r.rolname !~ '^(pg_|postgres$)' AND r.rolname !~ '__'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			t.Fatal(err)
		}
		if v != "" {
			got[k] = v
		}
	}
	rows.Close()
	for k, v := range got {
		if w, ok := want[k]; !ok {
			t.Errorf("%s holds privileges %q but is not on the reviewed list", k, v)
		} else if w != v && !(k == "decision_grant.execution_rw" && v == "rw") {
			t.Errorf("%s holds %q, reviewed %q", k, v, w)
		}
	}
	for k := range want {
		if _, ok := got[k]; !ok {
			t.Errorf("%s no longer holds any privilege: the reviewed list is out of date", k)
		}
	}
}
