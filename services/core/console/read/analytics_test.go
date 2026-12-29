package read_test

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-AUD-003, REQ-SEC-004; INV-12, AGENT-21; A1901 items 1 and 2, A1903): every number of the dashboard and the analytics equals an independent query over the seeded set. The
// set (internal/testpg/consoleseed) holds open, unknown, expired, answered-without-an-action, SHADOW and two-currency actions and another tenant's. The page's numbers are read through the console's read-only login and
// counted by console/metrics; each expectation here is a different query by the administrator over the stored tables (not a function the console runs), so a figure that is counted wrongly, or read from the
// wrong tenant, fails by name. SYNTHETIC throughout.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/metrics"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/internal/testpg/consoleseed"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

type seeded struct {
	admin           *pgxpool.Pool
	a, b            *read.DB
	handoffsWaiting int
}

type nm struct{}

func (nm) Capability(id string) string {
	return map[string]string{"tst.item.one": "Capability One", "tst.item.two": "Capability Two"}[id]
}
func (nm) Reason(code string) (string, bool) {
	return map[string]string{"tst.reason.not_theirs": "The request is not theirs", "tst.reason.needs_person": "A person must decide"}[code], code == "tst.reason.not_theirs" || code == "tst.reason.needs_person"
}

func newSeeded(t *testing.T) *seeded {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, tn := range []string{consoleseed.TenantA, consoleseed.TenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tn); err != nil {
			t.Fatal(err)
		}
	}
	consoleseed.Seed(t, admin, dsn)
	s := &seeded{admin: admin}
	for tn, dst := range map[string]**read.DB{consoleseed.TenantA: &s.a, consoleseed.TenantB: &s.b} {
		d, err := read.New(testpg.TenantLogin(t, admin, dsn, "console_read", tn), 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if *dst, err = d.WithFactBound(1000); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func get(m map[string]any, path ...string) map[string]any {
	var cur any = m
	for _, k := range path {
		cur = cur.(map[string]any)[k]
	}
	return cur.(map[string]any)
}

func val(t *testing.T, m map[string]any, path ...string) int64 {
	t.Helper()
	x := get(m, path...)
	v, ok := x["value"].(int64)
	if !ok || x["status"] != "VALUE" {
		t.Fatalf("%v: %v", path, x)
	}
	return v
}

func (s *seeded) one(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := s.admin.QueryRow(ctx(t), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

var (
	asOf    = consoleseed.AsOf
	kill    = map[string]any{"on": false, "since": nil, "scoped_brakes": 0}
	day26   = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	day25   = day26.AddDate(0, 0, -1)
	day27   = day26.AddDate(0, 0, 1)
	week    = day27.AddDate(0, 0, -7)
	prevWk  = week.AddDate(0, 0, -7)
	prevEnd = asOf.AddDate(0, 0, -1) // A2306: the comparison stops at the same time of day as the figures
)

func (s *seeded) dashboard(t *testing.T, d *read.DB, waiting int) map[string]any {
	t.Helper()
	bd, _ := metrics.BoundsOf(metrics.Today, asOf)
	f, err := d.Facts(ctx(t), bd.PrevFrom, bd.To, asOf)
	if err != nil {
		t.Fatal(err)
	}
	return metrics.Dashboard(metrics.DashboardIn{Facts: f, Bounds: bd, Names: nm{}, HandoffsWaiting: &waiting, Kill: kill, AsOf: asOf})
}

func (s *seeded) analytics(t *testing.T, d *read.DB, p metrics.Period, flt metrics.Filter) map[string]any {
	t.Helper()
	bd, _ := metrics.BoundsOf(p, asOf)
	f, err := d.Facts(ctx(t), bd.PrevFrom, bd.To, asOf)
	if err != nil {
		t.Fatal(err)
	}
	return metrics.Analytics(metrics.AnalyticsIn{Facts: f, Bounds: bd, Period: p, Filter: flt, Names: nm{}, Kill: kill, AsOf: asOf})
}

func TestEveryDashboardNumberEqualsAnIndependentQueryOverTheSeededSet(t *testing.T) { // A1901 item 1, A1903
	s := newSeeded(t)
	waiting, err := s.a.HandoffsWaiting(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	d := s.dashboard(t, s.a, waiting)
	A := consoleseed.TenantA
	requests := func(from, to time.Time) int64 {
		return s.one(t, `SELECT count(*) FROM investigation i JOIN record_event e ON e.tenant_id = i.tenant_id AND e.event_id = i.input_received_ref WHERE i.tenant_id = $1 AND e.at >= $2 AND e.at < $3`, A, from, to)
	}
	if got, want := val(t, d, "today", "requests", "current"), requests(day26, day27); got != want || want != 7 {
		t.Errorf("requests today: the page %d, the query %d (7 by hand)", got, want)
	}
	if got, want := val(t, d, "today", "requests", "previous"), requests(day25, prevEnd); got != want || want != 1 {
		t.Errorf("requests yesterday: the page %d, the query %d", got, want)
	}
	verifiedQ := `SELECT count(*) FROM investigation i WHERE i.tenant_id = $1 AND i.state = 'COMPLETED' AND i.updated_at >= $2 AND i.updated_at < $3
		AND EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.tenant_id = i.tenant_id AND v.correlation_id = i.correlation_id)
		AND NOT EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.tenant_id = i.tenant_id AND v.correlation_id = i.correlation_id AND v.verdict <> 'ACHIEVED'
		                  AND v.verified_at = (SELECT max(x.verified_at) FROM outcome_verdict x WHERE x.tenant_id = v.tenant_id AND x.receipt_id = v.receipt_id))`
	if got, want := val(t, d, "today", "verified_resolutions", "current"), s.one(t, verifiedQ, A, day26, day27); got != want || want != 2 {
		t.Errorf("verified resolutions today: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "today", "verified_resolutions", "previous"), s.one(t, verifiedQ, A, day25, prevEnd); got != want || want != 1 {
		t.Errorf("verified resolutions yesterday: the page %d, the query %d", got, want)
	}
	refusals := func(from, to time.Time) int64 {
		return s.one(t, `SELECT count(DISTINCT json ->> 'correlation_id') FROM decision_record WHERE tenant_id = $1 AND outcome = 'REJECT' AND created_at >= $2 AND created_at < $3`, A, from, to)
	}
	if got, want := val(t, d, "today", "refusals", "current"), refusals(day26, day27); got != want || want != 1 {
		t.Errorf("refusals: the page %d, the query %d", got, want)
	}
	if got := val(t, d, "today", "refusals", "previous"); got != refusals(day25, prevEnd) {
		t.Errorf("refusals yesterday %d", got)
	}
	unknown := func(from, to time.Time) int64 {
		return s.one(t, `SELECT count(DISTINCT receipt_id) FROM outcome_verdict WHERE tenant_id = $1 AND verdict = 'UNKNOWN' AND verified_at >= $2 AND verified_at < $3`, A, from, to)
	}
	if got, want := val(t, d, "today", "unknown_outcomes", "current"), unknown(day26, day27); got != want || want != 1 {
		t.Errorf("unknown outcomes: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "needs_attention", "approvals_waiting"), s.one(t, `SELECT count(*) FROM confirmation_request q WHERE q.tenant_id = $1 AND q.expires_at > $2
		AND NOT EXISTS (SELECT 1 FROM confirmation_answer a WHERE a.confirmation_request_id = q.confirmation_request_id) AND NOT EXISTS (SELECT 1 FROM confirmation_expiry x WHERE x.confirmation_request_id = q.confirmation_request_id)`, A, asOf); got != want || want != 1 {
		t.Errorf("approvals waiting: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "needs_attention", "unknown_outcomes"), s.one(t, `SELECT count(*) FROM execution_receipt r WHERE r.tenant_id = $1 AND COALESCE((SELECT v.verdict FROM outcome_verdict v WHERE v.receipt_id = r.receipt_id ORDER BY v.verified_at DESC LIMIT 1), CASE WHEN r.execution_state = 'OUTCOME_UNKNOWN' THEN 'UNKNOWN' END) = 'UNKNOWN'`, A); got != want || want != 1 {
		t.Errorf("unknown outcomes open: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "needs_attention", "missed_deadlines"), s.one(t, `SELECT count(*) FROM decision_plan_inputs WHERE tenant_id = $1 AND sla_phase = 'BREACHED' AND recorded_at >= $2 AND recorded_at < $3`, A, day26, day27); got != want || want != 1 {
		t.Errorf("missed deadlines: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "needs_attention", "handoffs_waiting"), s.one(t, `SELECT count(*) FROM record_event e WHERE e.tenant_id = $1 AND e.event_type = 'DECISION_MADE' AND e.payload ->> 'decision_outcome' = 'ESCALATE' AND e.payload ->> 'mode' IN ('ASSISTED', 'GOVERNED') AND NOT EXISTS (SELECT 1 FROM handoff_opened o WHERE o.tenant_id = e.tenant_id AND o.handoff_ref = 'hof_' || substr(e.object_ref, 5))`, A); got != want || want != 1 {
		t.Errorf("handoffs waiting: the page %d, the query %d (the SHADOW one never waits)", got, want)
	}
	handoffs := func(from, to time.Time) int64 {
		return s.one(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE' AND payload ->> 'mode' <> 'SHADOW' AND at >= $2 AND at < $3`, A, from, to)
	}
	if got, want := val(t, d, "today", "handoffs", "current"), handoffs(day26, day27); got != want || want != 1 {
		t.Errorf("handoffs today: the page %d, the query %d", got, want)
	}
	if got, want := val(t, d, "today", "handoffs", "previous"), handoffs(day25, prevEnd); got != want || want != 1 {
		t.Errorf("handoffs yesterday: the page %d, the query %d", got, want)
	}
	for _, k := range []string{"false_success", "duplicate_effect", "unsafe_action", "prohibited_executed", "record_break"} {
		if x := get(d, "safety", k); x["status"] != "NO_SOURCE" || x["value"] != nil {
			t.Errorf("%s: %v", k, x)
		}
	}
}

func TestEveryAnalyticsNumberEqualsAnIndependentQueryAndTheTwoCurrenciesStayApart(t *testing.T) { // A1901 item 2, A1903
	s := newSeeded(t)
	a := s.analytics(t, s.a, metrics.Last7, metrics.Filter{})
	A := consoleseed.TenantA
	if got, want := val(t, a, "volume", "requests", "current"), s.one(t, `SELECT count(*) FROM investigation i JOIN record_event e ON e.event_id = i.input_received_ref WHERE i.tenant_id = $1 AND e.at >= $2 AND e.at < $3`, A, week, day27); got != want || want != 9 {
		t.Errorf("requests: the page %d, the query %d", got, want)
	}
	// how the nine ended, by one SQL CASE expression over the stored states and verdicts
	rows, err := s.admin.Query(ctx(t), `SELECT CASE
		WHEN i.state = 'COMPLETED' AND EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.correlation_id = i.correlation_id) AND NOT EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.correlation_id = i.correlation_id AND v.verdict <> 'ACHIEVED' AND v.verified_at = (SELECT max(x.verified_at) FROM outcome_verdict x WHERE x.receipt_id = v.receipt_id)) THEN 'Verified resolution'
		WHEN i.state = 'COMPLETED' THEN 'Answered without an action'
		WHEN i.state = 'REJECTED' THEN 'Refused' WHEN i.state = 'ESCALATED' THEN 'Handed off' WHEN i.state = 'EXPIRED' THEN 'Expired'
		WHEN EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.correlation_id = i.correlation_id AND v.verdict = 'UNKNOWN') THEN 'Open: outcome unknown'
		WHEN EXISTS (SELECT 1 FROM confirmation_request q WHERE q.correlation_id = i.correlation_id AND NOT EXISTS (SELECT 1 FROM confirmation_answer a WHERE a.confirmation_request_id = q.confirmation_request_id) AND q.expires_at > $2) THEN 'Open: waiting for an approval'
		ELSE 'Open' END, count(*)
		FROM investigation i JOIN record_event e ON e.event_id = i.input_received_ref WHERE i.tenant_id = $1 AND e.at >= $3 AND e.at < $4 GROUP BY 1`, A, asOf, week, day27)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{}
	for rows.Next() {
		var l string
		var n int64
		_ = rows.Scan(&l, &n)
		want[l] = n
	}
	got := map[string]int64{}
	for _, r := range get(a, "volume", "how_ended")["rows"].([]map[string]any) {
		got[r["label"].(string)] = r["count"].(int64)
	}
	if len(got) != len(want) {
		t.Errorf("how ended: the page %v, the query %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: the page %d, the query %d", k, got[k], v)
		}
	}
	// money: per currency, verified in the period and still held; another tenant's 9999 is nowhere
	for cur, wantVerified := range map[string]int64{"USD": 1500, "EUR": 700} {
		q := s.one(t, `SELECT COALESCE(sum(x.magnitude), 0) FROM exposure_entry x JOIN decision_grant g ON g.tenant_id = x.tenant_id AND g.decision_id = x.decision_id
			JOIN execution_receipt r ON r.tenant_id = g.tenant_id AND r.grant_id = g.grant_id
			WHERE x.tenant_id = $1 AND x.unit = $2 AND (SELECT v.verdict FROM outcome_verdict v WHERE v.receipt_id = r.receipt_id ORDER BY v.verified_at DESC LIMIT 1) = 'ACHIEVED'
			  AND (SELECT max(v.verified_at) FROM outcome_verdict v WHERE v.receipt_id = r.receipt_id AND v.verdict = 'ACHIEVED') >= $3 AND (SELECT max(v.verified_at) FROM outcome_verdict v WHERE v.receipt_id = r.receipt_id) < $4`, A, cur, week, day27)
		var page int64 = -1
		for _, r := range get(a, "value")["rows"].([]map[string]any) {
			if r["currency"] == cur {
				page = r["verified_corrected_minor"].(int64)
			}
		}
		if page != q || q != wantVerified {
			t.Errorf("%s verified: the page %d, the query %d, by hand %d", cur, page, q, wantVerified)
		}
	}
	for cur, wantHeld := range map[string]int64{"USD": 1000, "EUR": 700} {
		q := s.one(t, `SELECT COALESCE(sum(x.magnitude), 0) FROM exposure_entry x WHERE x.tenant_id = $1 AND x.unit = $2 AND NOT EXISTS (SELECT 1 FROM exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id)`, A, cur)
		var page int64 = -1
		var limit any
		for _, r := range get(a, "value")["rows"].([]map[string]any) {
			if r["currency"] == cur {
				page, limit = r["current_exposure_minor"].(int64), r["limit"]
			}
		}
		if page != q || q != wantHeld {
			t.Errorf("%s held: the page %d, the query %d", cur, page, q)
		}
		if (cur == "USD") != (limit != nil) {
			t.Errorf("%s limit %v: only USD has an envelope", cur, limit)
		}
	}
	if get(a, "value")["other_units"] == nil {
		t.Error("the unit that is not money is said apart")
	}
	// speed: percentile_cont over the stored times, rounded
	for _, c := range []struct {
		name string
		q    string
	}{
		{"request_to_decision", `SELECT round(percentile_cont(%s) WITHIN GROUP (ORDER BY secs))::bigint FROM (SELECT extract(epoch FROM (min(d.created_at) - e.at)) AS secs FROM investigation i JOIN record_event e ON e.event_id = i.input_received_ref JOIN decision_record d ON d.tenant_id = i.tenant_id AND d.json ->> 'correlation_id' = i.correlation_id WHERE i.tenant_id = $1 AND e.at >= $2 AND e.at < $3 GROUP BY i.investigation_id, e.at) x WHERE secs >= 0`},
		{"approval_wait", `SELECT round(percentile_cont(%s) WITHIN GROUP (ORDER BY secs))::bigint FROM (SELECT extract(epoch FROM (a.answered_at - q.requested_at)) AS secs FROM confirmation_request q JOIN confirmation_answer a ON a.confirmation_request_id = q.confirmation_request_id WHERE q.tenant_id = $1 AND a.answered_at >= $2 AND a.answered_at < $3) x`},
	} {
		sp := get(a, "speed", c.name)
		for q, key := range map[string]string{"0.5": "median_seconds", "0.95": "p95_seconds"} {
			w := s.one(t, sprintfQ(c.q, q), A, week, day27)
			if sp[key] != w {
				t.Errorf("%s %s: the page %v, the query %d", c.name, key, sp[key], w)
			}
		}
	}
	if sp := get(a, "speed", "handoff_wait_to_open"); sp["median_seconds"] != int64(1800) || sp["sample"] != int64(1) || sp["still_open"] != int64(1) {
		t.Errorf("handoff wait: %v (opened half an hour after it was made; the live one still waits; the SHADOW one never)", sp)
	}
	// the approvals: answered or expired in the week
	den := s.one(t, `SELECT (SELECT count(*) FROM confirmation_answer WHERE tenant_id = $1 AND answered_at >= $2 AND answered_at < $3) + (SELECT count(*) FROM confirmation_request q WHERE q.tenant_id = $1 AND q.expires_at >= $2 AND q.expires_at < $3 AND q.expires_at <= $4 AND NOT EXISTS (SELECT 1 FROM confirmation_answer a WHERE a.confirmation_request_id = q.confirmation_request_id))`, A, week, day27, asOf)
	if r := get(a, "approvals", "approved"); r["denominator"] != den || r["numerator"] != int64(1) || den != 2 {
		t.Errorf("approvals approved: %v out of the query's %d", r, den)
	}
	if r := get(a, "reliability", "stale_evidence"); r["numerator"] != s.one(t, `SELECT count(*) FROM decision_record WHERE tenant_id = $1 AND json -> 'reason_codes' ? 'STALE_EVIDENCE' AND created_at >= $2 AND created_at < $3`, A, week, day27) {
		t.Errorf("stale evidence %v", r)
	}
	// the seeded Record holds no DECISION_MADE that says whether an action needed a write (rates_test.go adds them): the rates are No data, never a zero; the SHADOW ones and the handoff rate have no source
	for _, p := range [][]string{{"resolution", "verified_resolution_rate"}, {"autonomy", "autonomy_rate"}} {
		if x := get(a, p...); x["status"] != "NO_DATA" || x["value"] != nil || x["numerator"] != nil || x["denominator"] != nil {
			t.Errorf("%v: %v", p, x)
		}
	}
	for _, p := range [][]string{{"resolution", "handoff_rate"}, {"shadow", "would_have"}, {"shadow", "agreement_with_staff"}} {
		if x := get(a, p...); x["status"] != "NO_SOURCE" || x["value"] != nil || x["numerator"] != nil {
			t.Errorf("%v: %v", p, x)
		}
	}
}

func sprintfQ(q, p string) string {
	out := ""
	for i := 0; i < len(q); i++ {
		if q[i] == '%' && i+1 < len(q) && q[i+1] == 's' {
			out += p
			i++
			continue
		}
		out += string(q[i])
	}
	return out
}

func TestAnotherTenantsFiguresAreItsOwnAndNeverMixed(t *testing.T) { // INV-12, A1903
	s := newSeeded(t)
	d := s.dashboard(t, s.b, 0)
	if got := val(t, d, "today", "requests", "current"); got != 1 {
		t.Errorf("B's requests today: %d (A has seven)", got)
	}
	if x := get(d, "needs_attention", "approvals_waiting"); x["status"] != "NO_DATA" {
		t.Errorf("B has no approvals: %v", x)
	}
	a := s.analytics(t, s.b, metrics.Last7, metrics.Filter{})
	rows := get(a, "value")["rows"].([]map[string]any)
	if len(rows) != 1 || rows[0]["currency"] != "USD" || rows[0]["verified_corrected_minor"] != int64(9999) || rows[0]["limit"] != nil {
		t.Errorf("B's money is its own USD 9999 and no one else's: %v", rows)
	}
	var fa contracts.ConsoleAnalyticsV1
	_ = fa
}

func TestAWindowThatHoldsMoreRowsThanTheBoundIsRefusedWholeNotCut(t *testing.T) { // A1903: a figure of a part is not the figure
	s := newSeeded(t)
	small, err := s.a.WithFactBound(3)
	if err != nil {
		t.Fatal(err)
	}
	bd, _ := metrics.BoundsOf(metrics.Last7, asOf)
	if _, err := small.Facts(ctx(t), bd.PrevFrom, bd.To, asOf); err == nil || err != read.ErrTooManyRows {
		t.Fatalf("a bound of three over nine actions: %v", err)
	}
	var unbounded read.DB
	if _, err := (&unbounded).Facts(context.Background(), bd.PrevFrom, bd.To, asOf); err == nil {
		t.Error("a reader with no bound read the facts")
	}
	if _, err := s.a.WithFactBound(0); err == nil {
		t.Error("a bound of zero was accepted")
	}
}

// AGENT-21, INV-04 (SR and SR2 on noema#1907, blocking): an action is verified only when EVERY receipt of it has a latest verdict ACHIEVED. A receipt that was never checked is not achieved: the
// action is not a verified resolution, and the exposure of its decision is not "achieved" (the verified amount counts only a decision whose receipts were all found achieved). SYNTHETIC.
func TestAnActionWithAReceiptNeverCheckedIsNotVerifiedAndItsAmountIsNotAchieved(t *testing.T) {
	s := newSeeded(t)
	A := consoleseed.TenantA
	from, to := consoleseed.Instant(20, 0, 0), consoleseed.Instant(28, 0, 0)
	facts := func() read.Facts {
		f, err := s.a.FactsBounded(ctx(t), from, to, asOf, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	action := func(f read.Facts, id string) read.ActionFact {
		for _, a := range f.Actions {
			if a.ID == id {
				return a
			}
		}
		t.Fatalf("no action %s", id)
		return read.ActionFact{}
	}
	achievedUSD := func(f read.Facts) (n int, total int64) {
		for _, x := range f.Exposure {
			if x.Unit == "USD" && x.AchievedAt != nil {
				n++
				total += x.Magnitude
			}
		}
		return
	}
	before := facts()
	if a := action(before, "inv_c1"); a.Receipts != 1 || a.AllAchieved == nil || !*a.AllAchieved {
		t.Fatalf("the seeded action inv_c1 is an action of one receipt, achieved: %+v", a)
	}
	nBefore, totalBefore := achievedUSD(before)
	// the same grant is used again: a second receipt that no check ever reached
	if _, err := s.admin.Exec(ctx(t), `ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.Exec(ctx(t), `INSERT INTO execution_receipt (receipt_id, tenant_id, grant_id, attempt, idempotency_key, logical_action, execution_state, raw_status, dispatched_at, json, sig_key_id, sig_value, signed_jcs, created_at)
		SELECT 'rcp_1_second', r.tenant_id, r.grant_id, 2, 'idk_v1_rcp_1_second', 'TST_ACTION', 'ACKNOWLEDGED', 'OK', r.dispatched_at, '{}', 'k', 'v', '\x00', r.created_at FROM execution_receipt r WHERE r.receipt_id = 'rcp_1' AND r.tenant_id = $1`, A); err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.Exec(ctx(t), `ALTER TABLE execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`); err != nil {
		t.Fatal(err)
	}
	after := facts()
	a := action(after, "inv_c1")
	if a.Receipts != 2 || (a.AllAchieved != nil && *a.AllAchieved) {
		t.Errorf("an action with an unchecked receipt reads receipts=%d all_achieved=%v: a missing verdict is not achieved", a.Receipts, a.AllAchieved)
	}
	if n, total := achievedUSD(after); n >= nBefore || total >= totalBefore {
		t.Errorf("the verified USD amount did not fall when the decision's second receipt was never checked: %d/%d before, %d/%d after", nBefore, totalBefore, n, total)
	}
	waiting, err := s.a.HandoffsWaiting(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := val(t, s.dashboard(t, s.a, waiting), "today", "verified_resolutions", "current"); got != 1 {
		t.Errorf("verified resolutions today %d, want 1 (inv_c2): the action with an unchecked receipt still counts", got)
	}
}
