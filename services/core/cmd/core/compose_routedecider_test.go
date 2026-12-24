package main

import (
	"context"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

type recordingStepDecider struct{ got trustport.StepRequest }

func (r *recordingStepDecider) DecideStep(_ context.Context, s trustport.StepRequest) (trustport.RouteResult, error) {
	r.got = s
	return trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_x", GrantIDs: []string{"grt_x"}}, nil
}

// A1316, A1257, REQ-TRU-010: the route step is decided as a step of the escalation that follows the disposition the workflow names. Dropping the disposition made the intake refuse the step
// as one that leads to no write (STEP_NOT_WRITE) in the live G1 run, after the create and the evidence had both been verified.
func TestTheRouteStepCarriesItsDispositionToTrust(t *testing.T) {
	step := &recordingStepDecider{}
	res, err := routeDecider{next: step}.DecideRoute(context.Background(), RouteDecision{TenantID: "ten_a", CorrelationID: "corr_a", CaseID: "cas_a", OwnerQueue: "QUEUE_A", CapabilityID: "cap.route", DispositionDecisionID: "dec_disp"})
	if err != nil || res.DecisionID != "dec_x" || len(res.GrantIDs) != 1 {
		t.Fatalf("result %+v, %v", res, err)
	}
	if step.got.DispositionDecisionID != "dec_disp" || step.got.CaseID != "cas_a" || step.got.OwnerQueue != "QUEUE_A" || step.got.CapabilityID != "cap.route" || step.got.WithEvidencePacket {
		t.Fatalf("the step request %+v does not carry the disposition, the case, the queue and the capability, without an evidence packet", step.got)
	}
	if _, err := (routeDecider{next: step}).DecideRoute(context.Background(), RouteDecision{TenantID: "ten_a", CorrelationID: "corr_a", CapabilityID: "cap.route"}); err == nil {
		t.Fatal("a route that names no case was decided")
	}
}
