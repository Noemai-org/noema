package main

// TRU-05 (US-08, US-20, EC-T04; REQ-TRU-005, REQ-RCV-001; INV-01, INV-03, INV-12, INV-26, AGENT-08): the policy changes after the grant of a handoff was issued. Execution voids the
// grant, Trust decides the same step again and the new grant is written with. The composed runs use the stack of rcv04_g2_partial_test.go: the real Execution side over a migrated PostgreSQL, the
// synthetic case target's own binary, the real Outcome verifier and EscalateCase; a stand-in signs and stores the grants as Trust would, so Trust's own evaluation of a step is not under test here
// (trust/intake and trust/recorder test it). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

func createAgain() workflows.RouteGrantRequest {
	return workflows.RouteGrantRequest{TenantID: "ten_a", CorrelationID: "corr_abc123", DispositionDecisionID: "dec_disp", PlannedQueue: "QUEUE_IDLE", Step: workflows.StepCreate}
}

// The second decision is Trust's own, asked as the first was: the same step of the same handoff, after the same disposition.
func TestTheCreateIsAskedOfTrustAgainAsItWasTheFirstTime(t *testing.T) {
	second := &stepStub{res: allow()}
	acts := &workflows.EscalateActivities{}
	plugCreateGrants(acts, plannedSteps{trust: second, create: tstCreate})
	if acts.Create == nil {
		t.Fatal("the activities have no issuer for the create")
	}
	got, err := acts.IssueCreateGrant(escCtx(t), createAgain())
	if err != nil || got != "grt_create" {
		t.Fatalf("grant %q, %v", got, err)
	}
	want := trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: "ten_a", CorrelationID: "corr_abc123", CapabilityID: tstCreate}, DispositionDecisionID: "dec_disp"}
	if len(second.reqs) != 1 || second.reqs[0] != want { // the request of escalationStart.Start
		t.Errorf("Trust was asked %+v; want %+v", second.reqs, want)
	}
}

// INV-01: anything but an ALLOW with a decision and one grant is no grant, and a request that does not name what the step needs never reaches Trust. Without Trust nothing is plugged.
func TestNoCreateGrantWithoutTrustsAllow(t *testing.T) {
	ok := allow()
	for name, tr := range map[string]*stepStub{
		"escalate":    {res: trustport.RouteResult{Outcome: "ESCALATE", DecisionID: "dec_x", GrantIDs: []string{"grt_x"}}},
		"error":       {err: errors.New("trust down"), res: ok},
		"no decision": {res: trustport.RouteResult{Outcome: "ALLOW", GrantIDs: ok.GrantIDs}},
		"no grant":    {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_x"}},
		"two grants":  {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_x", GrantIDs: []string{"grt_a", "grt_b"}}},
		"not a grant": {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_x", GrantIDs: []string{"x"}}},
		"bare prefix": {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_x", GrantIDs: []string{"grt_"}}},
	} {
		if got, err := (createGrantIssuer{trust: tr, capability: tstCreate}).IssueCreateGrant(escCtx(t), createAgain()); err == nil || got != "" || len(tr.reqs) != 1 {
			t.Errorf("%s: grant %q, %v, Trust asked %d times", name, got, err, len(tr.reqs))
		}
	}
	for name, cut := range map[string]func(*workflows.RouteGrantRequest){
		"tenant": func(r *workflows.RouteGrantRequest) { r.TenantID = "" }, "correlation": func(r *workflows.RouteGrantRequest) { r.CorrelationID = "" },
		"disposition": func(r *workflows.RouteGrantRequest) { r.DispositionDecisionID = "" },
	} {
		tr, req := &stepStub{res: ok}, createAgain()
		cut(&req)
		if got, err := (createGrantIssuer{trust: tr, capability: tstCreate}).IssueCreateGrant(escCtx(t), req); err == nil || got != "" || len(tr.reqs) != 0 {
			t.Errorf("no %s: grant %q, %v, Trust asked %d times; want a refusal before Trust", name, got, err, len(tr.reqs))
		}
	}
	acts := &workflows.EscalateActivities{}
	plugCreateGrants(acts, plannedSteps{})
	plugCreateGrants(nil, plannedSteps{trust: &stepStub{}})
	if acts.Create != nil {
		t.Error("an issuer without Trust was plugged in")
	}
}

// The composition plugs the issuer into the activities it builds, before the worker takes them.
func TestTheCompositionPlugsTheCreateIssuerBeforeTheWorkerStarts(t *testing.T) {
	src, err := os.ReadFile("compose.go")
	if err != nil {
		t.Fatal(err)
	}
	built, plugged, started := strings.Index(string(src), "= composeWorkerActivities("), strings.Index(string(src), "\n\tplugCreateGrants(workerActs, steps)"), strings.Index(string(src), "d, workerActs")
	if built < 0 || plugged < built || started < plugged {
		t.Fatalf("composeWorkerActivities at %d, plugCreateGrants at %d, the worker at %d; want that order", built, plugged, started)
	}
}

// g2pSteps is Trust's step decision as the worker asks for it, over the stand-in. after runs once a grant was issued: what happens between the new grant and its check.
type g2pSteps struct {
	trust *g2pTrust
	after func() error
	asked int
}

func (s *g2pSteps) DecideStep(ctx context.Context, r trustport.StepRequest) (trustport.RouteResult, error) {
	s.asked++
	if r.CapabilityID != tstCreate || r.TenantID != g2pTenant || r.CorrelationID != g2pCorr || r.DispositionDecisionID != g2pDisposition {
		return trustport.RouteResult{}, errors.New("not the create of this case")
	}
	id, err := s.trust.issueCreate(ctx)
	if err == nil && s.after != nil {
		err = s.after()
	}
	return trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_g2pagain", GrantIDs: []string{id}}, err
}

// voidedCase issues the create's grant under 1.0, then publishes 1.1, and gives the case the issuer of the composition.
func voidedCase(t *testing.T) (*g2pWorld, *g2pSteps, string) {
	t.Helper()
	w := newG2PWorld(t)
	grant, err := w.trust.issueCreate(g2pCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.trust.publish(t, "1.1"); err != nil {
		t.Fatal(err)
	}
	steps := &g2pSteps{trust: w.trust}
	plugCreateGrants(w.acts, plannedSteps{trust: steps, create: tstCreate})
	return w, steps, grant
}

func (w *g2pWorld) voids(t *testing.T) int {
	t.Helper()
	return w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND payload->>'reason' = 'POLICY_SUPERSEDED'`, g2pTenant)
}

// US-08 on the real Execution side: the grant of 1.0 is void and never spent, the case is created once, under a grant of 1.1, and ends VERIFIED. Both versions stay on the Record's tables.
func TestAHandoffWhosePolicyChangedIsWrittenUnderTheNewPolicy(t *testing.T) {
	w, steps, grant := voidedCase(t)
	res := w.runBudget(t, grant, orchestrator.PERDMaxDispatchesPerKey)
	if res.Status != workflows.StatusVerified || res.Create.GrantID == grant || res.Create.State != "ACKNOWLEDGED" || res.Create.Attempt != 1 || steps.asked != 1 {
		t.Fatalf("result %+v, Trust asked %d times; want VERIFIED on a new grant", res, steps.asked)
	}
	if n := w.voids(t); n != 1 {
		t.Errorf("%d GRANT_VOIDED POLICY_SUPERSEDED events; want 1", n)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND status = 'VOID' AND json->>'policy_version' = 'pol_g2p@1.0'`:  1,
		`SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND status = 'SPENT' AND json->>'policy_version' = 'pol_g2p@1.1'`: 3,
		`SELECT count(DISTINCT json->>'policy_version') FROM decision_record WHERE tenant_id = $1`:                                  2,
		`SELECT count(*) FROM grant_spend WHERE tenant_id = $1`:                                                                     3,
	} {
		if got := w.count(t, q, g2pTenant); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grant); n != 0 {
		t.Errorf("the voided grant was spent %d times", n)
	}
	if truth := w.tg.state(t); len(truth.Cases) != 1 {
		t.Errorf("the target holds %d cases; want 1", len(truth.Cases))
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}

// A second publication lands between the new grant and its check: the new grant is void too, the budget is used up, and the case stops with nothing spent, sent or asked again.
func TestASecondPublicationUsesUpTheBudgetAndNothingIsWritten(t *testing.T) {
	w, steps, grant := voidedCase(t)
	steps.after = func() error { return w.trust.publish(t, "1.2") }
	res := w.runBudget(t, grant, orchestrator.PERDMaxDispatchesPerKey)
	if res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateVoid || steps.asked != 1 {
		t.Fatalf("result %+v, Trust asked %d times; want STOPPED %s after one second decision", res, steps.asked, workflows.ReasonCreateVoid)
	}
	events := w.events(t)
	if w.voids(t) != 2 || slices.Contains(events, "GRANT_SPENT") || slices.Contains(events, "DISPATCH_ATTEMPTED") || len(w.tg.state(t).Cases) != 0 {
		t.Errorf("events %v; want two voids and nothing spent or dispatched", events)
	}
}
