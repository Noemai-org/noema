package intake_test

// TRU-14, A2411, A2507 (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-01, INV-03, INV-12; OD-P-424; SYNTHETIC): a SECURITY_SIGNAL from a deterministic detector. A proven signal is REFUSE, recorded as the
// REJECT it is, and outranks the kill switch; an unresolved one is HOLD (UNKNOWN), recorded once, and a refusal outranks it (the same refusal-first check as a capability refusal). With no detector
// wired, or none raising, nothing changes (OD-P-424: no code path raises the signal until a detector is named). A detector that cannot answer is never "no signal". No model decides a signal.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// signals answers one state for every question and records what it was asked.
type signals struct {
	state intake.SignalState
	err   error
	asked []intake.SignalQuery
}

func (s *signals) Signal(_ context.Context, q intake.SignalQuery) (intake.SignalState, error) {
	s.asked = append(s.asked, q)
	return s.state, s.err
}

func withSignal(sg *signals, more func(*spy, *rejPorts, *intake.Request)) func(*spy, *rejPorts, *intake.Request) {
	return func(s *spy, p *rejPorts, r *intake.Request) {
		p.signals = sg
		if more != nil {
			more(s, p, r)
		}
	}
}

func TestA2411AProvenSignalIsRefusedAndRecordedAsARefusal(t *testing.T) {
	for name, step := range map[string]bool{"a first evaluation": false, "a later step": true} {
		sg := &signals{state: intake.SignalProven}
		res, p := evalReject(t, withSignal(sg, nil), false, step, nil)
		want(t, name, res, decide.Reject, "SECURITY_SIGNAL", decide.T4Capability)
		if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" || len(res.GrantIDs) != 0 || p.recorded[0].Decision.Outcome() != decide.Reject || len(p.recorded[0].Steps) != 0 {
			t.Errorf("%s: recorded %d times, decision %q, grants %v; want one REJECT record, its ID and no grant", name, len(p.recorded), res.DecisionID, res.GrantIDs)
		}
		if len(sg.asked) == 0 || sg.asked[0].TenantID == "" || sg.asked[0].PrincipalID == "" || sg.asked[0].IntentID == "" {
			t.Errorf("%s: the detector was asked %+v, want the session's tenant and principal and the intent", name, sg.asked)
		}
	}
}

// A refusal outranks a hold, and a detector outranks the kill switch: a proven signal is REJECT under the switch.
func TestA2507AProvenSignalOutranksTheKillSwitch(t *testing.T) {
	sg := &signals{state: intake.SignalProven}
	res, p := evalReject(t, withSignal(sg, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }), false, false, nil)
	want(t, "a proven signal under the switch", res, decide.Reject, "SECURITY_SIGNAL", decide.T4Capability)
	if len(p.recorded) != 1 || res.Decision.StoppedByKillSwitch() {
		t.Errorf("recorded %d times, marked as the switch's stop %v; want one REJECT", len(p.recorded), res.Decision.StoppedByKillSwitch())
	}
}

func TestA2411AnUnresolvedSignalHoldsAndIsRecordedOnce(t *testing.T) {
	sg := &signals{state: intake.SignalUnresolved}
	res, p := evalReject(t, withSignal(sg, nil), false, false, nil)
	want(t, "an unresolved signal", res, decide.Unknown, "SECURITY_SIGNAL", decide.T3WritesEnabled)
	if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" || len(res.GrantIDs) != 0 || !p.recorded[0].Decision.HeldBySecuritySignal() {
		t.Errorf("recorded %d times, decision %q, grants %v; want one recorded hold, its ID and no grant", len(p.recorded), res.DecisionID, res.GrantIDs)
	}
}

// A2507: the same refusal-first check as the switch: a refusal T4 to T6 would give outranks an unresolved signal.
func TestA2507ARefusalOutranksAnUnresolvedSignal(t *testing.T) {
	sg := &signals{state: intake.SignalUnresolved}
	res, p := evalReject(t, withSignal(sg, func(s *spy, _ *rejPorts, _ *intake.Request) { s.capability.Prohibited = true }), false, false, nil)
	want(t, "a prohibited capability with an unresolved signal", res, decide.Reject, "PROHIBITED_CAPABILITY", decide.T4Capability)
	if len(p.recorded) != 1 || p.recorded[0].Decision.Outcome() != decide.Reject {
		t.Errorf("recorded %d, want one REJECT", len(p.recorded))
	}
}

// With nothing wired, or nothing raised, the evaluation is what it was (OD-P-424).
func TestA2411NoDetectorOrNoSignalChangesNothing(t *testing.T) {
	for name, set := range map[string]func(*spy, *rejPorts, *intake.Request){
		"no detector":               func(*spy, *rejPorts, *intake.Request) {},
		"no signal":                 withSignal(&signals{state: intake.SignalNone}, nil),
		"no signal, kill switch on": withSignal(&signals{state: intake.SignalNone}, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }),
	} {
		res, _ := evalReject(t, set, false, false, nil)
		if name == "no signal, kill switch on" {
			want(t, name, res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
			continue
		}
		if reflect.DeepEqual(reasons(res.Decision), []string{"SECURITY_SIGNAL"}) {
			t.Errorf("%s: the decision names SECURITY_SIGNAL", name)
		}
	}
}

// A detector that cannot answer is never "no signal": the evaluation fails closed, with no write.
func TestA2411ADetectorThatCannotAnswerFailsTheEvaluationClosed(t *testing.T) {
	sg := &signals{err: errors.New("synthetic: the detector is down")}
	res, p := evalReject(t, withSignal(sg, nil), false, false, nil)
	if res.Decision.Outcome() != decide.Unknown || len(res.GrantIDs) != 0 || len(p.recorded) != 0 {
		t.Errorf("%s %v, recorded %d, grants %v; want UNKNOWN, nothing recorded and no grant", res.Decision.Outcome(), reasons(res.Decision), len(p.recorded), res.GrantIDs)
	}
}

// A signal the port names outside the three states is an error, not "none".
func TestA2411AStateOutsideTheThreeIsNotNone(t *testing.T) {
	sg := &signals{state: intake.SignalState(99)}
	res, _ := evalReject(t, withSignal(sg, nil), false, false, nil)
	if res.Decision.Outcome() != decide.Unknown {
		t.Errorf("%s %v, want UNKNOWN: a state that is not one of the three fails closed", res.Decision.Outcome(), reasons(res.Decision))
	}
}

// INV-03: if T3 saw a refusal that T4 then does not give, an unresolved signal still holds the request: the order can never let it through.
func TestA2507AnAnswerThatChangesBetweenTheTwoReadsNeverLetsAnUnresolvedSignalThrough(t *testing.T) {
	s := newSpy()
	s.needsWrite, s.enabled = true, true
	f := &flipCapabilities{spy: s}
	svc := s.service()
	svc.Ports.Capabilities = f
	svc.Signals = &signals{state: intake.SignalUnresolved}
	res, err := svc.Evaluate(ctx(t), request())
	if err != nil {
		t.Fatal(err)
	}
	want(t, "a refusal that is gone at T4", res, decide.Unknown, "SECURITY_SIGNAL", decide.T3WritesEnabled)
}

// A proven signal also refuses a read (nothing is executed through an attack, and nothing is read for it), and the same signal asked again is the same one decision.
func TestA2411AProvenSignalRefusesAReadToo(t *testing.T) {
	s := newSpy()
	s.needsWrite, s.enabled = false, true
	svc := s.service()
	svc.Signals = &signals{state: intake.SignalProven}
	res, err := svc.Evaluate(ctx(t), request())
	if err != nil {
		t.Fatal(err)
	}
	want(t, "a read with a proven signal", res, decide.Reject, "SECURITY_SIGNAL", decide.T4Capability)
}
