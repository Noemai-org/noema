package replay

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

var errNotBuilt = errors.New("replay: not built")

// The refusals of the library. Each is a refusal to replay, never a verdict.
var (
	ErrNoDeadline = errors.New("replay: the context needs a deadline")
	ErrTenant     = errors.New("replay: the tenant is not the caller's")
	ErrConfig     = errors.New("replay: a part of the replayer is missing")
	ErrInput      = errors.New("replay: the set of decisions is not acceptable")
	ErrPack       = errors.New("replay: the candidate pack cannot be loaded")
)

// Recorded is one past decision as the Record and the decision table hold it, with the inputs its policy stage was asked. An empty SnapshotID means the
// decision was made before the policy was asked (T1 to T9) and has no policy stage to replay.
type Recorded struct {
	TenantID      string
	DecisionID    string
	Outcome       string
	ReasonCodes   []string
	PolicyVersion string
	SnapshotID    string
	Queries       []intake.PolicyQuery
}

// Source reads recorded decisions. It has no write method.
type Source interface {
	Decision(ctx context.Context, tenantID, decisionID string) (Recorded, error)
}

// Verdict is what a replay found.
type Verdict string

// The three verdicts. NOT_REPLAYABLE is never a pass: it says what the replay could not do.
const (
	VerdictSame          Verdict = "SAME"
	VerdictDifferent     Verdict = "DIFFERENT"
	VerdictNotReplayable Verdict = "NOT_REPLAYABLE"
)

// Difference is one thing that is not the same.
type Difference struct {
	Field    string
	Recorded string
	Replayed string
}

// Result is the replay of one decision.
type Result struct {
	DecisionID string
	Verdict    Verdict
	// Stage is what the policy stage ended with: REJECT, ESCALATE, CONFIRM, WAIT, or CONTINUE for a PERMIT (a later step decides).
	Stage       string
	Differences []Difference
	Note        string
}

// Replayer replays decisions against one policy source: the pinned versions (the real adapter over the tenant's publication history) or a candidate.
type Replayer struct {
	Source   Source
	Policies intake.Policies
}

// Replay replays one recorded decision.
func (r Replayer) Replay(ctx context.Context, tenantID, decisionID string) (Result, error) {
	return Result{}, errNotBuilt
}

// Row is one decision of a set replay.
type Row struct {
	DecisionID string
	Recorded   string
	Pinned     Result
	Candidate  Result
	// Changed is true when the candidate's policy stage ends differently from the recorded decision.
	Changed bool
}

// Report is the result of a set replay. It is a report and never a Decision Record.
type Report struct {
	Rows          []Row
	Changed       int
	NotReplayable int
}

// ReplaySet replays the decisions against the pinned policies and against the candidate and reports the differences.
func ReplaySet(ctx context.Context, src Source, pinned, candidate intake.Policies, tenantID string, ids []string) (Report, error) {
	return Report{}, errNotBuilt
}

// stageOf is the policy stage's outcome for a combined evaluation: the outcome the stage ends with and its reason codes, or CONTINUE for a PERMIT.
func stageOf(res intake.PolicyEvaluation, now int64) (stage string, reasons []string, err error) {
	return "", nil, errNotBuilt
}
