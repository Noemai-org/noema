package decide

import "errors"

// Errors returned by WithBasis. Callers compare with errors.Is.
var (
	// ErrBasisInvalid is returned when a basis has an empty identifier or a missing time, when it is attached to a decision
	// no constructor built, or when a decision already has one.
	ErrBasisInvalid = errors.New("decide: the basis is invalid")
	// ErrBasisIncomplete is returned when an ALLOW or a CONFIRM would carry no policy rule, no evidence snapshot or no
	// evidence freshness: such a decision rests on nothing and is refused (fail closed).
	ErrBasisIncomplete = errors.New("decide: an ALLOW or CONFIRM needs the policy rules and the evidence it rests on")
)

// PolicyRuleVersion names the policy version of one rule that took part in the decision (INV-09: a decision can use rules of
// two versions, for example an AT_ADMISSION rule and an AT_DECISION rule, and records which was which).
type PolicyRuleVersion struct {
	RuleID   string
	PolicyID string
	Version  string
	// ReasonCode is the reason the rule states, a core or a pack code; empty when the evaluation holds none. It is for the Record's POLICY_EVALUATED (TRU-08, A1546) and is not part of
	// the basis digest: the writer reads it from the evaluated set, never from the decision's copy.
	ReasonCode string
}

// LimitSetBy says which limit set the effective freshness limit of an evidence item (SoT §43.2, enums.v1 LimitSetBy).
type LimitSetBy string

// The three values of the contract's enum.
const (
	LimitBySource          LimitSetBy = "SOURCE"
	LimitByTrustProfile    LimitSetBy = "TRUST_PROFILE"
	LimitByProfileOverride LimitSetBy = "PROFILE_OVERRIDE"
)

func (l LimitSetBy) valid() bool {
	return l == LimitBySource || l == LimitByTrustProfile || l == LimitByProfileOverride
}

// Freshness records one evidence item the decision rested on with what the Decision Record's evidence_freshness[] item requires (REQ-TRU-001,
// decision-record.v2): the source, the age at evaluation, the effective limit and who set it. The gate step T9 builds it from the read; no caller does.
type Freshness struct {
	EvidenceID            string
	EffectiveAt           int64
	Source                string
	AgeSeconds            int64
	EffectiveLimitSeconds int64
	LimitSetBy            LimitSetBy
}

// Basis is what a decision rests on (REQ-TRU-001): the pack version, the policy version of each rule that decided, the
// sealed evidence snapshot, the freshness of the evidence, and the time of the evaluation in Unix seconds. A refusal made
// before any evidence is read (T1 to T6) has no snapshot and no policy: it needs only the pack version and the time.
type Basis struct {
	PackVersion        string
	PolicyRules        []PolicyRuleVersion
	EvidenceSnapshotID string
	EvidenceFreshness  []Freshness
	EvaluatedAt        int64
}

func (b Basis) copied() Basis {
	b.PolicyRules = append([]PolicyRuleVersion(nil), b.PolicyRules...)
	b.EvidenceFreshness = append([]Freshness(nil), b.EvidenceFreshness...)
	return b
}

// valid checks the parts every basis needs.
func (b Basis) valid() bool {
	if b.PackVersion == "" || b.EvaluatedAt <= 0 {
		return false
	}
	for _, r := range b.PolicyRules {
		if r.RuleID == "" || r.PolicyID == "" || r.Version == "" {
			return false
		}
	}
	for _, f := range b.EvidenceFreshness {
		if f.EvidenceID == "" || f.EffectiveAt <= 0 || f.Source == "" || f.AgeSeconds < 0 || f.EffectiveLimitSeconds < 1 || !f.LimitSetBy.valid() {
			return false
		}
	}
	return true
}

// complete reports whether the basis names the policy and the evidence a decision rests on.
func (b Basis) complete() bool {
	return len(b.PolicyRules) > 0 && b.EvidenceSnapshotID != "" && len(b.EvidenceFreshness) > 0
}

// Basis returns a copy of the decision's basis; the zero Basis when none was attached.
func (d Decision) Basis() Basis { return d.basis.copied() }

// HasCompleteBasis reports whether the decision carries a basis that names its policy and its evidence. An ALLOW needs it:
// the evaluator refuses an ALLOW or CONFIRM without it.
func (d Decision) HasCompleteBasis() bool { return d.basis.valid() && d.basis.complete() }

// WithBasis returns the decision with its basis attached. It can be done once, and only to a decision a constructor built.
// An ALLOW or a CONFIRM needs a complete basis (REQ-TRU-001, DEC-2026-10-18); another outcome needs only the pack version and
// the time.
func (d Decision) WithBasis(b Basis) (Decision, error) {
	if d.outcome == "" || d.basis.PackVersion != "" || !b.valid() {
		return Decision{}, ErrBasisInvalid
	}
	if (d.outcome == Allow || d.outcome == Confirm) && !b.complete() {
		return Decision{}, ErrBasisIncomplete
	}
	d.basis = b.copied()
	return d, nil
}
