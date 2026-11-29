package workflows

import (
	"context"
	"errors"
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

// ClarificationLapse is the minimal timer of AMB-05. Red stub: not built.
func ClarificationLapse(ctx workflow.Context, in LapseInput) (LapseResult, error) {
	return LapseResult{}, errors.New("workflows: ClarificationLapse is not built")
}
