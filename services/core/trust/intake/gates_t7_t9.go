package intake

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// T7 to T9 are the first steps that may read about a target (PERD 23.3), each through its own port: T7 the scoped candidates, T8 the ownership answer, T9 the evidence
// snapshot's freshness. Everything they decide comes from the answers of those ports and from pack data the Candidates port carries; no number is held here (REQ-OPS-003).

// admit sorts the admitted intent into the resolved or the unresolved type (REQ-AMB-001, INV-06). An intent that is missing, or whose view is for another version than the one
// being evaluated, is a defect and fails the step.
func (e *evaluation) admit() (decide.Admission, error) {
	if e.intent == nil || e.intent.View.Version != e.version {
		return decide.Admission{}, ErrIntentView
	}
	return decide.Admit(e.intent.View), nil
}

// t7: material ambiguity. A resolved intent passes without reading anything. An unresolved one reads the candidates scoped to the session's principal and is clarified, or
// escalated when no question can be asked: none of the candidates reaches the pack's floor, more of them reach it than the pack allows in one question, or the question cannot
// be built (one candidate, labels that do not tell the options apart). Trust never resolves the slot itself (INV-06).
func (e *evaluation) t7(ctx context.Context) decide.StepResult {
	adm, err := e.admit()
	if err != nil {
		return decide.FailStep(err)
	}
	if res, done := e.named(ctx); done {
		return res
	}
	if _, ok := adm.Resolved(); ok {
		return e.t7Resolved(ctx)
	}
	u, ok := adm.Unresolved()
	if !ok {
		return decide.FailStep(ErrIntentView)
	}
	if e.svc.Questions != nil && slices.Contains(e.intent.View.MaterialFlags, lowKeySlotSpeech) {
		return e.t7KeySlot(ctx, u) // what was not heard well is asked about before anything is searched for with it
	}
	if res, done := e.reresolved(ctx); done {
		return res
	}
	s := e.req.Session
	tc, err := e.svc.Ports.Candidates.ScopedCandidates(ctx, s.TenantID, s.PrincipalID, *e.intent)
	if err != nil {
		return e.t7Missing(ctx, u, err)
	}
	e.candidateSetID, e.candidateRefs = tc.SetID, tc.Refs
	if tc.Resolution != nil {
		e.resolution = &RecordResolution{SetID: tc.SetID, Resolution: *tc.Resolution}
	}
	return e.t7Ask(ctx, u, tc)
}

// t7Resolved holds the reference Understanding marked RESOLVED to Trust's own ranking (A1297; a tightening). A port that cannot rank for a resolved slot, or an intent with nothing to rank, passes as
// before. The reference stands when Trust's ranking is AUTO_RESOLVED to the same reference, or when the person chose it themselves (chosen, A1969); anything else is treated exactly like an unresolved slot (the clarify-or-escalate branch below), and a
// read that fails fails closed. The ranking is kept for CANDIDATES_RESOLVED, which the decision records whatever it is.
func (e *evaluation) t7Resolved(ctx context.Context) decide.StepResult {
	rr, ok := e.svc.Ports.Candidates.(ResolvedRanker)
	if !ok {
		return decide.Continue()
	}
	res, ranked := e.t7Ranked(ctx, rr)
	if !ranked {
		return decide.Continue()
	}
	return res
}

// t7Ranked is t7Resolved with the ranker in hand. ranked is false when the intent has nothing to rank.
func (e *evaluation) t7Ranked(ctx context.Context, rr ResolvedRanker) (res decide.StepResult, ranked bool) {
	s := e.req.Session
	tc, err := rr.RankResolved(ctx, s.TenantID, s.PrincipalID, *e.intent)
	if errors.Is(err, ErrCandidatesNotNeeded) {
		return decide.StepResult{}, false
	}
	return e.t7Stands(ctx, tc, err), true
}

// t7Stands says whether the reference stands against the ranking read for it.
func (e *evaluation) t7Stands(ctx context.Context, tc TargetCandidates, err error) decide.StepResult {
	if err != nil {
		return decide.FailStep(err)
	}
	if tc.Resolution == nil || tc.ReferenceSlot == "" {
		return decide.FailStep(ErrBadCandidates)
	}
	e.candidateSetID, e.candidateRefs = tc.SetID, tc.Refs
	e.resolution = &RecordResolution{SetID: tc.SetID, Resolution: *tc.Resolution}
	if tc.Resolution.State == candidaterank.AutoResolved && tc.Resolution.ResolvedRef != "" && tc.Resolution.ResolvedRef == e.intent.TargetRef {
		return decide.Continue()
	}
	settled, err := e.chosen(ctx, tc)
	if err != nil {
		return decide.FailStep(err)
	}
	if settled {
		return decide.Continue()
	}
	view := e.intent.View
	view.RequiredSlots = maps.Clone(view.RequiredSlots)
	view.RequiredSlots[tc.ReferenceSlot] = decide.SlotAmbiguous
	held := *e.intent
	held.View = view
	e.intent = &held // the intent as Trust holds it from here: its reference is not resolved, so the question that follows names that slot
	u, ok := decide.Admit(view).Unresolved()
	if !ok {
		return decide.FailStep(ErrIntentView)
	}
	return e.t7Ask(ctx, u, tc)
}

// chosen says whether the reference is the person's own recorded choice and still stands (A1969): it is one of the candidates read now for this person, at or above the pack's floor. The ranking's
// margin tells candidates apart for the machine and does not apply to a person's choice. Whether it is theirs is asked again at T8, and its freshness at T9.
func (e *evaluation) chosen(ctx context.Context, tc TargetCandidates) (bool, error) {
	a := e.intent
	if e.svc.Choices == nil || a.TargetRef == "" {
		return false, nil
	}
	current := slices.ContainsFunc(tc.Ranked, func(c RankedCandidate) bool {
		return tc.Refs[c.ID] == a.TargetRef && c.Score >= tc.Disambiguation.Floor
	})
	if !current {
		return false, nil
	}
	s := e.req.Session
	return e.svc.Choices.Chose(ctx, s.TenantID, s.PrincipalID, a.CorrelationID, a.IntentID, a.Version, tc.ReferenceSlot)
}

// t7Ask is the clarify-or-escalate branch of T7: escalated when none of the candidates reaches the pack's floor, more of them reach it than the pack allows in one question, or the question
// cannot be built (one candidate, labels that do not tell the options apart) or has no text (A1971); clarified otherwise.
func (e *evaluation) t7Ask(ctx context.Context, u decide.UnresolvedIntent, tc TargetCandidates) decide.StepResult {
	d := tc.Disambiguation
	// A pack may be stricter than the ceilings and never looser (A154 as corrected, A205 Q1, PERD v1.24): a value above one is an unusable answer, not clamped and not shown.
	if d.MaxCandidates < 1 || d.MaxCandidates > ceilings.MaxClarificationOptions || d.Floor < 0 || d.MaxDigitRun < 0 || d.MaxDigitRun > ceilings.MaxLabelDigitRun {
		return decide.FailStep(ErrBadDisambiguation)
	}
	offered, err := offerable(tc.Ranked, d.Floor)
	if err != nil {
		return decide.FailStep(err)
	}
	reason, err := decide.Core("AMBIGUOUS_COUNTERPARTY")
	if err != nil {
		return decide.FailStep(err)
	}
	if len(offered) == 0 || len(offered) > d.MaxCandidates {
		return stopWith(u.Escalate(reason))
	}
	q, err := decide.BuildClarification(offered, d.AttributeOrder, d.OptionsKey, decide.Limits{MaxOptions: d.MaxCandidates, MaxDigitRun: d.MaxDigitRun})
	if err != nil {
		return stopWith(u.Escalate(reason)) // one candidate, or labels that do not tell the options apart: a handoff, not a question
	}
	if e.svc.Questions != nil {
		worded, err := e.svc.Questions.Worded(ctx, e.req.Session.TenantID, q.QuestionKey)
		if err != nil {
			return decide.FailStep(errors.Join(errNoQuestions, err))
		}
		if !worded {
			return stopWith(u.Escalate(reason))
		}
	}
	return stopWith(u.Clarify(q, reason))
}

// offerable returns the candidates at or above the floor, by score (highest first) and then by ID, so the order the port listed them in changes nothing (INV-21). A candidate
// with no ID, or an ID listed twice, is an unusable answer.
func offerable(ranked []RankedCandidate, floor int64) ([]decide.Candidate, error) {
	seen := map[string]bool{}
	var above []RankedCandidate
	for _, c := range ranked {
		if c.ID == "" || seen[c.ID] {
			return nil, ErrBadCandidates
		}
		seen[c.ID] = true
		if c.Score >= floor {
			above = append(above, c)
		}
	}
	sort.SliceStable(above, func(i, j int) bool {
		if above[i].Score != above[j].Score {
			return above[i].Score > above[j].Score
		}
		return above[i].ID < above[j].ID
	})
	out := make([]decide.Candidate, 0, len(above))
	for _, c := range above {
		out = append(out, c.Candidate)
	}
	return out, nil
}

// t8: the session's principal owns the resolved target. A target the principal does not own and a target that does not exist give the same decision, with the same one port
// call and the same trace, so that nothing about the target's existence can be read from the answer (REQ-TRU-003, PERD 23.3).
func (e *evaluation) t8(ctx context.Context) decide.StepResult {
	r, err := e.resolved()
	if err != nil {
		return decide.FailStep(err)
	}
	owned := false
	if !e.notTheirs { // T7 already read that the named target is not theirs, and nothing after it may say otherwise
		if owned, err = e.owns(ctx, *e.intent); err != nil {
			return decide.FailStep(err)
		}
	}
	if owned {
		return decide.Continue()
	}
	reason, err := decide.Core("NOT_FOUND_OR_NOT_AUTHORIZED")
	if err != nil {
		return decide.FailStep(err)
	}
	return stopWith(r.Reject(decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.Fail}, reason))
}

// resolved is the admitted intent as a ResolvedIntent: after T7 an unresolved intent cannot get here, and one that does is a defect.
func (e *evaluation) resolved() (decide.ResolvedIntent, error) {
	adm, err := e.admit()
	if err != nil {
		return decide.ResolvedIntent{}, err
	}
	r, ok := adm.Resolved()
	if !ok {
		return decide.ResolvedIntent{}, ErrIntentView
	}
	return r, nil
}

// t9: the evidence the decision rests on. A source the orchestrator or the evidence port reports unavailable is ESCALATE INSUFFICIENT_EVIDENCE; an item past its effective
// limit, which the Evidence Layer could not refresh, is ESCALATE STALE_EVIDENCE; unavailable wins over stale. Otherwise the snapshot and the freshness of each item, as the
// evidence port reported them and never as a caller supplied them, are recorded once in the evaluation's basis (REQ-CTX-003, REQ-TRU-001).
func (e *evaluation) t9(ctx context.Context) decide.StepResult {
	r, err := e.resolved()
	if err != nil {
		return decide.FailStep(err)
	}
	if e.bb == nil {
		return decide.FailStep(ErrNoBasis)
	}
	if e.req.EvidenceUnavailable {
		return e.escalateEvidence(r, "INSUFFICIENT_EVIDENCE")
	}
	if e.req.EvidenceSnapshotID == "" {
		return decide.FailStep(ErrNoSnapshot)
	}
	ev, err := e.svc.Ports.Evidence.SnapshotFreshness(ctx, e.req.Session.TenantID, e.req.EvidenceSnapshotID)
	if err != nil {
		return decide.FailStep(err)
	}
	// The snapshot ID is scoped to the tenant only: the adapter says which intent and version it was sealed for, and it must be this evaluation's (A226).
	if ev.IntentID == "" || ev.IntentID != e.intentID || ev.IntentVersion != e.version {
		return decide.FailStep(ErrBadEvidence)
	}
	if ev.EvidenceSetHash != "" && !hashRe.MatchString(ev.EvidenceSetHash) || ev.ConfirmationBindingEvidenceHash != "" && !hashRe.MatchString(ev.ConfirmationBindingEvidenceHash) {
		return decide.FailStep(ErrBadEvidence) // a hash the contract's form does not allow is not an answer: both forms are checked, and only the content digest is kept (A435)
	}
	e.confirmationBindingEvidenceHash = ev.ConfirmationBindingEvidenceHash
	unavailable, stale, err := classify(ev)
	switch {
	case err != nil:
		return decide.FailStep(err)
	case unavailable:
		return e.escalateEvidence(r, "INSUFFICIENT_EVIDENCE")
	case stale:
		return e.escalateEvidence(r, "STALE_EVIDENCE")
	}
	items := make([]decide.Freshness, 0, len(ev.Items))
	for _, it := range ev.Items {
		items = append(items, it.Freshness)
	}
	if err := e.bb.RecordEvidence(e.req.EvidenceSnapshotID, items); err != nil {
		return decide.FailStep(err)
	}
	if _, err := e.bb.Basis(); err != nil {
		return decide.FailStep(ErrBadEvidence) // what was recorded is not a set the Decision Record can hold
	}
	e.targetConfirmed = e.intent.TargetRef != "" // T8 found it the principal's, or T9 would not run
	return decide.Continue()
}

// classify reads the evidence report: whether a required source is unavailable, whether an item is past its limit, or an error for a status the contract does not know. Facts
// that are known, inferred, unknown, unauthorized, ambiguous or contradictory pass: reconciliation and policy decide on them (T10, T11).
func classify(ev SnapshotEvidence) (unavailable, stale bool, err error) {
	unavailable = ev.RequiredUnavailable
	for _, it := range ev.Items {
		switch it.Status {
		case contracts.EnumsV1FactStatusUNAVAILABLE:
			unavailable = true
		case contracts.EnumsV1FactStatusSTALE:
			stale = true
		case contracts.EnumsV1FactStatusKNOWN, contracts.EnumsV1FactStatusINFERRED, contracts.EnumsV1FactStatusAMBIGUOUS, contracts.EnumsV1FactStatusCONTRADICTORY,
			contracts.EnumsV1FactStatusUNKNOWN, contracts.EnumsV1FactStatusUNAUTHORIZED:
		default:
			return false, false, ErrBadEvidence
		}
		if it.Freshness.AgeSeconds > it.Freshness.EffectiveLimitSeconds {
			stale = true
		}
	}
	return unavailable, stale, nil
}

// askSlot is the CLARIFY of SLOT mode for one slot, or the handoff when there is no slot to name or the pack has no text to ask for it with.
func (e *evaluation) askSlot(ctx context.Context, u decide.UnresolvedIntent, slot string) decide.StepResult {
	reason, err := decide.Core("MISSING_SLOT")
	if err != nil {
		return decide.FailStep(err)
	}
	key := ""
	if slot != "" {
		if key, err = e.svc.Questions.SlotQuestion(ctx, e.req.Session.TenantID, e.intent.IntentNode, slot); err != nil {
			return decide.FailStep(errors.Join(errNoQuestions, err))
		}
	}
	if key == "" {
		return stopWith(u.Escalate(reason))
	}
	e.askedSlot = slot
	return stopWith(u.Clarify(decide.Clarification{Mode: decide.ModeSlot, QuestionKey: key}, reason))
}

// stopWith ends the evaluation with d, or fails the step when the decision could not be built.
func stopWith(d decide.Decision, err error) decide.StepResult {
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}
