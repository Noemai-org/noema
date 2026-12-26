package workflows_test

// STM-04, the card's worker-restart fault (REQ-EXE-006, REQ-RCV-002; INV-21, INV-30, AGENT-08): what a second worker does with the history a first worker left. The SDK's own
// replayer runs EscalateCase over that history, as a new worker does before it goes on. This proves DETERMINISM: the case asks for the same steps in the same order, so no step already in the
// history is asked for again. It is NOT a live restart: no server and no second process run, and the replayer compares each step's type and id, not its input (the grant id). The histories are
// built here in the shape a server writes; all values are SYNTHETIC (AGENT-25).

import (
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/Noemai-org/noema/services/core/workflows"
)

const replayID = "wf_replay_SYNTHETIC"

// historyStep is one activity of the recorded run and what it answered.
type historyStep struct {
	activity string
	answer   any
}

// recorded builds the history of a run up to the start of the workflow task after the last step: the point at which a restarted worker takes the case over.
func recorded(t *testing.T, in workflows.EscalateInput, steps ...historyStep) *historypb.History {
	t.Helper()
	payloads := func(v any) *commonpb.Payloads {
		p, err := converter.GetDefaultDataConverter().ToPayloads(v)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	h := &historypb.History{}
	add := func(e *historypb.HistoryEvent) int64 {
		e.EventId = int64(len(h.Events) + 1)
		h.Events = append(h.Events, e)
		return e.EventId
	}
	queue := &taskqueuepb.TaskQueue{Name: "q_SYNTHETIC"}
	taskStarted := func() (scheduled, started int64) {
		scheduled = add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_SCHEDULED,
			Attributes: &historypb.HistoryEvent_WorkflowTaskScheduledEventAttributes{WorkflowTaskScheduledEventAttributes: &historypb.WorkflowTaskScheduledEventAttributes{TaskQueue: queue}}})
		return scheduled, add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_STARTED,
			Attributes: &historypb.HistoryEvent_WorkflowTaskStartedEventAttributes{WorkflowTaskStartedEventAttributes: &historypb.WorkflowTaskStartedEventAttributes{ScheduledEventId: scheduled}}})
	}
	add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_STARTED,
		Attributes: &historypb.HistoryEvent_WorkflowExecutionStartedEventAttributes{WorkflowExecutionStartedEventAttributes: &historypb.WorkflowExecutionStartedEventAttributes{
			WorkflowType: &commonpb.WorkflowType{Name: workflows.EscalateWorkflowName}, TaskQueue: queue, Input: payloads(in)}}})
	scheduled, started := taskStarted()
	for _, s := range steps {
		done := add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_COMPLETED,
			Attributes: &historypb.HistoryEvent_WorkflowTaskCompletedEventAttributes{WorkflowTaskCompletedEventAttributes: &historypb.WorkflowTaskCompletedEventAttributes{ScheduledEventId: scheduled, StartedEventId: started}}})
		asked := add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED,
			Attributes: &historypb.HistoryEvent_ActivityTaskScheduledEventAttributes{ActivityTaskScheduledEventAttributes: &historypb.ActivityTaskScheduledEventAttributes{
				ActivityId: strconv.FormatInt(done+1, 10), ActivityType: &commonpb.ActivityType{Name: s.activity}, TaskQueue: queue, WorkflowTaskCompletedEventId: done}}})
		ran := add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_ACTIVITY_TASK_STARTED,
			Attributes: &historypb.HistoryEvent_ActivityTaskStartedEventAttributes{ActivityTaskStartedEventAttributes: &historypb.ActivityTaskStartedEventAttributes{ScheduledEventId: asked, Attempt: 1}}})
		add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_ACTIVITY_TASK_COMPLETED,
			Attributes: &historypb.HistoryEvent_ActivityTaskCompletedEventAttributes{ActivityTaskCompletedEventAttributes: &historypb.ActivityTaskCompletedEventAttributes{ScheduledEventId: asked, StartedEventId: ran, Result: payloads(s.answer)}}})
		scheduled, started = taskStarted()
	}
	return h
}

// completed adds the end of the case to a history: the replayer then also gives the result the replayed case reached.
func completed(h *historypb.History) *historypb.History {
	n := int64(len(h.Events))
	h.Events = append(h.Events,
		&historypb.HistoryEvent{EventId: n + 1, EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_COMPLETED,
			Attributes: &historypb.HistoryEvent_WorkflowTaskCompletedEventAttributes{WorkflowTaskCompletedEventAttributes: &historypb.WorkflowTaskCompletedEventAttributes{ScheduledEventId: n - 1, StartedEventId: n}}},
		&historypb.HistoryEvent{EventId: n + 2, EventType: enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_COMPLETED,
			Attributes: &historypb.HistoryEvent_WorkflowExecutionCompletedEventAttributes{WorkflowExecutionCompletedEventAttributes: &historypb.WorkflowExecutionCompletedEventAttributes{WorkflowTaskCompletedEventId: n + 1}}})
	return h
}

// resultReader is the replayer's own reader of a replayed result: the SDK's type has it and its public interface does not name it.
type resultReader interface {
	GetWorkflowResult(workflowID string, valuePtr interface{}) error
}

// replay runs the case over a history on a replayer that holds no activity at all, and gives the result when the history has an end.
func replay(t *testing.T, h *historypb.History) (workflows.EscalateResult, error) {
	t.Helper()
	r := worker.NewWorkflowReplayer()
	r.RegisterWorkflowWithOptions(workflows.EscalateCase, workflow.RegisterOptions{Name: workflows.EscalateWorkflowName})
	var res workflows.EscalateResult
	quiet := log.NewStructuredLogger(slog.New(slog.DiscardHandler))
	if err := r.ReplayWorkflowHistoryWithOptions(quiet, h, worker.ReplayWorkflowHistoryOptions{OriginalExecution: workflow.Execution{ID: replayID}}); err != nil {
		return res, err
	}
	if h.Events[len(h.Events)-1].GetEventType() != enumspb.EVENT_TYPE_WORKFLOW_EXECUTION_COMPLETED {
		return res, nil
	}
	rr, ok := r.(resultReader)
	if !ok {
		t.Fatal("the SDK's replayer no longer reads a replayed result")
	}
	return res, rr.GetWorkflowResult(replayID, &res)
}

func replayInput() workflows.EscalateInput {
	return workflows.EscalateInput{TenantID: "ten_SYN1", CorrelationID: "corr_SYN1", CreateGrantID: "grt_create", PlannedQueue: "REVIEW_QUEUE", RecordEvidence: true,
		ActivityTimeout: time.Minute, InvestigationID: "inv_SYN1"}
}

func replaySteps() []historyStep {
	run := func(g string) workflows.GrantRun {
		return workflows.GrantRun{GrantID: g, ReceiptID: "rcp_" + g, State: "ACKNOWLEDGED", IdempotencyKey: "key_" + g, Attempt: 1}
	}
	return []historyStep{
		{"ExecuteGrant", run("grt_create")}, {"VerifyRead", workflows.VerdictAchieved}, {"ReadBackCase", workflows.CaseView{CaseID: "case_SYN1", VersionToken: "1"}},
		{"IssueEvidenceGrant", "grt_evidence"}, {"ExecuteGrant", run("grt_evidence")}, {"VerifyRead", workflows.VerdictAchieved},
		{"IssueRouteGrant", "grt_route"}, {"ExecuteGrant", run("grt_route")}, {"VerifyRead", workflows.VerdictAchieved}, {"EndEscalation", true},
	}
}

// A worker that stops after any step leaves a history the case replays: every step in it is asked for once and in its place, the create included, and the whole history gives the same result.
// The replayer does not compare the last step of a history that has no end; the next longer history, and the whole one, do.
func TestEscalateCaseReplaysFromEveryStepOfItsHistory(t *testing.T) {
	steps := replaySteps()
	for n := 1; n <= len(steps); n++ {
		if _, err := replay(t, recorded(t, replayInput(), steps[:n]...)); err != nil {
			t.Errorf("a worker that takes over after step %d (%s): %v", n, steps[n-1].activity, err)
		}
	}
	res, err := replay(t, completed(recorded(t, replayInput(), steps...)))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != workflows.StatusVerified || res.Create.GrantID != "grt_create" || res.Route == nil || res.Route.GrantID != "grt_route" || len(res.Verdicts) != 3 {
		t.Fatalf("the replayed result %+v; want VERIFIED from the recorded create and route", res)
	}
}

// A worker stops after a create whose outcome is unknown: the replayed case verifies it, stops and hands off. It never asks for a second create (INV-07, AGENT-08).
func TestAReplayedUnknownCreateIsNotCreatedAgain(t *testing.T) {
	unknown := workflows.GrantRun{GrantID: "grt_create", ReceiptID: "rcp_create", State: "OUTCOME_UNKNOWN", TransportClass: "SERVER_5XX", IdempotencyKey: "key_create", Attempt: 1}
	res, err := replay(t, completed(recorded(t, replayInput(), historyStep{"ExecuteGrant", unknown}, historyStep{"VerifyRead", "NOT_ACHIEVED"}, historyStep{"EndEscalation", true})))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != workflows.StatusStopped || res.Reason != workflows.ReasonCreateNotAchieved || res.Create.State != "OUTCOME_UNKNOWN" {
		t.Fatalf("the replayed result %+v; want STOPPED %s on an unknown create", res, workflows.ReasonCreateNotAchieved)
	}
}

// The control: the replayer refuses a history the case would not write. Here the first worker created twice; the case asks for the verdict in that place.
func TestAHistoryWithASecondCreateDoesNotReplay(t *testing.T) {
	create := replaySteps()[0]
	_, err := replay(t, completed(recorded(t, replayInput(), create, create)))
	if err == nil || !strings.Contains(err.Error(), "nondeterministic") {
		t.Fatalf("replay gave %v; want a nondeterminism error", err)
	}
}
