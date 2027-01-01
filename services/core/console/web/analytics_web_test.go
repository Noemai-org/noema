package web_test

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-001, REQ-AUD-003; INV-12, AGENT-13, AGENT-21; A1901 items 1 and 2, A1903, A1904, A1905): the dashboard, the analytics, the CSV export and the definitions. The figures come
// from the facts the console login reads and are counted by console/metrics; this file holds the route: who may read it, the one answer to everyone else, the closed query, what happens when the database or the
// control service does not answer (nothing partial, no guess), that the body is exactly its contract, that every figure's id is defined, and that the export holds aggregates only. SYNTHETIC throughout.

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/definitions"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type fakeFacts struct {
	mu    sync.Mutex
	facts read.Facts
	err   error
	calls []factsCall
}

type factsCall struct{ from, to, asOf time.Time }

func (f *fakeFacts) Facts(_ context.Context, from, to, asOf time.Time) (read.Facts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, factsCall{from, to, asOf})
	out := f.facts
	out.From, out.To, out.AsOf = from, to, asOf
	return out, f.err
}

func (f *fakeFacts) set(facts read.Facts, err error) {
	f.mu.Lock()
	f.facts, f.err = facts, err
	f.mu.Unlock()
}

func tp(t time.Time) *time.Time { return &t }
func sp(s string) *string       { return &s }
func bp(b bool) *bool           { return &b }

// the bench clock is 24 Dec 2026 09:00: "today" is the 24th and the day before the 23rd
func day(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }

func benchFacts() read.Facts {
	return read.Facts{
		Actions: []read.ActionFact{
			{ID: "inv_w1", Correlation: "corr_w1", State: "COMPLETED", RequestedAt: tp(day(24, 8, 0)), UpdatedAt: day(24, 8, 30), Channel: sp("text"), Capability: sp("tst.cap.example_write"), PackVersion: sp("1.0.0"), Mode: sp("GOVERNED"),
				FirstDecisionAt: tp(day(24, 8, 1)), AllowIssuedAt: tp(day(24, 8, 1)), HasGrant: true, Receipts: 1, AllAchieved: bp(true), LatestUnknown: bp(false), FirstAchievedAt: tp(day(24, 8, 20)), Approval: "NONE"},
			{ID: "inv_w2", Correlation: "corr_w2", State: "AWAITING_CONFIRMATION", RequestedAt: tp(day(24, 8, 40)), UpdatedAt: day(24, 8, 45), Channel: sp("text"), Capability: sp("tst.cap.example_write"), PackVersion: sp("1.0.0"), FirstDecisionAt: tp(day(24, 8, 41)), Approval: "WAITING"},
			{ID: "inv_w3", Correlation: "corr_w3", State: "REJECTED", RequestedAt: tp(day(23, 8, 0)), UpdatedAt: day(23, 8, 5), Channel: sp("text"), PackVersion: sp("1.0.0"), FirstDecisionAt: tp(day(23, 8, 1)), Approval: "NONE"},
		},
		Decisions: []read.DecisionFact{
			{ID: "dec_w1", Correlation: "corr_w1", CreatedAt: day(24, 8, 1), Outcome: "ALLOW", Capability: sp("tst.cap.example_write"), Channel: sp("text"), PackVersion: sp("1.0.0"), Mode: sp("GOVERNED")},
			{ID: "dec_w3", Correlation: "corr_w3", CreatedAt: day(23, 8, 1), Outcome: "REJECT", Reasons: []string{"demo.reason.stale", "STALE_EVIDENCE"}, Channel: sp("text"), PackVersion: sp("1.0.0")},
		},
		Receipts:  []read.ReceiptFact{{ID: "rcp_w1", State: "ACKNOWLEDGED", Action: "X", DispatchedAt: day(24, 8, 10), LatestVerdict: sp("ACHIEVED"), LatestVerifiedAt: tp(day(24, 8, 20)), Capability: sp("tst.cap.example_write"), Channel: sp("text"), PackVersion: sp("1.0.0"), Mode: sp("GOVERNED")}},
		Approvals: []read.ApprovalFact{{ID: "cfr_wait01", RequestedAt: day(24, 8, 42), ExpiresAt: day(24, 12, 0), State: "WAITING", Capability: "tst.cap.example_write", Channel: sp("text"), PackVersion: sp("1.0.0")}},
		Exposure:  []read.ExposureFact{{Unit: "USD", Magnitude: 1500, AchievedAt: tp(day(24, 8, 20)), Capability: sp("tst.cap.example_write"), Channel: sp("text"), Pack: sp("1.0.0"), Mode: sp("GOVERNED")}},
		Limits:    []read.LimitFact{{Unit: "USD", Limit: 100000}},
		Versions:  []read.VersionFact{{At: day(23, 8, 30), Kind: "POLICY"}},
	}
}

func analyticsRig(t *testing.T) (*rig, *fakeFacts, *fakeOps) {
	t.Helper()
	ops, rd := newOps(), newReads()
	ff := &fakeFacts{}
	ff.set(benchFacts(), nil)
	defs, err := definitions.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := newRigWith(t, rigOpts{actions: true, ops: ops, reads: rd, mutate: func(c *web.Config) { c.Analytics, c.Definitions = ff, defs }})
	r.handoffs.set(page(), 2)
	return r, ff, ops
}

func TestTheDashboardIsTheFactsOfTheWindowCountedAndExactlyItsContract(t *testing.T) { // REQ-UI-003, A1901 item 1
	r, ff, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/dashboard")
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", res.StatusCode, res.Header, res.Body)
	}
	d := decode[contracts.ConsoleDashboardV1](t, res.Body)
	if string(d.Period.Label) != "Today" || d.Period.From != "2026-12-24T00:00:00Z" || d.Period.PreviousFrom != "2026-12-23T00:00:00Z" {
		t.Errorf("period %+v", d.Period)
	}
	if len(ff.calls) != 1 || !ff.calls[0].from.Equal(day(23, 0, 0)) || !ff.calls[0].to.Equal(day(25, 0, 0)) || !ff.calls[0].asOf.Equal(t0) {
		t.Errorf("the facts were read for %+v: the window is the previous period and today, at the bench clock", ff.calls)
	}
	if d.Today.Requests.Current.Value == nil || *d.Today.Requests.Current.Value != 2 || *d.Today.Requests.Previous.Value != 1 || d.Today.Requests.Change != "Up 1" {
		t.Errorf("requests %+v", d.Today.Requests)
	}
	if d.NeedsAttention.ApprovalsWaiting.Value == nil || *d.NeedsAttention.ApprovalsWaiting.Value != 1 || len(d.NeedsAttention.Approvals) != 1 || string(d.NeedsAttention.Approvals[0].RequestRef) != "••••it01" {
		t.Errorf("approvals waiting %+v %+v", d.NeedsAttention.ApprovalsWaiting, d.NeedsAttention.Approvals)
	}
	if d.NeedsAttention.HandoffsWaiting.Value == nil || *d.NeedsAttention.HandoffsWaiting.Value != 2 {
		t.Errorf("handoffs waiting: the number the handoff list reads, %+v", d.NeedsAttention.HandoffsWaiting)
	}
	for _, tile := range []contracts.ConsoleMeasureV1Measure{d.Safety.FalseSuccess, d.Safety.DuplicateEffect, d.Safety.UnsafeAction, d.Safety.ProhibitedExecuted, d.Safety.RecordBreak, d.NeedsAttention.OpenAlerts} {
		if tile.Status != contracts.ConsoleMeasureV1StatusNOSOURCE || tile.Value != nil || tile.Text != "No source" || tile.Why == nil {
			t.Errorf("a safety tile %+v", tile)
		}
	}
	if d.Capabilities.Status != contracts.ConsoleMeasureV1StatusVALUE || len(d.Capabilities.Rows) != 1 || string(d.Capabilities.Rows[0].Label) != "Shadow" {
		t.Errorf("capabilities by mode (from the control service's facts): %+v", d.Capabilities)
	}
	if d.KillSwitch.On {
		t.Error("the kill switch is shown as the shell reads it")
	}
}

func TestTheAnalyticsDefaultsToSevenDaysAndEchoesTheFiltersItApplied(t *testing.T) {
	r, ff, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	a := decode[contracts.ConsoleAnalyticsV1](t, b.get("/console/v1/analytics").Body)
	if a.Filters.Period != contracts.ConsoleAnalyticsV1FiltersPeriodLAST7DAYS || a.Comparison.Basis != "Compared with the same part of the previous period" || a.Period.From != "2026-12-18T00:00:00Z" {
		t.Errorf("%+v %+v %+v", a.Filters, a.Comparison, a.Period)
	}
	if !ff.calls[0].from.Equal(day(11, 0, 0)) || !ff.calls[0].to.Equal(day(25, 0, 0)) {
		t.Errorf("window %+v: the previous seven days and the seven", ff.calls[0])
	}
	f := decode[contracts.ConsoleAnalyticsV1](t, b.get("/console/v1/analytics?period=TODAY&capability=tst.cap.example_write&channel=text&mode=GOVERNED&pack_version=1.0.0").Body)
	if f.Filters.Period != contracts.ConsoleAnalyticsV1FiltersPeriodTODAY || f.Filters.Capability == nil || *f.Filters.Capability != "tst.cap.example_write" || f.Filters.Mode == nil || *f.Filters.Mode != "GOVERNED" || f.Filters.PackVersion == nil {
		t.Errorf("filters %+v", f.Filters)
	}
	if f.Volume.Requests.Current.Value == nil || *f.Volume.Requests.Current.Value != 1 { // w2 has no mode: a mode filter leaves it out
		t.Errorf("requests under the filters: %+v", f.Volume.Requests)
	}
	if f.Value.Status != contracts.ConsoleMeasureV1StatusVALUE || len(f.Value.Rows) != 1 || f.Value.Rows[0].Currency != "USD" {
		t.Errorf("value %+v", f.Value)
	}
}

func TestOnlyOpsAndAuditReadTheseScreensAndEveryoneElseGetsTheOneAnswer(t *testing.T) { // design note 7.3
	r, _, _ := analyticsRig(t)
	ref := r.browser().get("/console/v1/nothing-here").Body
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics/export.csv", "/console/v1/definitions"} {
		for person, want := range map[string]int{"ops-person": 200, "audit-person": 200, "approver-person": 404} {
			b := r.browser()
			b.signIn(person)
			res := b.get(path)
			if res.StatusCode != want || (want == 404 && norm(res.Body) != norm(ref)) {
				t.Errorf("%s %s: %d %s", person, path, res.StatusCode, res.Body)
			}
		}
		if res := r.browser().get(path); res.StatusCode != 401 {
			t.Errorf("%s with no session: %d", path, res.StatusCode)
		}
	}
}

func TestTheQueryIsClosedAndAnythingElseIsRefusedBeforeTheDatabaseIsAsked(t *testing.T) {
	r, ff, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	for name, q := range map[string]string{
		"an unknown member":                  "?widget=inv_w1",
		"a period of days":                   "?period=LAST_9_DAYS",
		"a lower-case period":                "?period=today",
		"a period twice":                     "?period=TODAY&period=LAST_7_DAYS",
		"a capability that is not a pack id": "?capability=DROP%20TABLE",
		"a mode of another kind":             "?mode=CHAOS",
		"a channel product":                  "?channel=chatapp",
		"a reason with a dot":                "?reason=tru.reason.x",
		"a pack version with a card number":  "?pack_version=4111%201111%201111%201111",
		"an empty value":                     "?channel=",
		"a long value":                       "?pack_version=" + strings.Repeat("a", 200),
	} {
		res := b.get("/console/v1/analytics" + q)
		if res.StatusCode != 400 || !strings.Contains(res.Body, "INPUT_INVALID") || strings.Contains(res.Body, "DROP") || strings.Contains(res.Body, "4111") {
			t.Errorf("%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
	if len(ff.calls) != 0 {
		t.Errorf("the database was asked %d times for a request that was refused", len(ff.calls))
	}
	if res := b.get("/console/v1/dashboard?period=TODAY"); res.StatusCode != 400 {
		t.Errorf("the dashboard takes no query: %d", res.StatusCode)
	}
}

func TestNoRouteOfThemWritesAnything(t *testing.T) { // A1904: read only
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics/export.csv", "/console/v1/definitions"} {
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			res := b.do(m, path, map[string]string{"X-Noema-CSRF": b.csrf(), "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}, "{}")
			if res.StatusCode != 404 {
				t.Errorf("%s %s: %d", m, path, res.StatusCode)
			}
		}
	}
}

func TestWhenTheDatabaseDoesNotAnswerThereIsNoFigureAndNoGuess(t *testing.T) { // A1903
	r, ff, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	for name, err := range map[string]error{"down": errors.New("secret driver text"), "too many rows": read.ErrTooManyRows} {
		ff.set(benchFacts(), err)
		for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics/export.csv"} {
			res := b.get(path)
			if res.StatusCode != 503 || !strings.Contains(res.Body, "DEPENDENCY_UNAVAILABLE") || strings.Contains(res.Body, "secret") || strings.Contains(res.Body, "metric_id") {
				t.Errorf("%s %s: %d %s", name, path, res.StatusCode, res.Body)
			}
		}
	}
	if strings.Contains(r.logs.String(), "secret driver text") {
		t.Error("a driver message reached the log")
	}
}

func TestWhatCannotBeReadIsNoSourceNotZero(t *testing.T) { // A1903
	r, _, ops := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	ops.fErr = errors.New("control service down")
	d := decode[contracts.ConsoleDashboardV1](t, b.get("/console/v1/dashboard").Body)
	if d.Capabilities.Status != contracts.ConsoleMeasureV1StatusNOSOURCE || d.Connectors.Qualification.Status != contracts.ConsoleMeasureV1StatusNOSOURCE || len(d.Capabilities.Rows) != 0 {
		t.Errorf("the control service did not answer: %+v %+v", d.Capabilities, d.Connectors.Qualification)
	}
	r.handoffs.countErr = errors.New("x")
	d = decode[contracts.ConsoleDashboardV1](t, b.get("/console/v1/dashboard").Body)
	if d.NeedsAttention.HandoffsWaiting.Status != contracts.ConsoleMeasureV1StatusNOSOURCE || d.NeedsAttention.HandoffsWaiting.Value != nil {
		t.Errorf("the handoff count could not be read: %+v", d.NeedsAttention.HandoffsWaiting)
	}
}

func TestEveryFigureNamesAMetricTheDefinitionsDefine(t *testing.T) { // A1903
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	defs := decode[contracts.ConsoleDefinitionsV1](t, b.get("/console/v1/definitions").Body)
	known := map[string]bool{}
	for _, it := range defs.Items {
		known[string(it.MetricId)] = true
		if strings.ContainsAny(string(it.Definition), "_") {
			t.Errorf("the definition of %s holds an internal name: %q", it.MetricId, it.Definition)
		}
	}
	idRe := regexp.MustCompile(`"(?:exposure_)?metric_id":"([^"]+)"`)
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics"} {
		body := b.get(path).Body
		ids := idRe.FindAllStringSubmatch(body, -1)
		if len(ids) < 20 {
			t.Fatalf("%s names %d metrics", path, len(ids))
		}
		for _, m := range ids {
			if !known[m[1]] {
				t.Errorf("%s: %s is not defined", path, m[1])
			}
		}
	}
}

func TestTheExportIsAggregatesOnlyWithItsDefinitionsAndCannotBeUsedToInjectAFormula(t *testing.T) {
	r, ff, _ := analyticsRig(t)
	facts := benchFacts()
	facts.Actions[0].Capability = sp("=cmd|' /C calc'!A0") // never a pack id in a real run; the cell must still be inert
	facts.Decisions[0].Capability = facts.Actions[0].Capability
	ff.set(facts, nil)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/analytics/export.csv?period=LAST_7_DAYS")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") || !strings.Contains(res.Header.Get("Content-Disposition"), "attachment") || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	for _, banned := range []string{"inv_", "corr_", "cfr_", "rcp_", "dec_", "usr_", "prn_", "hof_", "operator:", "Bearer", "token"} {
		if strings.Contains(res.Body, banned) {
			t.Errorf("the export holds %q: it is aggregates only", banned)
		}
	}
	rows, err := csv.NewReader(strings.NewReader(stripComments(res.Body))).ReadAll()
	if err != nil || len(rows) < 10 {
		t.Fatalf("not a csv: %v (%d rows)", err, len(rows))
	}
	if !strings.HasPrefix(res.Body, "# Decurrent console analytics export") || !strings.Contains(res.Body, "# aggregates only") || !strings.Contains(res.Body, "# metric_id,name,definition") {
		t.Errorf("the header block: %q", res.Body[:min(len(res.Body), 400)])
	}
	if !regexp.MustCompile(`(?m)^# dash\.requests,Requests,`).MatchString(res.Body) {
		t.Error("the definition of a metric the export holds is in its header block")
	}
	for _, row := range rows {
		for _, cell := range row {
			if cell != "" && strings.ContainsAny(cell[:1], "=+-@\t\r") && !regexp.MustCompile(`^-?[0-9][0-9,]*$`).MatchString(cell) {
				t.Errorf("a cell that a spreadsheet would run as a formula: %q", cell)
			}
		}
	}
	if !strings.Contains(res.Body, "'=cmd") && strings.Contains(res.Body, "=cmd") {
		t.Error("the formula-looking label was not made inert")
	}
	// the numbers are the page's numbers
	a := decode[contracts.ConsoleAnalyticsV1](t, b.get("/console/v1/analytics?period=LAST_7_DAYS").Body)
	want := "ana.how_ended"
	found := false
	for _, row := range rows {
		if len(row) > 2 && row[0] == want {
			found = true
		}
	}
	if !found || a.Volume.HowEnded.Total == nil {
		t.Errorf("how ended is in the export: found=%v", found)
	}
}

func stripComments(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestTheExportFollowsTheSameFiltersAndRefusesTheSameQueries(t *testing.T) {
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	if res := b.get("/console/v1/analytics/export.csv?period=NEVER"); res.StatusCode != 400 {
		t.Errorf("a bad period: %d", res.StatusCode)
	}
	res := b.get("/console/v1/analytics/export.csv?period=TODAY&channel=proposal")
	if res.StatusCode != 200 || !strings.Contains(res.Body, "# filters: period=TODAY, channel=proposal") {
		t.Errorf("%d %q", res.StatusCode, res.Body[:min(len(res.Body), 300)])
	}
}

func TestNoTokenCookieOrTenantIsInAnyBodyOrHeaderOfThese(t *testing.T) {
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics/export.csv", "/console/v1/definitions"} {
		res := b.get(path)
		blob := res.Body + headerText(res)
		for _, banned := range []string{"__Host-", "Set-Cookie", tenant, "id_token", "access_token", "Bearer"} {
			if strings.Contains(blob, banned) {
				t.Errorf("%s holds %q", path, banned)
			}
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: strict headers missing", path)
		}
	}
}

func TestABackgroundPollOfTheDashboardIsNotUse(t *testing.T) {
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	r.clk.Add(idle - time.Minute)
	if res := b.do("GET", "/console/v1/dashboard", map[string]string{"X-Noema-Background": "poll"}, ""); res.StatusCode != 200 {
		t.Fatalf("%d", res.StatusCode)
	}
	r.clk.Add(2 * time.Minute) // past the idle end of the last real use
	if res := b.get("/console/v1/dashboard"); res.StatusCode != 401 {
		t.Errorf("an open page kept the session alive: %d", res.StatusCode)
	}
}

func TestWithoutTheAnalyticsSourceTheRoutesAreTheOneNotFound(t *testing.T) {
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics/export.csv", "/console/v1/definitions"} {
		if res := b.get(path); res.StatusCode != 404 {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
}

func TestTheAnalyticsSourceAndTheDefinitionsAreGivenTogetherOrNotAtAll(t *testing.T) {
	var cfg web.Config
	newRigWith(t, rigOpts{mutate: func(c *web.Config) { cfg = *c }})
	defs, err := definitions.Load()
	if err != nil {
		t.Fatal(err)
	}
	only := cfg
	only.Analytics = &fakeFacts{}
	if _, err := web.New(only); err == nil {
		t.Error("a source with no definitions was accepted: a figure would link to nothing")
	}
	only = cfg
	only.Definitions = defs
	if _, err := web.New(only); err == nil {
		t.Error("definitions with no source were accepted")
	}
	both := cfg
	both.Analytics, both.Definitions = &fakeFacts{}, defs
	if _, err := web.New(both); err != nil {
		t.Errorf("both given: %v", err)
	}
}

// the generated Go types check the shape of a body, not the length or the pattern of a text: so every text member of what the routes send is held to the contract's types here (1 to the maximum characters,
// and no run of five digits of any script joined by separators: AGENT-13).
var runOfFive = regexp.MustCompile(`\p{Nd}(?:[\t\n\f\r \x0b\x1c-\x1f\x{85}\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\x{2212}\x{b7}\x{30fb}\x{ff0e}\x{ff0f}\x{ff1a}\x{ff3f}]*\p{Nd}){4}`)

var maxText = map[string]int{"text": 80, "name": 80, "label": 80, "unit": 80, "change": 80, "share": 80, "basis": 80, "section": 80, "expires_in": 80, "action": 80, "why": 200, "clock_note": 200, "other_units": 200, "definition": 200}

func textsOk(t *testing.T, where string, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if s, ok := y.(string); ok {
				if max, isText := maxText[k]; isText && (len([]rune(s)) < 1 || len([]rune(s)) > max || runOfFive.MatchString(s)) {
					t.Errorf("%s/%s is %q", where, k, s)
				}
				continue
			}
			textsOk(t, where+"/"+k, y)
		}
	case []any:
		for i, y := range x {
			textsOk(t, fmt.Sprintf("%s/%d", where, i), y)
		}
	}
}

func TestEveryTextOfTheseBodiesIsInTheContractsTypes(t *testing.T) {
	r, _, _ := analyticsRig(t)
	b := signedIn(t, r, "ops-person")
	for _, path := range []string{"/console/v1/dashboard", "/console/v1/analytics", "/console/v1/analytics?period=LAST_30_DAYS&channel=text", "/console/v1/definitions"} {
		var v any
		if err := json.Unmarshal([]byte(b.get(path).Body), &v); err != nil {
			t.Fatal(err)
		}
		textsOk(t, path, v)
	}
}
