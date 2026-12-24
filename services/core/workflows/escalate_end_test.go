package workflows_test

// RCV-06, gap 4 (rulings A1434, A1438; REQ-STM-001, REQ-STM-002, REQ-TRU-010; INV-07, INV-30, AGENT-21; SYNTHETIC): every end of the escalation case moves its investigation from
// ESCALATING to ESCALATED by the existing arrow "case verified, or handoff", through one write activity (EndEscalation, one attempt, D8). The move carries no verdict and no case: the
// Record's own RECEIPT and VERDICT events say what the case's writes did, and the workflow's result keeps its status and reason. A case with no investigation named (an input from before
// this slice) moves nothing.

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// endScript adds the end port to the evidence script and keeps every end it was asked for.
type endScript struct {
	*evidenceScript
	ends   []workflows.EndRequest
	endErr error
}

func (e *endScript) EndEscalation(_ context.Context, req workflows.EndRequest) (bool, error) {
	e.note("end:" + req.InvestigationID)
	e.mu.Lock()
	e.ends = append(e.ends, req)
	e.mu.Unlock()
	return e.endErr == nil, e.endErr
}

func runEnd(t *testing.T, s *endScript, in workflows.EscalateInput) (workflows.EscalateResult, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(workflows.EscalateCase, workflowOptions())
	env.RegisterActivity(&workflows.EscalateActivities{Executor: s, Reader: s, Issuer: s, Evidence: s, Verifier: s, Ends: s})
	in.RecordEvidence = true
	env.ExecuteWorkflow(workflows.EscalateWorkflowName, in)
	if !env.IsWorkflowCompleted() {
		t.Fatal("the workflow did not complete")
	}
	var res workflows.EscalateResult
	if err := env.GetWorkflowError(); err != nil {
		return res, err
	}
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

func endInput() workflows.EscalateInput {
	in := input()
	in.InvestigationID = "inv_esc0001"
	return in
}

// Every end: verified, stopped on a verdict that is not ACHIEVED, stopped on a void grant, stopped on a refused route grant, and an ExecuteGrant that failed. Each ends with exactly one
// EndEscalation for the case's own tenant, correlation and investigation, asked after every write of the case, and the result keeps the case's own status.
func TestA1434EveryEndOfTheCaseMovesTheInvestigationToEscalatedOnce(t *testing.T) {
	cases := map[string]struct {
		fix     func(*endScript)
		status  string
		failure bool
	}{
		"verified":            {func(*endScript) {}, workflows.StatusVerified, false},
		"create not achieved": {func(e *endScript) { e.verdicts["grt_create"] = "UNKNOWN" }, workflows.StatusStopped, false},
		"route grant refused": {func(e *endScript) { e.issueErr = errors.New("synthetic refusal") }, workflows.StatusStopped, false},
		"void create": {func(e *endScript) {
			e.runs["grt_create"] = workflows.GrantRun{GrantID: "grt_create", Void: "GRANT_EXPIRED"}
		}, workflows.StatusStopped, false},
		"create could not execute": {func(e *endScript) { e.runErr["grt_create"] = errors.New("synthetic executor failure") }, "", true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &endScript{evidenceScript: newEvidenceScript()}
			c.fix(s)
			res, err := runEnd(t, s, endInput())
			if c.failure != (err != nil) || (!c.failure && res.Status != c.status) {
				t.Fatalf("status %q, err %v; want status %q, failure %v", res.Status, err, c.status, c.failure)
			}
			want := workflows.EndRequest{TenantID: tenantID, CorrelationID: "corr_abc123", InvestigationID: "inv_esc0001"}
			if len(s.ends) != 1 || s.ends[0] != want {
				t.Fatalf("ends %+v; want exactly %+v", s.ends, want)
			}
			if last := s.calls[len(s.calls)-1]; last != "end:inv_esc0001" {
				t.Errorf("calls %v: the end must be the last call", s.calls)
			}
		})
	}
}

// The end is a write: it is asked once and never retried by Temporal (D8). A failed end is the workflow's failure, so the case does not look ended when its investigation was not moved.
func TestA1434AnEndThatFailsIsNotRetriedAndFailsTheWorkflow(t *testing.T) {
	s := &endScript{evidenceScript: newEvidenceScript(), endErr: errors.New("synthetic store failure")}
	if _, err := runEnd(t, s, endInput()); err == nil || s.count("end:") != 1 {
		t.Fatalf("err %v, ends %d; want an error and exactly one end", err, s.count("end:"))
	}
	if p, ok := workflows.PolicyFor("EndEscalation"); !ok || p.Kind != workflows.Write || p.Policy.MaximumAttempts != 1 {
		t.Fatalf("policy %+v %v; want a write with one attempt", p, ok)
	}
}

// An input that names no investigation moves nothing (the case's result is unchanged), and an input refused before any write moves nothing either.
func TestA1434ACaseWithNoInvestigationOrAnIncompleteInputMovesNothing(t *testing.T) {
	s := &endScript{evidenceScript: newEvidenceScript()}
	if res, err := runEnd(t, s, input()); err != nil || res.Status != workflows.StatusVerified || s.count("end:") != 0 {
		t.Fatalf("status %q, err %v, ends %d; want VERIFIED and no end", res.Status, err, s.count("end:"))
	}
	bad := endInput()
	bad.CreateGrantID = ""
	s2 := &endScript{evidenceScript: newEvidenceScript()}
	if _, err := runEnd(t, s2, bad); err == nil || s2.count("end:") != 0 {
		t.Fatalf("err %v, ends %d; want a refusal and no end", err, s2.count("end:"))
	}
}
