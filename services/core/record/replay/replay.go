package replay

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

var tenantRe = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)

// stageContinue is the stage outcome of a PERMIT: the policy permits and a later step decides.
const stageContinue = "CONTINUE"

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

// The verdicts. NOT_REPLAYABLE is never a pass: it says what the replay could not do.
const (
	VerdictSame          Verdict = "SAME"
	VerdictDifferent     Verdict = "DIFFERENT"
	VerdictNotReplayable Verdict = "NOT_REPLAYABLE"
	// VerdictUnknown is a replay whose policy stage could not be evaluated, whatever the Record says. It is never SAME and never "not replayable": a failed evaluation proves nothing either way (INV-16, INV-07).
	VerdictUnknown Verdict = "UNKNOWN"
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

// Replay replays one recorded decision against the policies of the replayer (the pinned versions) and compares the policy stage with the record, including the
// composite policy version.
func (r Replayer) Replay(ctx context.Context, tenantID string, decisionID string) (Result, error) {
	if err := ready(ctx, tenantID); err != nil {
		return Result{}, err
	}
	if r.Source == nil || r.Policies == nil {
		return Result{}, ErrConfig
	}
	rec, err := readRecorded(ctx, r.Source, tenantID, decisionID)
	if err != nil {
		return Result{}, err
	}
	return replayOne(ctx, r.Policies, rec, true)
}

func ready(ctx context.Context, tenantID string) error {
	if _, ok := ctx.Deadline(); !ok {
		return ErrNoDeadline
	}
	if !tenantRe.MatchString(tenantID) {
		return fmt.Errorf("%w: the tenant ID is not valid", ErrTenant)
	}
	return nil
}

// readRecorded reads one decision. The tenant is the caller's: a record that names another tenant, or another decision, is refused (INV-12).
func readRecorded(ctx context.Context, src Source, tenantID, decisionID string) (Recorded, error) {
	rec, err := src.Decision(ctx, tenantID, decisionID)
	if err != nil {
		return Recorded{}, fmt.Errorf("replay: read decision %q: %w", decisionID, err)
	}
	if rec.TenantID != tenantID {
		return Recorded{}, fmt.Errorf("%w: the decision belongs to another tenant", ErrTenant)
	}
	if rec.DecisionID != decisionID {
		return Recorded{}, fmt.Errorf("%w: the source answered another decision", ErrInput)
	}
	for _, q := range rec.Queries {
		if q.TenantID != tenantID {
			return Recorded{}, fmt.Errorf("%w: a recorded query names another tenant", ErrTenant)
		}
		// A query is evaluated against the evidence of the snapshot it names; replaying the recorded decision against another snapshot's evidence would not be a replay of it.
		if rec.SnapshotID != "" && q.SnapshotID != rec.SnapshotID {
			return Recorded{}, fmt.Errorf("%w: a recorded query names another snapshot than the decision's", ErrInput)
		}
	}
	return rec, nil
}

func notReplayable(rec Recorded, note string) Result {
	return Result{DecisionID: rec.DecisionID, Verdict: VerdictNotReplayable, Note: note}
}

// replayOne runs the recorded queries through the policies and compares. compareVersion is false for a candidate, whose version differs by design.
func replayOne(ctx context.Context, pol intake.Policies, rec Recorded, compareVersion bool) (Result, error) {
	switch {
	case rec.SnapshotID == "":
		return notReplayable(rec, "the decision was made before the policy was asked"), nil
	case len(rec.Queries) == 0:
		return notReplayable(rec, "the decision names no policy query"), nil
	case rec.Outcome == string(decide.Clarify):
		return notReplayable(rec, "a clarification is not made by the policy"), nil
	}
	unevaluable := func(note string) Result {
		return Result{DecisionID: rec.DecisionID, Verdict: VerdictUnknown, Note: note + ": nothing is proved either way (INV-16)"}
	}
	answers := make([]intake.PolicyEvaluation, 0, len(rec.Queries))
	for _, q := range rec.Queries {
		a, err := pol.Evaluate(ctx, q)
		if err != nil {
			return unevaluable("the policy stage could not be evaluated"), nil
		}
		answers = append(answers, a)
	}
	combined, err := intake.CombinePolicies(answers)
	if err != nil {
		return unevaluable("the answers could not be combined"), nil
	}
	stage, reasons, err := stageOf(combined, rec.Queries[0].Now)
	if err != nil {
		return unevaluable("the policy answer is not an outcome"), nil
	}
	res := Result{DecisionID: rec.DecisionID, Stage: stage}
	if stage == stageContinue {
		switch rec.Outcome {
		case string(decide.Allow):
		case string(decide.Reject), string(decide.Escalate), string(decide.Unknown):
			res.Note = "the policy permitted; a later step decided, and replay does not re-derive later steps"
		default:
			res.Differences = append(res.Differences, Difference{Field: "outcome", Recorded: rec.Outcome, Replayed: stageContinue})
		}
	} else {
		if rec.Outcome != stage {
			res.Differences = append(res.Differences, Difference{Field: "outcome", Recorded: rec.Outcome, Replayed: stage})
		}
		if joined := joinCodes(rec.ReasonCodes); joined != joinCodes(reasons) {
			res.Differences = append(res.Differences, Difference{Field: "reason_codes", Recorded: joined, Replayed: joinCodes(reasons)})
		}
	}
	if compareVersion {
		got, err := decide.CompositePolicyVersion(combined.Versions)
		if err != nil {
			return unevaluable("the policy versions could not be bound"), nil
		}
		if rec.PolicyVersion != got {
			res.Differences = append(res.Differences, Difference{Field: "policy_version", Recorded: rec.PolicyVersion, Replayed: got})
		}
	}
	res.Verdict = VerdictSame
	if len(res.Differences) > 0 {
		res.Verdict = VerdictDifferent
	}
	return res, nil
}

func joinCodes(codes []string) string {
	c := slices.Clone(codes)
	slices.Sort(c)
	return strings.Join(c, ",")
}

// Row is one decision of a set replay.
type Row struct {
	DecisionID string
	Recorded   string
	Pinned     Result
	Candidate  Result
	// Changed is true when the candidate's policy stage ends differently from the recorded decision or from the pinned policies' stage (a loosened candidate is a change).
	Changed bool
}

// Report is the result of a set replay. It is a report and never a Decision Record: it has no signature, no ID of its own and nothing that Execution could take for a decision.
type Report struct {
	Rows    []Row
	Changed int
	// NotReplayable counts the decisions that have no policy stage by design (no snapshot, no policy query, a clarification).
	NotReplayable int
	// Unknown counts the decisions where either replay could not be evaluated.
	Unknown int
	// Replayed counts the decisions whose pinned and candidate replays both reached a policy stage; Failed counts the decisions where either evaluation failed. Replayed + Failed + NotReplayable is the number
	// of rows, so no decision drops out of the count.
	Replayed int
	Failed   int
}

// ReplaySet replays the decisions against the pinned policies and against the candidate and reports the differences. The decisions are replayed in the order given.
func ReplaySet(ctx context.Context, src Source, pinned, candidate intake.Policies, tenantID string, ids []string) (Report, error) {
	if err := ready(ctx, tenantID); err != nil {
		return Report{}, err
	}
	if src == nil || pinned == nil || candidate == nil {
		return Report{}, ErrConfig
	}
	if len(ids) == 0 {
		return Report{}, fmt.Errorf("%w: no decision was given", ErrInput)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return Report{}, fmt.Errorf("%w: decision %q is given twice", ErrInput, id)
		}
		seen[id] = true
	}
	var rep Report
	for _, id := range ids {
		rec, err := readRecorded(ctx, src, tenantID, id)
		if err != nil {
			return Report{}, err
		}
		pin, err := replayOne(ctx, pinned, rec, true)
		if err != nil {
			return Report{}, err
		}
		cand, err := replayOne(ctx, candidate, rec, false)
		if err != nil {
			return Report{}, err
		}
		row := Row{DecisionID: id, Recorded: rec.Outcome, Pinned: pin, Candidate: cand, Changed: changed(pin, cand)}
		if row.Changed {
			rep.Changed++
		}
		if cand.Verdict == VerdictNotReplayable {
			rep.NotReplayable++
		}
		switch {
		case pin.Verdict == VerdictUnknown || cand.Verdict == VerdictUnknown:
			rep.Unknown++
			rep.Failed++
		case pin.Stage != "" && cand.Stage != "":
			rep.Replayed++
		}
		rep.Rows = append(rep.Rows, row)
	}
	return rep, nil
}

// changed is true when the candidate's policy stage ends differently from the recorded decision (the candidate's own verdict says DIFFERENT) or differently from the pinned policies' stage. The second
// half is what makes a loosened candidate visible: a candidate that permits what the pinned policies refused leaves the recorded REJECT to "a later step", so its own verdict reads SAME, and only the
// stages show the change. Two stages are compared only when both replays reached one (an unreplayable or unknown replay has none), and a replay that proves nothing is never a change.
func changed(pin, cand Result) bool {
	if cand.Verdict == VerdictDifferent {
		return true
	}
	if pin.Stage == "" || cand.Stage == "" || pin.Verdict == VerdictNotReplayable || cand.Verdict == VerdictNotReplayable || pin.Verdict == VerdictUnknown || cand.Verdict == VerdictUnknown {
		return false
	}
	return pin.Stage != cand.Stage
}

// stageOf is the policy stage's outcome for a combined evaluation, as T11 makes it (steps_t10_t12.go, policyOutcome): the outcome the stage ends with and its reason codes,
// or CONTINUE for a PERMIT that names a rule. A PERMIT with no rule, a REJECT with no reason and a CONFIRM with no PERMIT are the default deny.
func stageOf(res intake.PolicyEvaluation, now int64) (stage string, reasons []string, err error) {
	deny := func() (string, []string, error) { return string(decide.Reject), []string{policy.NoPermittingRule}, nil }
	var coded []string
	if res.ReasonCode != "" {
		coded = []string{res.ReasonCode}
	}
	switch res.Effect {
	case policy.Permit:
		if len(res.Rules) == 0 {
			return deny()
		}
		return stageContinue, nil, nil
	case policy.Reject:
		if len(coded) == 0 {
			return deny()
		}
		return string(decide.Reject), coded, nil
	case policy.Escalate:
		return string(decide.Escalate), coded, nil
	case policy.Confirm:
		if !res.PermitMatched {
			return deny()
		}
		return string(decide.Confirm), coded, nil
	case policy.Wait:
		if res.ReevaluateAt <= now {
			return "", nil, errors.New("replay: a WAIT that is not in the future")
		}
		return string(decide.Wait), coded, nil
	}
	return "", nil, errors.New("replay: the effect is not one of the five")
}
