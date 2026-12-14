package bridge_test

// A707 (interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14): the build site of the Dispatcher and the Revalidator is a small port in the bridge. Whoever implements it names only
// controller types. The production CaseSite builds both over ONE client, and builds nothing without a client. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type siteRecords struct{ adapters.CaseRecords }

func TestACaseSiteBuildsTheDispatcherAndTheRevalidatorOverOneClient(t *testing.T) {
	c := &recorder{}
	rec := siteRecords{}
	var s bridge.Site = bridge.CaseSite{Case: c, Records: rec}
	d, err := s.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Revalidator()
	if err != nil {
		t.Fatal(err)
	}
	cd, ok := d.(bridge.CaseDispatcher)
	if !ok || cd.Case != adapters.Case(c) || cd.Records != adapters.CaseRecords(rec) {
		t.Errorf("dispatcher %T %+v; want CaseDispatcher over the one client", d, d)
	}
	cr, ok := r.(bridge.CaseRevalidator)
	if !ok || cr.Case != adapters.Case(c) || cr.Records != adapters.CaseRecords(rec) {
		t.Errorf("revalidator %T %+v; want CaseRevalidator over the same client", r, r)
	}
}

func TestACaseSiteWithNoClientBuildsNothing(t *testing.T) {
	var s bridge.Site = bridge.CaseSite{}
	if d, err := s.Dispatcher(); !errors.Is(err, bridge.ErrNoClient) || d != nil {
		t.Errorf("dispatcher %v, %v; want ErrNoClient and none", d, err)
	}
	if r, err := s.Revalidator(); !errors.Is(err, bridge.ErrNoClient) || r != nil {
		t.Errorf("revalidator %v, %v; want ErrNoClient and none", r, err)
	}
}

func TestWithNoRecordsTheAppendOnlyCapabilitiesHaveNoMapping(t *testing.T) {
	d, err := bridge.CaseSite{Case: &recorder{}}.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	req := controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_abc", Attempt: 1,
		CapabilityID: bridge.CapRecordInvestigationEvidence, TargetRef: "sim.transaction:TX1", TimeoutMS: 1500, Params: map[string]any{"case_id": "case_1", "payload": "p"}}
	if got := d.Dispatch(context.Background(), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
		t.Errorf("result %+v; want a defect NO_ADAPTER_FOR_CAPABILITY and no call", got)
	}
}

// Whoever implements the port names only controller types: this compiles without the adapters package (a fake that cmd/core could be).
type siteWithoutAdapters struct{}

func (siteWithoutAdapters) Dispatcher() (controller.Dispatcher, error)   { return nil, nil }
func (siteWithoutAdapters) Revalidator() (controller.Revalidator, error) { return nil, nil }

var _ bridge.Site = siteWithoutAdapters{}
