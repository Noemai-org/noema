package tripwire_test

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-12, INV-21; A833, A1529, A1530, A1586): the observer counts a signal over its rule's window and the distinct VERIFIED principals behind it, and a rule with no principal
// does not fire. A principal is a PrincipalId (usr_...), never a session and never a service. The time is the injected clock. Every value is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	window    = int(time.Minute / time.Millisecond)
	synTenant = "ten_synth_a"
	start     = "2026-12-19T10:00:00Z" // SYNTHETIC clock
)

func obsScope(key string) brake.Scope { return brake.Scope{Kind: brake.Capability, Key: key} }

func rule(id string, threshold, distinct, windowMS int) tripwire.Rule {
	return tripwire.Rule{ID: id, Signal: tripwire.SignalStaleVersionRejections, Threshold: threshold, Scope: obsScope("syn.cap.alpha"), WindowMS: windowMS, DistinctPrincipals: distinct}
}

func newObserver(t *testing.T, rules ...tripwire.Rule) (*tripwire.Observer, *clock.Manual) {
	t.Helper()
	set, err := tripwire.New(rules)
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, start)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(at)
	o, err := tripwire.NewObserver(synTenant, set, clk)
	if err != nil {
		t.Fatal(err)
	}
	return o, clk
}

// staleOn is a stale-version void of the observer's tenant on one capability; stale is one on syn.cap.alpha.
func staleOn(o *tripwire.Observer, clk *clock.Manual, capability, principal string) {
	if err := o.Observe(tripwire.Event{TenantID: synTenant, Signal: tripwire.SignalStaleVersionRejections, Capability: capability, Principal: principal, At: clk.Now()}); err != nil {
		panic(err)
	}
}

func stale(o *tripwire.Observer, clk *clock.Manual, principal string) {
	staleOn(o, clk, "syn.cap.alpha", principal)
}

func ids(f []tripwire.Firing) []string {
	var out []string
	for _, x := range f {
		out = append(out, x.RuleID)
	}
	return out
}

func TestARuleFiresOnlyWhenTheCountAndTheDistinctPrincipalsAreBothMet(t *testing.T) { // A833, A1530
	o, clk := newObserver(t, rule("r", 3, 2, window))
	for i := 0; i < 3; i++ {
		stale(o, clk, "usr_synth0001")
	}
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("three events from ONE principal fired %v", ids(got))
	}
	stale(o, clk, "usr_synth0002")
	if got := ids(o.Firings()); len(got) != 1 || got[0] != "r" {
		t.Fatalf("four events from two principals fired %v", got)
	}
}

func TestAnEventDatedInTheFutureCountsForItsWindowAndNoLonger(t *testing.T) { // INV-21, A833
	o, clk := newObserver(t, rule("r", 1, 1, window))
	if err := o.Observe(tripwire.Event{TenantID: synTenant, Signal: tripwire.SignalStaleVersionRejections, Capability: "syn.cap.alpha", Principal: "usr_synth0001", At: clk.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got := ids(o.Firings()); len(got) != 1 {
		t.Fatalf("an event dated ahead of the clock fired %v; want the rule: a wrong date hides no event", got)
	}
	clk.Advance(time.Minute)
	if got := ids(o.Firings()); len(got) != 0 || o.Held() != 0 {
		t.Fatalf("one window later: fired %v, %d events held; want none of either", got, o.Held())
	}
}

func TestTheSameVerifiedPrincipalIsCountedOnce(t *testing.T) { // A1530: distinct principals, never sessions
	o, clk := newObserver(t, rule("r", 1, 2, window))
	for i := 0; i < 50; i++ {
		stale(o, clk, "usr_synth0001")
	}
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("one principal 50 times fired %v", ids(got))
	}
}

func TestAnEventWithNoPrincipalNeverFiresARuleThatNeedsOne(t *testing.T) { // A1530: with no principal, the rule does not fire
	o, clk := newObserver(t, rule("r", 1, 1, window))
	for i := 0; i < 100; i++ {
		stale(o, clk, "")
	}
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("100 events with no principal fired %v", ids(got))
	}
}

// A1721 (OD-P-153's default): a rule counts only signals from verified sessions. An event with no verified principal moves neither the count nor the principals, so it cannot top up a count
// that verified principals alone did not reach, and it is not held.
func TestAnEventWithNoVerifiedPrincipalIsNotCountedTowardTheThreshold(t *testing.T) {
	o, clk := newObserver(t, rule("r", 3, 2, window))
	stale(o, clk, "usr_synth0001")
	stale(o, clk, "usr_synth0002")
	for _, p := range []string{"", "core-execution", "ses_synth0001"} {
		stale(o, clk, p)
	}
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("two verified events and three unverified ones reached a threshold of three: %v", ids(got))
	}
	if o.Held() != 2 {
		t.Fatalf("held %d events; want only the two from verified principals", o.Held())
	}
	stale(o, clk, "usr_synth0001")
	if got := ids(o.Firings()); len(got) != 1 || got[0] != "r" {
		t.Fatalf("three verified events from two principals did not fire: %v", got)
	}
}

func TestAServiceOrASessionIsNotAPrincipal(t *testing.T) { // A1530, INV-12
	o, clk := newObserver(t, rule("r", 1, 1, window))
	for _, p := range []string{"core-execution", "core-evidence", "ses_synth0001", "usr_", "usr_a", "USR_SYNTH0001", "usr_synth0001 ", "synth0001"} {
		stale(o, clk, p)
	}
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("a service, a session or a malformed id fired %v", ids(got))
	}
}

func TestOnlyTheEventsInsideTheWindowAreCounted(t *testing.T) { // the window is (now - window, now]
	o, clk := newObserver(t, rule("r", 1, 1, window))
	stale(o, clk, "usr_synth0001")
	clk.Advance(time.Minute - time.Millisecond)
	if got := o.Firings(); len(got) != 1 {
		t.Fatalf("an event one millisecond inside the window did not count: %v", ids(got))
	}
	clk.Advance(time.Millisecond)
	if got := o.Firings(); len(got) != 0 {
		t.Fatalf("an event exactly one window old still counted: %v", ids(got))
	}
}

func TestEachRuleKeepsItsOwnWindowOnTheSameSignal(t *testing.T) {
	o, clk := newObserver(t, rule("short", 1, 1, int(10*time.Second/time.Millisecond)), rule("long", 1, 1, window))
	stale(o, clk, "usr_synth0001")
	clk.Advance(30 * time.Second)
	if got := ids(o.Firings()); len(got) != 1 || got[0] != "long" {
		t.Fatalf("after 30s the short rule must be quiet and the long one fire, got %v", got)
	}
}

func TestAShorterRuleDropsAnEventExactlyOneOfItsWindowsOldWhileALongerRuleKeepsIt(t *testing.T) {
	short := int(10 * time.Second / time.Millisecond)
	o, clk := newObserver(t, rule("short", 1, 1, short), rule("long", 1, 1, window))
	stale(o, clk, "usr_synth0001")
	clk.Advance(10*time.Second - time.Millisecond)
	if got := ids(o.Firings()); len(got) != 2 {
		t.Fatalf("one millisecond inside both windows, got %v", got)
	}
	clk.Advance(time.Millisecond)
	if got := ids(o.Firings()); len(got) != 1 || got[0] != "long" {
		t.Fatalf("exactly one short window old: the short rule must be quiet, got %v", got)
	}
}

func TestAnObserverKeepsOnlyWhatARuleStillNeeds(t *testing.T) { // memory is bounded by the longest window
	o, clk := newObserver(t, rule("r", 1, 1, window))
	if err := o.Observe(tripwire.Event{TenantID: synTenant, Signal: "NOT_WATCHED", Capability: "syn.cap.alpha", Principal: "usr_synth0001", At: clk.Now()}); err != nil || o.Held() != 0 {
		t.Fatalf("an event for a signal no rule watches was kept: %d", o.Held())
	}
	for i := 0; i < 1000; i++ {
		stale(o, clk, "usr_synth0001")
		clk.Advance(time.Second)
	}
	o.Firings()
	if o.Held() > 61 {
		t.Fatalf("1000 events over 1000s with a 60s window left %d held", o.Held())
	}
}

func TestAnObserverRefusesARuleWithNoWindow(t *testing.T) { // a hand-built rule has none; the pack's always does
	set, err := tripwire.New([]tripwire.Rule{rule("r", 1, 1, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tripwire.NewObserver(synTenant, set, clock.NewManual(time.Time{})); !errors.Is(err, tripwire.ErrNoWindow) {
		t.Fatalf("a rule with no window was accepted: %v", err)
	}
	if _, err := tripwire.NewObserver(synTenant, nil, clock.NewManual(time.Time{})); err == nil {
		t.Fatal("no rule set was accepted")
	}
}

type obsDispatch struct {
	mu       sync.Mutex
	engaged  []string
	incident []string
	engErr   error
}

func (d *obsDispatch) Engage(_ context.Context, _ string, s brake.Scope) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.engErr != nil {
		return false, d.engErr
	}
	d.engaged = append(d.engaged, string(s.Kind)+":"+s.Key)
	return false, nil
}

func (d *obsDispatch) Incident(_ context.Context, f tripwire.Firing, _ bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.incident = append(d.incident, f.RuleID)
	return nil
}

func TestASweepEngagesOnceAndAgainOnlyForANewEvent(t *testing.T) { // an engaged scope is not engaged and recorded again on every tick
	o, clk := newObserver(t, rule("r", 2, 2, window))
	stale(o, clk, "usr_synth0001")
	stale(o, clk, "usr_synth0002")
	d := &obsDispatch{}
	for i := 0; i < 5; i++ {
		clk.Advance(time.Second)
		if err := o.Sweep(context.Background(), d, d); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.engaged) != 1 || len(d.incident) != 1 {
		t.Fatalf("five ticks with no new event engaged %v and recorded %v", d.engaged, d.incident)
	}
	clk.Advance(time.Second)
	stale(o, clk, "usr_synth0003")
	if err := o.Sweep(context.Background(), d, d); err != nil {
		t.Fatal(err)
	}
	if len(d.engaged) != 2 {
		t.Fatalf("a new event after the firing did not fire again: %v", d.engaged)
	}
}

func TestASweepThatCouldNotEngageIsRetriedOnTheNextTick(t *testing.T) { // INV-03: a brake that could not be written is not forgotten
	o, clk := newObserver(t, rule("r", 1, 1, window))
	stale(o, clk, "usr_synth0001")
	d := &obsDispatch{engErr: errors.New("synthetic engage failure")}
	if err := o.Sweep(context.Background(), d, d); err == nil {
		t.Fatal("a failed engage was not returned")
	}
	d.engErr = nil
	clk.Advance(time.Second)
	if err := o.Sweep(context.Background(), d, d); err != nil {
		t.Fatal(err)
	}
	if len(d.engaged) != 1 || len(d.incident) != 1 {
		t.Fatalf("the retry engaged %v and recorded %v", d.engaged, d.incident)
	}
}

func TestObserveIsSafeFromManyGoroutines(t *testing.T) { // run with -race
	o, clk := newObserver(t, rule("r", 100, 1, window))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				stale(o, clk, "usr_synth0001")
				o.Firings()
			}
		}()
	}
	wg.Wait()
	if len(o.Firings()) != 1 {
		t.Fatal("400 events from one principal against a threshold of 100 must fire")
	}
}

func voidPayload(reason, principal string) []byte {
	p := `{"grant_id":"grt_synth0001","reason":"` + reason + `","from_status":"SPENT","to_status":"VOID","receipt_id":"rcp_synth0001"`
	if principal != "" {
		p += `,"principal_ref":"` + principal + `"`
	}
	return []byte(p + "}")
}

func TestAStaleVersionVoidIsAnEventWithTheVerifiedPrincipalOfThePayload(t *testing.T) { // A1530: the principal is the payload's principal_ref, never the event's actor
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	got, ok, err := tripwire.FromGrantVoided(synTenant, voidPayload("REJECTED_STALE_VERSION", "usr_synth0001"), at)
	if err != nil || !ok {
		t.Fatalf("a stale-version void was not read: %v %v", ok, err)
	}
	if got.Signal != tripwire.SignalStaleVersionRejections || got.Principal != "usr_synth0001" || !got.At.Equal(at) {
		t.Fatalf("event %+v", got)
	}
}

func TestOtherVoidsAreNotTheStaleVersionSignal(t *testing.T) {
	for _, reason := range []string{"EXPIRED", "BINDING_MISMATCH", "STATE_CHANGED", "WRITES_DISABLED", "REVALIDATION_UNAVAILABLE", "SIGNATURE_INVALID", "POLICY_SUPERSEDED", "INTENT_SUPERSEDED", ""} {
		if _, ok, err := tripwire.FromGrantVoided(synTenant, voidPayload(reason, "usr_synth0001"), time.Time{}); ok || err != nil {
			t.Errorf("reason %q read as a stale-version event (ok=%v err=%v)", reason, ok, err)
		}
	}
}

func TestAVoidWithNoOrAnUnverifiableMemberHasNoPrincipal(t *testing.T) { // a 4.5 event has none; a bad one counts for nobody
	for name, principal := range map[string]string{"absent": "", "a service": "core-execution", "a session": "ses_synth0001", "a prefix only": "usr_", "upper case": "USR_SYNTH0001"} {
		got, ok, err := tripwire.FromGrantVoided(synTenant, voidPayload("REJECTED_STALE_VERSION", principal), time.Time{})
		if err != nil || !ok {
			t.Fatalf("%s: the void was not read: %v %v", name, ok, err)
		}
		if got.Principal != "" {
			t.Errorf("%s: principal %q was kept", name, got.Principal)
		}
	}
}

func TestAPayloadThatIsNotAnObjectIsAnErrorAndNeverAnEvent(t *testing.T) {
	for _, p := range []string{"", "null", "[]", `{"reason":`, `"REJECTED_STALE_VERSION"`, `{"reason":7}`, `{"reason":"REJECTED_STALE_VERSION","principal_ref":7}`} {
		if _, ok, err := tripwire.FromGrantVoided(synTenant, []byte(p), time.Time{}); ok || err == nil {
			t.Errorf("payload %q gave ok=%v err=%v", p, ok, err)
		}
	}
}
