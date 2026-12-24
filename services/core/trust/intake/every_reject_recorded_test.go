package intake_test

// TRU-14, A1955 (REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-16, INV-25, EC-E16): every way a Trust evaluation can end in REJECT asks the Recorder for exactly one record, before the REJECT is
// returned, and the Recorder writes one TRUST_REFUSED beside its DECISION_MADE (trust/recorder, trust_refused_test.go holds the same reasons on PostgreSQL). An UNKNOWN is never recorded as a
// REJECT: the tenant's kill switch is UNKNOWN WRITES_DISABLED at T3. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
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

func evalReject(t *testing.T, set func(*spy, *rejPorts, *intake.Request), noTurn bool, recErr error) (intake.Result, *rejPorts) {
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
	svc.Rates, svc.Governed = p, rejGoverned{p}
	res, err := svc.Evaluate(ctx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	return res, p
}

func TestEveryRejectOfTrustIsRecordedOnceBeforeItIsReturned(t *testing.T) {
	for _, c := range rejectCases() {
		res, p := evalReject(t, c.set, c.noTurn, nil)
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

func TestARejectThatCannotBeRecordedIsUnknownWhateverRefusedIt(t *testing.T) {
	for _, c := range rejectCases() {
		if res, _ := evalReject(t, c.set, c.noTurn, errFault); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
			t.Errorf("%s: %s with decision %q, want UNKNOWN and none", c.name, res.Decision.Outcome(), res.DecisionID)
		}
	}
}

func TestTheKillSwitchIsUnknownAndIsNeverRecordedAsAReject(t *testing.T) {
	res, p := evalReject(t, func(s *spy, _ *rejPorts, _ *intake.Request) { s.enabled = false }, false, nil)
	want(t, "the kill switch", res, decide.Unknown, "WRITES_DISABLED", decide.T3WritesEnabled)
	if len(p.recorded) != 0 {
		t.Errorf("an UNKNOWN was recorded: %+v", p.recorded)
	}
}

// Every place of this package that builds a REJECT outside the gate table is one of the cases above: a new place fails here until it has its own case.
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
	if want := map[string]int{"t8": 1, "policyOutcome": 2, "rateLimited": 1, "governedGate": 1, "t13Declined": 1, "t13Refused": 1}; !reflect.DeepEqual(places, want) {
		t.Errorf("a REJECT is built in %v, want %v: give the new place its own case", places, want)
	}
}
