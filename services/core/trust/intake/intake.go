package intake

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// Service evaluates requests. Its zero value cannot run.
type Service struct {
	Ports       Ports
	Clock       clock.Clock
	PackVersion string
	// Runnable is optional (A511): which capabilities of the intent node's action graph may run now. When set, the first evaluation of a write asks it once, after T11, and the plan
	// request names the authorized capabilities that are runnable; an empty intersection is PLAN_INVALID. Nil keeps the earlier request, which names none. It is a field of the
	// service and not of Ports, as a continuation names its own (ContinuationRequest.Runnable): the composition sets it where it builds the plan contexts.
	Runnable Runnable
	// Handoffs is optional (A531): whether the pack routes a reason code to a handoff for the intent node. It is asked only when no authorized capability is runnable. Nil means no handoff.
	Handoffs Handoffs
	// Rates is optional (TRU-11, REQ-TRU-012): the per-principal rate check of T11. Nil means no capability is rate limited, so a deployment that has not composed the adapter limits nothing;
	// a composed adapter that cannot answer is an error and T11 fails closed. It is a field of the Service and not of Ports because cmd/core wires every Ports field and refuses to start
	// without it; the adapter is composed after the G1 run (status/TRU-11.md).
	Rates Rates
	// Clarifications is optional (A803, interim, relayed): the facts a CLARIFY is recorded with (the round, the candidate set's version, the expiry). Nil means a CLARIFY is returned and not
	// recorded, as before; a composed service records it, and an answer it cannot give is an UNKNOWN, never a CLARIFY nobody recorded.
	Clarifications ClarificationFacts
	// Choices is optional (A1969): whether the person chose the reference themselves. Nil means every reference is held to Trust's own ranking, as before.
	Choices RecordedChoices
	// Questions is optional (A1971): what the intent's pack can ask a person in the tenant's language. With it, a part of the message that is missing and has no candidates is asked about, and a question
	// with no text is a handoff. Nil means only candidates are asked about and the text is not checked, as before; the composition always sets it.
	Questions PackQuestions
	// Governed is optional (GW1, A1320): the finality and exposure gate of a governed write, asked once at the end of T11 for the plan's one write step. Nil means no capability is governed. The
	// composition builds it whenever the pack declares a governed capability, and /readyz names the gap when it is missing, so a governed write never goes ungated.
	Governed Governed
	// Refusals is optional (A2156): where a refusal at T1 with no admitted intent is recorded. Nil means it is returned and not recorded, as before; the composition always sets it.
	Refusals Refusals
	// Slots is optional (EXE-05): whether the effect slot of a plan step is already held, asked at the end of T12. Nil asks nothing, and Execution's own refusal of the grant stays; the composition sets
	// it wherever it can send a governed write.
	Slots EffectSlots
	// Modes is optional (A2285, REQ-TRU-017): whether each capability of the plan has a mode setting, asked last at T11 of a write that would go on. One that has none is refused there with ReasonModeNotSet, and the
	// refusal is recorded. Nil asks nothing; the Recorder's own mode gate then still issues no grant. The composition always sets it.
	Modes ModeSettings
	// Signals is optional (A2411, OD-P-424): the deterministic detectors of security signals, asked at T3 of every request. Nil asks nothing: no code path raises a signal until a detector is named.
	Signals SecuritySignals
}

// Result is the outcome of one evaluation: the decision and the trace of the steps it reached.
type Result struct {
	Decision decide.Decision
	Trace    []decide.TraceEntry
	// DecisionID and GrantIDs are set only for an ALLOW or a CONFIRM that T13 recorded (and DecisionID alone for a REJECT of a declined approval, A435): the Decision Record that was written before the decision was returned, and the
	// grants issued with it (one per write plan step for an ALLOW; none for a read, and none for a CONFIRM).
	DecisionID string
	GrantIDs   []string
	// ConfirmationRequestID is set only for a CONFIRM that T13 recorded: the confirmation request the approver answers, created by this evaluation or already open.
	ConfirmationRequestID string
	// FailedBecause names the intake error that failed a step (a fixed vocabulary, never error text); empty when no step failed.
	FailedBecause string
	// FailedError is the error that failed the step, for a report that describes it by type and static text only (A1310); nil when no step failed with an error.
	FailedError error
}

// ErrNotBuilt is what a step that does not exist yet returns: the evaluation ends in UNKNOWN INTERNAL_ERROR at that step (fail closed, INV-16).
var ErrNotBuilt = errors.New("intake: this step is not built")

// ErrNoDeadline is returned when the context has no deadline (AGENTS section 7: a deadline on every call).
var ErrNoDeadline = errors.New("intake: the context needs a deadline")

// ErrConfig is returned when the service is missing a port, the clock or the pack version: an error, never a decision.
var ErrConfig = errors.New("intake: the service is not configured")

func (s *Service) configured() error {
	p := s.Ports
	if p.Intents == nil || p.Writes == nil || p.Capabilities == nil || p.Scope == nil || p.Authority == nil || p.Candidates == nil || p.Ownership == nil || p.Evidence == nil || p.Reconciler == nil || p.Policies == nil || p.Clocks == nil || p.Confirmations == nil || p.Planner == nil || p.Recorder == nil || p.Dispatches == nil || s.Clock == nil || s.PackVersion == "" {
		return ErrConfig
	}
	return nil
}

// Evaluate runs T1 to T15 for r in the fixed order of PERD 23.3 and returns the one decision with its trace (REQ-TRU-002). A malformed intent reference is REJECT
// INTENT_INVALID at T1 and reads nothing. Every other failure of a step is UNKNOWN INTERNAL_ERROR (trust/decide), never ALLOW. Steps T1 to T15 are built; T15 is the only step that can end in ALLOW.
func (s *Service) Evaluate(ctx context.Context, r Request) (Result, error) {
	return s.evaluate(ctx, r, nil)
}

// evaluate is Evaluate and EvaluateStep: step is nil for the first evaluation of an intent and names the one step of a continuation otherwise.
func (s *Service) evaluate(ctx context.Context, r Request, step *stepScope) (Result, error) {
	if err := s.configured(); err != nil {
		return Result{}, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, ErrNoDeadline
	}
	intentID, version, perr := contracts.ParseIntentRef(r.IntentRef)
	if perr != nil {
		d, err := decide.FailAtGate(decide.T1AdmittedIntent, 0)
		if err != nil {
			return Result{}, fmt.Errorf("intake: %w", err)
		}
		trace := []decide.TraceEntry{{Step: decide.T1AdmittedIntent, Result: decide.StepTerminal}}
		if err := s.refuseWithoutIntent(ctx, r, step); err != nil {
			d, trace = unproven(0, trace)
			return Result{Decision: d, Trace: trace, FailedBecause: "RECORD", FailedError: err}, nil
		}
		return Result{Decision: d, Trace: trace}, nil
	}
	ev, err := s.newEvaluation(r, intentID, version)
	if err != nil {
		return Result{}, err
	}
	ev.step = step
	return ev.run(ctx, ev.steps()), nil
}

// run evaluates steps in the fixed order against the evaluated set of this call. An ALLOW carries the decision ID and the grant IDs that T15 wrote before it was returned; a
// CONFIRM that T13 recorded carries its decision ID and the confirmation request it names; a REJECT of a declined approval (A435) and an ESCALATE (A534) carry their decision ID alone.
func (e *evaluation) run(ctx context.Context, steps decide.Steps) Result {
	d, trace := decide.EvaluateBound(ctx, e.version, steps, e.bb)
	if (e.switchOff && d.StoppedByKillSwitch() || e.signalHold && d.HeldBySecuritySignal()) && len(trace) > 0 && trace[len(trace)-1].Step != decide.T3WritesEnabled {
		trace = killSwitchTrace(trace) // T6 held it after T4 to T6 passed a second time
	}
	return e.finish(ctx, d, trace)
}

// finish records what the decision needs recorded and makes the result.
func (e *evaluation) finish(ctx context.Context, d decide.Decision, trace []decide.TraceEntry) Result {
	if e.late.overRate {
		d, trace = e.refuseOverRate(ctx, d, trace)
	}
	if d.Outcome() == decide.Escalate {
		d, trace = e.recordEscalate(ctx, d, trace)
	}
	if d.Outcome() == decide.Reject && e.late.recorded.DecisionID == "" {
		d, trace = e.recordRefusal(ctx, d, trace)
	}
	if (d.StoppedByKillSwitch() || d.HeldBySecuritySignal()) && e.intent != nil {
		d, trace = e.recordKillSwitch(ctx, d, trace)
	}
	if d.Outcome() == decide.Clarify {
		d, trace = e.recordClarify(ctx, d, trace)
	}
	res := Result{Decision: d, Trace: trace, FailedBecause: e.failedBecause, FailedError: e.failedErr}
	switch d.Outcome() {
	case decide.Allow, decide.Confirm:
		res.DecisionID, res.GrantIDs, res.ConfirmationRequestID = e.late.recorded.DecisionID, append([]string(nil), e.late.recorded.GrantIDs...), e.late.requestID
	case decide.Escalate:
		// A534 (interim, relayed, not yet committed): an ESCALATE the evaluation accepted was recorded before it was returned (recordEscalate in run), with no step and no grant.
		res.DecisionID = e.late.recorded.DecisionID
	case decide.Clarify:
		// A803 (interim, relayed): a CLARIFY the evaluation accepted was recorded before it was returned (recordClarify in run), early, with no step and no grant; with no ClarificationFacts it carries no ID.
		res.DecisionID = e.late.recorded.DecisionID
	case decide.Unknown:
		if d.StoppedByKillSwitch() || d.HeldBySecuritySignal() { // A2161, A2411: the two UNKNOWNs that are recorded (recordKillSwitch in finish)
			res.DecisionID = e.late.recorded.DecisionID
		}
	case decide.Reject:
		// A435 (interim, relayed, not yet committed): a decline that T13 recorded carries its decision ID, no grant and no request; so does a refusal at T1 to T9 that recordRefusal recorded (A680).
		res.DecisionID = e.late.recorded.DecisionID
	}
	return res
}

// newEvaluation starts one evaluation: one clock reading, taken once, is the evaluation's time for every step (INV-21), and one basis builder holds what the
// steps read and evaluate (TRU-13).
func (s *Service) newEvaluation(r Request, intentID string, version int) (*evaluation, error) {
	now := s.Clock.Now().Unix()
	bb, err := decide.NewBasisBuilder(s.PackVersion, now)
	if err != nil {
		return nil, fmt.Errorf("intake: %w", err)
	}
	return &evaluation{svc: s, req: r, intentID: intentID, version: version, now: now, bb: bb, snapshotID: r.EvidenceSnapshotID}, nil
}

// killSwitchTrace puts the kill switch's stop where it belongs in the trace: at T3, after the steps before it passed. The switch is decided at T3 but stated after T4 to T6 found nothing to
// refuse (A2381), so the evaluation ended at T6; the trace of that evaluation is the trace of a stop at T3, as it was before the order changed.
func killSwitchTrace(trace []decide.TraceEntry) []decide.TraceEntry {
	out := make([]decide.TraceEntry, 0, int(decide.T3WritesEnabled))
	for _, t := range trace {
		if t.Step < decide.T3WritesEnabled {
			out = append(out, t)
		}
	}
	return append(out, decide.TraceEntry{Step: decide.T3WritesEnabled, Result: decide.StepTerminal})
}
