package workflows

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"
)

// LapseWorkflowName is the registered name of the clarification timer (AMB-05, REQ-AMB-006; INV-30).
const LapseWorkflowName = "ClarificationLapse"

// Statuses of the clarification timer.
const (
	// LapseStatusExpired: the investigation was EXPIRED (terminal); nothing more is due.
	LapseStatusExpired = "EXPIRED"
	// LapseStatusNotWaiting: Postgres says the investigation is no longer waiting (it was answered, resumed or moved on); nothing is due.
	LapseStatusNotWaiting = "NOT_WAITING"
	// LapseStatusRearm: the workflow made as many rounds as its input allows and stopped; the caller starts a new one from Postgres (the reconciliation read). It is never an error.
	LapseStatusRearm = "REARM"
)

// LapseInput starts the timer of one investigation. MaxRounds bounds the rounds of one run (a round is one read, one sleep and one apply); the timeouts and the bound come from
// configuration (REQ-OPS-003) and the workflow refuses to start without them rather than choosing one.
type LapseInput struct {
	TenantID        string
	InvestigationID string
	ActivityTimeout time.Duration
	MaxRounds       int
}

// LapseDue is what the read activity answers: the next lapse of the investigation as Postgres holds it, and when. An empty Action means nothing will fall due (not waiting).
type LapseDue struct {
	Action string
	DueAt  time.Time
}

// LapseApplied is what the write activity answers: whether the lapse was applied (the Record event and the state change), and the action's name. Applied is false when, at the
// moment of the call, Postgres no longer says the lapse is due (the customer answered while the timer slept).
type LapseApplied struct {
	Action  string
	Applied bool
}

// LapseResult is the workflow's report. It is a convenience: the authoritative state is in Postgres (INV-30).
type LapseResult struct {
	Status  string
	Applied []string
}

// LapseReader reads the next lapse of an investigation from Postgres (orchestrator/lapse/pgread over lapse.Config.NextDue).
type LapseReader interface {
	NextLapse(ctx context.Context, tenantID, investigationID string) (LapseDue, error)
}

// LapseApplier applies one lapse through Trust and the orchestrator's writers, after re-reading Postgres: it applies the lapse only if it is still due at its own clock.
type LapseApplier interface {
	ApplyLapse(ctx context.Context, tenantID, investigationID, action string) (LapseApplied, error)
}

// LapseActivities holds the ports the activities call.
type LapseActivities struct {
	Reader  LapseReader
	Applier LapseApplier
}

// ReadLapseDue is the read activity.
func (a *LapseActivities) ReadLapseDue(ctx context.Context, tenantID, investigationID string) (LapseDue, error) {
	if a.Reader == nil {
		return LapseDue{}, errors.New("workflows: no lapse reader")
	}
	return a.Reader.NextLapse(ctx, tenantID, investigationID)
}

// ApplyLapse is the write activity. It never retries (D8).
func (a *LapseActivities) ApplyLapse(ctx context.Context, tenantID, investigationID, action string) (LapseApplied, error) {
	if a.Applier == nil {
		return LapseApplied{}, errors.New("workflows: no lapse applier")
	}
	return a.Applier.ApplyLapse(ctx, tenantID, investigationID, action)
}

// ClarificationLapse is the minimal timer of AMB-05 (REQ-AMB-006; INV-30). A round reads the next lapse from Postgres (a read activity), sleeps with Temporal's own timer until it is due,
// and asks the write activity to apply it, which re-reads Postgres and applies it only if it is still due: so an answer or a resume that came while the timer slept moves nothing, and
// the next round reads the new due time. It ends when nothing more is due (NOT_WAITING), when the investigation is EXPIRED, or after MaxRounds (REARM: the caller starts a new run from
// Postgres). An apply that fails is not repeated: the next round, an activity timeout later, reads whether it took effect. It does no I/O, reads no wall clock, decides no lapse and
// holds no state of its own: after a restart the timers are re-armed from Postgres (Waiting), never from Temporal's history.
func ClarificationLapse(ctx workflow.Context, in LapseInput) (LapseResult, error) {
	if in.TenantID == "" || in.InvestigationID == "" || in.ActivityTimeout <= 0 || in.MaxRounds <= 0 {
		return LapseResult{}, errors.New("workflows: ClarificationLapse needs a tenant, an investigation, an activity timeout and a bound on its rounds")
	}
	var res LapseResult
	var refused LapseDue // the lapse the last round asked for and Postgres did not apply
	var failed error
	for round := 0; round < in.MaxRounds; round++ {
		var due LapseDue
		if err := workflow.ExecuteActivity(readOptions(ctx, "ReadLapseDue", in.ActivityTimeout), "ReadLapseDue", in.TenantID, in.InvestigationID).Get(ctx, &due); err != nil {
			return res, fmt.Errorf("workflows: ReadLapseDue %s: %w", in.InvestigationID, err)
		}
		if due.Action == "" {
			res.Status = LapseStatusNotWaiting
			return res, nil
		}
		wait := due.DueAt.Sub(workflow.Now(ctx))
		if wait <= 0 && due.Action == refused.Action && due.DueAt.Equal(refused.DueAt) {
			wait = in.ActivityTimeout // Postgres still names the lapse it did not apply: the core's clock is behind this one, so a round is not spent on asking at once again
		}
		if wait > 0 {
			if err := workflow.Sleep(ctx, wait); err != nil {
				return res, err
			}
		}
		var done LapseApplied
		if err := workflow.ExecuteActivity(writeOptions(ctx, in.ActivityTimeout), "ApplyLapse", in.TenantID, in.InvestigationID, due.Action).Get(ctx, &done); err != nil {
			failed, refused = fmt.Errorf("workflows: ApplyLapse %s: %w", in.InvestigationID, err), due // the attempt is not repeated (D8): the next round reads from Postgres whether it took effect
			continue
		}
		failed = nil
		if !done.Applied {
			refused = due
			continue
		}
		res.Applied = append(res.Applied, due.Action)
		if due.Action == lapseExpire {
			res.Status = LapseStatusExpired
			return res, nil
		}
	}
	if failed != nil {
		return res, failed // the last apply failed and no round is left: the run says so, it does not report a normal end
	}
	res.Status = LapseStatusRearm
	return res, nil
}

// lapseExpire is the name of the terminal action (orchestrator/lapse.ExpireDormant).
const lapseExpire = "EXPIRE"
