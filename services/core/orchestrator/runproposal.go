package orchestrator

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// proposalReceived is the Record event the edge writes for an agent's proposal before anything else (record-event.v6; A1490 D3, EC-E16).
const proposalReceived = "PROPOSAL_RECEIVED"

// proposalIntentRef is true for the reference of a proposal's intent: the contract's form, read by its one parser (contracts.ParseIntentRef, CON-08), at version 1 always (a
// proposal is answered once; a changed proposal is a new one, A1490 D6).
func proposalIntentRef(ref string) bool {
	_, version, err := contracts.ParseIntentRef(ref)
	return err == nil && version == 1
}

// ProposalTurn is one admitted Mode 2 proposal (BEN-39 P6b). ProposalReceivedRef is the Record event ID of its PROPOSAL_RECEIVED; IntentRef is the intent the
// deterministic builder made and the gate admitted (proposalgateway Admission), already stored with INTENT_ADMITTED.
type ProposalTurn struct{ InvestigationID, CorrelationID, ProposalReceivedRef, RequestID, IntentRef string }

// RunProposal runs an admitted proposal intent on the write path of RunWrite. It is admitted on the Record's PROPOSAL_RECEIVED of this tenant, principal,
// correlation and request (as RunWrite is on INPUT_RECEIVED, A161), records INTERPRETING (the builder's interpretation, done without a model) and EVALUATING,
// then evaluates as RunWrite does: Trust decides and the write path follows. The Interpreter is never asked.
func (w *WriteRunner) RunProposal(ctx context.Context, s Session, t ProposalTurn) (Result, error) {
	return w.ResumeProposal(ctx, s, t, Investigation{ID: t.InvestigationID, State: "RECEIVED"}, nil)
}

// ResumeProposal runs an admitted proposal from the state its investigation is in now (inv, as the store holds it): from RECEIVED it is RunProposal, from
// INTERPRETING it records EVALUATING and evaluates, and from EVALUATING it evaluates (A1679: a run that stopped before Trust decided resumes; BEN-39 P6b item
// 7). The caller resumes only a proposal whose Record holds no decision, under the proposal's run hold, so Trust is asked once per proposal; every move is
// made against the stored version, so a stale inv moves nothing (ErrStaleVersion). Any later state is ErrNotResumable: past EVALUATING, Trust has decided.
// decided, when not nil, is called once Trust's decision is recorded, before the write path goes on (A1727: the caller's run hold ends there, so no pooled
// connection is held for the whole run; a second run then reads the decision on the Record and does nothing). Mode 1 passes no hook.
func (w *WriteRunner) ResumeProposal(ctx context.Context, s Session, t ProposalTurn, inv Investigation, decided func()) (Result, error) {
	if err := w.admitProposal(ctx, s, t); err != nil {
		return Result{}, err
	}
	if inv.ID != t.InvestigationID {
		return Result{}, ErrBadTurn
	}
	steps, ok := proposalResumeSteps[inv.State]
	if !ok {
		return Result{Investigation: inv}, fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w, decided: decided}
	for _, to := range steps {
		if err := u.move(to); err != nil {
			return u.result(""), err
		}
	}
	return u.evaluate(t.IntentRef)
}

// proposalResumeSteps are the moves a proposal's run makes from each state it may resume from before it evaluates.
var proposalResumeSteps = map[State][]State{
	"RECEIVED":     {"INTERPRETING", "EVALUATING"},
	"INTERPRETING": {"EVALUATING"},
	"EVALUATING":   nil,
}

// admitProposal checks the session, the turn and the recorded PROPOSAL_RECEIVED it names before anything is recorded or run (A161).
func (w *WriteRunner) admitProposal(ctx context.Context, s Session, t ProposalTurn) error {
	if s.TenantID == "" || s.PrincipalID == "" {
		return ErrNoSession
	}
	if !plainID(t.InvestigationID) || !plainID(t.CorrelationID) || !requestID.MatchString(t.RequestID) || !proposalIntentRef(t.IntentRef) {
		return ErrBadTurn
	}
	if !recordEventID.MatchString(t.ProposalReceivedRef) {
		return ErrNoInputReceived
	}
	a, err := w.p.Admissions.Lookup(ctx, s, t.ProposalReceivedRef)
	if err != nil {
		return fmt.Errorf("%w: lookup: %w", ErrNoInputReceived, err)
	}
	if a.EventType != proposalReceived || a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.CorrelationID != t.CorrelationID || a.RequestID != t.RequestID {
		return ErrNoInputReceived
	}
	return nil
}
