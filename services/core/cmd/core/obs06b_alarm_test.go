package main

// OBS-06 · A1790(a) (interim, relayed; REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-SEC-004; INV-04, INV-12, AGENT-21): the composition hands the Outcome request source an alarm for a stored receipt
// that failed re-verification, one for each tenant, on that tenant's own outcome login, and builds nothing without one. Identifiers are SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

type alarmStub struct{ tenant string }

func (alarmStub) RaiseStoredReceiptInvalid(context.Context, verifier.Receipt) error { return nil }

func alarmsFor(tenants ...string) map[string]request.StoredReceiptAlarm {
	m := map[string]request.StoredReceiptAlarm{}
	for _, t := range tenants {
		m[t] = alarmStub{tenant: t}
	}
	return m
}

// A source with no alarm for a tenant is a named gap and builds nothing: a forged receipt must never be refused in silence.
func TestAnOutcomeRequestSourceWithoutAnAlarmForEveryTenantIsANamedGap(t *testing.T) {
	_, parts := sideParts(t, "ten_aa", "ten_bb")
	const gap = "outcome requests: stored receipt alarm missing"
	for name, alarms := range map[string]map[string]request.StoredReceiptAlarm{
		"none":                nil,
		"for one tenant only": alarmsFor("ten_aa"),
		"a nil alarm":         {"ten_aa": alarmStub{}, "ten_bb": nil},
		"for another tenant":  alarmsFor("ten_aa", "ten_cc"),
	} {
		s := reqSeams()
		s.Alarms = alarms
		got, gaps := buildOutcomeRequests(parts, s)
		if got != nil || len(gaps) != 1 || gaps[0] != gap {
			t.Errorf("%s: got %v, gaps %v; want nothing and %q", name, got, gaps, gap)
		}
	}
}

// INV-12: each tenant's request source carries that tenant's own alarm and no other.
func TestEachTenantsRequestSourceCarriesThatTenantsOwnAlarm(t *testing.T) {
	_, parts := sideParts(t, "ten_aa", "ten_bb")
	s := reqSeams()
	s.Alarms = alarmsFor("ten_aa", "ten_bb")
	got, gaps := buildOutcomeRequests(parts, s)
	o, ok := got.(*outcomeRequests)
	if !ok || len(gaps) != 0 || len(o.byTenant) != 2 {
		t.Fatalf("got %T, gaps %v", got, gaps)
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if a, ok := o.byTenant[tenant].Alarm.(alarmStub); !ok || a.tenant != tenant {
			t.Errorf("tenant %s carries the alarm %#v", tenant, o.byTenant[tenant].Alarm)
		}
	}
}

// INV-12, EC-E16: the alarms the composition makes are Outcome stores, each on its tenant's own outcome login, appending as core-outcome with a rollback bound.
func TestTheCompositionsAlarmsAreOutcomeStoresOnEachTenantsOwnLogin(t *testing.T) {
	_, parts := sideParts(t, "ten_aa", "ten_bb")
	clk := clock.NewManual(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	rec := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil)}
	alarms := outcomeAlarms(parts, clk, ids.New(clk, nil), rec, 5*time.Second)
	if len(alarms) != 2 {
		t.Fatalf("%d alarms; want one for each tenant", len(alarms))
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		st, ok := alarms[tenant].(*store.Store)
		if !ok || st.Pool != parts.OutcomePools[tenant] || st.Pool == nil || st.Rec != rec || st.RollbackTimeout != 5*time.Second || st.Clock != clk {
			t.Errorf("tenant %s: alarm %#v is not a store on its own outcome pool with the appender and the bound", tenant, alarms[tenant])
		}
	}
}

// The production composition (completeVerifierSeam) wires the alarm: every tenant's request source of the port it builds carries an Outcome store on that tenant's outcome login that appends as core-outcome.
func TestTheVerifierSeamWiresTheAlarmForEveryTenant(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa", "ten_bb"))
	vi := verifierIn{Parts: in.Parts, Clock: in.Clock, IDs: in.IDs, Pack: in.Pack, Effects: shippedEffects(t)}
	seams, gaps, err := completeVerifierSeam(vEnv(t, nil), vi, in.Seams)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	port, ok := seams.Verifier.(verifierport.Port)
	if !ok {
		t.Fatalf("verifier %T", seams.Verifier)
	}
	o, ok := port.Requests.(*outcomeRequests)
	if !ok || len(o.byTenant) != 2 {
		t.Fatalf("requests %T", port.Requests)
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		st, ok := o.byTenant[tenant].Alarm.(*store.Store)
		if !ok || st.Pool != in.Parts.OutcomePools[tenant] || st.Rec == nil || st.Rec.Signers["core-outcome"] == nil || st.RollbackTimeout <= 0 {
			t.Errorf("tenant %s: the request source's alarm is %#v", tenant, o.byTenant[tenant].Alarm)
		}
	}
}

// A router is never built over a reader whose tenant has no alarm: the request source of that tenant would refuse forged receipts in silence.
func TestARouterIsNotBuiltOverATenantWithNoAlarm(t *testing.T) {
	var calls []string
	s := reqSeams()
	s.Alarms = alarmsFor("ten_bb")
	if o := newOutcomeRequests(map[string]request.Reader{"ten_aa": readsTo{"a", &calls}}, s); o != nil {
		t.Fatal("a router was built over a tenant with no alarm")
	}
	s.Alarms = map[string]request.StoredReceiptAlarm{"ten_aa": nil}
	if o := newOutcomeRequests(map[string]request.Reader{"ten_aa": readsTo{"a", &calls}}, s); o != nil {
		t.Fatal("a router was built over a tenant with a nil alarm")
	}
}
