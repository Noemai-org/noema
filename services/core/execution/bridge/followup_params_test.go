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

func TestARouteWhoseCaseIsNotTheGrantsTargetIsATargetMismatch(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx}}
	req := routeReq()
	req.Params["case_id"] = "case_02"
	got := bridge.CaseDispatcher{Case: r}.Dispatch(context.Background(), req)
	if got.Class != controller.TransportDefect || got.RawCode != "TARGET_MISMATCH" || len(r.routes) != 0 {
		t.Errorf("result %+v, %d calls; want TARGET_MISMATCH and no call", got, len(r.routes))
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
