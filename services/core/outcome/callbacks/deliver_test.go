package callbacks_test

// ING-23 (the Architect's rulings of 1 Jan 2027, item 3 and R16; REQ-VER-005, REQ-API-006, REQ-SEC-009; INV-30; AGENT-09, AGENT-13, AGENT-16). The deliverer of the
// callback events of a held or handed-off action. At least once; event_id is the deduplication key; nothing is sent before the Record event it reports; the retry
// budget and the timeout are config fields with no default (the tests inject values); a notification never touches a hold. All data is SYNTHETIC (AGENT-25).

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
)

type fakeRecord struct{ have map[string]bool }

func (r fakeRecord) Recorded(_ context.Context, id string) (bool, error) { return r.have[id], nil }

type fakeSigner struct{}

func (fakeSigner) Sign(_ context.Context, canonical []byte) (string, string, error) {
	return "tenant-webhook-1", "c2ln" + string(rune('a'+len(canonical)%20)), nil
}

type fakePoster struct {
	mu     sync.Mutex
	bodies [][]byte
	script []func(ctx context.Context) (int, error)
}

func (p *fakePoster) Post(ctx context.Context, body []byte) (int, error) {
	p.mu.Lock()
	p.bodies = append(p.bodies, append([]byte(nil), body...))
	n := len(p.bodies) - 1
	var f func(ctx context.Context) (int, error)
	if n < len(p.script) {
		f = p.script[n]
	}
	p.mu.Unlock()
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

var at = time.Date(2027, 1, 2, 9, 48, 36, 0, time.UTC)

func fact(kind callbacks.Kind, rec string) callbacks.Fact {
	f := callbacks.Fact{RecordEventID: rec, Kind: kind, ProposalID: "prp_SYN0001", CorrelationID: "corr_SYN0001", At: at}
	if kind == callbacks.KindHeld {
		f.HoldReason = "AWAITING_AUTHENTICATED_CONFIRMATION"
	}
	return f
}

func newDeliverer(t *testing.T, rec fakeRecord, p *fakePoster, budget int, timeout time.Duration) (*callbacks.Deliverer, *fakeSent) {
	t.Helper()
	l := &fakeSent{done: map[string]bool{}}
	d, err := callbacks.New(callbacks.Config{RetryBudget: budget, Timeout: timeout}, rec, fakeSigner{}, p, l)
	if err != nil {
		t.Fatal(err)
	}
	return d, l
}

// REQ-VER-005; INV-30: a notification is never sent before the Record event it reports.
func TestNothingIsSentBeforeItsRecordEvent(t *testing.T) {
	p := &fakePoster{}
	d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{}}, p, 3, time.Second)
	_, err := d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_NOTYET1"))
	if !errors.Is(err, callbacks.ErrNotRecorded) {
		t.Fatalf("err = %v, want ErrNotRecorded", err)
	}
	if len(p.bodies) != 0 {
		t.Fatalf("%d posts before the Record event; want none", len(p.bodies))
	}
}

// REQ-VER-005: a retry after a timeout carries the same event_id and the same signed bytes.
func TestARetryAfterATimeoutCarriesTheSameEventID(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){
		func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() },
		func(context.Context) (int, error) { return 503, nil },
		func(context.Context) (int, error) { return 200, nil },
	}}
	d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_HELD001": true}}, p, 3, 20*time.Millisecond)
	res, err := d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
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

// AGENT-16: the budget is a config field; a spent budget ends the delivery and is never exceeded.
func TestTheBudgetIsNeverExceeded(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){
		func(context.Context) (int, error) { return 500, nil }, func(context.Context) (int, error) { return 500, nil }, func(context.Context) (int, error) { return 500, nil }, func(context.Context) (int, error) { return 200, nil },
	}}
	d, l := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_HELD001": true}}, p, 2, time.Second)
	res, err := d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if !errors.Is(err, callbacks.ErrBudgetSpent) || res.Delivered || res.Attempts != 2 || len(p.bodies) != 2 {
		t.Fatalf("result %+v, err %v, %d posts; want two attempts and ErrBudgetSpent", res, err, len(p.bodies))
	}
	if l.done[res.EventID] {
		t.Error("a failed delivery was marked delivered")
	}
}

// A 4xx other than 429 is the receiver's refusal, not a reason to retry.
func TestAReceiverRefusalIsNotRetried(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return 400, nil }}}
	d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_HELD001": true}}, p, 5, time.Second)
	res, err := d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if err == nil || res.Delivered || len(p.bodies) != 1 {
		t.Fatalf("result %+v, err %v, %d posts; want one attempt and an error", res, err, len(p.bodies))
	}
}

// R16, ruling item 4: a hold that ends at its maximum age produces exactly one expired notice, however often its Record event is offered.
func TestAnExpiredHoldIsNotifiedExactlyOnce(t *testing.T) {
	p := &fakePoster{}
	d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_EXPIR01": true}}, p, 3, time.Second)
	for i := 0; i < 3; i++ {
		if _, err := d.Deliver(context.Background(), fact(callbacks.KindExpired, "recev_EXPIR01")); err != nil {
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
		d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_X": true}}, p, 1, time.Second)
		if _, err := d.Deliver(context.Background(), fact(k, "recev_X")); err != nil {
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

// AGENT-16: no default. A budget or a timeout that is not positive is refused at construction.
func TestNoDefaultsForTheBudgetOrTheTimeout(t *testing.T) {
	for _, c := range []callbacks.Config{{}, {RetryBudget: 3}, {Timeout: time.Second}, {RetryBudget: -1, Timeout: time.Second}} {
		if _, err := callbacks.New(c, fakeRecord{}, fakeSigner{}, &fakePoster{}, &fakeSent{done: map[string]bool{}}); err == nil {
			t.Errorf("config %+v accepted", c)
		}
	}
}

// 429 is the receiver asking for time, not a refusal: it is tried again with the same event.
func TestATooManyRequestsAnswerIsRetried(t *testing.T) {
	p := &fakePoster{script: []func(context.Context) (int, error){func(context.Context) (int, error) { return 429, nil }}}
	d, _ := newDeliverer(t, fakeRecord{have: map[string]bool{"recev_HELD001": true}}, p, 2, time.Second)
	res, err := d.Deliver(context.Background(), fact(callbacks.KindHeld, "recev_HELD001"))
	if err != nil || !res.Delivered || res.Attempts != 2 {
		t.Fatalf("result %+v, err %v; want delivered on the second attempt", res, err)
	}
}
