package bridge_test

// A1314 (REQ-EXE-002, REQ-EXE-006, INV-03; PERD 27.2, A916): the follow-up steps of the escalation carry the case's reason code in the plan, as create does, because the write's key is built from it;
// it is never sent to the target. The route names its case, and the case must be the grant's target. Every value is SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestEvidenceWithTheReasonCodeDispatchesAndTheTargetIsNotSentIt(t *testing.T) {
	rec := &recordsRecorder{write: ack}
	req := evidenceReq()
	req.Params["reason_code"] = "REASON_ONE"
	got := bridge.CaseDispatcher{Case: &recorder{}, Records: rec}.Dispatch(context.Background(), req)
	if got.Class != controller.TransportAck2xx || len(rec.evidence) != 1 {
		t.Fatalf("result %+v, %d calls; want one dispatched append", got, len(rec.evidence))
	}
	want := adapters.AppendEvidenceInput{IdempotencyKey: "idk_v1_ev", TenantID: "ten_aa", CaseID: "case_01", Payload: `{"note":"card used at 14:02"}`, Timeout: 1500 * time.Millisecond}
	if rec.evidence[0] != want {
		t.Errorf("the target was sent %+v; want %+v, with no reason code", rec.evidence[0], want)
	}
}

func TestARouteWithItsCaseAndTheReasonCodeDispatches(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "x", RawCode: "200"}}
	got := bridge.CaseDispatcher{Case: r}.Dispatch(context.Background(), routeReq())
	if got.Class != controller.TransportAck2xx || len(r.routes) != 1 {
		t.Fatalf("result %+v, %d calls; want one dispatched route", got, len(r.routes))
	}
	if in := r.routes[0]; in.CaseID != "case_01" || in.OwnerQueue != routeReq().Params["owner_queue"] || in.ExpectedVersionToken != "v7" {
		t.Errorf("route input %+v", in)
	}
}

func TestARouteWithNoCaseInItsPlanIsMissingAParameterAndMakesNoCall(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx}}
	req := routeReq()
	delete(req.Params, "case_id")
	got := bridge.CaseDispatcher{Case: r}.Dispatch(context.Background(), req)
	if got.Class != controller.TransportDefect || got.RawCode != "MISSING_PARAMETER" || len(r.routes) != 0 {
		t.Errorf("result %+v, %d calls; want MISSING_PARAMETER and no call", got, len(r.routes))
	}
}

// A1315: the grant's target is the transaction, and the follow-up writes act on the plan's case: evidence and route dispatch to it with the grant of the live shape.
func TestFollowUpsOfTheLiveGrantShapeDispatchToThePlansCase(t *testing.T) {
	if evidenceReq().TargetRef != "sim.transaction:TX1" || routeReq().TargetRef != "sim.transaction:TX1" {
		t.Fatal("the fixtures are not of the live shape")
	}
	rec := &recordsRecorder{write: ack}
	if got := (bridge.CaseDispatcher{Case: &recorder{}, Records: rec}).Dispatch(context.Background(), evidenceReq()); got.Class != controller.TransportAck2xx || len(rec.evidence) != 1 || rec.evidence[0].CaseID != "case_01" {
		t.Errorf("evidence: %+v, %+v", got, rec.evidence)
	}
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "x"}}
	if got := (bridge.CaseDispatcher{Case: r}).Dispatch(context.Background(), routeReq()); got.Class != controller.TransportAck2xx || len(r.routes) != 1 || r.routes[0].CaseID != "case_01" || r.routes[0].ExpectedVersionToken != "v7" {
		t.Errorf("route: %+v, %+v", got, r.routes)
	}
}

// A1315: the complaints are read for the case, not for the grant's target.
func TestTheComplaintsReadAreThoseOfThePlansCase(t *testing.T) {
	rec := &recordsRecorder{cpage: adapters.ComplaintPage{Complete: true}}
	got, err := bridge.CaseRevalidator{Case: &recorder{get: ownCase("OPEN", "v1")}, Records: rec}.Revalidate(context.Background(), grant(),
		controller.PlanStep{CapabilityID: bridge.CapLogComplaintReference, Params: complaintReq().Params})
	if err != nil || !got.Passed || len(rec.cfinds) != 1 || rec.cfinds[0].CaseID != "case_01" || rec.cfinds[0].TenantID != "ten_aa" {
		t.Errorf("%+v, %v, finds %+v", got, err, rec.cfinds)
	}
}

func TestARouteWithAnUnknownParameterIsStillRefused(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx}}
	req := routeReq()
	req.Params["priority"] = "HIGH"
	got := bridge.CaseDispatcher{Case: r}.Dispatch(context.Background(), req)
	if got.Class != controller.TransportDefect || got.RawCode != "UNKNOWN_PARAMETER" || len(r.routes) != 0 {
		t.Errorf("result %+v, %d calls; want UNKNOWN_PARAMETER and no call", got, len(r.routes))
	}
}
