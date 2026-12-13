package intake

// A1257 (interim; REQ-TRU-002, REQ-TRU-004, REQ-TRU-010; INV-03, INV-05, INV-16): a continuation of the escalation plan whose disposition the Record verifies is the write of its
// evaluation at T3 and T4 (and so at T10, T11, T12 and T14, which read what T3 and T4 set). Anything the Record does not verify fails closed at T3. Every value is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type a1257Ports struct {
	*fake
	needs, enabled    bool
	capReg, capProhib bool
	checked           []string
	enabledAsked      int
}

func (p *a1257Ports) NeedsWrite(context.Context, AdmittedIntent) (bool, error) { return p.needs, nil }
func (p *a1257Ports) Enabled(context.Context, string) (bool, error) {
	p.enabledAsked++
	return p.enabled, nil
}
func (p *a1257Ports) Check(_ context.Context, _, id, _ string) (Capability, error) {
	p.checked = append(p.checked, id)
	return Capability{ID: id, Registered: p.capReg, Prohibited: p.capProhib}, nil
}

func a1257Ev(t *testing.T, p *a1257Ports, disp *dispFake, cap string) *evaluation {
	t.Helper()
	ev := newEv(t, p.fake)
	ev.svc.Ports.Writes, ev.svc.Ports.Capabilities = p, p
	ev.svc.Escalation = planSet{tCreateCap: true}
	if disp != nil {
		ev.svc.Dispositions = disp
	}
	ev.intent.CorrelationID = tCorr
	ev.step = &stepScope{capabilityID: cap, disposition: tDisp}
	return ev
}

func newA1257Ports() *a1257Ports { return &a1257Ports{fake: &fake{}, enabled: true, capReg: true} }

func TestA1257AVerifiedEscalationStepIsAWriteAtT3AndT4(t *testing.T) {
	p := newA1257Ports()
	ev := a1257Ev(t, p, goodDisposition(), tCreateCap)
	_, trace := run(t, ev, decide.T3WritesEnabled)
	wentOn(t, "T3 for a verified step", trace, decide.T3WritesEnabled)
	if !ev.late.needsWrite || p.enabledAsked != 1 {
		t.Errorf("needsWrite %v, kill switch asked %d times; want the step treated as a write", ev.late.needsWrite, p.enabledAsked)
	}
	_, trace = run(t, ev, decide.T4Capability)
	wentOn(t, "T4 for a verified step", trace, decide.T4Capability)
	if ev.capability == nil || ev.capability.ID != tCreateCap || len(p.checked) != 1 || p.checked[0] != tCreateCap {
		t.Errorf("capability %+v, registry asked %v; want the step's capability, asked once", ev.capability, p.checked)
	}
}

func TestA1257WritesDisabledStopsAVerifiedStepAtT3(t *testing.T) {
	p := newA1257Ports()
	p.enabled = false
	d, trace := run(t, a1257Ev(t, p, goodDisposition(), tCreateCap), decide.T3WritesEnabled)
	stopped(t, "writes disabled", d, trace, decide.T3WritesEnabled, decide.Unknown, []string{"WRITES_DISABLED"},
		decide.Authority{Technical: decide.NotEvaluated, Policy: decide.NotEvaluated, Business: decide.NotEvaluated})
}

func TestA1257AProhibitedOrUnregisteredStepCapabilityIsRefusedAtT4(t *testing.T) {
	for name, mut := range map[string]func(*a1257Ports){"prohibited": func(p *a1257Ports) { p.capProhib = true }, "unregistered": func(p *a1257Ports) { p.capReg = false }} {
		p := newA1257Ports()
		mut(p)
		d, trace := run(t, a1257Ev(t, p, goodDisposition(), tCreateCap), decide.T4Capability)
		if d.Outcome() == decide.Allow || trace[len(trace)-1].Step != decide.T4Capability || trace[len(trace)-1].Result != decide.StepTerminal {
			t.Errorf("%s: %s %v; want the step refused at T4", name, d.Outcome(), trace)
		}
	}
}

func TestA1257AnUnverifiedDispositionFailsClosedAtT3(t *testing.T) {
	other := func(mut func(*dispFake)) *dispFake { d := goodDisposition(); mut(d); return d }
	for name, c := range map[string]struct {
		disp *dispFake
		cap  string
	}{
		"not on the Record":             {&dispFake{}, tCreateCap},
		"another intent":                {other(func(d *dispFake) { d.d.IntentID = "int_synth0002" }), tCreateCap},
		"another correlation":           {other(func(d *dispFake) { d.d.CorrelationID = "corr_synth02" }), tCreateCap},
		"not an ESCALATE":               {other(func(d *dispFake) { d.d.Outcome = "REJECT" }), tCreateCap},
		"a capability outside the plan": {goodDisposition(), tWriteCap},
		"no Dispositions port":          {nil, tCreateCap},
	} {
		p := newA1257Ports()
		d, trace := run(t, a1257Ev(t, p, c.disp, c.cap), decide.T3WritesEnabled)
		failedClosed(t, name, d, trace, decide.T3WritesEnabled)
		if p.enabledAsked != 0 {
			t.Errorf("%s: the kill switch was read for a step that is not a write", name)
		}
	}
}

func TestA1257AnUnreadableRecordFailsClosedAtT3(t *testing.T) {
	disp := goodDisposition()
	disp.err = context.DeadlineExceeded
	d, trace := run(t, a1257Ev(t, newA1257Ports(), disp, tCreateCap), decide.T3WritesEnabled)
	failedClosed(t, "unreadable Record", d, trace, decide.T3WritesEnabled)
}

func TestA1257TheFirstEvaluationIsUnchanged(t *testing.T) {
	p := newA1257Ports()
	ev := a1257Ev(t, p, goodDisposition(), tCreateCap)
	ev.step = nil
	_, trace := run(t, ev, decide.T3WritesEnabled)
	wentOn(t, "first evaluation of a read", trace, decide.T3WritesEnabled)
	if ev.late.needsWrite || p.enabledAsked != 0 {
		t.Errorf("a first evaluation of a read became a write")
	}
}

// authorizedProbe answers the intent's own authorized set: it never holds the escalation plan's capability, as in production.
type authorizedProbe struct{ *a1257Ports }

type runnableOf []string

func (r runnableOf) Runnable(context.Context, RunnableQuery) ([]string, error) { return r, nil }

func (authorizedProbe) Authorized(context.Context, AdmittedIntent) ([]string, error) {
	return []string{tWriteCap}, nil
}

func TestA1257AVerifiedStepIsAuthorizedByThePlanAndTheRecordAndNothingWider(t *testing.T) {
	p := newA1257Ports()
	ev := a1257Ev(t, p, goodDisposition(), tCreateCap)
	ev.svc.Ports.Capabilities = authorizedProbe{p}
	ev.step.runnable = runnableOf{tCreateCap}
	got, err := ev.authorizedCapabilities(context.Background())
	if err != nil || len(got) != 1 || got[0] != tCreateCap {
		t.Fatalf("authorized %v, %v; want exactly the step's capability", got, err)
	}
	// An unverified step keeps the intent's own set, and the step is outside it: it is never decided.
	ev = a1257Ev(t, p, &dispFake{}, tCreateCap)
	ev.svc.Ports.Capabilities = authorizedProbe{p}
	if _, err := ev.authorizedCapabilities(context.Background()); err == nil {
		t.Fatal("an unverified step outside the intent's set was authorized")
	}
}

type queryRunnable struct{ got []RunnableQuery }

func (r *queryRunnable) Runnable(_ context.Context, q RunnableQuery) ([]string, error) {
	r.got = append(r.got, q)
	return []string{tCreateCap}, nil
}

// A1258 item 1: the Runnable port is asked about the step's own capability, so it reads that step's node and not the whole graph.
func TestA1258TheRunnablePortIsAskedAboutTheStepsOwnCapability(t *testing.T) {
	p := newA1257Ports()
	ev := a1257Ev(t, p, goodDisposition(), tCreateCap)
	ev.svc.Ports.Capabilities = authorizedProbe{p}
	q := &queryRunnable{}
	ev.step.runnable = q
	if _, err := ev.authorizedCapabilities(context.Background()); err != nil || len(q.got) != 1 || q.got[0].CapabilityID != tCreateCap {
		t.Fatalf("queries %+v, %v; want one, naming the step's capability", q.got, err)
	}
}
