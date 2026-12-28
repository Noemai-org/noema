package intake

import (
	"context"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// recordClarify records the CLARIFY that the evaluation has ACCEPTED, through the Recorder, before it is returned (A803, A795, A786; EC-E16, INV-25), the way recordEscalate records an
// ESCALATE: the decision with the evaluated basis, no step, no plan and no grant, keyed by the turn of the request. The facts of its question are Trust's own, from the Record and the
// pack, never from the request or a model (INV-02, INV-12). A service with no ClarificationFacts returns the CLARIFY as it always did. When a fact cannot be got, when the question would be
// asked once too often, when the context has ended, when the request names no turn, or when the Recorder answers what a CLARIFY cannot be, the result is UNKNOWN INTERNAL_ERROR and nothing is
// recorded, never a CLARIFY nobody recorded.
func (e *evaluation) recordClarify(ctx context.Context, d decide.Decision, trace []decide.TraceEntry) (decide.Decision, []decide.TraceEntry) {
	if e.svc.Clarifications == nil {
		return d, trace
	}
	failed := func() (decide.Decision, []decide.TraceEntry) {
		if n := len(trace); n > 0 {
			trace[n-1].Result = decide.StepFailed
		}
		return decide.InternalError(e.version), trace
	}
	if e.intent == nil || ctx.Err() != nil || !turnIDRe.MatchString(e.req.TurnID) || d.HasCompleteBasis() {
		return failed()
	}
	slot := e.askedSlot // the slot a SLOT question names; a question about candidates is about the first required slot that is not resolved
	if slot == "" {
		slot = e.firstMissingSlot()
	}
	if slot == "" {
		return failed()
	}
	asked, err := e.svc.Clarifications.Asked(ctx, e.intent.TenantID, e.intent.CorrelationID, slot)
	if err != nil || asked < 0 {
		e.noteClarify(err)
		return failed()
	}
	if asked+1 > ceilings.MaxClarificationRounds {
		// A814 item 2 (interim, relayed; PERD 18: "maximum 2 rounds per slot reached: ESCALATE (handoff)"): a slot asked about the most times it may be is not asked again. The evaluation
		// reaches an ESCALATE with ROUNDS_EXHAUSTED before the round check, and records it like every early ESCALATE; a failure to record it is UNKNOWN, never an ESCALATE nobody recorded.
		reason, rerr := decide.Core("ROUNDS_EXHAUSTED")
		if rerr != nil {
			return failed()
		}
		esc, eerr := d.Escalated(reason)
		if eerr != nil {
			return failed()
		}
		return e.recordEscalate(ctx, esc, trace)
	}
	facts, err := e.clarificationFacts(ctx, d, slot, asked)
	if err != nil {
		e.noteClarify(err)
		return failed()
	}
	d, err = e.withBasis(d)
	if err != nil {
		return failed()
	}
	digest, err := e.bb.Digest()
	if err != nil {
		return failed()
	}
	a := e.intent
	rec, err := e.record(ctx, RecordRequest{TenantID: a.TenantID, CorrelationID: a.CorrelationID, PrincipalID: a.PrincipalID, IntentID: a.IntentID,
		IntentHash: a.IntentHash, IntentVersion: a.Version, Decision: d, Evaluated: e.bb.Sealed(), BasisDigest: digest, TurnID: e.req.TurnID, Clarification: &facts})
	if err != nil || !decisionIDRe.MatchString(rec.DecisionID) || len(rec.GrantIDs) != 0 || rec.ConfirmationRequestID != "" {
		return failed()
	}
	e.late.recorded = RecordResult{DecisionID: rec.DecisionID}
	return d, trace
}

// noteClarify keeps which fact of a question could not be got, so that the caller's report names it (A1310: a fixed word and the error, never its text). A step that already failed keeps its own.
func (e *evaluation) noteClarify(err error) {
	if e.failedBecause == "" {
		e.failedBecause, e.failedErr = "CLARIFY_FACTS", errOrBad(err)
	}
}

// clarificationFacts builds the caller's part of the clarification (A803): the slot is the first required slot of the intent's declared order that is not resolved; the round is one plus the
// questions the Record holds for the intent and the slot, refused above the ceiling and never clamped; the expiry is the pack's, added to the evaluation's one clock reading; a candidate-set
// question names the set and its version (the next one when this decision records the set), and a SLOT question names neither.
func (e *evaluation) clarificationFacts(ctx context.Context, d decide.Decision, slot string, asked int) (NewClarification, error) {
	q := d.Clarification()
	if q == nil {
		return NewClarification{}, ErrBadClarifyFacts
	}
	a, cf := e.intent, e.svc.Clarifications
	if round := asked + 1; round > ceilings.MaxClarificationRounds {
		return NewClarification{}, ErrClarifyRounds
	}
	expiry, err := cf.Expiry(ctx, a.TenantID, a.IntentNode)
	if err != nil {
		return NewClarification{}, fmt.Errorf("intake: read the question's expiry: %w", err)
	}
	seconds := int64(expiry / time.Second)
	if seconds < 1 {
		return NewClarification{}, ErrBadClarifyFacts
	}
	f := NewClarification{Slot: slot, ExpiresAt: e.now + seconds, Round: asked + 1}
	if q.Mode == decide.ModeSlot {
		return f, nil
	}
	if e.candidateSetID == "" {
		return NewClarification{}, ErrBadClarifyFacts
	}
	read := cf.SetVersion
	if e.resolution != nil && e.resolution.SetID == e.candidateSetID {
		read = cf.NextSetVersion // this decision records the set, in its own transaction (A1290): the Record does not hold it yet
	}
	version, err := read(ctx, a.TenantID, a.CorrelationID, e.candidateSetID)
	if err != nil {
		return NewClarification{}, fmt.Errorf("intake: read the candidate set's version: %w", err)
	}
	if version < 1 {
		return NewClarification{}, ErrBadClarifyFacts
	}
	f.CandidateSetID, f.CandidateSetVersion = e.candidateSetID, version
	for _, o := range q.Options {
		ref := e.candidateRefs[o.CandidateID]
		if ref == "" {
			return NewClarification{}, ErrBadClarifyFacts // A2318: the Record could not say what this option showed, so the question is not asked
		}
		f.OfferedRefs = append(f.OfferedRefs, ref)
	}
	return f, nil
}

// firstMissingSlot is the first slot of the intent's declared order that the view holds as required and not resolved (A803 item 4); empty when there is none. The order is the pack's
// declaration order as the stored document lists it, so the choice never depends on a map's or an alphabet's order (INV-21).
func (e *evaluation) firstMissingSlot() string {
	for _, name := range e.intent.SlotOrder {
		if st, ok := e.intent.View.RequiredSlots[name]; ok && st != decide.SlotResolved {
			return name
		}
	}
	return ""
}
