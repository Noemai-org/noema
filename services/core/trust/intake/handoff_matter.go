package intake

import (
	"regexp"
	"strings"
)

// HandoffMatter is what the ESCALATE says of the matter it hands off (EXE-18; REQ-TRU-010, REQ-UI-003; INV-06, AGENT-13; A2044). TargetConfirmed is false when this evaluation did not confirm the target, and then
// nothing of a target is said: the console shows "not confirmed", never a candidate, a count of them or a guess. A member that is not known in the contract's form is empty. It holds no raw reference.
type HandoffMatter struct {
	Unresolved      string // the capability or intent that could not be served
	TargetConfirmed bool
	TargetMasked    string // the target's kind and the last characters of its identifier
	EvidenceRef     string // the sealed evidence the decision read
}

var (
	matterCodeRe     = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`)
	matterEvidenceRe = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,64}\z`)
	matterKindRe     = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
)

// targetMask stands for the hidden part of a target's identifier, and as many letters or digits are shown after it (AGENTS section 10: the last four).
const targetMask = "****"

// handoffMatter is what this evaluation knows of its matter when it ends in ESCALATE.
func (e *evaluation) handoffMatter() (m HandoffMatter) {
	m.Unresolved = e.intent.RequestedCapability
	if m.Unresolved == "" {
		m.Unresolved = e.intent.IntentNode
	}
	if !matterCodeRe.MatchString(m.Unresolved) {
		m.Unresolved = ""
	}
	if !e.targetConfirmed {
		return m
	}
	m.TargetConfirmed, m.TargetMasked = true, maskedTarget(e.intent.TargetRef)
	if matterEvidenceRe.MatchString(e.req.EvidenceSnapshotID) {
		m.EvidenceRef = e.req.EvidenceSnapshotID
	}
	return m
}

// maskedTarget keeps the kind of a target and the last four letters or digits of its identifier (AGENT-13, A1853). It is empty when the reference is not in the contract's form, and when the identifier has no more
// than those four, because then they would be the whole of it.
func maskedTarget(ref string) string {
	kind, id, ok := strings.Cut(ref, ":")
	if !ok || !matterKindRe.MatchString(kind) {
		return ""
	}
	shown := strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return c
		}
		return -1
	}, id)
	if len(shown) <= len(targetMask) {
		return ""
	}
	return kind + ":" + targetMask + shown[len(shown)-len(targetMask):]
}
