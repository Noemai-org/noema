package tripwire_test

// EXE-13 (REQ-EXE-008, REQ-OPS-002, REQ-SEC-004; INV-03, INV-11; A1529, A1530; DEC-2026-12-22-rulings-a1717-a1723): a rule engages only the scope its signal justifies. A rule on one capability
// counts the voids of that capability's grants, a rule on one principal counts that principal's, and an observer holds the events of its own tenant only. SYNTHETIC values (AGENT-25).

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestARuleCountsOnlyTheVoidsOfItsOwnCapability(t *testing.T) { // SR2 on noema#1571, condition 1
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"), scoped("x.b", "syn.cap.beta"))
	staleOn(o, clk, "syn.cap.beta", "usr_synth0001")
	staleOn(o, clk, "syn.cap.beta", "usr_synth0002")
	p := newPartial()
	if err := o.Sweep(t.Context(), p, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.engaged, []string{"syn.cap.beta"}) || !slices.Equal(p.recorded, []string{"x.b"}) {
		t.Fatalf("voids of beta's grants only: engaged %v, recorded %v; alpha's brake must stay off", p.engaged, p.recorded)
	}
}

func TestTheVoidsOfTwoCapabilitiesNeverAddUpToOneRule(t *testing.T) { // neither the count nor the principals
	r := rule("x.a", 2, 2, window)
	o, clk := newObserver(t, r)
	staleOn(o, clk, "syn.cap.alpha", "usr_synth0001")
	staleOn(o, clk, "syn.cap.beta", "usr_synth0002")
	staleOn(o, clk, "syn.cap.alpha", "usr_synth0001")
	if got := ids(o.Firings()); len(got) != 0 {
		t.Fatalf("another capability's principal was the second one: fired %v", got)
	}
	stale(o, clk, "usr_synth0002")
	if got := ids(o.Firings()); !slices.Equal(got, []string{"x.a"}) {
		t.Fatalf("two principals on the rule's own capability fired %v", got)
	}
}

func TestAnEventWithNoCapabilityCountsForNoCapabilityRule(t *testing.T) { // the grant could not be read, or the Record's payload names none
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	for range 5 {
		staleOn(o, clk, "", "usr_synth0001")
	}
	if got := ids(o.Firings()); len(got) != 0 {
		t.Fatalf("events that name no capability fired %v", got)
	}
}

func TestARuleOnOnePrincipalCountsOnlyThatPrincipalsVoids(t *testing.T) { // A1529: per capability or per principal
	r := rule("x.p", 2, 1, window)
	r.Scope = brake.Scope{Kind: brake.Principal, Key: "usr_synth0001"}
	o, clk := newObserver(t, r)
	stale(o, clk, "usr_synth0001")
	stale(o, clk, "usr_synth0002")
	if got := ids(o.Firings()); len(got) != 0 {
		t.Fatalf("another principal's void fired %v", got)
	}
	staleOn(o, clk, "", "usr_synth0001")
	if got := ids(o.Firings()); !slices.Equal(got, []string{"x.p"}) {
		t.Fatalf("two voids of the rule's principal fired %v", got)
	}
}

func TestAnObserverIsOfOneTenantAndRefusesAnothersEvents(t *testing.T) { // SR2 on noema#1571, condition 4
	set, err := tripwire.New([]tripwire.Rule{scoped("x.a", "syn.cap.alpha")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tripwire.NewObserver("", set, clock.NewManual(time.Time{})); !errors.Is(err, tripwire.ErrTenant) {
		t.Errorf("an observer of no tenant: %v; want ErrTenant", err)
	}
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	for _, other := range []string{"ten_synth_b", ""} {
		e := tripwire.Event{TenantID: other, Signal: tripwire.SignalStaleVersionRejections, Capability: "syn.cap.alpha", Principal: "usr_synth0001", At: clk.Now()}
		if err := o.Observe(e); !errors.Is(err, tripwire.ErrTenant) || o.Held() != 0 {
			t.Errorf("an event of %q: %v, %d held; want ErrTenant and none", other, err, o.Held())
		}
	}
	stale(o, clk, "usr_synth0001")
	if f := o.Firings(); len(f) != 1 || f[0].TenantID != synTenant {
		t.Fatalf("firings %+v; want one that names its tenant", f)
	}
}

func TestAVoidOfTheRecordNamesItsTenantAndItsCapabilityWhenItHasOne(t *testing.T) { // the payload's own optional capability_id; no contract change
	with := []byte(`{"grant_id":"grt_synth0001","reason":"REJECTED_STALE_VERSION","principal_ref":"usr_synth0001","capability_id":"syn.cap.alpha"}`)
	if got, ok, err := tripwire.FromGrantVoided(synTenant, with, time.Time{}); err != nil || !ok || got.TenantID != synTenant || got.Capability != "syn.cap.alpha" {
		t.Errorf("event %+v, %v, %v", got, ok, err)
	}
	if got, ok, err := tripwire.FromGrantVoided(synTenant, voidPayload("REJECTED_STALE_VERSION", "usr_synth0001"), time.Time{}); err != nil || !ok || got.Capability != "" {
		t.Errorf("a payload with no capability: %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := tripwire.FromGrantVoided(synTenant, []byte(`{"reason":"REJECTED_STALE_VERSION","capability_id":7}`), time.Time{}); ok || err == nil {
		t.Errorf("a capability that is not text: ok=%v err=%v", ok, err)
	}
}

// tenantOf is a brake that keeps whose scope it was asked to engage, and a Record that takes everything.
type tenantOf struct{ asked []string }

func (b *tenantOf) Engage(_ context.Context, tenantID string, _ brake.Scope) (bool, error) {
	b.asked = append(b.asked, tenantID)
	return false, nil
}

func (b *tenantOf) Incident(context.Context, tripwire.Firing, bool) error { return nil }

func TestTheEngagerIsToldWhoseFiringItIs(t *testing.T) { // REQ-SEC-004: so that an engager over another tenant's login can refuse it
	o, clk := newObserver(t, scoped("x.a", "syn.cap.alpha"))
	stale(o, clk, "usr_synth0001")
	b := &tenantOf{}
	if err := errors.Join(tripwire.Act(t.Context(), b, b, o.Firings()), o.Sweep(t.Context(), b, b)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.asked, []string{synTenant, synTenant}) {
		t.Fatalf("engaged for %q; want the observer's tenant from the act and from the sweep", b.asked)
	}
}
