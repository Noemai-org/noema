package intake

// A2309 (REQ-TRU-002, REQ-TRU-004, REQ-TRU-010, REQ-TRU-012; INV-03, INV-16, INV-20): a later step has no exemption. While the escalation plan wrote to a case system, a step that named its
// recorded ESCALATE passed T3, T4, T10 and T11 on it. Nothing of the POC writes after a handoff, so every gate holds a later step as it holds a first request. Every value is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

func laterStep(ev *evaluation, capability string) *evaluation {
	ev.intent.CorrelationID = "corr_synth01"
	ev.step = &stepScope{capabilityID: capability}
	return ev
}

// T10: each state the pack routes to a person ends a later step in ESCALATE, whatever the pack allows on a frozen target.
func TestALaterStepEndsAtT10LikeAFirstRequest(t *testing.T) {
	allowed := []string{tCreateCap}
	for name, rec := range map[string]Reconciliation{
		"an unknown outcome":                  {Classification: reconcile.ExecutionOutcomeUnknown, EscalateReason: tPackCode},
		"an unknown outcome, frozen":          {Classification: reconcile.ExecutionOutcomeUnknown, Frozen: true, AllowedUnderFreeze: allowed, EscalateReason: tPackCode},
		"a contradiction":                     {Classification: reconcile.ContradictoryState, EscalateReason: tPackCode},
		"a contradiction, frozen, listed":     {Classification: reconcile.ContradictoryState, Frozen: true, AllowedUnderFreeze: allowed, EscalateReason: tPackCode},
		"a contradiction, frozen, not listed": {Classification: reconcile.ContradictoryState, Frozen: true, EscalateReason: tPackCode},
		"a confirmed compensation, listed":    {Classification: reconcile.CompensationConfirmed, AllowedUnderFreeze: allowed, EscalateReason: tPackCode},
		"a confirmed compensation, no reason": {Classification: reconcile.CompensationConfirmed, AllowedUnderFreeze: allowed},
	} {
		d, trace := run(t, laterStep(newEv(t, &fake{rec: rec}).withCapability(tCreateCap), tCreateCap), decide.T10Reconciliation)
		if d.Outcome() != decide.Escalate || trace[len(trace)-1].Step != decide.T10Reconciliation || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s, trace %v; want ESCALATE at T10", name, d.Outcome(), trace)
		}
	}
}

type stepPorts struct {
	*fake
	needs, enabled, registered, prohibited bool
	authorized                             []string
	checked                                []string
	enabledAsked                           int
}

func (p *stepPorts) NeedsWrite(context.Context, AdmittedIntent) (bool, error) { return p.needs, nil }
func (p *stepPorts) Enabled(context.Context, string) (bool, error) {
	p.enabledAsked++
	return p.enabled, nil
}
func (p *stepPorts) Requested(context.Context, AdmittedIntent) (Capability, bool, error) {
	return Capability{ID: tCreateCap, Registered: p.registered, Prohibited: p.prohibited}, true, nil
}
func (p *stepPorts) Authorized(context.Context, AdmittedIntent) ([]string, error) {
	return p.authorized, nil
}

func stepEv(t *testing.T, change func(*stepPorts)) (*evaluation, *stepPorts) {
	t.Helper()
	p := &stepPorts{fake: &fake{}, needs: true, enabled: true, registered: true, authorized: []string{tCreateCap}}
	change(p)
	ev := laterStep(newEv(t, p.fake), tCreateCap)
	ev.svc.Ports.Writes, ev.svc.Ports.Capabilities = p, p
	return ev, p
}

// T3: a step of an intent that leads to no write fails closed, and the kill switch stops one that leads to a write.
func TestALaterStepIsAWriteOnlyWhenItsIntentIs(t *testing.T) {
	ev, p := stepEv(t, func(p *stepPorts) { p.needs = false })
	d, trace := run(t, ev, decide.T3WritesEnabled)
	failedClosed(t, "a step of a read", d, trace, decide.T3WritesEnabled)
	if p.enabledAsked != 0 {
		t.Error("the kill switch was read for a step that is not a write")
	}
	ev, _ = stepEv(t, func(p *stepPorts) { p.enabled = false })
	d, trace = run(t, ev, decide.T3WritesEnabled)
	stopped(t, "writes disabled", d, trace, decide.T3WritesEnabled, decide.Unknown, []string{"WRITES_DISABLED"},
		decide.Authority{Technical: decide.NotEvaluated, Policy: decide.NotEvaluated, Business: decide.NotEvaluated})
}

// T4: a step whose capability is prohibited or unregistered is refused.
func TestALaterStepOfAProhibitedOrUnregisteredCapabilityIsRefusedAtT4(t *testing.T) {
	for name, change := range map[string]func(*stepPorts){"prohibited": func(p *stepPorts) { p.prohibited = true }, "unregistered": func(p *stepPorts) { p.registered = false }} {
		ev, _ := stepEv(t, change)
		d, trace := run(t, ev, decide.T4Capability)
		if d.Outcome() == decide.Allow || trace[len(trace)-1].Step != decide.T4Capability || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s %v; want the step refused at T4", name, d.Outcome(), trace)
		}
	}
}

type queryRunnable struct{ got []RunnableQuery }

func (r *queryRunnable) Runnable(_ context.Context, q RunnableQuery) ([]string, error) {
	r.got = append(r.got, q)
	return []string{tCreateCap}, nil
}

// The authorized set of a step is its own capability, and only when the intent's own set holds it. The Runnable port is asked about that capability alone (A1258).
func TestALaterStepIsAuthorizedOnlyByItsIntent(t *testing.T) {
	ev, _ := stepEv(t, func(*stepPorts) {})
	q := &queryRunnable{}
	ev.step.runnable = q
	if got, err := ev.authorizedCapabilities(context.Background()); err != nil || len(got) != 1 || got[0] != tCreateCap || len(q.got) != 1 || q.got[0].CapabilityID != tCreateCap {
		t.Fatalf("authorized %v, %v, asked %+v; want the step's capability, asked once by its name", got, err, q.got)
	}
	ev, _ = stepEv(t, func(p *stepPorts) { p.authorized = []string{tWriteCap} })
	ev.step.runnable = &queryRunnable{}
	if got, err := ev.authorizedCapabilities(context.Background()); err == nil {
		t.Fatalf("a step outside its intent's set was authorized: %v", got)
	}
}

// T11: a later step is held to the hourly limit of its capability like a first request.
func TestALaterStepIsHeldToItsRate(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, _ := writeEv(t, []string{tCreateCap}, rf)
	if over, err := laterStep(ev, tCreateCap).overRate(context.Background(), []string{tCreateCap}); !over || err != nil {
		t.Errorf("over %v, %v; want the limit to hold", over, err)
	}
	ev, _ = writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	ev.capability = &Capability{ID: tCreateCap, Registered: true}
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "a direct ask over the limit", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
}
