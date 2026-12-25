package bridge_test

// A707 (interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14): the build site of the Dispatcher and the Revalidator is a small port in the bridge. Whoever uses it names only
// controller types. The production site (execution/casesource) builds both over ONE client, and builds nothing without a client. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestTheSiteBuildsTheDispatcherAndTheRevalidatorOverOneClient(t *testing.T) {
	c := &recorder{write: ack, get: ownCase("OPEN", "v7")}
	var s bridge.Site = casesource.Over(caseconnector.System{Case: c, Clock: caseClock}, casesource.Served{Bindings: shippedBindings, Finished: noneDeclared})
	d, err := s.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Revalidator()
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Dispatch(context.Background(), createReq()); got.Class != controller.TransportAck2xx || len(c.creates) != 1 {
		t.Errorf("dispatcher: %+v, %d creates; want one write through the client", got, len(c.creates))
	}
	rev, err := r.Revalidate(context.Background(), grant(), controller.PlanStep{CapabilityID: capRoute, Params: routeReq().Params})
	if err != nil || !rev.Passed || rev.ExpectedFrom[0].VersionToken != "v7" {
		t.Errorf("revalidator: %+v, %v; want the version the same client holds", rev, err)
	}
}

func TestASiteWithNoClientBuildsNothing(t *testing.T) {
	var s bridge.Site = casesource.Over(caseconnector.System{Clock: caseClock}, casesource.Served{Bindings: shippedBindings})
	if d, err := s.Dispatcher(); !errors.Is(err, casesource.ErrNoClient) || d != nil {
		t.Errorf("dispatcher %v, %v; want ErrNoClient and none", d, err)
	}
	if r, err := s.Revalidator(); !errors.Is(err, casesource.ErrNoClient) || r != nil {
		t.Errorf("revalidator %v, %v; want ErrNoClient and none", r, err)
	}
	if r, err := casesource.Over(caseconnector.System{Case: &recorder{}}, casesource.Served{}).Revalidator(); !errors.Is(err, casesource.ErrNoClient) || r != nil {
		t.Errorf("revalidator with no clock %v, %v; want ErrNoClient and none", r, err)
	}
}

func TestWithNoRecordsTheAppendOnlyCapabilitiesHaveNoMapping(t *testing.T) {
	d, err := casesource.Over(caseconnector.System{Case: &recorder{}, Clock: caseClock}, casesource.Served{Bindings: shippedBindings}).Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	req := controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_abc", Attempt: 1,
		CapabilityID: capEvidence, TargetRef: "sim.transaction:TX1", TimeoutMS: 1500, Params: map[string]any{"case_id": "case_1", "payload": "p"}}
	if got := d.Dispatch(context.Background(), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
		t.Errorf("result %+v; want a defect NO_ADAPTER_FOR_CAPABILITY and no call", got)
	}
}

// With nothing served there is no binding, so nothing is written and nothing is revalidated (REQ-CAP-002, INV-03).
func TestASiteThatServesNoPackSendsAndPassesNothing(t *testing.T) {
	c := &recorder{write: ack, get: ownCase("OPEN", "v7"), page: adapters.CasePage{Complete: true}}
	s := casesource.Over(caseconnector.System{Case: c, Records: &recordsRecorder{write: ack}, Clock: caseClock}, casesource.Served{Finished: noneDeclared})
	d, _ := s.Dispatcher()
	r, _ := s.Revalidator()
	for _, req := range []controller.DispatchRequest{createReq(), routeReq(), evidenceReq(), complaintReq()} {
		if got := d.Dispatch(context.Background(), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
			t.Errorf("%s: %+v", req.CapabilityID, got)
		}
		if rev, err := r.Revalidate(context.Background(), grant(), controller.PlanStep{CapabilityID: req.CapabilityID, Params: req.Params}); err == nil || rev.Passed {
			t.Errorf("%s: %+v, %v; want an error", req.CapabilityID, rev, err)
		}
	}
	if len(c.creates)+len(c.routes)+len(c.finds) != 0 {
		t.Errorf("the client was called: %+v", c)
	}
}

// Whoever implements the port names only controller types: this compiles without the adapters package (a fake that cmd/core could be).
type siteWithoutAdapters struct{}

func (siteWithoutAdapters) Dispatcher() (controller.Dispatcher, error)   { return nil, nil }
func (siteWithoutAdapters) Revalidator() (controller.Revalidator, error) { return nil, nil }

var _ bridge.Site = siteWithoutAdapters{}

// A2209 (INV-03, INV-19, A2035): the packs say which statuses mean that a case is over. A site that was never told them does not read "not finished" into every status: it builds no revalidator.
func TestASiteThatWasNeverToldTheFinishedStatusesRevalidatesNothing(t *testing.T) {
	c := &recorder{write: ack, get: ownCase("Closed", "v7")}
	r, err := casesource.Over(caseconnector.System{Case: c, Clock: caseClock}, casesource.Served{Bindings: shippedBindings}).Revalidator()
	if !errors.Is(err, casesource.ErrNoFinished) || r != nil {
		t.Errorf("revalidator %v, %v; want ErrNoFinished and none", r, err)
	}
}
