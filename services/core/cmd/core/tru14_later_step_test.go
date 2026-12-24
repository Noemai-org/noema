package main

// TRU-14, A1955 (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-12, INV-25, EC-E16): a later step that Trust refuses before the evidence and the policy were evaluated is in the Record, once. Real over
// a migrated PostgreSQL: the intake, the Recorder adapter, the Writer and the chain (the rig of US-18). SYNTHETIC: every identity, and the role that is refused.

import (
	"context"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// refusedRole refuses every role (T6); refusedScope refuses every intent node (T5).
type refusedRole struct{}

func (refusedRole) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return false, nil
}

type refusedScope struct{}

func (refusedScope) InScope(context.Context, string, string) (bool, error) { return false, nil }

func (w *us18World) step(ref, disposition string) intake.ContinuationRequest {
	return intake.ContinuationRequest{Request: intake.Request{Session: intake.Session{TenantID: confTenant, PrincipalID: us18User, Role: us18Session.Role}, CorrelationID: us18Corr, IntentRef: us18Intent + "@1",
		EvidenceSnapshotID: "evs_AA1"}, CapabilityID: us18Pack.Capability, Facts: map[string]string{"ref": ref}, Runnable: w.svc.Runnable, DispositionDecisionID: disposition}
}

func TestALaterStepRefusedEarlyIsRecordedOnceAndNeverAsAnother(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	w.svc.Ports.Authority = refusedRole{}
	refuse := func(r intake.ContinuationRequest) string {
		t.Helper()
		res, err := w.svc.EvaluateStep(deadline(t), r)
		if err != nil || res.Decision.Outcome() != decide.Reject || res.DecisionID == "" || len(res.GrantIDs) != 0 {
			t.Fatalf("%v %s %q %v; want a recorded REJECT with no grant", err, res.Decision.Outcome(), res.DecisionID, res.GrantIDs)
		}
		return res.DecisionID
	}
	one := func(want int, what string) {
		t.Helper()
		if d, r, n := w.events("DECISION_MADE"), w.events("TRUST_REFUSED"), w.count(`SELECT count(*) FROM decision_record WHERE outcome = 'REJECT'`); d != want || r != want || n != want {
			t.Errorf("%s: %d DECISION_MADE, %d TRUST_REFUSED, %d rows; want %d of each", what, d, r, n, want)
		}
	}
	step := w.step("case_AA", "dec_DISPAA")
	ids := make([]string, 4)
	var wg sync.WaitGroup
	for i := range ids { // four workers refused at once on the same step
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := w.svc.EvaluateStep(deadline(t), step); err == nil {
				ids[i] = res.DecisionID
			}
		}()
	}
	wg.Wait()
	first := refuse(step)
	for _, id := range ids {
		if id != first {
			t.Errorf("a retry of one step gave %q, want %q", id, first)
		}
	}
	one(1, "one step, five times")
	if other := refuse(w.step("case_BB", "dec_DISPAA")); other == first {
		t.Error("another step was given the first step's record")
	}
	if other := refuse(w.step("case_AA", "dec_DISPBB")); other == first {
		t.Error("the step of another prior decision was given the first step's record")
	}
	turn := step.Request
	turn.TurnID = us18Turn.RequestID
	res, err := w.svc.Evaluate(deadline(t), turn)
	if err != nil || res.DecisionID == "" || res.DecisionID == first {
		t.Errorf("the turn's own refusal: %v, %q; want a record of its own", err, res.DecisionID)
	}
	one(4, "three steps and one turn")

	foreign := w.step("case_AA", "dec_DISPAA") // the same step named by a session of another tenant: it finds no intent, and no record
	foreign.Request.Session.TenantID = n14Other
	if res, err := w.svc.EvaluateStep(deadline(t), foreign); err != nil || res.DecisionID != "" {
		t.Errorf("another tenant's session was given %q (%v)", res.DecisionID, err)
	}
	w.svc.Ports.Authority, w.svc.Ports.Scope = us18Allowed{}, refusedScope{} // the same step, now refused for another reason: never the first record, and never a second one under its key
	if res, err := w.svc.EvaluateStep(deadline(t), step); err != nil || res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("the step refused for another reason: %v %s %q, want UNKNOWN", err, res.Decision.Outcome(), res.DecisionID)
	}
	one(4, "after a foreign session and a changed reason")
	w.nothingWritten()
	w.chainVerifies()
}

const n14Other = "ten_bb"

type us18Allowed struct{}

func (us18Allowed) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}
