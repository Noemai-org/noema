package main

// SEC-24, A2381, A2401 (REQ-AUD-001; INV-07, INV-29): the Record appenders that were not reporting a signing refusal now report to the tracker's port. The composition hands each the process's metrics, and the
// metrics give the port to an appender whether it was built before the port or after it (the orchestrator's Recorder is built first, because its key signs the summary). Keys and DSNs are SYNTHETIC.
// The source-level ratchet is obs06_wiring_test.go (TestEveryRecordAppenderOfTheCoreIsObservedOrNamed); these tests read the behaviour of the builders that can be reached without a live database.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// An appender built before the port exists is given it when it is set, and one built after has it; a nil port or a nil metrics changes nothing.
func TestAnAppenderBuiltBeforeThePortIsGivenItWhenItIsSet(t *testing.T) {
	port := someOutagePort(t)
	o := testObsWithOutage(t, nil)
	early := o.appender(&chain.Appender{})
	o.setOutage(nil)
	if early.Outage != nil || o.outage != nil {
		t.Fatal("a nil port was set")
	}
	o.setOutage(port)
	late := o.appender(&chain.Appender{})
	for name, a := range map[string]*chain.Appender{"built before the port": early, "built after the port": late} {
		if a.Outage != signoutage.Port(port) {
			t.Errorf("the appender %s reports to %v, want the tracker's port", name, a.Outage)
		}
	}
	var none *obsMetrics
	none.setOutage(port) // must not panic
}

// The evidence appender (core-evidence) of the per-tenant recorder reports; with no metrics it reports to nobody.
func TestTheEvidenceRecorderAppenderReportsToThePort(t *testing.T) {
	port := someOutagePort(t)
	e := evSettings(t)
	clk := clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC))
	for name, tc := range map[string]struct {
		obs  *obsMetrics
		want signoutage.Port
	}{"with the metrics": {testObsWithOutage(t, port), port}, "without": {nil, nil}} {
		rec, closer, err := buildEvidenceRecorder(context.Background(), osEnv(e), clk, ids.New(clk, nil), tc.obs)
		if err != nil || rec == nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Cleanup(closer)
		got := rec.(tenantInjectionRecorder).Appender().Outage
		if got != tc.want {
			t.Errorf("%s: the evidence appender reports to %v, want %v", name, got, tc.want)
		}
	}
}

// The investigation store's appender is built before the port: the port reaches it when it is set.
func TestTheInvestigationStoreAppenderReportsToThePortOnceItIsSet(t *testing.T) {
	port := someOutagePort(t)
	clk := clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC))
	o := testObsWithOutage(t, nil)
	store := newStore(nil, clk, ids.New(clk, nil), nil, nil, o)
	if store.Appender.Outage != nil {
		t.Fatal("the investigation appender reports to a port that does not exist yet")
	}
	o.setOutage(port)
	if store.Appender.Outage != signoutage.Port(port) {
		t.Fatalf("the investigation appender reports to %v, want the tracker's port", store.Appender.Outage)
	}
	if bare := newStore(nil, clk, ids.New(clk, nil), nil, nil, nil); bare.Appender.Outage != nil {
		t.Fatal("an appender made with no metrics reports somewhere")
	}
}

// The Outcome watch's exposure driver (core-trust appends) reports.
func TestTheExposureDriverAppenderReportsToThePort(t *testing.T) {
	port := someOutagePort(t)
	clk := clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC))
	logins := ccPools(t, "ten_aa")
	for name, tc := range map[string]struct {
		obs  *obsMetrics
		want signoutage.Port
	}{"with the metrics": {testObsWithOutage(t, port), port}, "without": {nil, nil}} {
		e := exposureIn{Signer: stubSigner{}, Logins: logins, Obs: tc.obs}
		run, ok := e.driver("ten_aa", logins["ten_aa"], clk, ids.New(clk, nil), time.Second)
		if !ok {
			t.Fatalf("%s: no driver", name)
		}
		d, isDriver := run.(exposure.Driver)
		if !isDriver || d.Meter == nil || d.Meter.Rec.Outage != tc.want {
			t.Errorf("%s: the sweep's appender reports to %v, want %v", name, d.Meter, tc.want)
		}
	}
}
