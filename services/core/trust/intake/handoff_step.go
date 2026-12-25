package intake

import (
	"context"
	"regexp"
	"strings"
)

// The facts Trust puts into the plan request of a declared handoff step (EXE-18; REQ-TRU-010, A1853). They say which decision could not act, why, what is unresolved, which sealed evidence it read and
// which target it is about, and nothing else: no owner, queue, priority, clock, amount or text. They come from the Record and the admitted intent only, so a value of the same name that a caller gave is
// replaced, and one that cannot be given in the contract's form is left out, which makes the plan not plannable.
const (
	HandoffRefFact        = "handoff_ref"
	HandoffDecisionFact   = "decision_ref"
	HandoffReasonFact     = "handoff_reason"
	HandoffUnresolvedFact = "handoff_unresolved"
	HandoffEvidenceFact   = "handoff_evidence_refs"
	HandoffTargetFact     = "handoff_target"
)

var (
	handoffCodeRe     = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`)
	handoffDecisionRe = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	handoffEvidenceRe = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,64}\z`)
	handoffKindRe     = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
)

// planned is whether a capability follows an ESCALATE: a step of the pack's escalation plan or a declared handoff step.
func (s *Service) planned(capabilityID string) bool {
	return s.Escalation != nil && s.Escalation.Contains(capabilityID) || s.HandoffSteps != nil && s.HandoffSteps.Contains(capabilityID)
}

// handoffStep is the recorded ESCALATE that this evaluation hands off, or nil when the evaluation is not the declared handoff step of a decision the Record verifies. It is the one question the gates ask
// before they let a handoff pass what stops any other write: the capability is the pack's, the decision is the Record's, and neither is taken on the caller's word (INV-25, A1865).
func (e *evaluation) handoffStep(ctx context.Context) (*RecordedDisposition, error) {
	if e.step == nil || e.svc.HandoffSteps == nil || !e.svc.HandoffSteps.Contains(e.step.capabilityID) {
		return nil, nil
	}
	return e.verifiedDisposition(ctx)
}

// withHandoffFacts replaces the handoff's facts. Without a verified handoff step they are removed, so no caller can put a handoff's words into another plan.
func (e *evaluation) withHandoffFacts(facts map[string]string) map[string]string {
	for _, name := range []string{HandoffRefFact, HandoffDecisionFact, HandoffReasonFact, HandoffUnresolvedFact, HandoffEvidenceFact, HandoffTargetFact} {
		delete(facts, name)
	}
	if e.verified == nil || e.svc.HandoffSteps == nil || !e.svc.HandoffSteps.Contains(e.step.capabilityID) {
		return facts
	}
	d, a := e.verified, e.intent
	put := func(name, value string, form *regexp.Regexp) {
		if form.MatchString(value) {
			facts[name] = value
		}
	}
	if handoffDecisionRe.MatchString(e.step.disposition) {
		facts[HandoffDecisionFact], facts[HandoffRefFact] = e.step.disposition, "hof_"+strings.TrimPrefix(e.step.disposition, "dec_")
	}
	if len(d.ReasonCodes) > 0 {
		put(HandoffReasonFact, d.ReasonCodes[0], handoffCodeRe)
	}
	evidence := d.SnapshotID
	if evidence == "" { // the decision read none: the evidence this step was decided on
		evidence = e.req.EvidenceSnapshotID
	}
	m := matterOf(a, evidence)
	for name, value := range map[string]string{HandoffUnresolvedFact: m.Unresolved, HandoffTargetFact: m.TargetMasked, HandoffEvidenceFact: m.EvidenceRef} {
		if value != "" {
			facts[name] = value
		}
	}
	return facts
}

// matterOf is what a handoff says of the matter it is about. One function makes it for the Record of the ESCALATE and for the message, so the console and the channel show the same.
func matterOf(a *AdmittedIntent, evidence string) (m HandoffMatter) {
	m.Unresolved = a.RequestedCapability
	if m.Unresolved == "" {
		m.Unresolved = a.IntentNode
	}
	if !handoffCodeRe.MatchString(m.Unresolved) {
		m.Unresolved = ""
	}
	if masked, ok := maskedTarget(a.TargetRef); ok {
		m.TargetMasked = masked
	}
	if handoffEvidenceRe.MatchString(evidence) {
		m.EvidenceRef = evidence
	}
	return m
}

// targetMask stands for the hidden part of a target's identifier, and as many letters or digits are shown after it (section 10: the last four).
const targetMask = "****"

// maskedTarget keeps the kind of a target and the last letters or digits of its identifier (AGENT-13, A1853).
func maskedTarget(ref string) (string, bool) {
	kind, id, ok := strings.Cut(ref, ":")
	if !ok || !handoffKindRe.MatchString(kind) {
		return "", false
	}
	last := ""
	for i := len(id) - 1; i >= 0 && len(last) < len(targetMask); i-- {
		if c := id[i]; c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			last = string(c) + last
		}
	}
	return kind + ":" + targetMask + last, last != ""
}
