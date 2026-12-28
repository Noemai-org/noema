package workflows_test

// STM-04, the card's worker-restart fault (REQ-EXE-006, REQ-RCV-002; INV-21, INV-30, AGENT-08): what a second worker does with the history a first worker left. The SDK's own
// replayer runs ClarificationLapse over that history, as a new worker does before it goes on. This proves DETERMINISM: the timer asks for the same steps in the same order, so no step already in
// the history, an applied lapse above all, is asked for again. It is NOT a live restart: no server and no second process run, and the replayer compares each step's type and id, not its input (the action). The histories are
// built here in the shape a server writes; all values are SYNTHETIC (AGENT-25).

import (
	"log/slog"
	"slices"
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

// replayStart is the time of every event of the histories: they carry none, which the SDK reads as the Unix epoch.
var replayStart = time.Unix(0, 0).UTC()

// historyStep is one step of the recorded run: an activity and what it answered, or, with no activity, a timer that fired.
type historyStep struct {
	activity string
	answer   any
}

// recorded builds the history of a run up to the start of the workflow task after the last step: the point at which a restarted worker takes the timer over.
func recorded(t *testing.T, in workflows.LapseInput, steps ...historyStep) *historypb.History {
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
			WorkflowType: &commonpb.WorkflowType{Name: workflows.LapseWorkflowName}, TaskQueue: queue, Input: payloads(in)}}})
	scheduled, started := taskStarted()
	for _, s := range steps {
		done := add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_WORKFLOW_TASK_COMPLETED,
			Attributes: &historypb.HistoryEvent_WorkflowTaskCompletedEventAttributes{WorkflowTaskCompletedEventAttributes: &historypb.WorkflowTaskCompletedEventAttributes{ScheduledEventId: scheduled, StartedEventId: started}}})
		if s.activity == "" {
			id := strconv.FormatInt(done+1, 10)
			timer := add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_TIMER_STARTED,
				Attributes: &historypb.HistoryEvent_TimerStartedEventAttributes{TimerStartedEventAttributes: &historypb.TimerStartedEventAttributes{
					TimerId: id, WorkflowTaskCompletedEventId: done}}})
			add(&historypb.HistoryEvent{EventType: enumspb.EVENT_TYPE_TIMER_FIRED,
				Attributes: &historypb.HistoryEvent_TimerFiredEventAttributes{TimerFiredEventAttributes: &historypb.TimerFiredEventAttributes{TimerId: id, StartedEventId: timer}}})
			scheduled, started = taskStarted()
			continue
		}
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

// completed adds the end of the run to a history: the replayer then also gives the result the replayed run reached.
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

// replay runs the timer over a history on a replayer that holds no activity at all, and gives the result when the history has an end.
func replay(t *testing.T, h *historypb.History) (workflows.LapseResult, error) {
	t.Helper()
	r := worker.NewWorkflowReplayer()
	r.RegisterWorkflowWithOptions(workflows.ClarificationLapse, workflowOptionsNamed(workflows.LapseWorkflowName))
	var res workflows.LapseResult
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

func replayInput() workflows.LapseInput {
	return workflows.LapseInput{TenantID: "ten_SYN1", InvestigationID: "inv_SYN1", ActivityTimeout: time.Minute, MaxRounds: 4}
}

// replaySteps is a run of two lapses: the first is due at once, the second an hour later, and ends the investigation.
func replaySteps() []historyStep {
	return []historyStep{
		{activity: "ReadLapseDue", answer: workflows.LapseDue{Action: "REMIND", DueAt: replayStart}}, {activity: "ApplyLapse", answer: workflows.LapseApplied{Action: "REMIND", Applied: true}},
		{activity: "ReadLapseDue", answer: workflows.LapseDue{Action: "EXPIRE", DueAt: replayStart.Add(time.Hour)}}, {},
		{activity: "ApplyLapse", answer: workflows.LapseApplied{Action: "EXPIRE", Applied: true}},
	}
}

// A worker that stops after any step leaves a history the timer replays: every step in it is asked for once and in its place, and the whole history gives the same result. The replayer does not
// compare the last step of a history that has no end; the next longer history, and the whole one, do.
func TestTheClarificationTimerReplaysFromEveryStepOfItsHistory(t *testing.T) {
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
	if res.Status != workflows.LapseStatusExpired || !slices.Equal(res.Applied, []string{"REMIND", "EXPIRE"}) {
		t.Fatalf("the replayed result %+v; want EXPIRED after the two lapses", res)
	}
}

// The control: the replayer refuses a history the timer would not write. Here the first worker applied one lapse twice; the timer asks Postgres in that place (AGENT-08).
func TestAHistoryWithASecondApplyDoesNotReplay(t *testing.T) {
	steps := replaySteps()
	_, err := replay(t, completed(recorded(t, replayInput(), steps[0], steps[1], steps[1])))
	if err == nil || !strings.Contains(err.Error(), "nondeterministic") {
		t.Fatalf("replay gave %v; want a nondeterminism error", err)
	}
}
