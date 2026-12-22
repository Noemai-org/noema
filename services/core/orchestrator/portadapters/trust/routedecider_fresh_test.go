package trustport_test

// A1258 (item 2; REQ-EXE-006, REQ-TRU-002; INV-03, INV-12, INV-19): every step of the escalation graph is decided on a fresh read. The snapshot sealed before the create does not hold the
// case; the one sealed just before the step does, and the scope names it. A read that fails is an error and Trust is not asked. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// freshSpy seals "evs_fresh" when asked, and the scope then names it: the newest snapshot of the correlation.
type freshSpy struct {
	sc    *scopeStub
	asked []string
	corr  []string
	err   error
}

func (f *freshSpy) Refresh(ctx context.Context, s intake.Session, intentRef string) error {
	f.corr = append(f.corr, telemetry.CorrelationFrom(ctx))
	f.asked = append(f.asked, s.TenantID+"/"+s.PrincipalID+"/"+intentRef)
	if f.err == nil {
		f.sc.s.EvidenceSnapshotID = "evs_fresh"
	}
	return f.err
}

func TestAStepIsDecidedOnTheSnapshotSealedJustBeforeIt(t *testing.T) {
	for _, c := range []trustport.StepRequest{
		{RouteRequest: trustport.RouteRequest{TenantID: "ten_1", CorrelationID: "corr_1", CapabilityID: createCap}, DispositionDecisionID: "dec_disp"},
		{RouteRequest: routeReq(), DispositionDecisionID: "dec_disp"},
	} {
		s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
		sc := routeScope()
		f := &freshSpy{sc: sc}
		d := decider(s, sc)
		d.Fresh = f
		if _, err := d.DecideStep(ctx(t), c); err != nil {
			t.Fatal(err)
		}
		if len(f.asked) != 1 || f.asked[0] != "ten_1/prn_1/int_1@2" {
			t.Errorf("fresh reads %v; want one, for the admitted intent as the recorded session", f.asked)
		}
		if got := s.got[0].Request.EvidenceSnapshotID; got != "evs_fresh" {
			t.Errorf("%s: the step was decided on %s; want the fresh snapshot", c.CapabilityID, got)
		}
	}
}

func TestWithoutAFreshReadTheStepKeepsTheSnapshotOfTheScope(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	if _, err := decider(s, routeScope()).DecideStep(ctx(t), trustport.StepRequest{RouteRequest: routeReq()}); err != nil {
		t.Fatal(err)
	}
	if got := s.got[0].Request.EvidenceSnapshotID; got != "evs_1" {
		t.Errorf("decided on %s; want the scope's own snapshot", got)
	}
}

func TestAFreshReadThatFailsIsAnErrorAndTrustIsNotAsked(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	sc := routeScope()
	f := &freshSpy{sc: sc, err: errors.New("the source could not be read")}
	d := decider(s, sc)
	d.Fresh = f
	if _, err := d.DecideStep(ctx(t), trustport.StepRequest{RouteRequest: routeReq()}); err == nil || len(s.got) != 0 {
		t.Fatalf("err %v, Trust asked %d times; want an error and Trust not asked", err, len(s.got))
	}
}

// The fresh read runs under the step's own correlation, as the first read does under the request's: the screen of the payloads it reads puts its event on that chain and refuses a read with
// none (REQ-CTX-007, REQ-AUD-004; A1257b).
func TestTheFreshReadRunsUnderTheStepsCorrelation(t *testing.T) {
	s := &stepSpy{res: withAllow(t, allowed("grt_1"))}
	sc := routeScope()
	f := &freshSpy{sc: sc}
	d := decider(s, sc)
	d.Fresh = f
	if _, err := d.DecideStep(ctx(t), trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: "ten_1", CorrelationID: "corr_ab", CapabilityID: createCap}}); err != nil {
		t.Fatal(err)
	}
	if len(f.corr) != 1 || f.corr[0] != "corr_ab" {
		t.Errorf("the fresh read saw correlations %v; want corr_ab", f.corr)
	}
	if len(s.corr) != 1 || s.corr[0] != "corr_ab" { // Trust reads the sealed payloads too, through the same screen
		t.Errorf("Trust was asked under correlations %v; want corr_ab", s.corr)
	}
}
