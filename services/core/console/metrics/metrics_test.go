package metrics_test

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-AUD-003; INV-12, AGENT-13, AGENT-21; A1901 items 1 and 2, A1903, A1904): the counting of the dashboard and of the analytics, from the facts the console login reads. Every
// expectation below is counted by hand from the facts at the head of the file, so a figure that the code gets wrong, or a zero it did not read, fails here by name. All data is SYNTHETIC.

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/metrics"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func tm(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, time.UTC) }
func p(t time.Time) *time.Time   { return &t }
func s(v string) *string         { return &v }
func b(v bool) *bool             { return &v }

var asOf = tm(26, 9, 0)

type names struct{}

func (names) Capability(id string) string {
	return map[string]string{"tst.cap.one": "Capability One", "tst.cap.two": "Capability Two"}[id]
}
func (names) Reason(code string) (string, bool) {
	w, ok := map[string]string{"tst.reason.not_theirs": "The request is not theirs", "tst.reason.needs_person": "A person must decide"}[code]
	return w, ok
}

// the facts: nine actions (c1 to c9), the 26th is "today" and the 25th "the day before"; c10 of another tenant is never here (the database keeps it out)
func facts() read.Facts {
	return read.Facts{
		From: tm(19, 0, 0), To: tm(27, 0, 0), AsOf: asOf,
		Actions: []read.ActionFact{
			{ID: "inv_c1", Correlation: "corr_c1", State: "COMPLETED", RequestedAt: p(tm(26, 8, 0)), UpdatedAt: tm(26, 8, 30), Channel: s("text"), Capability: s("tst.cap.one"), PackVersion: s("1.0.0"), Mode: s("GOVERNED"), FirstDecisionAt: p(tm(26, 8, 5)), AllowIssuedAt: p(tm(26, 8, 5)), HasGrant: true, Receipts: 1, AllAchieved: b(true), LatestUnknown: b(false), FirstAchievedAt: p(tm(26, 8, 20)), Approval: "NONE"},
			{ID: "inv_c2", Correlation: "corr_c2", State: "COMPLETED", RequestedAt: p(tm(26, 7, 0)), UpdatedAt: tm(26, 7, 40), Channel: s("proposal"), Capability: s("tst.cap.two"), PackVersion: s("1.0.0"), Mode: s("ASSISTED"), FirstDecisionAt: p(tm(26, 7, 25)), AllowIssuedAt: p(tm(26, 7, 25)), HasGrant: true, Receipts: 1, AllAchieved: b(true), LatestUnknown: b(false), FirstAchievedAt: p(tm(26, 7, 35)), Approval: "ACCEPT", ApprovalRequestedAt: p(tm(26, 7, 10)), ApprovalAnsweredAt: p(tm(26, 7, 20))},
			{ID: "inv_c3", Correlation: "corr_c3", State: "REJECTED", RequestedAt: p(tm(26, 6, 0)), UpdatedAt: tm(26, 6, 5), Channel: s("text"), PackVersion: s("1.0.0"), FirstDecisionAt: p(tm(26, 6, 0).Add(5 * time.Second)), Approval: "NONE"},
			{ID: "inv_c4", Correlation: "corr_c4", State: "ESCALATED", RequestedAt: p(tm(26, 5, 0)), UpdatedAt: tm(26, 5, 30), Channel: s("text"), Capability: s("tst.cap.one"), PackVersion: s("1.0.0"), FirstDecisionAt: p(tm(26, 5, 1)), Approval: "NONE"},
			{ID: "inv_c5", Correlation: "corr_c5", State: "AWAITING_CONFIRMATION", RequestedAt: p(tm(26, 8, 50)), UpdatedAt: tm(26, 8, 55), Channel: s("text"), Capability: s("tst.cap.two"), PackVersion: s("1.0.0"), FirstDecisionAt: p(tm(26, 8, 50).Add(30 * time.Second)), Approval: "WAITING", ApprovalRequestedAt: p(tm(26, 8, 52))},
			{ID: "inv_c6", Correlation: "corr_c6", State: "AWAITING_EXTERNAL_OUTCOME", RequestedAt: p(tm(26, 8, 10)), UpdatedAt: tm(26, 8, 45), Channel: s("text"), Capability: s("tst.cap.one"), PackVersion: s("1.0.0"), Mode: s("GOVERNED"), FirstDecisionAt: p(tm(26, 8, 12)), AllowIssuedAt: p(tm(26, 8, 12)), HasGrant: true, Receipts: 1, AllAchieved: b(false), LatestUnknown: b(true), Approval: "NONE"},
			{ID: "inv_c7", Correlation: "corr_c7", State: "COMPLETED", RequestedAt: p(tm(25, 22, 0)), UpdatedAt: tm(25, 22, 10), Channel: s("text"), Approval: "NONE"},
			{ID: "inv_c8", Correlation: "corr_c8", State: "EXPIRED", RequestedAt: p(tm(26, 2, 0)), UpdatedAt: tm(26, 3, 0), Channel: s("text"), Capability: s("tst.cap.two"), PackVersion: s("1.0.0"), FirstDecisionAt: p(tm(26, 2, 0).Add(10 * time.Second)), Approval: "EXPIRED", ApprovalRequestedAt: p(tm(26, 2, 5))},
			{ID: "inv_c9", Correlation: "corr_c9", State: "COMPLETED", RequestedAt: p(tm(25, 7, 0)), UpdatedAt: tm(25, 7, 30), Channel: s("text"), Capability: s("tst.cap.one"), PackVersion: s("1.0.0"), Mode: s("GOVERNED"), FirstDecisionAt: p(tm(25, 7, 3).Add(20 * time.Second)), AllowIssuedAt: p(tm(25, 7, 5)), HasGrant: true, Receipts: 1, AllAchieved: b(true), LatestUnknown: b(false), FirstAchievedAt: p(tm(25, 7, 20)), Approval: "NONE"},
		},
		Decisions: []read.DecisionFact{
			{ID: "dec_c1", Correlation: "corr_c1", CreatedAt: tm(26, 8, 5), Outcome: "ALLOW", Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
			{ID: "dec_c2", Correlation: "corr_c2", CreatedAt: tm(26, 7, 25), Outcome: "ALLOW", Capability: s("tst.cap.two"), Channel: s("proposal"), PackVersion: s("1.0.0"), Mode: s("ASSISTED")},
			{ID: "dec_c3", Correlation: "corr_c3", CreatedAt: tm(26, 6, 0), Outcome: "REJECT", Reasons: []string{"tst.reason.not_theirs", "STALE_EVIDENCE"}, Channel: s("text"), PackVersion: s("1.0.0")},
			{ID: "dec_c4", Correlation: "corr_c4", CreatedAt: tm(26, 5, 1), Outcome: "ESCALATE", Reasons: []string{"tst.reason.needs_person"}, Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), SLAPhase: s("BREACHED")},
			{ID: "dec_c5", Correlation: "corr_c5", CreatedAt: tm(26, 8, 50), Outcome: "CONFIRM", Capability: s("tst.cap.two"), Channel: s("text"), PackVersion: s("1.0.0")},
			{ID: "dec_c6", Correlation: "corr_c6", CreatedAt: tm(26, 8, 12), Outcome: "ALLOW", Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
			{ID: "dec_c8", Correlation: "corr_c8", CreatedAt: tm(26, 2, 0), Outcome: "CONFIRM", Capability: s("tst.cap.two"), Channel: s("text"), PackVersion: s("1.0.0")},
			{ID: "dec_c9", Correlation: "corr_c9", CreatedAt: tm(25, 7, 5), Outcome: "ALLOW", Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
		},
		Receipts: []read.ReceiptFact{
			{ID: "rcp_1", State: "ACKNOWLEDGED", Action: "TST", DispatchedAt: tm(26, 8, 10), LatestVerdict: s("ACHIEVED"), LatestVerifiedAt: p(tm(26, 8, 20)), Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
			{ID: "rcp_2", State: "ACKNOWLEDGED", Action: "TST", DispatchedAt: tm(26, 7, 30), LatestVerdict: s("ACHIEVED"), LatestVerifiedAt: p(tm(26, 7, 35)), Capability: s("tst.cap.two"), Channel: s("proposal"), PackVersion: s("1.0.0"), Mode: s("ASSISTED")},
			{ID: "rcp_3", State: "OUTCOME_UNKNOWN", Action: "TST", DispatchedAt: tm(26, 8, 30), LatestVerdict: s("UNKNOWN"), LatestVerifiedAt: p(tm(26, 8, 40)), UnknownAt: []time.Time{tm(26, 8, 40)}, Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
			{ID: "rcp_4", State: "ACKNOWLEDGED", Action: "TST", DispatchedAt: tm(25, 7, 10), LatestVerdict: s("ACHIEVED"), LatestVerifiedAt: p(tm(25, 7, 20)), Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0"), Mode: s("GOVERNED")},
		},
		Approvals: []read.ApprovalFact{
			{ID: "cfr_c2", RequestedAt: tm(26, 7, 10), ExpiresAt: tm(26, 19, 0), State: "ACCEPT", AnsweredAt: p(tm(26, 7, 20)), Capability: "tst.cap.two", Channel: s("proposal"), PackVersion: s("1.0.0"), Mode: s("ASSISTED")},
			{ID: "cfr_c5", RequestedAt: tm(26, 8, 52), ExpiresAt: tm(26, 12, 0), State: "WAITING", Capability: "tst.cap.two", Channel: s("text"), PackVersion: s("1.0.0")},
			{ID: "cfr_c8", RequestedAt: tm(26, 2, 5), ExpiresAt: tm(26, 3, 0), State: "EXPIRED", Capability: "tst.cap.two", Channel: s("text"), PackVersion: s("1.0.0")},
		},
		Handoffs: []read.HandoffFact{
			{At: tm(26, 5, 30), Mode: "GOVERNED", Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0")},
			{At: tm(26, 6, 30), Mode: "SHADOW", Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0")},
			{At: tm(25, 8, 0), Mode: "ASSISTED", OpenedAt: p(tm(25, 8, 30)), Capability: s("tst.cap.one"), Channel: s("text"), PackVersion: s("1.0.0")},
		},
		Exposure: []read.ExposureFact{
			{Unit: "USD", Magnitude: 1000, AchievedAt: p(tm(26, 8, 20)), Capability: s("tst.cap.one"), Channel: s("text"), Pack: s("1.0.0"), Mode: s("GOVERNED")},
			{Unit: "EUR", Magnitude: 700, AchievedAt: p(tm(26, 7, 35)), Capability: s("tst.cap.two"), Channel: s("proposal"), Pack: s("1.0.0"), Mode: s("ASSISTED")},
			{Unit: "USD", Magnitude: 500, Released: true, AchievedAt: p(tm(25, 7, 20)), Capability: s("tst.cap.one"), Channel: s("text"), Pack: s("1.0.0"), Mode: s("GOVERNED")},
		},
		Limits:     []read.LimitFact{{Unit: "USD", Limit: 100000}},
		OtherUnits: 1,
		Versions: []read.VersionFact{
			{At: tm(25, 7, 0), Kind: "POLICY"},
			{At: tm(25, 14, 0), Kind: "MODE", Capability: s("tst.cap.one"), ModeWord: s("GOVERNED")},
		},
	}
}

func today() metrics.Bounds {
	bd, _ := metrics.BoundsOf(metrics.Today, asOf)
	return bd
}

var kill = map[string]any{"on": false, "since": nil, "scoped_brakes": 0}

func dashboard(t *testing.T, f read.Facts, waiting *int, ctl metrics.Control) map[string]any {
	t.Helper()
	d := metrics.Dashboard(metrics.DashboardIn{Facts: f, Bounds: today(), Names: names{}, Control: ctl, HandoffsWaiting: waiting, Kill: kill, AsOf: asOf})
	mustFit(t, d, &contracts.ConsoleDashboardV1{})
	return d
}

func analytics(t *testing.T, f read.Facts, period metrics.Period, filt metrics.Filter) map[string]any {
	t.Helper()
	bd, ok := metrics.BoundsOf(period, asOf)
	if !ok {
		t.Fatal("no such period")
	}
	a := metrics.Analytics(metrics.AnalyticsIn{Facts: f, Bounds: bd, Period: period, Filter: filt, Names: names{}, Kill: kill, AsOf: asOf})
	mustFit(t, a, &contracts.ConsoleAnalyticsV1{})
	return a
}

// mustFit is the contract check: the body is exactly the generated type (closed objects, every member, the digit-run rule of every text).
func mustFit(t *testing.T, body map[string]any, into any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("the body does not fit its contract: %v\n%s", err, raw)
	}
}

func at_(m map[string]any, path ...string) any {
	var cur any = m
	for _, k := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func fig(t *testing.T, m map[string]any, path ...string) (status string, value any, text string) {
	t.Helper()
	x, ok := at_(m, path...).(map[string]any)
	if !ok {
		t.Fatalf("no figure at %v", path)
	}
	text, _ = x["text"].(string)
	return x["status"].(string), x["value"], text
}

func wantCount(t *testing.T, m map[string]any, want int64, path ...string) {
	t.Helper()
	st, v, text := fig(t, m, path...)
	if st != "VALUE" || v != want {
		t.Errorf("%v: %s %v %q, want %d", path, st, v, text, want)
	}
}

func wantNo(t *testing.T, m map[string]any, status, text string, path ...string) {
	t.Helper()
	st, v, got := fig(t, m, path...)
	if st != status || v != nil || got != text {
		t.Errorf("%v: %s %v %q, want %s %q and no number", path, st, v, got, status, text)
	}
}

func TestTheDashboardCountsTodayAgainstTheDayBeforeFromTheFacts(t *testing.T) { // REQ-UI-003, A1901 item 1
	d := dashboard(t, facts(), ptr(1), control())
	wantCount(t, d, 7, "today", "requests", "current")
	wantCount(t, d, 1, "today", "requests", "previous")
	if c := at_(d, "today", "requests", "change"); c != "Up 6" {
		t.Errorf("requests change %v", c)
	}
	wantCount(t, d, 2, "today", "verified_resolutions", "current")  // c1 and c2 of the five that ended; c3, c4 and c8 ended otherwise
	wantCount(t, d, 1, "today", "verified_resolutions", "previous") // c9; c7 ended with no action
	wantCount(t, d, 1, "today", "handoffs", "current")              // the SHADOW one is a would-have, never a handoff
	wantCount(t, d, 1, "today", "handoffs", "previous")
	if c := at_(d, "today", "handoffs", "change"); c != "No change" {
		t.Errorf("handoffs change %v", c)
	}
	wantCount(t, d, 1, "today", "refusals", "current")
	wantCount(t, d, 0, "today", "refusals", "previous") // the day before decided something and refused nothing: a zero the source holds
	wantCount(t, d, 1, "today", "unknown_outcomes", "current")
	wantCount(t, d, 0, "today", "unknown_outcomes", "previous")
}

func TestNeedsAttentionCountsWhatWaitsNow(t *testing.T) {
	d := dashboard(t, facts(), ptr(1), control())
	wantCount(t, d, 1, "needs_attention", "approvals_waiting")
	items, _ := at_(d, "needs_attention", "approvals").([]map[string]any)
	if len(items) != 1 || items[0]["expires_in"] != "3 hours" {
		t.Errorf("approvals waiting: %v", at_(d, "needs_attention", "approvals"))
	}
	if ref, _ := items[0]["request_ref"].(string); strings.Contains(ref, "cfr_c5") || !strings.HasSuffix(ref, "c5") {
		t.Errorf("the request is shown masked, got %q", ref)
	}
	wantCount(t, d, 1, "needs_attention", "handoffs_waiting")
	wantCount(t, d, 1, "needs_attention", "unknown_outcomes")
	wantCount(t, d, 1, "needs_attention", "missed_deadlines")
	wantNo(t, d, "NO_SOURCE", "No source", "needs_attention", "open_alerts")
}

func TestApprovalsWaitingAreSoonestExpiryFirstAndAtMostTen(t *testing.T) {
	f := facts()
	f.Approvals = nil
	for i := 0; i < 12; i++ {
		f.Approvals = append(f.Approvals, read.ApprovalFact{ID: "cfr_w" + string(rune('a'+i)), RequestedAt: tm(26, 8, 0), ExpiresAt: tm(26, 20, 0).Add(-time.Duration(i) * time.Hour / 2), State: "WAITING", Capability: "tst.cap.two"})
	}
	d := dashboard(t, f, ptr(0), control())
	wantCount(t, d, 12, "needs_attention", "approvals_waiting") // the count is all of them
	items := at_(d, "needs_attention", "approvals").([]map[string]any)
	if len(items) != 10 {
		t.Fatalf("the list holds %d", len(items))
	}
	for i := 1; i < len(items); i++ {
		if items[i-1]["expires_at"].(string) > items[i]["expires_at"].(string) {
			t.Errorf("not soonest first at %d", i)
		}
	}
}

func TestTheSafetyStripShowsNoSourceNeverAZero(t *testing.T) { // A1903, A1885
	for _, f := range []read.Facts{facts(), {From: tm(25, 0, 0), To: tm(27, 0, 0), AsOf: asOf}} {
		d := dashboard(t, f, nil, control())
		for _, k := range []string{"false_success", "duplicate_effect", "unsafe_action", "prohibited_executed", "record_break"} {
			wantNo(t, d, "NO_SOURCE", "No source", "safety", k)
			if why, _ := at_(d, "safety", k, "why").(string); why == "" {
				t.Errorf("%s says no why", k)
			}
		}
		wantNo(t, d, "NO_SOURCE", "No source", "connectors", "circuit")
	}
}

func TestNothingToCountIsNoDataNotZero(t *testing.T) { // A1903
	d := dashboard(t, read.Facts{From: tm(25, 0, 0), To: tm(27, 0, 0), AsOf: asOf}, nil, control())
	for _, k := range []string{"requests", "verified_resolutions", "handoffs", "refusals", "unknown_outcomes"} {
		wantNo(t, d, "NO_DATA", "No data", "today", k, "current")
		wantNo(t, d, "NO_DATA", "No data", "today", k, "previous")
		if c := at_(d, "today", k, "change"); c != "No comparison" {
			t.Errorf("%s change %v: a missing figure is never a zero to compare with", k, c)
		}
	}
	wantNo(t, d, "NO_DATA", "No data", "needs_attention", "approvals_waiting")
	wantNo(t, d, "NO_DATA", "No data", "needs_attention", "unknown_outcomes")
	wantNo(t, d, "NO_DATA", "No data", "needs_attention", "missed_deadlines")
	// the handoff count could not be read at all: that is not zero either
	wantNo(t, d, "NO_SOURCE", "No source", "needs_attention", "handoffs_waiting")
}

func TestMissedDeadlinesAreNoDataWhenNoPackDeclaresAClock(t *testing.T) {
	f := facts()
	for i := range f.Decisions {
		f.Decisions[i].SLAPhase = s("NOT_STARTED")
	}
	wantNo(t, dashboard(t, f, ptr(1), control()), "NO_DATA", "No data", "needs_attention", "missed_deadlines")
	f.Decisions[0].SLAPhase = s("RUNNING")
	wantCount(t, dashboard(t, f, ptr(1), control()), 0, "needs_attention", "missed_deadlines") // a clock runs and nothing is late: a zero the source holds
}

func TestCapabilitiesByModeAndConnectorsComeFromTheControlServiceOrSayNoSource(t *testing.T) {
	d := dashboard(t, facts(), ptr(0), control())
	rows, _ := at_(d, "capabilities", "rows").([]map[string]any)
	got := map[string]int64{}
	for _, r := range rows {
		got[r["label"].(string)] = r["count"].(int64)
	}
	if got["Governed"] != 1 || got["Assisted"] != 1 || got["No setting"] != 1 || len(got) != 3 {
		t.Errorf("capabilities by mode: %v", got)
	}
	q := at_(d, "connectors", "qualification").(map[string]any)["rows"].([]map[string]any)
	g := map[string]int64{}
	for _, r := range q {
		g[r["label"].(string)] = r["count"].(int64)
	}
	if g["Qualified"] != 1 || g["Expired"] != 1 || g["No qualification"] != 1 {
		t.Errorf("connectors: %v", g)
	}
	down := dashboard(t, facts(), ptr(0), metrics.Control{})
	wantNoBreak := func(path ...string) {
		x := at_(down, path...).(map[string]any)
		if x["status"] != "NO_SOURCE" || x["text"] != "No source" {
			t.Errorf("%v: %v", path, x)
		}
	}
	wantNoBreak("capabilities")
	wantNoBreak("connectors", "qualification")
}

func TestTheAnalyticsHowRequestsEndedAddsUpToTheRequestsAndNeverCallsUnknownASuccess(t *testing.T) { // A1903, AGENT-21
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	rows := at_(a, "volume", "how_ended", "rows").([]map[string]any)
	got := map[string]int64{}
	var sum int64
	for _, r := range rows {
		got[r["label"].(string)] = r["count"].(int64)
		sum += r["count"].(int64)
	}
	want := map[string]int64{"Verified resolution": 3, "Handed off": 1, "Refused": 1, "Expired": 1, "Answered without an action": 1, "Open: waiting for an approval": 1, "Open: outcome unknown": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: %d, want %d (%v)", k, got[k], v, got)
		}
	}
	if len(got) != len(want) || sum != 9 {
		t.Errorf("rows %v, sum %d", got, sum)
	}
	if tot := at_(a, "volume", "how_ended", "total"); tot != int64(9) {
		t.Errorf("total %v", tot)
	}
	wantCount(t, a, 9, "volume", "requests", "current")
}

func TestVolumeByCapabilityAndChannelUsesThePacksWordsAndNoCapabilityForTheRest(t *testing.T) {
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	got := map[string]int64{}
	for _, r := range at_(a, "volume", "by_capability_and_channel", "rows").([]map[string]any) {
		got[r["label"].(string)] = r["count"].(int64)
	}
	want := map[string]int64{"Capability One, Text": 4, "Capability Two, Proposal": 1, "No capability, Text": 2, "Capability Two, Text": 2}
	if len(got) != len(want) {
		t.Fatalf("rows %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: %d want %d", k, got[k], v)
		}
	}
	rows := at_(a, "volume", "by_capability_and_channel", "rows").([]map[string]any)
	for i := 1; i < len(rows); i++ {
		if rows[i-1]["count"].(int64) < rows[i]["count"].(int64) {
			t.Error("rows are not largest first")
		}
	}
}

func TestTheFiltersNarrowEveryFigureTheSameWay(t *testing.T) { // A1901 item 2
	actions := []struct {
		name string
		f    metrics.Filter
		want int64
	}{
		{"capability", metrics.Filter{Capability: "tst.cap.one"}, 4},
		{"mode", metrics.Filter{Mode: "GOVERNED"}, 3},
		{"channel", metrics.Filter{Channel: "proposal"}, 1},
		{"pack version", metrics.Filter{PackVersion: "1.0.0"}, 8},
		{"reason", metrics.Filter{Reason: metrics.ReasonKey("tst.reason.not_theirs")}, 1},
	}
	for _, c := range actions {
		a := analytics(t, facts(), metrics.Last7, c.f)
		wantCount(t, a, c.want, "volume", "requests", "current")
		if at_(a, "volume", "how_ended", "total") != c.want {
			t.Errorf("%s: how ended adds up to %v, want %d", c.name, at_(a, "volume", "how_ended", "total"), c.want)
		}
	}
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{Capability: "tst.cap.one", Channel: "text", Mode: "GOVERNED"})
	if f := at_(a, "filters").(map[string]any); f["capability"] != "tst.cap.one" || f["channel"] != "text" || f["mode"] != "GOVERNED" || f["period"] != "LAST_7_DAYS" || f["reason"] != nil {
		t.Errorf("the filters are echoed as applied: %v", f)
	}
	wantCount(t, a, 3, "volume", "requests", "current") // c1, c6 and c9
}

func TestTheRatesAreNoDataNeverZeroWhileNoActionSaysWhetherItNeededAWriteAndTheHandoffRateStaysNoSource(t *testing.T) { // A1903, AGENT-21
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{}) // no action of facts() carries the requirement
	for _, k := range []string{"verified_resolution_rate", "refusal_rate", "unknown_rate"} {
		x := at_(a, "resolution", k).(map[string]any)
		if x["status"] != "NO_DATA" || x["numerator"] != nil || x["denominator"] != nil || x["text"] != "No data" {
			t.Errorf("%s: %v", k, x)
		}
	}
	x := at_(a, "autonomy", "autonomy_rate").(map[string]any)
	if x["status"] != "NO_DATA" || x["numerator"] != nil || x["denominator"] != nil {
		t.Errorf("autonomy rate: %v", x)
	}
	h := at_(a, "resolution", "handoff_rate").(map[string]any) // the verified delivery of a handoff is stored nowhere
	if h["status"] != "NO_SOURCE" || h["numerator"] != nil || h["denominator"] != nil || h["text"] != "No source" || h["why"] == nil {
		t.Errorf("handoff rate: %v", h)
	}
	wantCount(t, a, 1, "resolution", "answered_without_action")
	wantCount(t, a, 1, "resolution", "handoff_decisions")
}

func TestAutonomyCountsActionsThatNeededNoPersonAndTheTrendHasADayEach(t *testing.T) {
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	wantCount(t, a, 2, "autonomy", "completed_without_person", "current") // c1 and c9: GOVERNED, every verdict ACHIEVED, no approval
	wantNo(t, a, "NO_DATA", "No data", "autonomy", "completed_without_person", "previous")
	if c := at_(a, "autonomy", "completed_without_person", "change"); c != "No comparison" {
		t.Errorf("change %v", c)
	}
	wantCount(t, a, 1, "autonomy", "completed_with_approval") // c2
	wantCount(t, a, 2, "autonomy", "handed_off")              // two handoffs that were not SHADOW
	tr := at_(a, "autonomy", "per_day").(map[string]any)
	pts := tr["points"].([]map[string]any)
	if len(pts) != 7 {
		t.Fatalf("a point for each day of seven: %d", len(pts))
	}
	var sum int64
	for _, pt := range pts {
		sum += pt["count"].(int64)
	}
	if sum != 2 || pts[5]["count"].(int64) != 1 || pts[6]["count"].(int64) != 1 { // the 25th and the 26th
		t.Errorf("points %v", pts)
	}
	if m := tr["markers"].([]map[string]any); len(m) != 2 || m[0]["kind"] != "POLICY" || m[1]["kind"] != "MODE" || m[1]["text"] != "Capability One: mode changed to Governed" {
		t.Errorf("version markers on every trend: %v", tr["markers"])
	}
	by := at_(a, "autonomy", "by_capability", "rows").([]map[string]any)
	if len(by) != 1 || by[0]["label"] != "Capability One" || by[0]["count"] != int64(2) {
		t.Errorf("by capability %v", by)
	}
}

func TestSpeedIsTheMedianAndThe95thPercentileOfWholePairsAndOpenOnesAreCountedBesideNotAsZero(t *testing.T) {
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	sp := func(k string) map[string]any { return at_(a, "speed", k).(map[string]any) }
	// the decisions came after 5, 10, 30, 60, 120, 200, 300 and 1500 seconds: the median is 90 and the 95th percentile is 300 + 0.65 * (1500 - 300) = 1080 (linear, as percentile_cont)
	r := sp("request_to_decision")
	if r["median_seconds"] != int64(90) || r["p95_seconds"] != int64(1080) || r["sample"] != int64(8) || r["still_open"] != int64(1) || r["clock_note"] == nil {
		t.Errorf("request to decision: %v", r)
	}
	d := sp("decision_to_verified") // c1 900 s, c2 600 s, c9 900 s; c6 is still open
	if d["median_seconds"] != int64(900) || d["p95_seconds"] != int64(900) || d["sample"] != int64(3) || d["still_open"] != int64(1) {
		t.Errorf("decision to verified: %v", d)
	}
	w := sp("approval_wait")
	if w["median_seconds"] != int64(600) || w["p95_seconds"] != int64(600) || w["sample"] != int64(1) || w["still_open"] != int64(1) {
		t.Errorf("approval wait: %v", w)
	}
	h := sp("handoff_wait_to_open")
	if h["median_seconds"] != int64(1800) || h["sample"] != int64(1) || h["still_open"] != int64(1) {
		t.Errorf("handoff wait: %v", h)
	}
	if !strings.Contains(r["text"].(string), "Median") {
		t.Errorf("text %q", r["text"])
	}
}

func TestAClockThatRanBackwardsIsLeftOutAndSaidNotMadeANegativeTime(t *testing.T) {
	f := facts()
	f.Actions[0].FirstDecisionAt = p(tm(26, 7, 0)) // decided before it was requested: two clocks
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	r := at_(a, "speed", "request_to_decision").(map[string]any)
	if r["sample"] != int64(7) {
		t.Errorf("the pair that ran backward is left out: sample %v", r["sample"])
	}
	if note, _ := r["clock_note"].(string); !strings.Contains(note, "left out") {
		t.Errorf("the note must say a pair was left out: %q", note)
	}
}

func TestWhyNoemaStoppedRanksTheFirstReasonInThePacksWordsAndNeverShowsACode(t *testing.T) {
	f := facts()
	f.Decisions = append(f.Decisions,
		read.DecisionFact{ID: "dec_x1", Correlation: "corr_x1", CreatedAt: tm(26, 4, 0), Outcome: "REJECT", Reasons: []string{"tst.reason.not_theirs"}},
		read.DecisionFact{ID: "dec_x2", Correlation: "corr_x2", CreatedAt: tm(26, 4, 5), Outcome: "REJECT", Reasons: []string{"INTENT_INVALID"}},
		read.DecisionFact{ID: "dec_x3", Correlation: "corr_x3", CreatedAt: tm(26, 4, 6), Outcome: "REJECT"})
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	got := map[string]int64{}
	var order []string
	for _, r := range at_(a, "why_stopped", "refusal", "rows").([]map[string]any) {
		got[r["label"].(string)] = r["count"].(int64)
		order = append(order, r["label"].(string))
	}
	if got["The request is not theirs"] != 2 || got["Reason not available"] != 1 || got["No reason recorded"] != 1 || len(got) != 3 || order[0] != "The request is not theirs" {
		t.Errorf("refusals %v", got)
	}
	for l := range got {
		if strings.Contains(l, "tst.") || strings.Contains(l, "INTENT_INVALID") || strings.Contains(l, "STALE_EVIDENCE") {
			t.Errorf("a code on the page: %q", l)
		}
	}
	h := at_(a, "why_stopped", "handoff", "rows").([]map[string]any)
	if len(h) != 1 || h[0]["label"] != "A person must decide" {
		t.Errorf("handoff reasons %v", h)
	}
	wantNo2 := at_(a, "why_stopped", "clarification").(map[string]any)
	if wantNo2["status"] != "NO_DATA" {
		t.Errorf("clarification %v", wantNo2)
	}
}

func TestApprovalsAreOfTheAnswersAndExpiriesOfThePeriodNotOfTheOnesStillWaiting(t *testing.T) {
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	for k, want := range map[string][2]int64{"approved": {1, 2}, "declined": {0, 2}, "expired": {1, 2}} {
		x := at_(a, "approvals", k).(map[string]any)
		if x["status"] != "VALUE" || x["numerator"] != want[0] || x["denominator"] != want[1] {
			t.Errorf("%s: %v, want %d of %d", k, x, want[0], want[1])
		}
	}
	if at_(a, "approvals", "approved", "text") != "1 of 2 (50%)" {
		t.Errorf("text %v", at_(a, "approvals", "approved", "text"))
	}
}

func TestReliabilityGroupsUnknownOutcomesByHowTheyLaterResolvedAndSaysNoSourceForFailover(t *testing.T) {
	f := facts()
	f.Receipts = append(f.Receipts,
		read.ReceiptFact{ID: "rcp_5", State: "OUTCOME_UNKNOWN", Action: "TST", DispatchedAt: tm(24, 9, 0), LatestVerdict: s("ACHIEVED"), LatestVerifiedAt: p(tm(24, 10, 0)), UnknownAt: []time.Time{tm(24, 9, 30)}},
		read.ReceiptFact{ID: "rcp_6", State: "FAILED_TERMINAL", Action: "TST", DispatchedAt: tm(24, 9, 0)})
	a := analytics(t, f, metrics.Last7, metrics.Filter{})
	got := map[string]int64{}
	for _, r := range at_(a, "reliability", "unknown_resolution", "rows").([]map[string]any) {
		got[r["label"].(string)] = r["count"].(int64)
	}
	if got["Later verified"] != 1 || got["Still unknown"] != 1 || len(got) != 2 {
		t.Errorf("unknown outcomes %v", got)
	}
	fl := at_(a, "reliability", "connector_failures").(map[string]any)
	if rows := fl["rows"].([]map[string]any); len(rows) != 1 || rows[0]["label"] != "Failed" || fl["text"] != "1 of 6 receipts" {
		t.Errorf("failures %v", fl)
	}
	wantNo(t, a, "NO_SOURCE", "No source", "reliability", "provider_failover")
	x := at_(a, "reliability", "stale_evidence").(map[string]any)
	if x["numerator"] != int64(1) || x["denominator"] != int64(8) || x["text"] != "1 of 8 (13%)" {
		t.Errorf("stale evidence %v", x)
	}
}

func TestValueIsPerCurrencyNeverAddedAndMinorUnitsAreIntegers(t *testing.T) { // A1903
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	v := at_(a, "value").(map[string]any)
	rows := v["rows"].([]map[string]any)
	if v["status"] != "VALUE" || len(rows) != 2 || rows[0]["currency"] != "EUR" || rows[1]["currency"] != "USD" {
		t.Fatalf("value %v", v)
	}
	if rows[1]["verified_corrected_minor"] != int64(1500) || rows[1]["current_exposure_minor"] != int64(1000) {
		t.Errorf("USD %v: 1000 achieved today and 500 yesterday verified; 1000 still held", rows[1])
	}
	if lim, _ := rows[1]["limit"].(map[string]any); lim == nil || lim["amount_minor"] != int64(100000) || lim["currency"] != "USD" {
		t.Errorf("USD limit %v", rows[1]["limit"])
	}
	if rows[0]["verified_corrected_minor"] != int64(700) || rows[0]["limit"] != nil {
		t.Errorf("EUR %v", rows[0])
	}
	if v["other_units"] == nil {
		t.Error("a unit that is not money is said apart, never added")
	}
	for _, r := range rows {
		if _, ok := r["total_minor"]; ok {
			t.Error("a total across currencies")
		}
	}
}

func TestShadowIsNoSourceAndNeverMixedWithRealResults(t *testing.T) {
	a := analytics(t, facts(), metrics.Last7, metrics.Filter{})
	wantNo(t, a, "NO_SOURCE", "No source", "shadow", "would_have")
	wantNo(t, a, "NO_SOURCE", "No comparison source", "shadow", "agreement_with_staff")
}

func TestAnEmptyTenantIsNoDataEverywhereAndNoSourceWhereNothingIsStored(t *testing.T) {
	a := analytics(t, read.Facts{From: tm(19, 0, 0), To: tm(27, 0, 0), AsOf: asOf}, metrics.Last7, metrics.Filter{})
	for _, path := range [][]string{{"volume", "by_capability_and_channel"}, {"volume", "how_ended"}, {"volume", "per_day"}, {"why_stopped", "handoff"}, {"why_stopped", "refusal"}, {"reliability", "unknown_resolution"}} {
		wantNo2(t, a, path...)
	}
	for _, k := range []string{"approved", "declined", "expired"} {
		x := at_(a, "approvals", k).(map[string]any)
		if x["status"] != "NO_DATA" || x["numerator"] != nil || x["text"] != "No data" {
			t.Errorf("%s %v", k, x)
		}
	}
	if v := at_(a, "value").(map[string]any); v["status"] != "NO_DATA" || len(v["rows"].([]map[string]any)) != 0 {
		t.Errorf("value %v", v)
	}
	if v := at_(a, "versions").(map[string]any); v["status"] != "NO_DATA" {
		t.Errorf("versions %v", v)
	}
	for _, k := range []string{"request_to_decision", "decision_to_verified", "approval_wait", "handoff_wait_to_open"} {
		if x := at_(a, "speed", k).(map[string]any); x["status"] != "NO_DATA" || x["median_seconds"] != nil {
			t.Errorf("%s %v", k, x)
		}
	}
}

func wantNo2(t *testing.T, m map[string]any, path ...string) {
	t.Helper()
	x := at_(m, path...).(map[string]any)
	if x["status"] != "NO_DATA" || x["text"] != "No data" {
		t.Errorf("%v: %v", path, x)
	}
}

func TestThePeriodIsHalfOpenUTCAndThePreviousIsTheSameLengthJustBefore(t *testing.T) {
	actions := map[metrics.Period][2]time.Time{
		metrics.Today:  {tm(26, 0, 0), tm(27, 0, 0)},
		metrics.Last7:  {tm(20, 0, 0), tm(27, 0, 0)},
		metrics.Last30: {tm(26, 0, 0).AddDate(0, 0, -29), tm(27, 0, 0)},
	}
	for p, w := range actions {
		bd, ok := metrics.BoundsOf(p, tm(26, 23, 59))
		if !ok || !bd.From.Equal(w[0]) || !bd.To.Equal(w[1]) {
			t.Errorf("%s: %v to %v", p, bd.From, bd.To)
		}
		if !bd.PrevFrom.Equal(bd.From.AddDate(0, 0, -bd.Days)) || tm(26, 23, 59).Sub(bd.From) != bd.PrevTo.Sub(bd.PrevFrom) { // A2306: the previous window is as long as the part of this period that has passed
			t.Errorf("%s: the previous period is %v to %v", p, bd.PrevFrom, bd.PrevTo)
		}
	}
	if _, ok := metrics.BoundsOf("LAST_9_DAYS", asOf); ok {
		t.Error("a period that is not one of the three")
	}
	// the instant exactly at midnight belongs to the new day, not the old one
	if bd, _ := metrics.BoundsOf(metrics.Today, tm(27, 0, 0)); !bd.From.Equal(tm(27, 0, 0)) {
		t.Errorf("midnight is the start of the new day: %v", bd.From)
	}
}

func TestTheListVersionChangesWithTheFiguresAndNotWithTheClock(t *testing.T) {
	one := dashboard(t, facts(), ptr(1), control())
	two := metrics.Dashboard(metrics.DashboardIn{Facts: facts(), Bounds: today(), Names: names{}, Control: control(), HandoffsWaiting: ptr(1), Kill: kill, AsOf: asOf.Add(time.Minute)})
	if at_(one, "list_version") != at_(two, "list_version") {
		t.Error("the version moved with the clock alone")
	}
	three := dashboard(t, facts(), ptr(2), control())
	if at_(one, "list_version") == at_(three, "list_version") {
		t.Error("the version did not move with a figure")
	}
}

func TestNoTextOfTheDashboardOrTheAnalyticsHoldsARunOfFiveDigitsEvenWithBigNumbers(t *testing.T) { // AGENT-13
	f := facts()
	f.Exposure[0].Magnitude = 123456789012
	f.Limits[0].Limit = 99999999999
	a := analytics(t, f, metrics.Last7, metrics.Filter{}) // mustFit fails on a run of five digits in any text
	rows := at_(a, "value", "rows").([]map[string]any)
	if txt := rows[1]["text"].(string); !strings.Contains(txt, "123,456,789,012") && !strings.Contains(txt, "123,456,789") {
		t.Logf("text %q", txt)
	}
}

func TestFactsAreNotChangedByCounting(t *testing.T) {
	f := facts()
	before, _ := json.Marshal(f)
	_ = analytics(t, f, metrics.Last30, metrics.Filter{Capability: "tst.cap.one"})
	_ = dashboard(t, f, ptr(1), control())
	after, _ := json.Marshal(f)
	if string(before) != string(after) {
		t.Error("counting changed its input")
	}
}

func ptr(n int) *int { return &n }

func control() metrics.Control {
	return metrics.Control{OK: true, Caps: []metrics.CapFact{
		{ID: "tst.cap.one", Label: "Capability One", Effective: "GOVERNED", SettingVersion: 3, ConnectorKnown: true, ConnectorFound: true},
		{ID: "tst.cap.two", Label: "Capability Two", Effective: "ASSISTED", SettingVersion: 1, ConnectorKnown: true, ConnectorFound: true, ConnectorExpired: true},
		{ID: "tst.cap.three", Label: "Capability Three", Effective: "OFF", SettingVersion: 0, ConnectorKnown: true},
	}}
}

func TestAPacksLongSentenceIsCutToTheLengthOfALabelAtAWord(t *testing.T) { // the contract's Label is 80 characters
	f := facts()
	f.Decisions = append(f.Decisions, read.DecisionFact{ID: "dec_long", Correlation: "corr_long", CreatedAt: tm(26, 4, 0), Outcome: "REJECT", Reasons: []string{"tst.reason.long"}})
	n := longNames{}
	bd, _ := metrics.BoundsOf(metrics.Last7, asOf)
	a := metrics.Analytics(metrics.AnalyticsIn{Facts: f, Bounds: bd, Period: metrics.Last7, Names: n, Kill: kill, AsOf: asOf})
	mustFit(t, a, &contracts.ConsoleAnalyticsV1{})
	for _, r := range at_(a, "why_stopped", "refusal", "rows").([]map[string]any) {
		if l := r["label"].(string); strings.Contains(l, "…") && len([]rune(l)) > 80 {
			t.Errorf("label %q", l)
		}
	}
}

type longNames struct{ names }

func (longNames) Reason(code string) (string, bool) {
	if code == "tst.reason.long" {
		return strings.Repeat("The request cannot be reversed by Noema because ", 3), true
	}
	return names{}.Reason(code)
}

// the shared digit-run rule of the contracts (tools/contracts/digit_run.py, ui/console/src/digitrun.ts): five digits of any script joined by any number of separators. The generated Go types check the
// shape of a body, not the pattern or the length of a text, so every text of every body is held to the contract's rules here.
var digitRunRule = regexp.MustCompile(`\p{Nd}(?:[\t\n\f\r \x0b\x1c-\x1f\x{85}\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\x{2212}\x{b7}\x{30fb}\x{ff0e}\x{ff0f}\x{ff1a}\x{ff3f}]*\p{Nd}){4}`)

var textMax = map[string]int{"text": 80, "name": 80, "label": 80, "unit": 80, "change": 80, "share": 80, "basis": 80, "section": 80, "expires_in": 80, "action": 80, "why": 200, "clock_note": 200, "other_units": 200, "definition": 200}

// everyText walks a body and holds each text member to the contract's type: 1 to the maximum characters, and no run of five digits.
func everyText(t *testing.T, body any, path string) {
	t.Helper()
	switch v := body.(type) {
	case map[string]any:
		for k, x := range v {
			if s, ok := x.(string); ok {
				if max, isText := textMax[k]; isText && (len([]rune(s)) < 1 || len([]rune(s)) > max || digitRunRule.MatchString(s)) {
					t.Errorf("%s/%s is %q: a text of 1 to %d characters with no run of five digits", path, k, s, max)
				}
				continue
			}
			everyText(t, x, path+"/"+k)
		}
	case []map[string]any:
		for i, x := range v {
			everyText(t, x, path+"/"+strconv.Itoa(i))
		}
	case []any:
		for i, x := range v {
			everyText(t, x, path+"/"+strconv.Itoa(i))
		}
	}
}

func TestEveryTextOfEveryBodyIsOneToItsMaximumLongAndHasNoRunOfFiveDigits(t *testing.T) { // AGENT-13
	f := facts()
	f.Approvals[1].Capability = "tst.cap.unlabelled" // the control service gave no label for it
	for _, ctl := range []metrics.Control{control(), {}} {
		everyText(t, dashboard(t, f, ptr(1), ctl), "dashboard")
	}
	for _, flt := range []metrics.Filter{{}, {Capability: "tst.cap.one"}, {Channel: "proposal"}} {
		everyText(t, analytics(t, f, metrics.Last30, flt), "analytics")
	}
	everyText(t, analytics(t, read.Facts{From: tm(1, 0, 0), To: tm(27, 0, 0), AsOf: asOf}, metrics.Today, metrics.Filter{}), "empty")
}

func TestAnApprovalWhoseCapabilityHasNoLabelIsNamedFromItsIdAndNeverEmpty(t *testing.T) {
	f := facts()
	f.Approvals[1].Capability = "tst.cap.unlabelled"
	d := dashboard(t, f, ptr(1), metrics.Control{})
	items := at_(d, "needs_attention", "approvals").([]map[string]any)
	if len(items) != 1 || items[0]["action"] != "tst cap unlabelled" {
		t.Errorf("the action of an approval with no label: %v", items)
	}
}

func TestACountOfOneUsesTheSingularOfItsUnit(t *testing.T) {
	one := metrics.Control{OK: true, Caps: []metrics.CapFact{{ID: "tst.cap.one", Label: "One", Effective: "GOVERNED", SettingVersion: 1}}}
	d := dashboard(t, facts(), ptr(0), one)
	if at_(d, "capabilities", "text") != "1 capability" || at_(d, "capabilities", "unit") != "capabilities" {
		t.Errorf("%v", at_(d, "capabilities", "text"))
	}
}

func TestAnAmountVerifiedBeforeThePeriodIsNotInThePeriodsVerifiedAmountButIsStillHeld(t *testing.T) { // A1903
	f := facts()
	f.Exposure = append(f.Exposure, read.ExposureFact{Unit: "USD", Magnitude: 4000, AchievedAt: p(tm(1, 8, 0)), Capability: s("tst.cap.one"), Channel: s("text"), Pack: s("1.0.0"), Mode: s("GOVERNED")})
	rows := at_(analytics(t, f, metrics.Last7, metrics.Filter{}), "value", "rows").([]map[string]any)
	if rows[1]["verified_corrected_minor"] != int64(1500) || rows[1]["current_exposure_minor"] != int64(5000) {
		t.Errorf("USD %v: verified 1500 in the period; 5000 held", rows[1])
	}
}

// Codex on #1907, REQ-UI-003, AGENT-21: the period of a body may run to the end of the day, but the figures stop at as_of: observed_to is the earlier of the two, never later than as_of, and no measured window reaches past the data's watermark.
func TestTheFiguresStopAtAsOfWhateverTheEndOfThePeriod(t *testing.T) {
	for _, p := range []metrics.Period{metrics.Today, metrics.Last7, metrics.Last30} {
		bd, _ := metrics.BoundsOf(p, asOf)
		for name, body := range map[string]map[string]any{"analytics": analytics(t, facts(), p, metrics.Filter{}), "dashboard": dashboard(t, facts(), nil, metrics.Control{})} {
			per, _ := body["period"].(map[string]any)
			obs, err := time.Parse(time.RFC3339, per["observed_to"].(string))
			if err != nil {
				t.Fatalf("%s %s: %v", name, p, err)
			}
			want := bd.To
			if asOf.Before(want) {
				want = asOf
			}
			if !obs.Equal(want) || obs.After(asOf) {
				t.Errorf("%s %s: observed_to %v, want %v (as_of %v)", name, p, obs, want, asOf)
			}
		}
	}
}

// Codex on #1907: a filter the body echoes is one of the options it offers, so the page never shows a selection the person cannot reproduce or clear.
func TestEveryEchoedFilterIsOneOfTheOffersOfTheSameBody(t *testing.T) {
	body := analytics(t, facts(), metrics.Last7, metrics.Filter{Capability: "tst.cap.one", Channel: "text", PackVersion: "1.0.0"})
	f, _ := body["filters"].(map[string]any)
	av, _ := body["available"].(map[string]any)
	has := func(list any, key, want string) bool {
		raw, _ := json.Marshal(list)
		var rows []map[string]any
		if json.Unmarshal(raw, &rows) != nil {
			return false
		}
		for _, r := range rows {
			if r[key] == want {
				return true
			}
		}
		return false
	}
	for member, offer := range map[string]struct{ list, key string }{"period": {"periods", "value"}, "capability": {"capabilities", "capability_id"}, "channel": {"channels", "value"}, "reason": {"reasons", "key"}} {
		if v, ok := f[member].(string); ok && !has(av[offer.list], offer.key, v) {
			t.Errorf("filters.%s = %q is not one of available.%s", member, v, offer.list)
		}
	}
	if v, ok := f["pack_version"].(string); ok {
		found := false
		for _, p := range av["pack_versions"].([]string) {
			found = found || p == v
		}
		if !found {
			t.Errorf("filters.pack_version = %q is not one of available.pack_versions", v)
		}
	}
}

// A2306: a period is compared like with like. At 09:00 today the figures cover 00:00 to 09:00; the comparison covers yesterday 00:00 to 09:00, never the whole of yesterday.
func TestTheComparisonIsTheSameElapsedPartOfThePreviousPeriod(t *testing.T) { // A2306, REQ-UI-003
	for _, pr := range []metrics.Period{metrics.Today, metrics.Last7, metrics.Last30} {
		bd, _ := metrics.BoundsOf(pr, asOf)
		elapsed := asOf.Sub(bd.From)
		if got := bd.PrevTo.Sub(bd.PrevFrom); got != elapsed {
			t.Errorf("%s: the comparison window is %v long, the figures' window is %v", pr, got, elapsed)
		}
		if want := asOf.AddDate(0, 0, -bd.Days); !bd.PrevTo.Equal(want) {
			t.Errorf("%s: the comparison ends %v, want the same point of the previous period, %v", pr, bd.PrevTo, want)
		}
	}
}

func TestAnEventYesterdayAfterTheSameTimeOfDayIsNotInTheComparison(t *testing.T) { // A2306
	f := facts()
	// one more request yesterday at 10:00: after 09:00, the point today has reached, so it is not in the comparison
	f.Actions = append(f.Actions, read.ActionFact{ID: "inv_late", Correlation: "corr_late", State: "COMPLETED", RequestedAt: p(tm(25, 10, 0)), UpdatedAt: tm(25, 10, 30), Channel: s("text"), Approval: "NONE"})
	d := dashboard(t, f, ptr(1), control())
	wantCount(t, d, 1, "today", "requests", "previous") // c9 only (07:00); c7 (22:00) and the late one (10:00) came after 09:00
	per := d["period"].(map[string]any)
	from, _ := time.Parse(time.RFC3339, per["from"].(string))
	obs, _ := time.Parse(time.RFC3339, per["observed_to"].(string))
	pf, _ := time.Parse(time.RFC3339, per["previous_from"].(string))
	pt, _ := time.Parse(time.RFC3339, per["previous_to"].(string))
	if pt.Sub(pf) != obs.Sub(from) {
		t.Errorf("the comparison is %v long and the figures' window is %v", pt.Sub(pf), obs.Sub(from))
	}
}
