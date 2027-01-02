package intake_test

// TRU-14, A1955 (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-16, INV-25, EC-E16): every way a Trust evaluation can end in REJECT asks the Recorder for exactly one record, before the REJECT is
// returned, and the Recorder writes one TRUST_REFUSED beside its DECISION_MADE (trust/recorder, trust_refused_test.go holds the same reasons on PostgreSQL). An UNKNOWN is never recorded as a
// REJECT: the tenant's kill switch is UNKNOWN WRITES_DISABLED at T3 (A2161). Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

const (
	rejTurn = "0a1b2c3d-0000-4000-8000-0000000000a1"
	rejCap  = "syn.cap.write"
	rejPack = "syn.reason.held"
)

// rejPorts answers what the cases below change, and records as the Recorder adapter does: a turn is named by a decision with an incomplete basis and by no other.
type rejPorts struct {
	pol      intake.PolicyEvaluation
	conf     intake.Confirmation
	over     bool
	governed intake.GovernedAnswer
	signals  intake.SecuritySignals // a deterministic detector (A2411), nil when none is wired
	noMode   bool                   // the enterprise set no mode for the capability (A2285)
	recorded []intake.RecordRequest
	recErr   error
}

func (p *rejPorts) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return p.pol, nil
}

func (p *rejPorts) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return p.conf, nil
}

func (p *rejPorts) Exceeded(context.Context, intake.RateQuery) (bool, error) { return p.over, nil }

func (p *rejPorts) HasMode(context.Context, string, string) (bool, error) { return !p.noMode, nil }

func (p *rejPorts) Record(_ context.Context, r intake.RecordRequest) (intake.RecordResult, error) {
	if (r.TurnID == "") != r.Decision.HasCompleteBasis() {
		return intake.RecordResult{}, errors.New("synthetic: a turn on a complete basis, or none on an incomplete one")
	}
	p.recorded = append(p.recorded, r)
	return intake.RecordResult{DecisionID: "dec_synth0001"}, p.recErr
}

type rejGoverned struct{ p *rejPorts }

func (g rejGoverned) Evaluate(context.Context, intake.GovernedQuery) (intake.GovernedAnswer, error) {
	return g.p.governed, nil
}

type rejCaps struct{ *spy }

func (rejCaps) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{rejCap}, nil
}

func (rejCaps) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	return intake.Capability{ID: id, Registered: true, RoleAllowed: true}, nil
}

type rejPlanner struct{}

func (rejPlanner) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	return intake.Plan{Hash: "sha256:" + hex64(), Steps: []intake.PlanStep{{CapabilityID: rejCap, TargetRef: "txn_synth0001", ParamsHash: "sha256:" + hex64()}}}, nil
}

type rejCase struct {
	name, reason string
	step         decide.GateStep
	set          func(*spy, *rejPorts, *intake.Request)
	noTurn       bool // the request is a later step's, which answers no turn of a person
}

func policyRule() []decide.PolicyRuleVersion {
	return []decide.PolicyRuleVersion{{RuleID: "rule_a", PolicyID: "syn.pol", Version: "1.0"}}
}

func rejectCases() []rejCase {
	refusedBy := func(reason string) func(*spy, *rejPorts, *intake.Request) {
		return func(_ *spy, p *rejPorts, _ *intake.Request) {
			p.pol = intake.PolicyEvaluation{Effect: policy.Reject, ReasonCode: reason, Rules: policyRule()}
		}
	}
	governed := func(_ *spy, p *rejPorts, _ *intake.Request) {
		p.governed = intake.GovernedAnswer{Governed: true, Disposition: finality.Reject, ReasonCode: rejPack}
	}
	// A2410: a capability with no mode setting is an ESCALATE (CAPABILITY_NOT_ENABLED), not a REJECT, so modeGate left the table of REJECT places below and its two cases moved to mode_not_set_test.go, which asserts the recorded ESCALATE.
	answered := func(status intake.ConfirmationStatus) func(*spy, *rejPorts, *intake.Request) {
		return func(_ *spy, p *rejPorts, _ *intake.Request) {
			p.conf = intake.Confirmation{Status: status, RequestID: "cfr_synth0001"}
		}
	}
	return []rejCase{
		{"a newer version of the intent exists", "INTENT_INVALID", decide.T1AdmittedIntent, func(s *spy, _ *rejPorts, _ *intake.Request) { s.latest = 3 }, false},
		{"the intent names another person", "UNAUTHENTICATED", decide.T2Session, func(s *spy, _ *rejPorts, _ *intake.Request) { s.intent.PrincipalID = "usr_synth02" }, false},
		{"the capability is prohibited", "PROHIBITED_CAPABILITY", decide.T4Capability, func(s *spy, _ *rejPorts, _ *intake.Request) { s.capability.Prohibited = true }, false},
		{"the capability is not registered", "PROHIBITED_CAPABILITY", decide.T4Capability, func(s *spy, _ *rejPorts, _ *intake.Request) { s.capability.Registered = false }, false},
		{"the intent node is out of scope", "OUT_OF_SCOPE", decide.T5Scope, func(s *spy, _ *rejPorts, _ *intake.Request) { s.inScope = false }, false},
		{"the role is not allowed", "NOT_AUTHORIZED", decide.T6TechnicalAuthority, func(s *spy, _ *rejPorts, _ *intake.Request) { s.roleAllowed = false }, false},
		{"the target is another person's", "NOT_FOUND_OR_NOT_AUTHORIZED", decide.T8BusinessOwnership, func(s *spy, _ *rejPorts, _ *intake.Request) { s.owned = false }, false},
		{"the principal is over the rate", "RATE_LIMITED", decide.T11Policy, func(_ *spy, p *rejPorts, _ *intake.Request) { p.over = true }, false},
		{"no rule permits", "NO_PERMITTING_RULE", decide.T11Policy, func(_ *spy, p *rejPorts, _ *intake.Request) { p.pol = intake.PolicyEvaluation{Effect: policy.Permit} }, false},
		{"a policy rule refuses", rejPack, decide.T11Policy, refusedBy(rejPack), false},
		{"a policy rule refuses, with no turn", rejPack, decide.T11Policy, refusedBy(rejPack), true},
		{"the governed gate refuses", rejPack, decide.T11Policy, governed, false},
		{"the governed gate refuses, with no turn", rejPack, decide.T11Policy, governed, true},
		{"the approver declined", "DECLINED_BY_APPROVER", decide.T13Confirmation, answered(intake.ConfirmationDeclined), false},
		{"a late ACCEPT is refused", "NOT_AUTHORIZED", decide.T13Confirmation, answered(intake.ConfirmationRefused), false},
	}
}

// askedRejectCase is a case, asked of Evaluate or of EvaluateStep.
type askedRejectCase struct {
	rejCase
	laterStep bool
}

// allRejectCases is every case, and every case before T13 again for a later step.
func allRejectCases() []askedRejectCase {
	var all []askedRejectCase
	for _, c := range rejectCases() {
		all = append(all, askedRejectCase{c, false})
		if !c.noTurn && c.step != decide.T13Confirmation {
			c.name += ", for a later step"
			all = append(all, askedRejectCase{c, true})
		}
	}
	return all
}

func evalReject(t *testing.T, set func(*spy, *rejPorts, *intake.Request), noTurn, step bool, recErr error) (intake.Result, *rejPorts) {
	t.Helper()
	s, r := newSpy(), request()
	s.needsWrite, s.capability.ID, s.intent.TargetRef, r.TurnID = true, rejCap, "txn_synth0001", rejTurn
	p := &rejPorts{recErr: recErr, pol: intake.PolicyEvaluation{Effect: policy.Permit, Rules: policyRule(), PermitMatched: true}, conf: intake.Confirmation{Status: intake.ConfirmationNotRequired}}
	set(s, p, &r)
	if noTurn {
		r.TurnID = ""
	}
	svc := s.service()
	svc.Ports.Policies, svc.Ports.Confirmations, svc.Ports.Recorder, svc.Ports.Planner, svc.Ports.Capabilities = p, p, p, rejPlanner{}, rejCaps{s}
	svc.Rates, svc.Governed, svc.Modes = p, rejGoverned{p}, p
	svc.Signals = p.signals
	if step {
		res, err := svc.EvaluateStep(ctx(t), stepOf(r))
		if err != nil {
			t.Fatal(err)
		}
		return res, p
	}
	res, err := svc.Evaluate(ctx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	return res, p
}

func TestEveryRejectOfTrustIsRecordedOnceBeforeItIsReturned(t *testing.T) {
	for _, c := range allRejectCases() {
		res, p := evalReject(t, c.set, c.noTurn, c.laterStep, nil)
		want(t, c.name, res, decide.Reject, c.reason, c.step)
		if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" || len(res.GrantIDs) != 0 {
			t.Errorf("%s: recorded %d times, decision %q, grants %v; want one record, its ID and no grant", c.name, len(p.recorded), res.DecisionID, res.GrantIDs)
			continue
		}
		r := p.recorded[0]
		if r.Decision.Outcome() != decide.Reject || !reflect.DeepEqual(reasons(r.Decision), []string{c.reason}) || len(r.Steps) != 0 || r.PlanHash != "" || r.ConfirmationRequest != nil {
			t.Errorf("%s: recorded %s %v with %d steps", c.name, r.Decision.Outcome(), reasons(r.Decision), len(r.Steps))
		}
	}
}

// stepOf is the request of a later step: a worker asks for it after a handoff, so it answers no turn of a person.
func stepOf(r intake.Request) intake.ContinuationRequest {
	r.TurnID = ""
	return intake.ContinuationRequest{Request: r, CapabilityID: rejCap, Facts: map[string]string{"ref": "case_synth0001"}, Runnable: rejRunnable{}}
}

type rejRunnable struct{}

func (rejRunnable) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return []string{rejCap}, nil
}

// evalStep refuses a later step at T6, before the evidence and the policy were evaluated, unless set says otherwise.
func evalStep(t *testing.T, change func(*spy, *intake.ContinuationRequest), recErr error) (intake.Result, *rejPorts) {
	t.Helper()
	s := newSpy()
	s.needsWrite, s.roleAllowed, s.intent.TargetRef = true, false, "txn_synth0001"
	r := stepOf(request())
	if change != nil {
		change(s, &r)
	}
	p := &rejPorts{recErr: recErr}
	svc := s.service()
	svc.Ports.Recorder, svc.Ports.Capabilities = p, rejCaps{s}
	res, err := svc.EvaluateStep(ctx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	return res, p
}

func TestALaterStepRefusedBeforeThePolicyIsRecordedUnderAKeyOfItsOwn(t *testing.T) { // A1955: it has a null basis and no turn of a person
	res, p := evalStep(t, nil, nil)
	want(t, "a later step", res, decide.Reject, "NOT_AUTHORIZED", decide.T6TechnicalAuthority)
	if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" {
		t.Fatalf("recorded %d times, decision %q; want one record and its ID", len(p.recorded), res.DecisionID)
	}
	key := p.recorded[0].TurnID
	if !regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\z`).MatchString(key) { // UUID version 8: made from the step, never a random client ID
		t.Fatalf("the key is %q", key)
	}
	same := func(name string, change func(*spy, *intake.ContinuationRequest), wantSame bool) {
		_, q := evalStep(t, change, nil)
		if len(q.recorded) != 1 || (q.recorded[0].TurnID == key) != wantSame {
			t.Errorf("%s: %d records, same key %v; want one and %v", name, len(q.recorded), len(q.recorded) == 1 && q.recorded[0].TurnID == key, wantSame)
		}
	}
	same("the same step again", nil, true)
	same("the same step on fresh evidence", func(_ *spy, r *intake.ContinuationRequest) {
		r.Request.EvidenceSnapshotID, r.EvidencePacket = "evs_synth0002", "sha256:"+hex64()
	}, true)
	for name, change := range map[string]func(*spy, *intake.ContinuationRequest){
		"another capability":     func(_ *spy, r *intake.ContinuationRequest) { r.CapabilityID = "syn.cap.other" },
		"another fact":           func(_ *spy, r *intake.ContinuationRequest) { r.Facts["ref"] = "case_synth0002" },
		"a fact of another name": func(_ *spy, r *intake.ContinuationRequest) { r.Facts = map[string]string{"other": "case_synth0001"} },
		"another correlation": func(s *spy, r *intake.ContinuationRequest) {
			s.intent.CorrelationID, r.Request.CorrelationID = "corr_synth0002", "corr_synth0002"
		},
		"another intent": func(s *spy, r *intake.ContinuationRequest) {
			s.intent.IntentID, r.Request.IntentRef = "int_synth0002", "int_synth0002@2"
		},
		"another version": func(s *spy, r *intake.ContinuationRequest) {
			s.intent.Version, s.intent.View.Version, s.latest = 3, 3, 3
			r.Request.IntentRef = "int_synth0001@3"
		},
		"another verified principal": func(s *spy, r *intake.ContinuationRequest) {
			s.intent.PrincipalID, r.Request.Session.PrincipalID = "usr_synth02", "usr_synth02"
		},
		"another tenant": func(s *spy, r *intake.ContinuationRequest) {
			s.intent.TenantID, r.Request.Session.TenantID = "ten_zz", "ten_zz"
		},
	} {
		same(name, change, false)
	}
	if res, _ := evalStep(t, nil, errFault); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("a step's refusal that cannot be recorded: %s %q, want UNKNOWN and none", res.Decision.Outcome(), res.DecisionID)
	}
}

func TestATurnsIDIsTheKeyOfItsFirstEvaluationAndOfNoStep(t *testing.T) { // A581; two steps of one turn are two decisions
	if _, p := evalReject(t, func(s *spy, _ *rejPorts, _ *intake.Request) { s.roleAllowed = false }, false, false, nil); len(p.recorded) != 1 || p.recorded[0].TurnID != rejTurn {
		t.Errorf("a first evaluation recorded %+v, want one under the turn", p.recorded)
	}
	if _, p := evalStep(t, func(_ *spy, r *intake.ContinuationRequest) { r.Request.TurnID = rejTurn }, nil); len(p.recorded) != 1 || p.recorded[0].TurnID == rejTurn {
		t.Errorf("a step recorded %+v, want one under a key of its own", p.recorded)
	}
}

func TestARefusalWithNoAdmittedIntentIsNotRecorded(t *testing.T) { // there is no verified intent to name: a decision record needs its hash (listed as [OPEN])
	res, p := evalStep(t, func(s *spy, _ *intake.ContinuationRequest) { s.getErr = intake.ErrNotFound }, nil)
	want(t, "an unknown intent", res, decide.Reject, "INTENT_INVALID", decide.T1AdmittedIntent)
	if len(p.recorded) != 0 || res.DecisionID != "" {
		t.Errorf("recorded %+v, decision %q", p.recorded, res.DecisionID)
	}
}

func TestARejectThatCannotBeRecordedIsUnknownWhateverRefusedIt(t *testing.T) {
	for _, c := range allRejectCases() {
		if res, _ := evalReject(t, c.set, c.noTurn, c.laterStep, errFault); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
			t.Errorf("%s: %s with decision %q, want UNKNOWN and none", c.name, res.Decision.Outcome(), res.DecisionID)
		}
	}
}

// A2161 (Interim; it changes what this test held, that the kill switch records nothing): an UNKNOWN is never recorded as a REJECT, and one that the kill switch made has its own Decision Record, once, naming the switch.
func TestTheKillSwitchIsUnknownAndIsNeverRecordedAsAReject(t *testing.T) {
	off := func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }
	keys := map[string]string{}
	for name, step := range map[string]bool{"a first evaluation": false, "a later step": true} {
		for range 2 {
			res, p := evalReject(t, off, false, step, nil)
			want(t, name, res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
			if len(p.recorded) != 1 || res.DecisionID != "dec_synth0001" || len(res.GrantIDs) != 0 {
				t.Fatalf("%s: recorded %d times, decision %q, grants %v; want one record, its ID and no grant", name, len(p.recorded), res.DecisionID, res.GrantIDs)
			}
			r := p.recorded[0]
			if r.Decision.Outcome() != decide.Unknown || !reflect.DeepEqual(reasons(r.Decision), []string{"WRITES_DISABLED"}) || len(r.Steps) != 0 || r.PlanHash != "" || r.ConfirmationRequest != nil {
				t.Errorf("%s: recorded %s %v with %d steps", name, r.Decision.Outcome(), reasons(r.Decision), len(r.Steps))
			}
			// The key is not the turn: the turn's own decision, once the switch is off, is another decision.
			if !recKey.MatchString(r.TurnID) || r.TurnID == rejTurn || keys[name] != "" && keys[name] != r.TurnID {
				t.Errorf("%s: the key %q after %q", name, r.TurnID, keys[name])
			}
			keys[name] = r.TurnID
		}
	}
	if keys["a first evaluation"] == keys["a later step"] {
		t.Error("a turn and its step share a key")
	}
}

func TestA2161AnUnknownThatTheKillSwitchDidNotMakeIsNotRecorded(t *testing.T) {
	for name, set := range map[string]func(*spy, *rejPorts, *intake.Request){"the switch cannot be read": func(s *spy, _ *rejPorts, _ *intake.Request) { s.failAt = "Writes.Enabled" },
		"the intent store is down": func(s *spy, _ *rejPorts, _ *intake.Request) { s.getErr = errFault }} {
		res, p := evalReject(t, set, false, false, nil)
		if res.Decision.Outcome() != decide.Unknown || len(p.recorded) != 0 || res.DecisionID != "" {
			t.Errorf("%s: %s, recorded %+v", name, res.Decision.Outcome(), p.recorded)
		}
	}
	// With no turn there is no key: it is returned as before.
	if res, p := evalReject(t, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }, true, false, nil); len(p.recorded) != 0 || res.DecisionID != "" || res.Decision.Outcome() != decide.Unknown {
		t.Errorf("no turn: %s, recorded %+v", res.Decision.Outcome(), p.recorded)
	}
}

func TestA2161AKillSwitchDecisionThatIsNotOnTheRecordSaysSo(t *testing.T) { // EC-E16
	res, _ := evalReject(t, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }, false, false, errFault)
	if res.Decision.Outcome() != decide.Unknown || !reflect.DeepEqual(reasons(res.Decision), []string{"INTERNAL_ERROR"}) || res.DecisionID != "" || res.FailedBecause != "RECORD" || res.FailedError == nil {
		t.Errorf("%s %v, decision %q, because %q (%v)", res.Decision.Outcome(), reasons(res.Decision), res.DecisionID, res.FailedBecause, res.FailedError)
	}
}

// Every place of this package that builds a REJECT outside the gate table is one of the cases above, or has its own test named here: t13AgentIneligible is
// TestT13AnAgentsIntentUnderSelfOrARoleIsARecordedRefusal and TestT13AnAgentsRefusalTheRecordCannotTakeIsUnknown (t13_agent_test.go; it needs the confirmation fixtures of the package): a new place fails here until it has its own case.
func TestEveryPlaceThatBuildsARejectHasACase(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]int{}
	for _, f := range pkgs["intake"].Files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Reject" {
						places[fn.Name.Name]++
					}
				}
				return true
			})
		}
	}
	if want := map[string]int{"t8": 1, "policyOutcome": 2, "rateLimited": 1, "refuseOverRate": 1, "governedGate": 1, "t13Declined": 1, "t13Refused": 1, "t13AgentIneligible": 1}; !reflect.DeepEqual(places, want) {
		t.Errorf("a REJECT is built in %v, want %v: give the new place its own case", places, want)
	}
}
