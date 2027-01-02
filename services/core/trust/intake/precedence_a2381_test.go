package intake_test

// TRU-14, A2381 (Founder ruling of 29 Dec 2026, relayed by the Architect; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-03, INV-16, EC-E16): the precedence is REFUSE, then HOLD, then HANDOFF, then EXECUTE.
// The tenant's kill switch is a HOLD (UNKNOWN WRITES_DISABLED, T3); a refusal that T4, T5 or T6 would give (a prohibited capability, an intent node out of scope, a session role the node does not allow)
// outranks it and is recorded as the REJECT it is. With nothing to refuse the kill switch stands, as TestTheKillSwitchIsUnknownAndIsNeverRecordedAsAReject holds. Every value is SYNTHETIC.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestA2381ARefusalOutranksTheKillSwitchAndIsRecordedAsARefusal(t *testing.T) {
	for _, c := range []struct {
		name   string
		set    func(*spy, *rejPorts, *intake.Request)
		reason string
		layers decide.LayerResult // the technical layer the decision names
	}{
		{"a prohibited capability", func(s *spy, _ *rejPorts, _ *intake.Request) { s.capability.Prohibited = true }, "PROHIBITED_CAPABILITY", decide.NotEvaluated},
		{"an intent node out of scope", func(s *spy, _ *rejPorts, _ *intake.Request) { s.inScope = false }, "OUT_OF_SCOPE", decide.NotEvaluated},
		{"a role the node does not allow", func(s *spy, _ *rejPorts, _ *intake.Request) { s.roleAllowed = false }, "NOT_AUTHORIZED", decide.Fail},
		{"a session with no role", func(_ *spy, _ *rejPorts, r *intake.Request) { r.Session.Role = "" }, "NOT_AUTHORIZED", decide.Fail},
	} {
		for name, step := range map[string]bool{"a first evaluation": false, "a later step": true} {
			set := func(s *spy, p *rejPorts, r *intake.Request) { s.enabled = false; c.set(s, p, r) }
			res, p := evalReject(t, set, false, step, nil)
			who := c.name + ", " + name
			if got := res.Decision.Outcome(); got != decide.Reject {
				t.Errorf("%s: %s %v, want REJECT: a refusal outranks a hold", who, got, reasons(res.Decision))
				continue
			}
			if got := reasons(res.Decision); !reflect.DeepEqual(got, []string{c.reason}) {
				t.Errorf("%s: reasons %v, want [%s]", who, got, c.reason)
			}
			if got := res.Decision.Authority().Technical; got != c.layers {
				t.Errorf("%s: the technical layer is %v, want %v", who, got, c.layers)
			}
			// The Record: exactly one, before the REJECT is returned, naming the refusal and not the switch; no step and no grant.
			if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" || len(res.GrantIDs) != 0 {
				t.Errorf("%s: recorded %d times, decision %q, grants %v; want one record, its ID and no grant", who, len(p.recorded), res.DecisionID, res.GrantIDs)
				continue
			}
			r := p.recorded[0]
			if r.Decision.Outcome() != decide.Reject || !reflect.DeepEqual(reasons(r.Decision), []string{c.reason}) || len(r.Steps) != 0 || r.PlanHash != "" || r.ConfirmationRequest != nil {
				t.Errorf("%s: recorded %s %v with %d steps", who, r.Decision.Outcome(), reasons(r.Decision), len(r.Steps))
			}
			if res.Decision.StoppedByKillSwitch() {
				t.Errorf("%s: the refusal is marked as the kill switch's stop", who)
			}
		}
	}
}

// The other side of the order: the switch alone is still a HOLD, and a switch that cannot be read is not a refusal and not a hold that was recorded.
func TestA2381TheKillSwitchStillHoldsWhenNothingIsRefused(t *testing.T) {
	res, p := evalReject(t, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }, false, false, nil)
	want(t, "the switch alone", res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
	if len(p.recorded) != 1 || p.recorded[0].Decision.Outcome() != decide.Unknown {
		t.Errorf("recorded %d, want one UNKNOWN", len(p.recorded))
	}
}

// A refusal is never reached by a read the switch does not stop: a read with the switch on goes past T3 as before, and the refusal is T4's as before.
func TestA2381AReadWithTheSwitchOnIsRefusedAtItsOwnStep(t *testing.T) {
	s := newSpy()
	s.needsWrite, s.enabled, s.capability.Prohibited = false, false, true
	res := eval(t, s, request())
	want(t, "a prohibited read with the switch on", res, decide.Reject, "PROHIBITED_CAPABILITY", decide.T4Capability)
}

// An unclear case is a hold: when the question a refusal would turn on cannot be read, the switch stops the write and the evaluation does not fail with an internal error.
func TestA2381AQuestionThatCannotBeReadLeavesTheKillSwitchInForce(t *testing.T) {
	for _, at := range []string{"Capabilities.Requested", "Scope.InScope", "Authority.RoleAllowed"} {
		s := newSpy()
		s.needsWrite, s.enabled, s.failAt = true, false, at
		res := eval(t, s, request())
		want(t, "the switch with "+at+" unreadable", res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
	}
}

// flipCapabilities refuses on its first answer and allows on every later one, as a registry that changed between two reads would.
type flipCapabilities struct {
	*spy
	asked int
}

func (f *flipCapabilities) Requested(ctx context.Context, a intake.AdmittedIntent) (intake.Capability, bool, error) {
	f.asked++
	c, present, err := f.spy.Requested(ctx, a)
	c.Prohibited = f.asked == 1
	return c, present, err
}

// If T3 saw a refusal that T4 then does not give, the switch still holds the write: the order can never let a write through (INV-03, INV-16).
func TestA2381AnAnswerThatChangesBetweenTheTwoReadsNeverLetsTheWriteThrough(t *testing.T) {
	s := newSpy()
	s.needsWrite, s.enabled = true, false
	f := &flipCapabilities{spy: s}
	svc := s.service()
	svc.Ports.Capabilities = f
	res, err := svc.Evaluate(ctx(t), request())
	if err != nil {
		t.Fatal(err)
	}
	want(t, "a refusal that is gone at T4", res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
}
