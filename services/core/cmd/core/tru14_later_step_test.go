package main

// TRU-14, A1955 (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-12, INV-25, EC-E16): a later step that Trust refuses before the evidence and the policy were evaluated is in the Record, once. Real over
// a migrated PostgreSQL: the intake, the Recorder adapter, the Writer and the chain (the rig of US-18). SYNTHETIC: every identity, and the role that is refused.

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// refusedRole refuses every role (T6); refusedScope refuses every intent node (T5).
type refusedRole struct{}

func (refusedRole) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return false, nil
}

type refusedScope struct{}

func (refusedScope) InScope(context.Context, string, string) (bool, error) { return false, nil }

func (w *us18World) step(ref string) intake.ContinuationRequest {
	return intake.ContinuationRequest{Request: intake.Request{Session: intake.Session{TenantID: confTenant, PrincipalID: us18User, Role: us18Session.Role}, CorrelationID: us18Corr, IntentRef: us18Intent + "@1",
		EvidenceSnapshotID: "evs_AA1"}, CapabilityID: us18Pack.Capability, Facts: map[string]string{"ref": ref}, Runnable: w.svc.Runnable}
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
	step := w.step("ref_AA")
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
	if other := refuse(w.step("ref_BB")); other == first {
		t.Error("another step was given the first step's record")
	}
	turn := step.Request
	turn.TurnID = us18Turn.RequestID
	res, err := w.svc.Evaluate(deadline(t), turn)
	if err != nil || res.DecisionID == "" || res.DecisionID == first {
		t.Errorf("the turn's own refusal: %v, %q; want a record of its own", err, res.DecisionID)
	}
	one(3, "two steps and one turn")

	foreign := w.step("ref_AA") // the same step named by a session of another tenant: it finds no intent, and no record
	foreign.Request.Session.TenantID = n14Other
	if res, err := w.svc.EvaluateStep(deadline(t), foreign); err != nil || res.DecisionID != "" {
		t.Errorf("another tenant's session was given %q (%v)", res.DecisionID, err)
	}
	w.svc.Ports.Authority, w.svc.Ports.Scope = us18Allowed{}, refusedScope{} // the same step, now refused for another reason: never the first record, and never a second one under its key
	if res, err := w.svc.EvaluateStep(deadline(t), step); err != nil || res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("the step refused for another reason: %v %s %q, want UNKNOWN", err, res.Decision.Outcome(), res.DecisionID)
	}
	one(3, "after a foreign session and a changed reason")
	w.nothingWritten()
	w.chainVerifies()
}

// A2309 (REQ-TRU-002, REQ-TRU-010, REQ-TRU-012; INV-03, INV-16, INV-20): a handoff on the Record exempts nothing. After it, a step for the write is held by every gate as a first request is, and only when each of them
// lets it through is there one grant, which the hour counts.
func TestALaterStepAfterARecordedHandoffIsHeldByEveryGate(t *testing.T) {
	const planted = 2
	for name, c := range map[string]struct {
		hold    func(w *us18World, trust *handoffTrust)
		outcome decide.Outcome
		reason  string
	}{
		"nothing holds it":   {func(*us18World, *handoffTrust) {}, decide.Allow, ""},
		"T3: writes are off": {func(w *us18World, _ *handoffTrust) { w.svc.Ports.Writes = writesOff{w.svc.Ports.Writes} }, decide.Unknown, "WRITES_DISABLED"},
		"T4: the write is prohibited": {func(w *us18World, _ *handoffTrust) {
			w.svc.Ports.Capabilities = prohibitedWrite{w.svc.Ports.Capabilities}
		}, decide.Reject, "PROHIBITED_CAPABILITY"},
		"T10: the target is in doubt":  {func(w *us18World, _ *handoffTrust) { w.svc.Ports.Reconciler = contradicted{} }, decide.Escalate, firstPackID("reason.contradictory_state")},
		"T11: the policy hands it off": {func(_ *us18World, trust *handoffTrust) { trust.direct = false }, decide.Escalate, "zz.reason.handed_off"},
		"T11: its hour is used up":     {func(w *us18World, _ *handoffTrust) { w.limitTo(planted) }, decide.Reject, "RATE_LIMITED"},
	} {
		t.Run(name, func(t *testing.T) {
			w, trust, _ := newHandoffWorld(t)
			w.writeGrants(planted)
			w.seal("AA1", us18Pack.Before)
			if res := w.evaluate(w.snap); res.Decision.Outcome() != decide.Escalate || res.DecisionID == "" {
				t.Fatalf("the handoff: %s %q", res.Decision.Outcome(), res.DecisionID)
			}
			trust.direct = true
			w.limitTo(planted + 1)
			c.hold(w, trust)
			w.seal("BB2", us18Pack.Before)
			step := w.step("ref_AA")
			step.Request.EvidenceSnapshotID, step.Request.TurnID = w.snap, us18Turn.RequestID
			res, err := w.svc.EvaluateStep(deadline(t), step)
			if err != nil {
				t.Fatal(err)
			}
			want := map[bool]int{true: 1, false: 0}[c.outcome == decide.Allow]
			if got := reasonsOf(res.Decision); res.Decision.Outcome() != c.outcome || len(res.GrantIDs) != want || (c.reason != "" && !slices.Contains(got, c.reason)) {
				t.Errorf("%s %v, grants %v (%s %v); want %s %s and %d grants", res.Decision.Outcome(), got, res.GrantIDs, res.FailedBecause, res.FailedError, c.outcome, c.reason, want)
			}
			if n := w.count(`SELECT count(*) FROM decision_grant`); n != planted+want {
				t.Errorf("%d grants, want the %d planted ones and %d", n, planted, want)
			}
			if w.executed != 0 {
				t.Errorf("%d executions; want none", w.executed)
			}
			if want == 1 { // its grant used the hour up, though a handoff came before it
				w.seal("CC3", us18Pack.Before)
				step.Request.EvidenceSnapshotID = w.snap
				if res, err := w.svc.EvaluateStep(deadline(t), step); err != nil || res.Decision.Outcome() != decide.Reject || !slices.Equal(reasonsOf(res.Decision), []string{"RATE_LIMITED"}) {
					t.Errorf("the next step: %v %s %v; want RATE_LIMITED", err, res.Decision.Outcome(), reasonsOf(res.Decision))
				}
			}
		})
	}
}

// limitTo gives Trust the real rate adapter with an hourly limit.
func (w *us18World) limitTo(limit int) {
	w.t.Helper()
	r, err := trustport.NewRates(trustport.PoolsOf(map[string]*pgxpool.Pool{confTenant: w.trust}), everyLimit(limit), 10*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	w.svc.Rates = r
}

// writesOff is the kill switch, engaged.
type writesOff struct{ intake.Writes }

func (writesOff) Enabled(context.Context, string) (bool, error) { return false, nil }

// prohibitedWrite prohibits every capability.
type prohibitedWrite struct{ intake.Capabilities }

func (p prohibitedWrite) Requested(ctx context.Context, a intake.AdmittedIntent) (intake.Capability, bool, error) {
	c, ok, err := p.Capabilities.Requested(ctx, a)
	c.Prohibited = true
	return c, ok, err
}

func (p prohibitedWrite) Check(ctx context.Context, tenant, capability, role string) (intake.Capability, error) {
	c, err := p.Capabilities.Check(ctx, tenant, capability, role)
	c.Prohibited = true
	return c, err
}

// contradicted finds a target whose sources contradict each other, frozen, with the write on the list of what a freeze allows: the list exempts no step from the handoff.
type contradicted struct{}

func (contradicted) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	return intake.Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, AllowedUnderFreeze: []string{us18Pack.Capability}, EscalateReason: firstPackID("reason.contradictory_state")}, nil
}

const n14Other = "ten_bb"

type us18Allowed struct{}

func (us18Allowed) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}
