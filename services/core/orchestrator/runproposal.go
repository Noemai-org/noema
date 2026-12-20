package orchestrator

import (
	"context"
	"fmt"
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// proposalReceived is the Record event the edge writes for an agent's proposal before anything else (record-event.v6; A1490 D3, EC-E16).
const proposalReceived = "PROPOSAL_RECEIVED"

// proposalIntentRef is the reference of a proposal's intent: always version 1 (a proposal is answered once; a changed proposal is a new one, A1490 D6).
var proposalIntentRef = regexp.MustCompile(`\Aint_[0-9A-Za-z]{2,32}@1\z`)

// ProposalTurn is one admitted Mode 2 proposal (BEN-39 P6b). ProposalReceivedRef is the Record event ID of its PROPOSAL_RECEIVED; IntentRef is the intent the
// deterministic builder made and the gate admitted (proposalgateway Admission), already stored with INTENT_ADMITTED.
type ProposalTurn struct{ InvestigationID, CorrelationID, ProposalReceivedRef, RequestID, IntentRef string }

// RunProposal runs an admitted proposal intent on the write path of RunWrite. It is admitted on the Record's PROPOSAL_RECEIVED of this tenant, principal,
// correlation and request (as RunWrite is on INPUT_RECEIVED, A161), records INTERPRETING (the builder's interpretation, done without a model) and EVALUATING,
// then evaluates as RunWrite does: Trust decides and the write path follows. The Interpreter is never asked.
func (w *WriteRunner) RunProposal(ctx context.Context, s Session, t ProposalTurn) (Result, error) {
	if s.TenantID == "" || s.PrincipalID == "" {
		return Result{}, ErrNoSession
	}
	if !plainID(t.InvestigationID) || !plainID(t.CorrelationID) || !requestID.MatchString(t.RequestID) || !proposalIntentRef.MatchString(t.IntentRef) {
		return Result{}, ErrBadTurn
	}
	if !recordEventID.MatchString(t.ProposalReceivedRef) {
		return Result{}, ErrNoInputReceived
	}
	a, err := w.p.Admissions.Lookup(ctx, s, t.ProposalReceivedRef)
	if err != nil {
		return Result{}, fmt.Errorf("%w: lookup: %w", ErrNoInputReceived, err)
	}
	if a.EventType != proposalReceived || a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.CorrelationID != t.CorrelationID || a.RequestID != t.RequestID {
		return Result{}, ErrNoInputReceived
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: Investigation{ID: t.InvestigationID, State: "RECEIVED"}}, w: w}
	if err := u.move("INTERPRETING"); err != nil {
		return u.result(""), err
	}
	if err := u.move("EVALUATING"); err != nil {
		return u.result(""), err
	}
	return u.evaluate(t.IntentRef)
}
