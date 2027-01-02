// Package holdoverride is the O9 override of a hold on Trust's side (TRU-14; R19, R33 of 2 Jan 2027; REQ-TRU-010, REQ-SEC-006; INV-03, INV-07, INV-12, AGENT-08). It needs the permission
// hold.override; its approval is bound to the hold, the intent hash, the policy version and the operator; the maker is never the checker; the re-authentication is recent. The Record carries a
// masked reason and the hash of the typed words, never the words. An override is a fresh Trust decision and a new grant, never a bypass: after an UNKNOWN write verdict it may only run read-only
// verification, and a second write needs a verified "not applied" result and a new grant. The age of the re-authentication and the cap on the reason are configuration with no default.
package holdoverride

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"unicode/utf8"
)

// Permission is the permission that lets an operator override a hold.
const Permission = "hold.override"

var (
	// ErrConfig is returned for a re-authentication age or a reason cap that is not set.
	ErrConfig = errors.New("holdoverride: a value is not set")
	// ErrNotPermitted is returned for an operator without hold.override.
	ErrNotPermitted = errors.New("holdoverride: the operator does not hold hold.override")
	// ErrApprovalNotBound is returned for an approval that is not for this hold, intent hash, policy version and operator.
	ErrApprovalNotBound = errors.New("holdoverride: the approval is not bound to this hold")
	// ErrMakerIsChecker is returned when the maker of the proposal is the operator who checks it, or no maker is known.
	ErrMakerIsChecker = errors.New("holdoverride: the maker is never the checker")
	// ErrReAuthStale is returned for a re-authentication that is missing, in the future or older than the age.
	ErrReAuthStale = errors.New("holdoverride: the re-authentication is not recent")
	// ErrReason is returned for a typed reason that is empty or over the cap.
	ErrReason = errors.New("holdoverride: the reason is empty or too long")
)

// Config holds the Founder's values (O9: 5 minutes and 500 characters, set by the deployment). None has a default in code.
type Config struct {
	ReAuthMaxAge   time.Duration
	MaxReasonChars int
}

// Validate refuses a missing value.
func (c Config) Validate() error {
	if c.ReAuthMaxAge <= 0 || c.MaxReasonChars <= 0 {
		return ErrConfig
	}
	return nil
}

// Approval is what the approver signed: the four things it is bound to.
type Approval struct {
	HeldEventID   string
	IntentHash    string
	PolicyVersion string
	Operator      string
}

// Request is the override as the verified session and the approval give it (INV-12): the operator and the permissions are from the verified token, never from the body.
type Request struct {
	HeldEventID   string
	IntentHash    string
	PolicyVersion string
	Operator      string
	Maker         string
	Permissions   []string
	ReAuthAt      time.Time
	TypedReason   string
	Approval      Approval
}

// Authorised is what the Record carries: the masked reason and the hash of the typed words.
type Authorised struct {
	HeldEventID  string
	Operator     string
	ReasonMasked string
	ReasonHash   string
}

// maskedReason is the only form of the reason that is recorded beside the hash: its length, never its words (REC-18).
func maskedReason(n int) string { return "[" + itoa(n) + " characters, masked]" }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Authorise checks every rule and returns what the Record carries. It refuses on the first rule broken, and decides nothing else: the fresh Trust decision and the new grant follow.
func Authorise(c Config, r Request, now time.Time) (Authorised, error) {
	if err := c.Validate(); err != nil {
		return Authorised{}, err
	}
	held := false
	for _, p := range r.Permissions {
		if p == Permission {
			held = true
		}
	}
	if !held {
		return Authorised{}, ErrNotPermitted
	}
	if r.HeldEventID == "" || r.IntentHash == "" || r.PolicyVersion == "" || r.Operator == "" ||
		r.Approval.HeldEventID != r.HeldEventID || r.Approval.IntentHash != r.IntentHash || r.Approval.PolicyVersion != r.PolicyVersion || r.Approval.Operator != r.Operator {
		return Authorised{}, ErrApprovalNotBound
	}
	if r.Maker == "" || r.Maker == r.Operator {
		return Authorised{}, ErrMakerIsChecker
	}
	if r.ReAuthAt.IsZero() || r.ReAuthAt.After(now) || now.Sub(r.ReAuthAt) > c.ReAuthMaxAge {
		return Authorised{}, ErrReAuthStale
	}
	n := utf8.RuneCountInString(r.TypedReason)
	if n == 0 || n > c.MaxReasonChars {
		return Authorised{}, ErrReason
	}
	sum := sha256.Sum256([]byte(r.TypedReason))
	return Authorised{HeldEventID: r.HeldEventID, Operator: r.Operator, ReasonMasked: maskedReason(n), ReasonHash: "sha256:" + hex.EncodeToString(sum[:])}, nil
}

// PriorWrite is the last write on the hold's matter: its verdict and the grant it used.
type PriorWrite struct {
	Verdict string // "UNKNOWN" is the one that restricts (INV-07)
	GrantID string
}

// Attempt is what the override asks to do next.
type Attempt struct {
	Write              bool
	GrantID            string // the grant the write would use
	VerifiedNotApplied bool   // read-only verification showed the earlier write did not apply
	VerifiedApplied    bool
}

// Step is what the override may do.
type Step int

// The steps.
const (
	// FreshDecision: no restriction from a prior write; the override is a fresh Trust decision like any other.
	FreshDecision Step = iota
	// ReadOnlyVerification: holdOnly stays true and the last grant is passed; nothing is written.
	ReadOnlyVerification
	// SecondWrite: a verified "not applied" result and a new grant exist.
	SecondWrite
)

// Next applies R33. After an UNKNOWN write verdict an override may only verify read-only; a second write needs a verified not-applied result and a grant that is not the last one (INV-07, AGENT-08).
func Next(prior PriorWrite, a Attempt) Step {
	if prior.Verdict != "UNKNOWN" {
		return FreshDecision
	}
	if a.Write && a.VerifiedNotApplied && !a.VerifiedApplied && a.GrantID != "" && a.GrantID != prior.GrantID {
		return SecondWrite
	}
	return ReadOnlyVerification
}
