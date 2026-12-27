package db_test

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1901 items 1 and 2, A1903, A1904): what the dashboard and the analytics read through the console's read-only role: eight
// functions of the login's own tenant that give facts (a row per action, decision, receipt, approval, handoff, exposure and version change) and no document, no word and no clock. The seeded set (internal/testpg/consoleseed)
// is SYNTHETIC and small enough to count by hand: open, unknown, expired, answered-without-an-action, two currencies and another tenant's actions are all in it.

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/internal/testpg/consoleseed"
)

var (
	dAsOf = consoleseed.AsOf
	dFrom = consoleseed.From
	dTo   = consoleseed.To
)

func newDashWorld(t *testing.T) *consoleWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Tenant A'), ('ten_bb', 'Tenant B')`); err != nil {
		t.Fatal(err)
	}
	return &consoleWorld{admin: admin, dsn: dsn, a: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_aa"), b: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_bb"),
		trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa")}
}

func at(day, h, m int) string { return consoleseed.At(day, h, m) }

// dashSeed holds one investigation and what hangs on it. Every column the functions read is set; every other NOT NULL column has a synthetic value.
func (w *consoleWorld) seedDash(t *testing.T) { t.Helper(); consoleseed.Seed(t, w.admin, w.dsn) }

func (w *consoleWorld) dashCall(t *testing.T, p *pgxpool.Pool, sql string, args ...any) [][]any {
	t.Helper()
	rows, err := p.Query(ctx(t), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return out
}

const actionsSQL = `SELECT o_investigation_id, o_state, o_channel, o_capability, o_pack_version, o_mode, o_has_grant, o_receipts, o_all_achieved, o_latest_unknown, o_approval FROM console_analytics_actions_t($1, $2, $3) ORDER BY 1`

func TestTheActionsOfTheWindowAreTheLoginsOwnWithTheirFacts(t *testing.T) { // REQ-UI-003, REQ-AUD-003, INV-12, AGENT-21
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, actionsSQL, dFrom, dTo, dAsOf)
	str := func(v any) string {
		switch x := v.(type) {
		case nil:
			return "-"
		case string:
			return x
		case bool:
			return fmt.Sprint(x)
		}
		return fmt.Sprint(v)
	}
	var have []string
	for _, r := range got {
		have = append(have, fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", str(r[0]), str(r[1]), str(r[2]), str(r[3]), str(r[4]), str(r[5]), str(r[6]), str(r[7]), str(r[8]), str(r[9]), str(r[10])))
	}
	want := []string{
		"inv_c1|COMPLETED|text|tst.item.one|1.0.0|GOVERNED|true|1|true|false|NONE",
		"inv_c2|COMPLETED|proposal|tst.item.two|1.0.0|ASSISTED|true|1|true|false|ACCEPT",
		"inv_c3|REJECTED|text|-|1.0.0|-|false|0|-|-|NONE",
		"inv_c4|ESCALATED|text|tst.item.one|1.0.0|-|false|0|-|-|NONE", // the capability is the single one its plan was made for
		"inv_c5|AWAITING_CONFIRMATION|text|tst.item.two|1.0.0|-|false|0|-|-|WAITING",
		"inv_c6|AWAITING_EXTERNAL_OUTCOME|text|tst.item.one|1.0.0|GOVERNED|true|1|false|true|NONE",
		"inv_c7|COMPLETED|text|-|-|-|false|0|-|-|NONE",
		"inv_c8|EXPIRED|text|tst.item.two|1.0.0|-|false|0|-|-|EXPIRED",
		"inv_c9|COMPLETED|text|tst.item.one|1.0.0|GOVERNED|true|1|true|false|NONE",
	}
	if len(have) != len(want) {
		t.Fatalf("A reads %d actions, want %d:\n%v", len(have), len(want), have)
	}
	for i := range want {
		if have[i] != want[i] {
			t.Errorf("row %d:\n have %s\n want %s", i, have[i], want[i])
		}
	}
	if b := w.dashCall(t, w.b, actionsSQL, dFrom, dTo, dAsOf); len(b) != 1 || b[0][0] != "inv_c10" {
		t.Fatalf("B reads %v: another tenant's action leaked or B's is missing", b)
	}
	// the window is half open: the actions of 25 Dec only (c7 and c9) when the window ends at midnight, and none when it ends at the first instant of c9's request
	if n := len(w.dashCall(t, w.a, actionsSQL, dFrom, time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), dAsOf)); n != 2 {
		t.Errorf("the 25th has %d actions, want 2", n)
	}
	if n := len(w.dashCall(t, w.a, actionsSQL, dFrom, time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC), dAsOf)); n != 0 { // c9 was requested AT `to`: out
		t.Errorf("a window ending at c9's request has %d actions, want 0", n)
	}
	if n := len(w.dashCall(t, w.a, actionsSQL, time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 7, 1, 0, 0, time.UTC), dAsOf)); n != 1 { // and AT `from`: in
		t.Errorf("a window starting at c9's request has %d actions, want 1", n)
	}
}

func TestTheDecisionsReceiptsAndApprovalsOfTheWindow(t *testing.T) { // REQ-UI-003, AGENT-21
	w := newDashWorld(t)
	w.seedDash(t)
	dec := w.dashCall(t, w.a, `SELECT o_decision_id, o_outcome, array_to_string(o_reasons, ','), o_sla_phase, o_correlation_id FROM console_decisions_t($1, $2) ORDER BY 1`, dFrom, dTo)
	if len(dec) != 8 { // c1 to c6, c8 and c9 each made one decision
		t.Fatalf("A reads %d decisions, want 8: %v", len(dec), dec)
	}
	for _, d := range dec {
		if d[0] == "dec_c3" && (d[1] != "REJECT" || d[2] != "tst.reason.not_theirs,STALE_EVIDENCE") {
			t.Errorf("c3: %v", d)
		}
		if d[0] == "dec_c4" && (d[1] != "ESCALATE" || d[3] != "BREACHED" || d[4] != "corr_c4") {
			t.Errorf("c4: %v", d)
		}
	}
	rc := w.dashCall(t, w.a, `SELECT o_receipt_id, o_latest_verdict, o_capability, o_unknown_at IS NOT NULL FROM console_receipts_t($1, $2) ORDER BY 1`, dFrom, dTo)
	if len(rc) != 4 || rc[2][0] != "rcp_3" || rc[2][1] != "UNKNOWN" || rc[2][3] != true || rc[0][1] != "ACHIEVED" {
		t.Fatalf("A reads receipts %v", rc)
	}
	if n := len(w.dashCall(t, w.a, `SELECT 1 FROM console_receipts_t($1, $2)`, at(1, 0, 0), at(2, 0, 0))); n != 1 { // only the receipt whose outcome is unknown now is read outside the window
		t.Errorf("an unknown outcome is read whatever the window: %d rows", n)
	}
	ap := w.dashCall(t, w.a, `SELECT o_request_id, o_state, o_capability FROM console_approvals_t($1, $2, $3) ORDER BY 1`, dFrom, dTo, dAsOf)
	wantAp := map[string]string{"cfr_c2": "ACCEPT", "cfr_c5": "WAITING", "cfr_c8": "EXPIRED"}
	if len(ap) != 3 {
		t.Fatalf("A reads approvals %v", ap)
	}
	for _, r := range ap {
		if wantAp[r[0].(string)] != r[1] {
			t.Errorf("approval %v", r)
		}
	}
	if w.dashCall(t, w.b, `SELECT 1 FROM console_approvals_t($1, $2, $3)`, dFrom, dTo, dAsOf) != nil {
		t.Error("B reads A's approvals")
	}
}

func TestMoneyIsPerCurrencyAndOnlyCurrenciesAreMoney(t *testing.T) { // A1903: money is never added across currencies
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, `SELECT o_unit, sum(o_magnitude)::bigint, count(*) FILTER (WHERE o_achieved_at IS NOT NULL), count(*) FILTER (WHERE NOT o_released) FROM console_exposure_t($1, $2) GROUP BY o_unit ORDER BY 1`, dFrom, dTo)
	if len(got) != 2 || got[0][0] != "EUR" || got[0][1] != int64(700) || got[1][0] != "USD" || got[1][1] != int64(1500) {
		t.Fatalf("A reads exposure %v", got)
	}
	lim := w.dashCall(t, w.a, `SELECT o_unit, o_limit, o_other_units FROM console_exposure_limits_t()`)
	if len(lim) != 1 || lim[0][0] != "USD" || lim[0][1] != int64(100000) || lim[0][2] != int64(1) {
		t.Fatalf("A reads limits %v (the pack's own unit is not money and is counted apart)", lim)
	}
	if b := w.dashCall(t, w.b, `SELECT o_unit, o_limit, o_other_units FROM console_exposure_limits_t()`); len(b) != 1 || b[0][0] != nil || b[0][1] != nil || b[0][2] != int64(0) {
		t.Fatalf("B has no envelope: one row with no unit and no other units, got %v", b)
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_exposure_limits_t()`); sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_exposure_limits_t: %v", err)
	}
	if b := w.dashCall(t, w.b, `SELECT o_magnitude FROM console_exposure_t($1, $2)`, dFrom, dTo); len(b) != 1 || b[0][0] != int64(9999) {
		t.Fatalf("B reads %v", b)
	}
}

func TestTheVersionChangesOfTheWindow(t *testing.T) {
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, `SELECT o_kind, o_capability, o_mode_word FROM console_versions_t($1, $2) ORDER BY o_at`, dFrom, dTo)
	if len(got) != 2 || got[0][0] != "POLICY" || got[1][0] != "MODE" || got[1][1] != "tst.item.one" || got[1][2] != "GOVERNED" { // the pack was bound on the 24th, before the window
		t.Fatalf("A reads %v", got)
	}
	// REQ-SEC-004: the function reads tenant_pack_set and policy_publication for the console login's own tenant only; B has a mode change in the window and no policy publication, and sees none of A's
	if b := w.dashCall(t, w.b, `SELECT o_kind, o_capability FROM console_versions_t($1, $2)`, dFrom, dTo); len(b) != 1 || b[0][0] != "MODE" {
		t.Fatalf("B reads %v: A's policy publication or pack binding is not B's", b)
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_versions_t($1, $2)`, dFrom, dTo); sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_versions_t: %v", err)
	}
}

func TestTheHandoffFactsAreReadThroughTheSameViewAsTheList(t *testing.T) {
	w := newDashWorld(t)
	if n := len(w.dashCall(t, w.a, `SELECT 1 FROM console_handoff_facts_t($1, $2)`, dFrom, dTo)); n != 0 {
		t.Fatalf("an empty tenant has %d handoffs", n)
	}
	w.seedDash(t)
	got := w.dashCall(t, w.a, `SELECT o_mode, o_opened_at IS NOT NULL, o_capability FROM console_handoff_facts_t($1, $2) ORDER BY o_at`, dFrom, dTo)
	if len(got) != 3 || got[0][0] != "ASSISTED" || got[0][1] != true || got[1][0] != "GOVERNED" || got[1][1] != false || got[2][0] != "SHADOW" { // the SHADOW one is a would-have: it is read, and never counted as a handoff by the counting
		t.Fatalf("A reads handoffs %v", got)
	}
	if b := w.dashCall(t, w.b, `SELECT 1 FROM console_handoff_facts_t($1, $2)`, dFrom, dTo); len(b) != 0 {
		t.Fatalf("B reads A's handoffs: %v", b)
	}
}

func TestTheDashboardFunctionsRefuseWhatIsNotAWindowAndWhatIsNotAConsoleLogin(t *testing.T) {
	w := newDashWorld(t)
	for name, sql := range map[string]string{
		"an empty window":  `SELECT * FROM console_decisions_t(now(), now())`,
		"a reversed one":   `SELECT * FROM console_decisions_t(now(), now() - interval '1 day')`,
		"an unbounded one": `SELECT * FROM console_decisions_t(now() - interval '2000 days', now())`,
		"a null one":       `SELECT * FROM console_receipts_t(NULL, now())`,
		"no instant":       `SELECT * FROM console_analytics_actions_t(now() - interval '1 day', now(), NULL)`,
	} {
		if _, err := w.a.Exec(ctx(t), sql); err == nil || sqlState(err) != "22023" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_decisions_t($1, $2)`, dFrom, dTo); err == nil || sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_decisions_t: %v", err)
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_analytics_actions_t($1, $2, $3)`, dFrom, dTo, dAsOf); err == nil || sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_analytics_actions_t: %v", err)
	}
}

func TestNoFunctionOfTheDashboardMovesWhatItReads(t *testing.T) { // INV-03, INV-25: the functions are read-only and not callable by anyone but the console
	w := newDashWorld(t)
	for _, fn := range []string{"console_analytics_actions_t(timestamptz,timestamptz,timestamptz)", "console_decisions_t(timestamptz,timestamptz)", "console_receipts_t(timestamptz,timestamptz)", "console_approvals_t(timestamptz,timestamptz,timestamptz)",
		"console_handoff_facts_t(timestamptz,timestamptz)", "console_exposure_t(timestamptz,timestamptz)", "console_exposure_limits_t()", "console_versions_t(timestamptz,timestamptz)"} {
		var pub, trust, console, vol bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE'), has_function_privilege('trust_rw', $1::regprocedure, 'EXECUTE'), has_function_privilege('console_read', $1::regprocedure, 'EXECUTE'),
			(SELECT p.provolatile = 'v' FROM pg_proc p WHERE p.oid = $1::regprocedure)`, fn).Scan(&pub, &trust, &console, &vol); err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if pub || trust || !console || vol {
			t.Errorf("%s: PUBLIC=%v trust_rw=%v console_read=%v volatile=%v", fn, pub, trust, console, vol)
		}
	}
	for _, helper := range []string{"console_action_attrs()", "console_tenant_required()", "console_window_ok(timestamptz,timestamptz)"} {
		var console bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('console_read', $1::regprocedure, 'EXECUTE')`, helper).Scan(&console); err != nil {
			t.Fatalf("%s: %v", helper, err)
		}
		if console {
			t.Errorf("the console login can call the helper %s", helper)
		}
	}
}
