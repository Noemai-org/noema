package callbacks_test

// ING-23 (the Architect's rulings of 1 Jan 2027, item 3, R16; the Founder's configuration of 2 Jan 2027, R27, R37; REQ-VER-005, REQ-API-006, REQ-SEC-009; INV-30; AGENT-09, AGENT-13,
// AGENT-16). The deliverer of the callback events of a held or handed-off action. At least once; event_id is the deduplication key; nothing is sent before the Record event it reports,
// and only when that event is of the same kind, proposal and correlation as the fact; every value of the schedule is a config field with no default (the tests inject values); the
// signature carries Outcome's own label; a notification never changes an outcome. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/callbacks"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/egress"
)

type fakeRecord struct {
	have map[string]callbacks.RecordedEvent
}

func (r fakeRecord) Event(_ context.Context, id string) (callbacks.RecordedEvent, bool, error) {
	e, ok := r.have[id]
	return e, ok, nil
}

func recorded(kind callbacks.Kind, id string) fakeRecord {
	return fakeRecord{have: map[string]callbacks.RecordedEvent{id: {Kind: kind, TenantID: "ten_SYN0001", ProposalID: "prp_SYN0001", CorrelationID: "corr_SYN0001"}}}
}

type fakeSigner struct {
	mu     sync.Mutex
	labels []string
}

func (s *fakeSigner) Sign(_ context.Context, label string, canonical []byte) (string, string, error) {
	s.mu.Lock()
	s.labels = append(s.labels, label)
	s.mu.Unlock()
	return "outcome.ed25519.1", "c2ln" + string(rune('a'+len(canonical)%20)), nil
}

type fakePoster struct {
	mu      sync.Mutex
	bodies  [][]byte
	tenants []string
	script  []func(ctx context.Context) (int, error)
	active  int
	maxSeen int
	hold    time.Duration
}

func (p *fakePoster) Post(ctx context.Context, tenantID string, body []byte) (int, error) {
	p.mu.Lock()
	p.bodies = append(p.bodies, append([]byte(nil), body...))
	p.tenants = append(p.tenants, tenantID)
	n := len(p.bodies) - 1
	p.active++
	if p.active > p.maxSeen {
		p.maxSeen = p.active
	}
	var f func(ctx context.Context) (int, error)
	if n < len(p.script) {
		f = p.script[n]
	}
	hold := p.hold
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.active--; p.mu.Unlock() }()
	if hold > 0 {
		time.Sleep(hold)
	}
	if f == nil {
		return 200, nil
	}
	return f(ctx)
}

type fakeSent struct {
	mu   sync.Mutex
	done map[string]bool
}

func (l *fakeSent) WasSent(_ context.Context, id string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.done[id], nil
}
func (l *fakeSent) MarkSent(_ context.Context, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.done[id] = true
	return nil
}

type fakeHealth struct {
	mu     sync.Mutex
	bad    map[string]int
	marked []int
}

func (h *fakeHealth) Unhealthy(_ context.Context, tenant string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.bad[tenant]
	return ok, nil
}
func (h *fakeHealth) MarkUnhealthy(_ context.Context, tenant string, status int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bad[tenant] = status
	h.marked = append(h.marked, status)
	return nil
}

var at = time.Date(2027, 1, 2, 9, 48, 36, 0, time.UTC)

func fact(kind callbacks.Kind, rec string) callbacks.Fact {
	f := callbacks.Fact{RecordEventID: rec, Kind: kind, TenantID: "ten_SYN0001", ProposalID: "prp_SYN0001", CorrelationID: "corr_SYN0001", At: at}
	if kind == callbacks.KindHeld {
		f.HoldReason = "AWAITING_AUTHENTICATED_CONFIRMATION"
	}
	return f
}

// rig holds every port of a deliverer. The clock is manual and the jitter is the identity (the whole window), so a test reads the windows the schedule produces and waits for nothing.
type rig struct {
	d      *callbacks.Deliverer
	sent   *fakeSent
	health *fakeHealth
	signer *fakeSigner
	clk    *clock.Manual
	waits  []time.Duration
	mu     sync.Mutex
}

// cfg is a test value of the schedule (SYNTHETIC; the Founder's values arrive through the deployment's configuration, never from this package).
func cfg(attempts int) callbacks.Config {
	return callbacks.Config{Attempts: attempts, FirstDelay: 5 * time.Second, DelayCap: 15 * time.Minute, Timeout: time.Second, TenantConcurrency: 2}
}

func newRig(t *testing.T, rec fakeRecord, p *fakePoster, c callbacks.Config) *rig {
	t.Helper()
	r := &rig{sent: &fakeSent{done: map[string]bool{}}, health: &fakeHealth{bad: map[string]int{}}, signer: &fakeSigner{}, clk: clock.NewManual(at)}
	jitter := func(window time.Duration) time.Duration {
		r.mu.Lock()
		r.waits = append(r.waits, window)
		r.mu.Unlock()
		return window
	}
	d, err := callbacks.New(c, callbacks.Ports{Record: rec, Signer: r.signer, Poster: p, Sent: r.sent, Health: r.health, Clock: r.clk, Jitter: jitter})
	if err != nil {
		t.Fatal(err)
	}
	r.d = d
	return r
}

// REQ-VER-005; INV-30: a notification is never sent before the Record event it reports.
func TestNothingIsSentBeforeItsRecordEvent(t *testing.T) {
	p := &fakePoster{}
	r := newRig(t, fakeRecord{have: map[string]callbacks.RecordedEvent{}}, p, cfg(3))
	_, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_NOTYET1"))
	if !errors.Is(err, callbacks.ErrNotRecorded) {
		t.Fatalf("err = %v, want ErrNotRecorded", err)
	}
	if len(p.bodies) != 0 {
		t.Fatalf("%d posts before the Record event; want none", len(p.bodies))
	}
}

// SR2 (R27 item 3): Recorded must check the event's kind, proposal, correlation and tenant. A held event's id with a "released" fact must not send, nor another proposal's or another tenant's.
func TestTheRecordEventMustBeOfTheFactsKindProposalCorrelationAndTenant(t *testing.T) {
	cases := map[string]func(f *callbacks.Fact){
		"kind":        func(f *callbacks.Fact) { f.Kind = callbacks.KindReleased },
		"proposal":    func(f *callbacks.Fact) { f.ProposalID = "prp_SYN0002" },
		"correlation": func(f *callbacks.Fact) { f.CorrelationID = "corr_SYN0002" },
		"tenant":      func(f *callbacks.Fact) { f.TenantID = "ten_SYN0002" },
	}
	for name, mutate := range cases {
		p := &fakePoster{}
		r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(3))
		f := fact(callbacks.KindHeld, "recev_HELD001")
		mutate(&f)
		if _, err := r.d.Deliver(context.Background(), f); !errors.Is(err, callbacks.ErrRecordMismatch) {
			t.Errorf("%s: err = %v, want ErrRecordMismatch", name, err)
		}
		if len(p.bodies) != 0 {
			t.Errorf("%s: %d posts for a fact its Record event does not carry", name, len(p.bodies))
		}
	}
}

// R37: the signer is handed Outcome's own label, and the body carries the event_id and the occurred_at the signature covers.
func TestTheSignatureIsOverOutcomesOwnLabel(t *testing.T) {
	p := &fakePoster{}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(1))
	if _, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001")); err != nil {
		t.Fatal(err)
	}
	if len(r.signer.labels) != 1 || r.signer.labels[0] != "noema/outcome-updated/v2" || callbacks.SigLabel != "noema/outcome-updated/v2" {
		t.Fatalf("labels = %v, want exactly noema/outcome-updated/v2", r.signer.labels)
	}
	var m map[string]any
	_ = json.Unmarshal(p.bodies[0], &m)
	if m["event_id"] == nil || m["occurred_at"] == nil || m["sig"].(map[string]any)["key_id"] != "outcome.ed25519.1" {
		t.Errorf("body does not carry event_id, occurred_at and the signature: %v", m)
	}
}

// R27 item 2: ten attempts, full jitter inside windows that double from the first delay to the cap; the same bytes on every attempt.
func TestTheScheduleDoublesFromTheFirstDelayToTheCapWithFullJitter(t *testing.T) {
	p := &fakePoster{}
	for i := 0; i < 10; i++ {
		p.script = append(p.script, func(context.Context) (int, error) { return 503, nil })
	}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(10))
	go func() {
		for i := 0; i < 9; i++ {
			for r.clk.Pending() == 0 {
				time.Sleep(time.Millisecond)
			}
			r.clk.Advance(15 * time.Minute)
		}
	}()
	res, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if !errors.Is(err, callbacks.ErrBudgetSpent) || res.Attempts != 10 || len(p.bodies) != 10 {
		t.Fatalf("result %+v, err %v, %d posts; want ten attempts and ErrBudgetSpent", res, err, len(p.bodies))
	}
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 160 * time.Second, 320 * time.Second, 640 * time.Second, 15 * time.Minute}
	if len(r.waits) != len(want) {
		t.Fatalf("windows = %v, want %v", r.waits, want)
	}
	for i, w := range want {
		if r.waits[i] != w {
			t.Errorf("window %d = %v, want %v", i+1, r.waits[i], w)
		}
	}
	for i, b := range p.bodies {
		if string(b) != string(p.bodies[0]) {
			t.Errorf("attempt %d carried other bytes than attempt 1", i+1)
		}
	}
}

// Full jitter: the wait is whatever the jitter source returns inside [0, window]; a source that answers more than the window is clamped, never obeyed.
func TestAJitterAboveItsWindowIsClamped(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return 503, nil }}}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(2))
	d, err := callbacks.New(cfg(2), callbacks.Ports{Record: recorded(callbacks.KindHeld, "recev_HELD001"), Signer: r.signer, Poster: p, Sent: r.sent, Health: r.health, Clock: r.clk,
		Jitter: func(w time.Duration) time.Duration { return w * 100 }})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _, _ = d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001")); close(done) }()
	for r.clk.Pending() == 0 {
		time.Sleep(time.Millisecond)
	}
	r.clk.Advance(5 * time.Second)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a jitter of 100 windows was obeyed: the wait outlasted its 5 s window")
	}
}

// REQ-VER-005: a retry after a timeout carries the same event_id and the same signed bytes.
func TestARetryAfterATimeoutCarriesTheSameEventID(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){
		func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() },
		func(context.Context) (int, error) { return 503, nil },
		func(context.Context) (int, error) { return 200, nil },
	}}
	c := cfg(3)
	c.Timeout = 20 * time.Millisecond
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, c)
	go func() {
		for i := 0; i < 2; i++ {
			for r.clk.Pending() == 0 {
				time.Sleep(time.Millisecond)
			}
			r.clk.Advance(15 * time.Minute)
		}
	}()
	res, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if err != nil || !res.Delivered || res.Attempts != 3 {
		t.Fatalf("result %+v, err %v; want delivered on the third attempt", res, err)
	}
	ids := map[string]bool{}
	for i, b := range p.bodies {
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		ids[m["event_id"].(string)] = true
		if i > 0 && string(b) != string(p.bodies[0]) {
			t.Errorf("attempt %d carried other bytes than attempt 1", i+1)
		}
	}
	if len(ids) != 1 || !ids[res.EventID] {
		t.Errorf("event ids over the attempts: %v, want only %s", ids, res.EventID)
	}
}

// R27 item 2: 408, 429 and 5xx are retried; a 3xx is never followed and counts as a failed attempt; a failed callback never marks the event sent.
func TestRetryableAnswersAreRetriedAndARedirectIsAFailedAttempt(t *testing.T) {
	for _, status := range []int{408, 429, 500, 502, 503, 504, 301, 302, 307, 308} {
		p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return status, nil }}}
		r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(2))
		go func() {
			for r.clk.Pending() == 0 {
				time.Sleep(time.Millisecond)
			}
			r.clk.Advance(15 * time.Minute)
		}()
		res, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
		if err != nil || !res.Delivered || res.Attempts != 2 {
			t.Errorf("status %d: result %+v, err %v; want delivered on the second attempt", status, res, err)
		}
	}
}

// AGENT-16: the budget is a config field; a spent budget ends the delivery, is never exceeded, and a failed callback changes nothing else (INV-30).
func TestTheBudgetIsNeverExceeded(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){
		func(context.Context) (int, error) { return 500, nil }, func(context.Context) (int, error) { return 500, nil }, func(context.Context) (int, error) { return 200, nil },
	}}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(2))
	go func() {
		for r.clk.Pending() == 0 {
			time.Sleep(time.Millisecond)
		}
		r.clk.Advance(15 * time.Minute)
	}()
	res, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if !errors.Is(err, callbacks.ErrBudgetSpent) || res.Delivered || res.Attempts != 2 || len(p.bodies) != 2 {
		t.Fatalf("result %+v, err %v, %d posts; want two attempts and ErrBudgetSpent", res, err, len(p.bodies))
	}
	if r.sent.done[res.EventID] || len(r.health.marked) != 0 {
		t.Error("a failed delivery was marked delivered, or marked the endpoint unhealthy")
	}
}

// R27 item 2: a 401 or a 404 marks the endpoint unhealthy and is not tried again; while it is unhealthy nothing is posted for any event of that tenant.
func TestA401Or404MarksTheEndpointUnhealthyWithoutHammering(t *testing.T) {
	for _, status := range []int{401, 404} {
		p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return status, nil }}}
		rec := recorded(callbacks.KindHeld, "recev_HELD001")
		rec.have["recev_HELD002"] = rec.have["recev_HELD001"]
		r := newRig(t, rec, p, cfg(5))
		_, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
		if !errors.Is(err, callbacks.ErrEndpointUnhealthy) || len(p.bodies) != 1 || len(r.health.marked) != 1 || r.health.marked[0] != status {
			t.Fatalf("status %d: err %v, %d posts, marked %v; want one post, unhealthy", status, err, len(p.bodies), r.health.marked)
		}
		if _, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD002")); !errors.Is(err, callbacks.ErrEndpointUnhealthy) || len(p.bodies) != 1 {
			t.Errorf("status %d: a second event was posted to an unhealthy endpoint (%v, %d posts)", status, err, len(p.bodies))
		}
	}
}

// A 4xx other than 401, 404, 408 and 429 is the receiver's refusal, not a reason to retry; the endpoint stays healthy.
func TestAReceiverRefusalIsNotRetried(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return 400, nil }}}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(5))
	res, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if !errors.Is(err, callbacks.ErrRefused) || res.Delivered || len(p.bodies) != 1 || len(r.health.marked) != 0 {
		t.Fatalf("result %+v, err %v, %d posts; want one attempt and ErrRefused", res, err, len(p.bodies))
	}
}

// An egress refusal (a host that is not registered, a non-public address) is not retried: retrying cannot change it.
func TestAnEgressRefusalIsNotRetried(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return 0, egress.ErrEgressDenied }}}
	r := newRig(t, recorded(callbacks.KindHeld, "recev_HELD001"), p, cfg(5))
	if _, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001")); !errors.Is(err, egress.ErrEgressDenied) || len(p.bodies) != 1 {
		t.Fatalf("err %v, %d posts; want one attempt and the egress refusal", err, len(p.bodies))
	}
}

// R27 item 2: a per-tenant concurrency cap. Five deliveries for one tenant at once never post more than the cap at a time; the port is handed the tenant.
func TestAPerTenantConcurrencyCap(t *testing.T) {
	p := &fakePoster{hold: 30 * time.Millisecond}
	rec := fakeRecord{have: map[string]callbacks.RecordedEvent{}}
	for _, id := range []string{"recev_A1", "recev_A2", "recev_A3", "recev_A4", "recev_A5"} {
		rec.have[id] = callbacks.RecordedEvent{Kind: callbacks.KindHeld, TenantID: "ten_SYN0001", ProposalID: "prp_SYN0001", CorrelationID: "corr_SYN0001"}
	}
	r := newRig(t, rec, p, cfg(1))
	var wg sync.WaitGroup
	for id := range rec.have {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if _, err := r.d.Deliver(context.Background(), fact(callbacks.KindHeld, id)); err != nil {
				t.Error(err)
			}
		}(id)
	}
	wg.Wait()
	if p.maxSeen > 2 || p.maxSeen == 0 {
		t.Fatalf("at most %d posts at once; want 1 or 2 (the cap)", p.maxSeen)
	}
	for _, tn := range p.tenants {
		if tn != "ten_SYN0001" {
			t.Errorf("a post was made for tenant %q", tn)
		}
	}
}

// R16, ruling item 4: a hold that ends at its maximum age produces exactly one expired notice, however often its Record event is offered.
func TestAnExpiredHoldIsNotifiedExactlyOnce(t *testing.T) {
	p := &fakePoster{}
	r := newRig(t, recorded(callbacks.KindExpired, "recev_EXPIR01"), p, cfg(3))
	for i := 0; i < 3; i++ {
		if _, err := r.d.Deliver(context.Background(), fact(callbacks.KindExpired, "recev_EXPIR01")); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.bodies) != 1 {
		t.Fatalf("%d notices for one expired hold; want exactly one", len(p.bodies))
	}
	var m map[string]any
	_ = json.Unmarshal(p.bodies[0], &m)
	if m["event_type"] != "action.hold_expired" {
		t.Errorf("event_type = %v", m["event_type"])
	}
}

// Every body is a valid outcome-updated.v2 of its own shape, signed, with no tenant and no free text.
func TestEveryKindBuildsAValidV2Body(t *testing.T) {
	for _, k := range []callbacks.Kind{callbacks.KindHeld, callbacks.KindReleased, callbacks.KindRefused, callbacks.KindExpired, callbacks.KindHandedOff} {
		p := &fakePoster{}
		r := newRig(t, recorded(k, "recev_X"), p, cfg(1))
		if _, err := r.d.Deliver(context.Background(), fact(k, "recev_X")); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		var v contracts.OutcomeUpdatedV2
		if err := json.Unmarshal(p.bodies[0], &v); err != nil {
			t.Errorf("%s: not a valid outcome-updated.v2: %v\n%s", k, err, p.bodies[0])
		}
		var m map[string]any
		_ = json.Unmarshal(p.bodies[0], &m)
		if _, ok := m["tenant_id"]; ok {
			t.Errorf("%s: carries a tenant", k)
		}
		if m["sig"] == nil {
			t.Errorf("%s: unsigned", k)
		}
	}
}

var digits5 = regexp.MustCompile(`[0-9]{5}`)

// AGENT-09, AGENT-13; ruling item 4: the summary is a fixed template, a hold reason is one word of the list and never prose, and nothing an operator typed can reach it.
func TestTheSummaryIsATemplateAndNeverCarriesReasonText(t *testing.T) {
	for _, k := range []callbacks.Kind{callbacks.KindHeld, callbacks.KindReleased, callbacks.KindRefused, callbacks.KindExpired, callbacks.KindHandedOff} {
		s, err := callbacks.Summary(k, "OPERATOR_STOP")
		if err != nil || s == "" || len(s) > 500 || digits5.MatchString(s) {
			t.Errorf("%s: %q, %v", k, s, err)
		}
		if strings.Contains(s, "OPERATOR_STOP") {
			t.Errorf("%s: the summary names the reason word %q", k, s)
		}
	}
	if _, err := callbacks.Summary(callbacks.KindHeld, "a person asked us to wait, account 1234567890"); err == nil {
		t.Error("a reason outside the list was accepted")
	}
	if _, err := callbacks.Summary("action.paused", ""); err == nil {
		t.Error("an unknown kind was accepted")
	}
}

// AGENT-16: no default. Every value of the schedule must be given and positive, and the delay cap may not be below the first delay; every port is required.
func TestNoDefaultsForTheSchedule(t *testing.T) {
	good := cfg(3)
	bad := []callbacks.Config{{}}
	for _, m := range []func(c *callbacks.Config){
		func(c *callbacks.Config) { c.Attempts = 0 }, func(c *callbacks.Config) { c.FirstDelay = 0 }, func(c *callbacks.Config) { c.DelayCap = 0 },
		func(c *callbacks.Config) { c.Timeout = 0 }, func(c *callbacks.Config) { c.TenantConcurrency = 0 }, func(c *callbacks.Config) { c.Attempts = -1 },
		func(c *callbacks.Config) { c.DelayCap = c.FirstDelay / 2 },
	} {
		c := good
		m(&c)
		bad = append(bad, c)
	}
	ok := callbacks.Ports{Record: fakeRecord{}, Signer: &fakeSigner{}, Poster: &fakePoster{}, Sent: &fakeSent{done: map[string]bool{}}, Health: &fakeHealth{bad: map[string]int{}}, Clock: clock.NewManual(at), Jitter: func(time.Duration) time.Duration { return 0 }}
	for _, c := range bad {
		if _, err := callbacks.New(c, ok); err == nil {
			t.Errorf("config %+v accepted", c)
		}
	}
	if _, err := callbacks.New(good, callbacks.Ports{}); err == nil {
		t.Error("a deliverer without ports was accepted")
	}
	if _, err := callbacks.New(good, ok); err != nil {
		t.Errorf("a complete config was refused: %v", err)
	}
}
