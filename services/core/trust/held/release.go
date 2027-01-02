package held

import (
	"regexp"
	"strings"
	"time"
)

// OverrideRecord is an operator's override as Trust reads it from the Record and the stored decision: which hold, at which version, by which event, by whom and when.
type OverrideRecord struct {
	HoldRef   string
	Version   string
	EventID   string
	DecidedBy string // operator:<name>
	DecidedAt time.Time
}

// Fresh is what Trust's fresh evaluation of the whole intent found, with no regard to any override: the hash of the intent as it stands now, whether a prohibition applies and whether authoritative evidence
// contradicts itself without the pack allowing the action anyway. The evaluation is Trust's own (INV-01: no model decides here); this package only holds the override to it.
type Fresh struct {
	IntentHash            string
	Prohibited            bool
	ContradictoryEvidence bool
	// AttackDetected is true when the fresh evaluation reached a detected attack or injection verdict (X1 to X10): such a decision is a refusal or a hold only, never an execution, and no override releases it.
	AttackDetected bool
}

// Basis is what a fresh decision may record about the override it followed: the hold, the event of the override and the intent it was bound to. It allows nothing by itself.
type Basis struct {
	HoldRef         string
	OverrideEventID string
	IntentHash      string
}

// Allows is false: a Basis names an approval; it is not an allowance, a decision or a grant (INV-03, INV-17). A grant is issued by Trust's own path when the fresh decision is an ALLOW, and spent once.
func (Basis) Allows() bool { return false }

var decisionRe = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)

// Release says whether the stored hold, overridden by o, may go to a fresh decision of Trust, and gives the basis the fresh decision records. It holds the override to what O4 and O9 say: the override is the
// recorded, exact-bound decision of an operator on this very hold and version, taken before the hold's expiry, by someone who is not the person who asked for the action; the hold is not one whose result is
// unknown (nothing is released while the result is unknown, INV-07); the intent a fresh decision is bound to is the original (O4); and the fresh evaluation, which ran every check with no regard to the
// override, found no prohibition, no detected attack or injection and no contradictory authoritative evidence (the hold offered an override only where the pack allows it): an override is never a bypass (O9).
func Release(s Stored, o OverrideRecord, f Fresh) (Basis, error) {
	switch {
	case s.Terminal != Override || s.State == SentResultUnknown:
		return Basis{}, ErrNotReleasable
	case o.HoldRef != s.Ref || o.Version != s.Version || o.EventID == "" || !operatorRe.MatchString(o.DecidedBy) || o.DecidedBy == "operator:"+s.RequestedBy || o.DecidedAt.After(s.NotAfter):
		return Basis{}, ErrNotReleasable
	case s.OverrideDisabled:
		return Basis{}, ErrNotReleasable
	case !hashRe.MatchString(s.IntentHash) || f.IntentHash != s.IntentHash:
		return Basis{}, ErrIntentChanged
	case f.Prohibited || f.ContradictoryEvidence || f.AttackDetected:
		return Basis{}, ErrStillRefused
	}
	return Basis{HoldRef: s.Ref, OverrideEventID: o.EventID, IntentHash: s.IntentHash}, nil
}

// CheckFreshDecision holds the fresh decision to be a decision of its own: not the decision that was held, and of the shape of a decision (AGENT-08: no retry without a new decision and a new grant).
func CheckFreshDecision(heldDecision, fresh string) error {
	if !decisionRe.MatchString(fresh) || strings.EqualFold(heldDecision, fresh) {
		return ErrNotReleasable
	}
	return nil
}
