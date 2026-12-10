package bridge_test

// A707 (interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14): the build site of the Dispatcher and the Revalidator is a small port in the bridge. Whoever implements it names only
// controller types. The production ConnectorSite builds both over ONE client, and builds nothing without a client. All data is SYNTHETIC.

import (
	"context"
	"errors"
	tushe "github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/ports"
)

type siteRecords struct{ adapters.CaseRecords }

func TestAConnectorSiteBuildsTheDispatcherAndTheRevalidatorOverOneConnector(t *testing.T) {
	conn := tushe.CaseConnector{Case: &recorder{}, Records: siteRecords{}}
	b := tushe.FixtureBindings()
	var s bridge.Site = bridge.ConnectorSite{Bindings: b, Connector: conn, Reader: conn}
	d, err := s.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Revalidator()
	if err != nil {
		t.Fatal(err)
	}
	cd, ok := d.(bridge.Dispatcher)
	if !ok || cd.Connector != ports.ActionConnector(conn) {
		t.Errorf("dispatcher %T %+v; want a Dispatcher over the one connector", d, d)
	}
	cr, ok := r.(bridge.Revalidator)
	if !ok || cr.Reader != ports.TargetRecordReader(conn) {
		t.Errorf("revalidator %T %+v; want a Revalidator over the same connector", r, r)
	}
	for _, id := range b.Capabilities() {
		if _, ok := cd.Bindings.ArchetypeOf(id); !ok {
			t.Errorf("the dispatcher lost the binding of %q", id)
		}
		if _, ok := cr.Bindings.ArchetypeOf(id); !ok {
			t.Errorf("the revalidator lost the binding of %q", id)
		}
	}
}

func TestAConnectorSiteWithNoConnectorBuildsNothing(t *testing.T) {
	var s bridge.Site = bridge.ConnectorSite{Bindings: tushe.FixtureBindings()}
	if d, err := s.Dispatcher(); !errors.Is(err, bridge.ErrNoClient) || d != nil {
		t.Errorf("dispatcher %v, %v; want ErrNoClient and none", d, err)
	}
	if r, err := s.Revalidator(); !errors.Is(err, bridge.ErrNoClient) || r != nil {
		t.Errorf("revalidator %v, %v; want ErrNoClient and none", r, err)
	}
}

func TestWithNoRecordsTheAppendOnlyCapabilitiesHaveNoMapping(t *testing.T) {
	d, err := bridge.ConnectorSite{Bindings: tushe.FixtureBindings(), Connector: tushe.CaseConnector{Case: &recorder{}}}.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	req := controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_abc", Attempt: 1,
		CapabilityID: tushe.CapRecordInvestigationEvidence, TargetRef: "case_1", TimeoutMS: 1500, Params: map[string]any{"case_id": "case_1", "payload": "p"}}
	if got := d.Dispatch(context.Background(), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
		t.Errorf("result %+v; want a defect NO_ADAPTER_FOR_CAPABILITY and no call", got)
	}
}

// Whoever implements the port names only controller types: this compiles without the adapters package (a fake that cmd/core could be).
type siteWithoutAdapters struct{}

func (siteWithoutAdapters) Dispatcher() (controller.Dispatcher, error)   { return nil, nil }
func (siteWithoutAdapters) Revalidator() (controller.Revalidator, error) { return nil, nil }

var _ bridge.Site = siteWithoutAdapters{}
