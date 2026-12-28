package workflows_test

// TRU-05 (US-08, US-20, EC-T04, EC-T07; REQ-TRU-005, REQ-RCV-001, REQ-EXE-006; INV-03, INV-07, INV-26, INV-30, AGENT-08): a grant of the handoff that was voided before anything was
// dispatched goes back to Trust, which decides the same step again; the new grant is presented once. Only a void with nothing dispatched does, only for the reasons a new decision can answer, and
// only within the configured budget. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const superseded = "POLICY_SUPERSEDED"

// redecideScript is the evidence script whose issuers answer from a queue per step, so a step can be given a second and a third grant. An empty queue is a refusal.
type redecideScript struct {
	*evidenceScript
	queue map[string][]string
	reqs  map[string][]workflows.RouteGrantRequest
}

func (s *redecideScript) next(step string, req workflows.RouteGrantRequest) (string, error) {
	s.note("issue:" + step)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs[step] = append(s.reqs[step], req)
	if len(s.queue[step]) == 0 {
		return "", errors.New("Trust did not allow the step")
	}
	id := s.queue[step][0]
	s.queue[step] = s.queue[step][1:]
	return id, nil
}

func (s *redecideScript) IssueCreateGrant(_ context.Context, r workflows.RouteGrantRequest) (string, error) {
	return s.next("create", r)
}

func (s *redecideScript) IssueEvidenceGrant(_ context.Context, r workflows.RouteGrantRequest) (string, error) {
	return s.next("evidence", r)
}

func (s *redecideScript) IssueRouteGrant(_ context.Context, r workflows.RouteGrantRequest) (string, error) {
	return s.next("route", r)
}

// newRedecideScript acknowledges and verifies the grants 1 to 3 of every step. The create's first grant is the input's.
func newRedecideScript() *redecideScript {
	s := &redecideScript{evidenceScript: newEvidenceScript(), reqs: map[string][]workflows.RouteGrantRequest{},
		queue: map[string][]string{"create": {"grt_create2", "grt_create3"}, "evidence": {"grt_evidence", "grt_evidence2", "grt_evidence3"}, "route": {"grt_route", "grt_route2", "grt_route3"}}}
	for _, step := range []string{"create", "evidence", "route"} {
		for _, n := range []string{"2", "3"} {
			id := "grt_" + step + n
			s.runs[id], s.verdicts[id] = acked(id, "rcp_"+step+n), workflows.VerdictAchieved
		}
	}
	return s
}

func (s *redecideScript) void(grant, reason string) { s.runs[grant] = voided(grant, reason) }

func voided(grant, reason string) workflows.GrantRun {
	return workflows.GrantRun{GrantID: grant, Void: reason}
}

func budget(n int) workflows.EscalateInput {
	in := input()
	in.MaxDispatchesPerKey, in.RecordEvidence, in.DispositionDecisionID = n, true, "dec_disp"
	return in
}

func runRedecide(t *testing.T, s *redecideScript, in workflows.EscalateInput) (workflows.EscalateResult, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(workflows.EscalateCase, workflowOptions())
	env.RegisterActivity(&workflows.EscalateActivities{Executor: s, Reader: s, Issuer: s, Evidence: s, Verifier: s, Create: s})
	env.ExecuteWorkflow(workflows.EscalateWorkflowName, in)
	if err := env.GetWorkflowError(); err != nil {
		return workflows.EscalateResult{}, err
	}
	var res workflows.EscalateResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

// steps of the case: the grant each presents first and the stop its void gives.
var redecideSteps = []struct{ step, reason string }{
	{"create", workflows.ReasonCreateVoid}, {"evidence", workflows.ReasonEvidenceVoid}, {"route", workflows.ReasonRouteVoid},
}

// US-08, US-20: the policy changed after the grant. At every step of the case the voided grant goes back to Trust and the new grant's write is done and verified; the voided one is never verified or
// presented again.
func TestAStepWhosePolicyChangedIsDecidedAgainAndTheCaseGoesOn(t *testing.T) {
	for _, c := range redecideSteps {
		s := newRedecideScript()
		first, second := "grt_"+c.step, "grt_"+c.step+"2"
		s.void(first, superseded)
		res, err := runRedecide(t, s, budget(2))
		if err != nil || res.Status != workflows.StatusVerified || res.Reason != "" {
			t.Errorf("%s: %+v, %v; want VERIFIED after a second decision", c.step, res, err)
			continue
		}
		if s.count("execute:"+first) != 2 || s.count("execute:"+second) != 1 || s.count("verify:"+second) != 1 { // the prefix of the first is the second's too
			t.Errorf("%s: calls %v; want each grant presented once and the new one verified", c.step, s.calls)
		}
		if slices.Contains(s.calls, "verify:"+first) {
			t.Errorf("%s: a voided grant was verified: %v", c.step, s.calls)
		}
	}
}

// The new decision is about the same step: the disposition, the correlation and the case are those of the first, and the result names the grant that was written with.
func TestTheSecondDecisionIsAskedForTheSameStep(t *testing.T) {
	s := newRedecideScript()
	for _, c := range redecideSteps {
		s.void("grt_"+c.step, superseded)
	}
	res, err := runRedecide(t, s, budget(2))
	if err != nil || res.Status != workflows.StatusVerified {
		t.Fatalf("%+v, %v", res, err)
	}
	if r := s.reqs["create"]; len(r) != 1 || r[0] != (workflows.RouteGrantRequest{TenantID: tenantID, CorrelationID: "corr_abc123", PlannedQueue: input().PlannedQueue, DispositionDecisionID: "dec_disp", Step: workflows.StepCreate}) {
		t.Errorf("the create was asked for with %+v", r)
	}
	for step, name := range map[string]string{"evidence": workflows.StepEvidence, "route": workflows.StepRoute} {
		if r := s.reqs[step]; len(r) != 2 || r[0] != r[1] || r[1].Step != name || r[1].CaseID != "case_1" || r[1].DispositionDecisionID != "dec_disp" {
			t.Errorf("%s was asked for with %+v; want the same request twice", step, r)
		}
	}
	if res.Create.GrantID != "grt_create2" || res.EvidenceGrantID != "grt_evidence2" || res.RouteGrantID != "grt_route2" {
		t.Errorf("the result names %s, %s, %s; want the grants that were written with", res.Create.GrantID, res.EvidenceGrantID, res.RouteGrantID)
	}
}

// Every reason the Record accepts for a void, so a reason added later has to be placed here. A kill switch, a signature, a binding and a changed intent are not answered by a second decision of the
// same step, and a stale version was refused by the target after a dispatch (US-19: no automatic retry).
func TestOnlyAVoidANewDecisionCanAnswerIsDecidedAgain(t *testing.T) {
	again := map[string]bool{superseded: true, "EXPIRED": true, "STATE_CHANGED": true, "REVALIDATION_UNAVAILABLE": true,
		"SIGNATURE_INVALID": false, "BINDING_MISMATCH": false, "WRITES_DISABLED": false, "INTENT_SUPERSEDED": false, "REJECTED_STALE_VERSION": false}
	reasons := chain.GrantVoidReasons()
	if len(reasons) != len(again) {
		t.Fatalf("the Record knows %d reasons and this test places %d", len(reasons), len(again))
	}
	for _, reason := range append(reasons, "A_REASON_NOBODY_KNOWS") {
		for _, c := range redecideSteps {
			s := newRedecideScript()
			s.void("grt_"+c.step, reason)
			res, err := runRedecide(t, s, budget(2))
			if err != nil {
				t.Fatal(err)
			}
			if again[reason] {
				if res.Status != workflows.StatusVerified {
					t.Errorf("%s at %s: %s/%s; want VERIFIED", reason, c.step, res.Status, res.Reason)
				}
				continue
			}
			if res.Status != workflows.StatusStopped || res.Reason != c.reason || slices.Contains(s.calls, "execute:grt_"+c.step+"2") {
				t.Errorf("%s at %s: %s/%s, calls %v; want STOPPED %s with no second grant", reason, c.step, res.Status, res.Reason, s.calls, c.reason)
			}
		}
	}
}

// AGENT-08, INV-03, INV-07: a grant that was spent, a receipt of any kind and a lost race are never decided again, whatever else the run says.
func TestAGrantThatWasSpentIsNeverDecidedAgain(t *testing.T) {
	for name, run := range map[string]workflows.GrantRun{
		"replay":                {Replayed: true},
		"replay and a void":     {Replayed: true, Void: superseded},
		"unknown outcome":       {ReceiptID: "rcp_1", State: "OUTCOME_UNKNOWN", TransportClass: "TIMEOUT"},
		"unknown and a void":    {ReceiptID: "rcp_1", State: "OUTCOME_UNKNOWN", Void: superseded},
		"a state and a void":    {State: "DISPATCHED", Void: superseded},
		"stale version receipt": {ReceiptID: "rcp_1", State: "REJECTED_STALE_VERSION", Void: "STATE_CHANGED"},
		"raced":                 {Raced: true},
		"raced and a void":      {Raced: true, Void: superseded},
		"attempt and a void":    {Attempt: 1, Void: superseded},
	} {
		for _, c := range redecideSteps {
			s := newRedecideScript()
			run.GrantID = "grt_" + c.step
			s.runs[run.GrantID], s.verdicts[run.GrantID] = run, "NOT_ACHIEVED"
			res, err := runRedecide(t, s, budget(2))
			if err != nil || res.Status != workflows.StatusStopped {
				t.Errorf("%s at %s: %+v, %v; want STOPPED", name, c.step, res, err)
			}
			if slices.Contains(s.calls, "execute:grt_"+c.step+"2") || (c.step == "create" && s.count("issue:create") != 0) {
				t.Errorf("%s at %s: calls %v; want no second grant", name, c.step, s.calls)
			}
		}
	}
}

// A second publication can land between the new grant and its check. The budget is the configured one, counted per step: n grants are presented, then the void stands and Trust is asked no more.
func TestTheSecondDecisionIsBoundedByTheConfiguredBudget(t *testing.T) {
	for _, c := range []struct{ limit, presented, asked int }{{-1, 1, 0}, {0, 1, 0}, {1, 1, 0}, {2, 2, 1}, {3, 3, 2}} {
		s := newRedecideScript()
		for _, id := range []string{"grt_create", "grt_create2", "grt_create3"} {
			s.void(id, superseded)
		}
		res, err := runRedecide(t, s, budget(c.limit))
		if err != nil || res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateVoid {
			t.Errorf("limit %d: %+v, %v; want STOPPED %s", c.limit, res, err, workflows.ReasonCreateVoid)
		}
		if s.count("execute:") != c.presented || s.count("issue:create") != c.asked {
			t.Errorf("limit %d: calls %v; want %d grants presented and Trust asked %d times", c.limit, s.calls, c.presented, c.asked)
		}
	}
	// The budget is the step's own: a second decision of the create leaves the route its own.
	s := newRedecideScript()
	s.void("grt_create", superseded)
	s.void("grt_route", superseded)
	if res, err := runRedecide(t, s, budget(2)); err != nil || res.Status != workflows.StatusVerified {
		t.Errorf("two steps, one void each: %+v, %v; want VERIFIED", res, err)
	}
}

// Trust's refusal, an error, an answer with no grant and the voided grant itself all leave the void standing: nothing more is presented and Trust is not asked twice.
func TestARefusedSecondDecisionStopsAsTheVoidDid(t *testing.T) {
	for name, answers := range map[string][]string{"refused": {}, "no grant": {"", "grt_create3"}, "the voided grant": {"grt_create", "grt_create3"}} {
		s := newRedecideScript()
		s.void("grt_create", superseded)
		s.queue["create"] = answers
		res, err := runRedecide(t, s, budget(3))
		if err != nil || res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateVoid || res.Create.Void != superseded {
			t.Errorf("%s: %+v, %v; want STOPPED %s with the void in the result", name, res, err, workflows.ReasonCreateVoid)
		}
		if s.count("execute:") != 1 || s.count("issue:create") != 1 {
			t.Errorf("%s: calls %v; want one grant presented and Trust asked once", name, s.calls)
		}
	}
}

// After the new grant the case is what it was: an unknown outcome is verified by its key and not decided again, and an executor that fails is not run again (D8).
func TestTheNewGrantsWriteIsHandledLikeTheFirsts(t *testing.T) {
	s := newRedecideScript()
	s.void("grt_create", superseded)
	s.runs["grt_create2"] = workflows.GrantRun{GrantID: "grt_create2", ReceiptID: "rcp_2", State: "OUTCOME_UNKNOWN", TransportClass: "TIMEOUT", IdempotencyKey: "idk_v1_k1", Attempt: 1}
	s.verdicts["grt_create2"] = "NOT_ACHIEVED"
	res, err := runRedecide(t, s, budget(3))
	if err != nil || res.Reason != workflows.ReasonCreateNotAchieved || s.count("execute:") != 2 || s.count("issue:create") != 1 || s.count("verify:grt_create2") != 1 {
		t.Errorf("unknown: %+v, %v, calls %v", res, err, s.calls)
	}

	s = newRedecideScript()
	s.void("grt_create", superseded)
	s.runErr["grt_create2"] = errors.New("the store could not be reached")
	if _, err := runRedecide(t, s, budget(3)); err == nil || s.count("execute:") != 2 || s.count("issue:create") != 1 {
		t.Errorf("executor error: %v, calls %v; want the case to fail with nothing run again", err, s.calls)
	}
}

// The earlier create-and-route case has the same rule.
func TestTheCreateAndRouteCaseIsDecidedAgainToo(t *testing.T) {
	s := newRedecideScript()
	s.void("grt_create", superseded)
	s.void("grt_route", "EXPIRED")
	in := budget(2)
	in.RecordEvidence = false
	res, err := runRedecide(t, s, in)
	if err != nil || res.Status != workflows.StatusAwaitingVerification || res.Create.GrantID != "grt_create2" || res.RouteGrantID != "grt_route2" {
		t.Fatalf("%+v, %v", res, err)
	}
}

// INV-30: what a second worker does with each history. A case started before the budget existed, or with none, replays its stop; a case with one replays the second decision from every step of it.
func TestTheSecondDecisionReplaysFromEveryStepOfItsHistory(t *testing.T) {
	stop := []historyStep{{"ExecuteGrant", voided("grt_create", superseded)}, {"EndEscalation", true}}
	res, err := replay(t, completed(recorded(t, replayInput(), stop...)))
	if err != nil || res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateVoid {
		t.Fatalf("an earlier history: %+v, %v; want STOPPED %s", res, err, workflows.ReasonCreateVoid)
	}

	in := replayInput()
	in.MaxDispatchesPerKey = 2
	ok := replaySteps()
	second := workflows.GrantRun{GrantID: "grt_create2", ReceiptID: "rcp_2", State: "ACKNOWLEDGED", IdempotencyKey: "key_2", Attempt: 1}
	steps := append([]historyStep{stop[0], {"IssueCreateGrant", "grt_create2"}, {"ExecuteGrant", second}}, ok[1:]...)
	for n := 1; n <= len(steps); n++ {
		if _, err := replay(t, recorded(t, in, steps[:n]...)); err != nil {
			t.Errorf("a worker that takes over after step %d (%s): %v", n, steps[n-1].activity, err)
		}
	}
	res, err = replay(t, completed(recorded(t, in, steps...)))
	if err != nil || res.Status != workflows.StatusVerified || res.Create.GrantID != "grt_create2" {
		t.Fatalf("the whole history: %+v, %v; want VERIFIED with the new grant", res, err)
	}
	// The worker that stopped after Trust answered presents the grant Trust gave; it does not ask for a third.
	if _, err := replay(t, completed(recorded(t, in, steps[0], steps[1], steps[1]))); err == nil || !strings.Contains(err.Error(), "nondeterministic") {
		t.Errorf("a history that asks Trust twice in a row replays: %v", err)
	}
}

// D8, INV-30: the new activity is declared as a write of one attempt, and the new file is workflow code: no I/O, no clock.
func TestTheSecondDecisionIsAWriteOfOneAttemptAndDoesNoIO(t *testing.T) {
	if a, ok := workflows.PolicyFor("IssueCreateGrant"); !ok || a.Kind != workflows.Write || a.Policy.MaximumAttempts != 1 {
		t.Errorf("IssueCreateGrant is declared as %+v (%v); want a write of one attempt", a, ok)
	}
	allowed := map[string]bool{"context": true, "errors": true, "go.temporal.io/sdk/workflow": true} // context only for the activity's own signature
	f, err := parser.ParseFile(token.NewFileSet(), "redecide.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); !allowed[path] {
			t.Errorf("redecide.go imports %q: workflow code does no I/O", path)
		}
	}
	if _, err := (&workflows.EscalateActivities{}).IssueCreateGrant(context.Background(), workflows.RouteGrantRequest{}); err == nil {
		t.Error("an activity with no issuer gave a grant")
	}
}
