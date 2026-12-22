package workflows_test

// A1255 (item 2d and 2e; REQ-EXE-006, REQ-RCV-002, REQ-VER-001; INV-03, INV-30, AGENT-08): the escalation case that records the investigation evidence, on the Temporal test environment.
// Order: create, verify, read back, evidence grant, evidence write, verify, route grant, route write, verify. An unknown outcome is verified by its key and never retried; only ACHIEVED
// goes on. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"

	"github.com/Noemai-org/noema/services/core/workflows"
)

// evidenceScript adds the two ports of the evidence case to the script.
type evidenceScript struct {
	*script
	evidenceID  string
	evidenceErr error
	verdicts    map[string]string // by grant id
	verifyErr   map[string]error
}

func (e *evidenceScript) IssueEvidenceGrant(_ context.Context, req workflows.RouteGrantRequest) (string, error) {
	e.note("issue-evidence:" + req.Step + ":" + req.CaseID)
	return e.evidenceID, e.evidenceErr
}

func (e *evidenceScript) VerifyGrant(_ context.Context, req workflows.VerifyRequest) (string, error) {
	e.note("verify:" + req.GrantID)
	if err := e.verifyErr[req.GrantID]; err != nil {
		return "", err
	}
	return e.verdicts[req.GrantID], nil
}

func newEvidenceScript() *evidenceScript {
	s := newScript()
	s.runs["grt_evidence"] = acked("grt_evidence", "rcp_evidence")
	return &evidenceScript{script: s, evidenceID: "grt_evidence", verifyErr: map[string]error{},
		verdicts: map[string]string{"grt_create": "ACHIEVED", "grt_evidence": "ACHIEVED", "grt_route": "ACHIEVED"}}
}

func runEvidence(t *testing.T, s *evidenceScript, in workflows.EscalateInput) (workflows.EscalateResult, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(log.NewStructuredLogger(slog.New(slog.DiscardHandler)))
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(workflows.EscalateCase, workflowOptions())
	env.RegisterActivity(&workflows.EscalateActivities{Executor: s, Reader: s, Issuer: s, Evidence: s, Verifier: s})
	in.RecordEvidence = true
	env.ExecuteWorkflow(workflows.EscalateWorkflowName, in)
	if !env.IsWorkflowCompleted() {
		t.Fatal("the workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		return workflows.EscalateResult{}, err
	}
	var res workflows.EscalateResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res, nil
}

func TestTheEvidenceCaseWritesCreateEvidenceRouteEachOnItsOwnGrantAndVerifiesEach(t *testing.T) {
	s := newEvidenceScript()
	res, err := runEvidence(t, s, input())
	if err != nil || res.Status != workflows.StatusVerified || res.Reason != "" {
		t.Fatalf("result %+v, %v", res, err)
	}
	want := []string{"execute:grt_create", "verify:grt_create", "read:idk_v1_k1", "issue-evidence:record_investigation_evidence:case_1", "execute:grt_evidence", "verify:grt_evidence",
		"issue", "execute:grt_route", "verify:grt_route"}
	if strings.Join(s.calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls %v, want %v", s.calls, want)
	}
	if res.EvidenceGrantID != "grt_evidence" || res.RouteGrantID != "grt_route" || res.Evidence == nil || res.Route == nil {
		t.Errorf("result %+v", res)
	}
	if got := s.issueReqs[0].Step; got != workflows.StepRoute {
		t.Errorf("the route request names step %q", got)
	}
}

// An unknown outcome is never retried: the write is verified by its key, and ACHIEVED goes on to the next write.
func TestAnUnknownWriteIsVerifiedByItsKeyNotRetriedAndAchievedGoesOn(t *testing.T) {
	s := newEvidenceScript()
	s.runs["grt_create"] = workflows.GrantRun{GrantID: "grt_create", ReceiptID: "rcp_create", State: "OUTCOME_UNKNOWN", TransportClass: "TIMEOUT", IdempotencyKey: "idk_v1_k1", Attempt: 1}
	res, err := runEvidence(t, s, input())
	if err != nil || res.Status != workflows.StatusVerified {
		t.Fatalf("result %+v, %v", res, err)
	}
	if s.count("execute:grt_create") != 1 || s.count("verify:grt_create") != 1 {
		t.Errorf("calls %v: the unknown write must be executed once and verified once", s.calls)
	}
}

func TestAWriteWhoseVerdictIsNotAchievedStopsTheCaseWithItsReason(t *testing.T) {
	for _, c := range []struct {
		grant, verdict, reason string
	}{
		{"grt_create", "UNKNOWN", workflows.ReasonCreateNotAchieved},
		{"grt_create", "NOT_ACHIEVED", workflows.ReasonCreateNotAchieved},
		{"grt_evidence", "PENDING_EXTERNAL", workflows.ReasonEvidenceNotAchieved},
		{"grt_route", "NOT_ACHIEVED", workflows.ReasonRouteNotAchieved},
	} {
		s := newEvidenceScript()
		s.verdicts[c.grant] = c.verdict
		res, err := runEvidence(t, s, input())
		if err != nil || res.Status != workflows.StatusStopped || res.Reason != c.reason {
			t.Errorf("%s %s: %+v, %v; want STOPPED %s", c.grant, c.verdict, res, err, c.reason)
		}
		if res.Verdicts == nil {
			t.Errorf("%s %s: the verdict is not in the result", c.grant, c.verdict)
		}
		for _, grant := range []string{"grt_create", "grt_evidence", "grt_route"} {
			if s.count("execute:"+grant) > 1 {
				t.Errorf("%s was executed twice: %v", grant, s.calls)
			}
		}
	}
	// Nothing after the write that stopped it was asked for.
	s := newEvidenceScript()
	s.verdicts["grt_evidence"] = "UNKNOWN"
	if _, err := runEvidence(t, s, input()); err != nil || strings.Contains(","+strings.Join(s.calls, ",")+",", ",issue,") || s.count("execute:grt_route") != 0 {
		t.Errorf("calls %v: the route was asked for after an evidence write that was not achieved", s.calls)
	}
}

// A verification that cannot be read is not a verdict: the case stops (INV-04).
func TestAVerificationThatCannotBeReadStopsTheCase(t *testing.T) {
	s := newEvidenceScript()
	s.verifyErr["grt_create"] = errors.New("the read failed")
	res, err := runEvidence(t, s, input())
	if err != nil || res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateNotAchieved || res.Verdicts["create_escalation_case"] != "UNVERIFIED" {
		t.Fatalf("result %+v, %v", res, err)
	}
	if s.count("execute:grt_create") != 1 {
		t.Errorf("the create ran %d times", s.count("execute:grt_create"))
	}
}

func TestAVoidOrSpentEvidenceGrantStopsAndAnEvidenceGrantTrustRefusedIsNeverRetried(t *testing.T) {
	s := newEvidenceScript()
	s.runs["grt_evidence"] = workflows.GrantRun{GrantID: "grt_evidence", Void: "EXPIRED"}
	if res, err := runEvidence(t, s, input()); err != nil || res.Reason != workflows.ReasonEvidenceVoid || s.count("verify:grt_evidence") != 0 {
		t.Errorf("void: %+v, %v, calls %v", res, err, s.calls)
	}
	s = newEvidenceScript()
	s.runs["grt_evidence"] = workflows.GrantRun{GrantID: "grt_evidence", Replayed: true}
	if res, err := runEvidence(t, s, input()); err != nil || res.Reason != workflows.ReasonEvidenceReplay {
		t.Errorf("replay: %+v, %v", res, err)
	}
	s = newEvidenceScript()
	s.evidenceErr = errors.New("trust refused")
	res, err := runEvidence(t, s, input())
	if err != nil || res.Reason != workflows.ReasonEvidenceGrantRefuse || s.count("issue-evidence") != 1 || s.count("execute:grt_evidence") != 0 {
		t.Errorf("refused: %+v, %v, calls %v", res, err, s.calls)
	}
}
