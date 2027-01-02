package web_test

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-AUD-003; INV-12, INV-16, AGENT-13, AGENT-21; A1901 to A1906): the System health screen. Eight sections, each tied to one
// metric of docs/design/console-metrics.v1.json; five of them say `No source` and hold no number, time or row; an empty source says `No data`, never a zero; an acknowledged write is never called verified;
// no key id, public key, tenant or person reaches the page; a wrong role and a missing session get one answer; a read that fails shows nothing of an earlier read. The database half (the real reads,
// another tenant) is console/read's and platform/db's tests. SYNTHETIC throughout.

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type fakeHealth struct {
	mu    sync.Mutex
	val   read.Health
	err   error
	calls int
	limit int
}

func (f *fakeHealth) Health(_ context.Context, clk clock.Clock, limit int) (read.Health, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.limit = limit
	v := f.val
	v.AsOf = clk.Now().UTC()
	return v, f.err
}

func (f *fakeHealth) set(h read.Health, err error) {
	f.mu.Lock()
	f.val, f.err = h, err
	f.mu.Unlock()
}

func (f *fakeHealth) count() int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }

func healthRig(t *testing.T) (*rig, *fakeHealth) {
	t.Helper()
	fh := &fakeHealth{}
	r := newRigWith(t, rigOpts{mutate: func(c *web.Config) { c.Health = fh }})
	return r, fh
}

func ts(s string) *time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &v
}

func fullHealth() read.Health {
	return read.Health{
		Connectors: []read.HealthConnector{
			{Connector: "bench-conn", Command: "demo.cap.other", Tier: "B", QualifiedAt: *ts("2026-11-02T08:00:00Z"), ValidUntil: *ts("2026-12-02T08:00:00Z")},
			{Connector: "bench-conn", Command: "demo.cap.write", Tier: "A", QualifiedAt: *ts("2026-12-20T08:00:00Z"), ValidUntil: *ts("2027-01-20T08:00:00Z")},
		},
		Acknowledged: ts("2026-12-24T08:41:00Z"),
		Failovers:    &read.HealthFailovers{Total: 12345, Latest: *ts("2026-12-23T14:02:00Z")},
		Keys: []read.HealthKey{
			{Identity: "core-execution", ActiveSince: ts("2026-11-01T00:00:00Z"), Retired: 1},
			{Identity: "core-outcome", Revoked: 1},
		},
	}
}

func getHealth(t *testing.T, b *browser) (contracts.ConsoleHealthV1, string) {
	t.Helper()
	res := b.get("/console/v1/health")
	if res.StatusCode != 200 {
		t.Fatalf("health: %d %s", res.StatusCode, res.Body)
	}
	return decode[contracts.ConsoleHealthV1](t, res.Body), res.Body
}

func TestTheHealthScreenHasEightSectionsEachTiedToOneMetricOfTheDefinitionsFile(t *testing.T) { // A1903: ONE definitions file
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	got := map[string]string{
		h.Connectors.MetricId: string(h.Connectors.Title), h.AiProviders.MetricId: string(h.AiProviders.Title), h.VoiceProviders.MetricId: string(h.VoiceProviders.Title),
		h.DeliveryChannels.MetricId: string(h.DeliveryChannels.Title), h.RecordVerification.MetricId: string(h.RecordVerification.Title), h.Anchoring.MetricId: string(h.Anchoring.Title),
		h.Keys.MetricId: string(h.Keys.Title), h.Alerts.MetricId: string(h.Alerts.Title),
	}
	raw, err := os.ReadFile("../../../../docs/design/console-metrics.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Metrics []struct{ ID, Name, Group, Computability string } `json:"metrics"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	health := map[string][2]string{}
	for _, m := range file.Metrics {
		if m.Group == "health" {
			health[m.ID] = [2]string{m.Name, m.Computability}
		}
	}
	if len(got) != 8 || len(health) != 8 {
		t.Fatalf("sections %d, metrics %d", len(got), len(health))
	}
	for id, title := range got {
		m, ok := health[id]
		if !ok || m[0] != title {
			t.Errorf("section %q titled %q: the definitions file has %v", id, title, m)
		}
	}
	noSource := map[string]string{h.VoiceProviders.MetricId: string(h.VoiceProviders.Status), h.DeliveryChannels.MetricId: string(h.DeliveryChannels.Status), h.RecordVerification.MetricId: string(h.RecordVerification.Status),
		h.Anchoring.MetricId: string(h.Anchoring.Status), h.Alerts.MetricId: string(h.Alerts.Status)}
	for id, m := range health {
		if m[1] == "NOT_COMPUTABLE" && noSource[id] != "NO_SOURCE" {
			t.Errorf("%s is NOT_COMPUTABLE in the definitions file and the page says %q", id, noSource[id])
		}
	}
}

func TestAConnectorIsQualifiedUntilItsWindowEndsAndExpiredAfterAndThePageNeverCallsItVerified(t *testing.T) { // AGENT-21
	r, fh := healthRig(t)
	v := fullHealth()
	fh.set(v, nil)
	b := signedIn(t, r, "ops-person")
	h, body := getHealth(t, b)
	c := h.Connectors
	if c.Status != "SHOWN" || c.Source != "STORED_RECORDS" || len(c.Items) != 2 {
		t.Fatalf("%+v", c)
	}
	if c.Items[0].Qualification != "EXPIRED" || c.Items[0].Tier != "B" || c.Items[1].Qualification != "QUALIFIED" || c.Items[1].Tier != "A" {
		t.Errorf("items %+v", c.Items)
	}
	if c.Items[1].ConnectorLabel != "bench-conn" || c.Items[1].CommandLabel != "demo cap write" {
		t.Errorf("labels %q %q: a command is shown as words, with no dot or underscore", c.Items[1].ConnectorLabel, c.Items[1].CommandLabel)
	}
	// the window ends exactly at as_of: expired (the tier gate asks Before(valid_until))
	v.Connectors[1].ValidUntil = t0
	fh.set(v, nil)
	if h, _ := getHealth(t, b); h.Connectors.Items[1].Qualification != "EXPIRED" {
		t.Errorf("a window that ends at as_of is %q", h.Connectors.Items[1].Qualification)
	}
	if c.LastAcknowledged.Status != "SHOWN" || c.LastAcknowledged.At == nil || string(*c.LastAcknowledged.At) != "2026-12-24T08:41:00Z" {
		t.Errorf("last acknowledged %+v", c.LastAcknowledged)
	}
	for _, w := range []string{"verified outcome", "succeeded", "success", "resolved"} {
		if strings.Contains(strings.ToLower(body), w) {
			t.Errorf("the page says %q of an acknowledged write (AGENT-21: an acknowledgement is not an outcome)", w)
		}
	}
	if !strings.Contains(string(c.LastAcknowledged.Text), "not the same as verified") {
		t.Errorf("an acknowledged write must be said not to be a verified outcome: %q", c.LastAcknowledged.Text)
	}
	if c.Circuit.Status != "NO_SOURCE" || c.Circuit.Source != "NONE" {
		t.Errorf("circuit %+v: the circuit state has no source (CAP-01)", c.Circuit)
	}
	if strings.Contains(body, "record_sha256") || strings.Contains(body, `"record"`) {
		t.Errorf("an internal member reached the page: %s", body)
	}
	if !strings.Contains(string(c.Text), "does not check the signature") {
		t.Errorf("the page must say that it does not check the signature of a record: %q", c.Text)
	}
}

func TestNothingStoredSaysNoDataAndNeverZeroOrAnInventedTime(t *testing.T) { // A1903
	r, fh := healthRig(t)
	fh.set(read.Health{}, nil)
	h, body := getHealth(t, signedIn(t, r, "ops-person"))
	if h.Connectors.Status != "NO_DATA" || len(h.Connectors.Items) != 0 || h.Connectors.LastAcknowledged.Status != "NO_DATA" || h.Connectors.LastAcknowledged.At != nil {
		t.Errorf("connectors %+v", h.Connectors)
	}
	f := h.AiProviders.Failovers
	if f.Status != "NO_DATA" || f.RecordedTotal != nil || f.LatestAt != nil {
		t.Errorf("failovers %+v: no failover is NO_DATA with no number and no time", f)
	}
	if h.Keys.Status != "NO_DATA" || len(h.Keys.Items) != 0 {
		t.Errorf("keys %+v", h.Keys)
	}
	for _, bad := range []string{`"recorded_total":0`, `"retired":0,"revoked":0` + "}]"} {
		if strings.Contains(body, bad) {
			t.Errorf("a zero it did not read: %s", bad)
		}
	}
}

func TestTheFiveSectionsWithNoSourceSayNoSourceAndHoldNothingElse(t *testing.T) { // A1903
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	h, body := getHealth(t, signedIn(t, r, "ops-person"))
	for name, s := range map[string]struct{ status, source string }{
		"voice": {string(h.VoiceProviders.Status), h.VoiceProviders.Source}, "delivery": {string(h.DeliveryChannels.Status), h.DeliveryChannels.Source},
		"verification": {string(h.RecordVerification.Status), h.RecordVerification.Source}, "anchoring": {string(h.Anchoring.Status), h.Anchoring.Source},
		"alerts":       {string(h.Alerts.Status), h.Alerts.Source},
		"availability": {string(h.AiProviders.Availability.Status), h.AiProviders.Availability.Source}, "other keys": {string(h.Keys.OtherKeys.Status), h.Keys.OtherKeys.Source},
	} {
		if s.status != "NO_SOURCE" || s.source != "NONE" {
			t.Errorf("%s: %+v", name, s)
		}
	}
	var m map[string]map[string]any
	_ = json.Unmarshal([]byte(body), &m)
	for _, name := range []string{"voice_providers", "delivery_channels", "record_verification", "anchoring", "alerts"} {
		if len(m[name]) != 6 {
			t.Errorf("%s has members %v: a section with no source holds its words only", name, m[name])
		}
	}
}

func TestTheFailoverCountIsAnIntegerAndTheTextHoldsNoDigitRun(t *testing.T) { // AGENT-13
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil) // 12345 failovers: five digits
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	f := h.AiProviders.Failovers
	if f.Status != "SHOWN" || f.RecordedTotal == nil || *f.RecordedTotal != 12345 || f.LatestAt == nil || string(*f.LatestAt) != "2026-12-23T14:02:00Z" || f.Source != "STORED_RECORDS" {
		t.Errorf("failovers %+v", f)
	}
	if regexp.MustCompile(`[0-9]{5}`).MatchString(string(f.Text)) {
		t.Errorf("a count is in free text: %q", f.Text)
	}
}

func TestEachSigningIdentityShowsItsStateAgeAndCountsAndNoKeyIdOrPublicKey(t *testing.T) { // health.key_status
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	h, body := getHealth(t, signedIn(t, r, "audit-person"))
	k := h.Keys
	if k.Status != "SHOWN" || len(k.Items) != 2 {
		t.Fatalf("%+v", k)
	}
	a, o := k.Items[0], k.Items[1]
	if a.IdentityLabel != "Core execution" || a.State != "ACTIVE" || a.ActiveSince == nil || a.Age == nil || a.Age.Text != "53 days" || a.Retired != 1 || a.Revoked != 0 {
		t.Errorf("active identity %+v (age %+v)", a, a.Age)
	}
	if o.IdentityLabel != "Core outcome" || o.State != "NO_ACTIVE_KEY" || o.ActiveSince != nil || o.Age != nil || o.Revoked != 1 {
		t.Errorf("no active key %+v: a revoked key is never shown as active", o)
	}
	for _, bad := range []string{"ed25519", "key_id", "public_key", "sig_", "core-execution", "core-outcome"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Errorf("the page carries %q", bad)
		}
	}
	if k.OtherKeys.Status != "NO_SOURCE" {
		t.Errorf("the keys that sign grants and decisions have no record: %+v", k.OtherKeys)
	}
}

func TestOpsAndAuditReadHealthAndAnApproverGetsTheAnswerOfAnUnknownRouteAndReadsNothing(t *testing.T) {
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	for _, p := range []string{"ops-person", "audit-person"} {
		if res := signedIn(t, r, p).get("/console/v1/health"); res.StatusCode != 200 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
	before := fh.count()
	ap := signedIn(t, r, "approver-person")
	a := ap.get("/console/v1/health")
	unknown := ap.get("/console/v1/nothing-here")
	if a.StatusCode != 404 || stripCorrelation(a.Body) != stripCorrelation(unknown.Body) {
		t.Errorf("an approver: %d %s, want the answer of an unknown route: %d %s", a.StatusCode, a.Body, unknown.StatusCode, unknown.Body)
	}
	if fh.count() != before {
		t.Error("an approver's request read the database")
	}
	if res := r.browser().get("/console/v1/health"); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
}

func TestHealthIsReadOnlyAndTakesNoQuery(t *testing.T) { // INV-12: no tenant, no filter, no write
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	b := signedIn(t, r, "ops-person")
	n := fh.count()
	for _, q := range []string{"?tenant=ten_other1", "?x=1", "?filter=ALL", "?limit=5"} {
		if res := b.get("/console/v1/health" + q); res.StatusCode != 400 {
			t.Errorf("%s: %d, want 400", q, res.StatusCode)
		}
	}
	if fh.count() != n {
		t.Error("an invalid query reached the database")
	}
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		res := b.do(m, "/console/v1/health", map[string]string{"Content-Type": "application/json", "X-Noema-CSRF": "x", "Origin": r.srv.URL}, "{}")
		if res.StatusCode != 404 {
			t.Errorf("%s: %d, want the one 404", m, res.StatusCode)
		}
	}
}

func TestTheBoundIsThePageSizeMaximumOfTheEnterprise(t *testing.T) { // AGENT-16: no number invented here
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	getHealth(t, signedIn(t, r, "ops-person"))
	if fh.limit != 50 {
		t.Errorf("the read was bounded at %d, want the configured page size maximum 50", fh.limit)
	}
}

func TestADatabaseThatDoesNotAnswerIsOneUnavailableAndNothingOfAnEarlierReadIsShown(t *testing.T) {
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	b := signedIn(t, r, "ops-person")
	getHealth(t, b)
	fh.set(read.Health{}, read.ErrUnavailable)
	res := b.get("/console/v1/health")
	if res.StatusCode != 503 || strings.Contains(res.Body, "bench-conn") || !strings.Contains(res.Body, "DEPENDENCY_UNAVAILABLE") || strings.Contains(strings.ToLower(res.Body), "database") {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
	if strings.Contains(r.logs.String(), "bench-conn") {
		t.Error("a connector name is in the log")
	}
}

func TestARowThePageCannotShowIsNeverDroppedTheWholeScreenIsUnavailable(t *testing.T) { // AGENT-13
	for name, mut := range map[string]func(*read.Health){
		"a connector with a run of five digits": func(h *read.Health) { h.Connectors[0].Connector = "conn-12345" },
		"a command that is not words":           func(h *read.Health) { h.Connectors[0].Command = "" },
		"a tier that is not A B or C":           func(h *read.Health) { h.Connectors[0].Tier = "D" },
		"an identity that is not a label":       func(h *read.Health) { h.Keys[0].Identity = "Core Execution 98765" },
		"a window that ends before it begins":   func(h *read.Health) { h.Connectors[0].ValidUntil = h.Connectors[0].QualifiedAt.Add(-time.Hour) },
		"a failover count of zero with a time": func(h *read.Health) {
			h.Failovers = &read.HealthFailovers{Total: 0, Latest: *ts("2026-12-23T14:02:00Z")}
		},
		"a negative count of retired keys": func(h *read.Health) { h.Keys[0].Retired = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			r, fh := healthRig(t)
			v := fullHealth()
			mut(&v)
			fh.set(v, nil)
			res := signedIn(t, r, "ops-person").get("/console/v1/health")
			if res.StatusCode != 503 || strings.Contains(res.Body, "conn-") || strings.Contains(res.Body, "98765") {
				t.Errorf("%d %s", res.StatusCode, res.Body)
			}
		})
	}
}

func TestTheKillSwitchAndTheTimeAreOfTheSameReadAndTheVersionChangesWithWhatIsShown(t *testing.T) {
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	b := signedIn(t, r, "ops-person")
	h1, _ := getHealth(t, b)
	h1b, _ := getHealth(t, b)
	if h1.ListVersion != h1b.ListVersion {
		t.Error("the same content has two versions")
	}
	if string(h1.AsOf) != "2026-12-24T09:00:00Z" {
		t.Errorf("as of %s", h1.AsOf)
	}
	v := fullHealth()
	v.Keys[0].Retired = 2
	fh.set(v, nil)
	h2, _ := getHealth(t, b)
	if h2.ListVersion == h1.ListVersion {
		t.Error("a changed key count kept its version")
	}
	r.shell.set(read.Shell{TenantName: "Synthetic bench tenant", Synthetic: true, KillSwitchOn: true, KillSince: ts("2026-12-24T08:50:00Z"), ScopedBrakes: 2}, nil)
	h3, _ := getHealth(t, b)
	if !h3.KillSwitch.On || h3.KillSwitch.Since == nil || string(*h3.KillSwitch.Since) != "2026-12-24T08:50:00Z" || h3.KillSwitch.ScopedBrakes != 2 {
		t.Errorf("kill switch %+v", h3.KillSwitch)
	}
	r.shell.set(read.Shell{}, read.ErrUnavailable)
	if res := b.get("/console/v1/health"); res.StatusCode != 503 {
		t.Errorf("a shell that cannot be read: %d", res.StatusCode)
	}
}

func TestAPollDoesNotSlideTheIdleEndAndNoLogLineHoldsAHealthFact(t *testing.T) {
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	b := signedIn(t, r, "ops-person")
	r.clk.Add(idle - time.Minute)
	if res := b.do("GET", "/console/v1/health", map[string]string{"X-Noema-Background": "poll"}, ""); res.StatusCode != 200 {
		t.Fatalf("poll: %d", res.StatusCode)
	}
	r.clk.Add(2 * time.Minute)
	if res := b.get("/console/v1/health"); res.StatusCode != 401 {
		t.Errorf("a poll slid the idle end: %d", res.StatusCode)
	}
	for _, s := range []string{"bench-conn", "demo.cap", "core-execution"} {
		if strings.Contains(r.logs.String(), s) {
			t.Errorf("the log holds %q", s)
		}
	}
}

func TestWithoutAHealthSourceTheRouteIsTheOne404(t *testing.T) { // AGENT-16: nothing is guessed
	r := newRig(t)
	b := signedIn(t, r, "ops-person")
	res := b.get("/console/v1/health")
	unknown := b.get("/console/v1/nothing-here")
	if res.StatusCode != 404 || stripCorrelation(res.Body) != stripCorrelation(unknown.Body) {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
}
