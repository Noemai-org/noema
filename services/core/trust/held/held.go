// Package held is what Trust knows of a held action and of the one decision an operator may take on it (UI-08; O9 of docs#485, Interim; A2381; REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12,
// INV-17; AGENT-08, AGENT-13, AGENT-16). It is pure: it reads no clock, no store and no network, and calls no model (INV-01).
//
// A hold records what the action is, why it is held, on what evidence, the state of the action when it was held (not committed, not sent, or sent with the result unknown), the release condition,
// who asked for it, and an expiry (O4). Admit says whether an operator's decision on it may be taken now:
//   - a hold whose result is unknown takes only a re-check (read-only) and a recorded outcome (the operator's attestation, never a verdict, INV-04) and never an override or a refusal: nothing is sent
//     while the result is unknown (INV-07); every other hold takes only an override or a refusal;
//   - a decision on any version but the stored one is void, and so is one taken after the expiry (O4, O9);
//   - a hold takes one override, refusal or recorded outcome in all (a re-check may be asked again until then);
//   - an override of a hold that does not offer it (a prohibition, contradictory authoritative evidence, unless the pack allows it) is refused; a refusal is always open;
//   - the person who asked for the action never decides on it (maker-checker, INV-12), and only an operator does: not an agent, not an approver, not a service.
//
// An override is never a bypass. This package gives no allowance, no grant and no decision: an override only records that an authorised operator, bound to this hold's exact version, accepts the
// hold's release condition, after which Trust makes a fresh decision and issues a fresh grant on the normal path (INV-03, INV-17, AGENT-08; Release).
//
// May import: the standard library.
//
// Must never: decide, issue or spend a grant, read a clock (the caller passes now), hold a limit (the bound of the reason is an argument and has no default, AGENT-16), name an industry term.
package held

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// State is the state of an action when it was held (O1, O9). The two execution states after the result is known are not hold states.
type State string

// The states a hold is made in.
const (
	NotCommitted      State = "NOT_COMMITTED"
	NotSent           State = "NOT_SENT"
	SentResultUnknown State = "SENT_RESULT_UNKNOWN"
)

// Kind is what an operator decides.
type Kind string

// The four decisions.
const (
	Override      Kind = "OVERRIDE"
	Refuse        Kind = "REFUSE"
	Recheck       Kind = "RECHECK"
	RecordOutcome Kind = "RECORD_OUTCOME"
)

// Observed is what an operator says they saw when they record an outcome: their attestation, never a verdict.
type Observed string

// The two attestations.
const (
	Happened     Observed = "HAPPENED"
	DidNotHappen Observed = "DID_NOT_HAPPEN"
)

// AdviceDoNotResend is the advice of a hold whose result is unknown (O1).
const AdviceDoNotResend = "DO_NOT_RESEND"

// Errors. A caller compares with errors.Is.
var (
	ErrConfig             = errors.New("held: the bound of the operator's words is not set")
	ErrStale              = errors.New("held: the decision is on a version of the hold that is not the stored one")
	ErrExpired            = errors.New("held: the hold has expired")
	ErrDecided            = errors.New("held: the hold is already decided")
	ErrNotAllowed         = errors.New("held: this decision does not belong to this state of the action")
	ErrOverrideNotOffered = errors.New("held: an override is not offered on this hold")
	ErrMakerChecker       = errors.New("held: the person who asked for the action does not decide on it, and only an operator decides")
	ErrReason             = errors.New("held: the operator's words or attestation are not valid")
	ErrHold               = errors.New("held: the hold is not valid")
	ErrNotReleasable      = errors.New("held: the hold is not released by this decision")
	ErrStillRefused       = errors.New("held: the fresh evaluation still refuses: an override never bypasses a prohibition or contradictory evidence")
	ErrIntentChanged      = errors.New("held: the intent is not the one that was held")
)

// Stored is what Admit reads of a stored hold: nothing the operator supplies.
type Stored struct {
	Ref              string
	Version          string
	State            State
	RequestedBy      string // the principal who asked for the action
	IntentHash       string // the hash of the intent a fresh decision is bound to (O4); read by Release
	NotAfter         time.Time
	OverrideDisabled bool
	Terminal         Kind // an override, refusal or recorded outcome already taken; empty when none
}

// Request is the operator's decision. Operator is `operator:` and a name, from the verified token (INV-12).
type Request struct {
	Kind     Kind
	Version  string
	Operator string
	Reason   string
	Observed Observed
}

var operatorRe = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)

// Admit says whether the decision may be taken at now. The checks run in an order that leaks nothing: the version first (a stale decision learns nothing more), then once, expiry, the kind against the
// state, the offer, the person and the words.
func Admit(s Stored, r Request, now time.Time) error {
	switch {
	case r.Version != s.Version:
		return ErrStale
	case s.Terminal != "":
		return ErrDecided
	case now.After(s.NotAfter):
		return ErrExpired
	case !knownKind(r.Kind) || (s.State == SentResultUnknown) != (r.Kind == Recheck || r.Kind == RecordOutcome):
		return ErrNotAllowed
	case r.Kind == Override && s.OverrideDisabled:
		return ErrOverrideNotOffered
	case !operatorRe.MatchString(r.Operator) || r.Operator == "operator:"+s.RequestedBy:
		return ErrMakerChecker
	}
	words := strings.TrimSpace(r.Reason) != ""
	switch {
	case r.Kind == Recheck && (r.Reason != "" || r.Observed != ""):
		return ErrReason
	case r.Kind != Recheck && !words:
		return ErrReason
	case r.Kind == RecordOutcome && r.Observed != Happened && r.Observed != DidNotHappen:
		return ErrReason
	case r.Kind != RecordOutcome && r.Observed != "":
		return ErrReason
	}
	return nil
}

func knownKind(k Kind) bool {
	return k == Override || k == Refuse || k == Recheck || k == RecordOutcome
}

// The separators of the shared digit-run rule (ui/console/src/digitrun.ts, the Record guard's `separators`, contracts/fixtures/digit_run_vectors.json): five digits of any script joined by any separators
// are a run, so a grouped card number is a run (AGENT-13). Restated here because Trust may not link the Record; a test holds it to the shared vectors.
const digitRunSeparators = `\t\n\f\r \x0b\x1c-\x1f\x{85}\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\x{2212}\x{b7}\x{30fb}\x{ff0e}\x{ff0f}\x{ff1a}\x{ff3f}`

var digitRun = regexp.MustCompile(`\p{Nd}(?:[` + digitRunSeparators + `]*\p{Nd}){4}`)

// HasDigitRun is the shared digit-run rule.
func HasDigitRun(s string) bool { return digitRun.MatchString(s) }

// CheckReason holds the operator's words to the enterprise's bound (a count of characters; no default: an unset bound is ErrConfig, AGENT-16) and to valid text with no control character. A run of digits
// is not refused here (O9, 31 Dec 2026): the store masks the words with the standard redactor before they reach the Record or the row, and refuses a masker that leaves one.
func CheckReason(s string, max int) error {
	switch {
	case max <= 0:
		return ErrConfig
	case strings.TrimSpace(s) == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || strings.ContainsFunc(s, unicode.IsControl):
		return ErrReason
	}
	return nil
}

// Fact is one masked fact an operator is shown.
type Fact struct{ Label, Value string }

// Hold is a hold as Trust makes it. Every time is given by the caller (INV-21); NotAfter is the enterprise's expiry and has no default (AGENT-16).
type Hold struct {
	Ref, InvestigationID, CorrelationID, DecisionID, IntentHash, RequestedBy string
	State                                                                    State
	ReasonCode, Reason, Advice, ReleaseCondition, ActionText, TargetMasked   string
	Evidence                                                                 []Fact
	PolicyVersion                                                            string
	OverrideDisabledReason                                                   string // empty: an override is offered; else the plain words of why it is not
	CreatedAt, NotAfter                                                      time.Time
}

var (
	refRe     = regexp.MustCompile(`\Ahld_[0-9A-Za-z]{2,32}\z`)
	invRe     = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	corrRe    = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)
	decRe     = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	hashRe    = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	principal = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	codeRe    = regexp.MustCompile(`\A[a-z][a-z0-9_.]*\z`)
	policyRe  = regexp.MustCompile(`\A[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?\z`)
)

// Validate refuses a hold the store would refuse, before any statement: an expiry or a time made that is not given, an expiry that is not after the time made, no reason, no evidence, no release condition,
// an unknown result without the advice not to resend, and a reference of the wrong shape.
func (h Hold) Validate() error {
	bad := func(why string) error { return fmt.Errorf("%w: %s", ErrHold, why) }
	switch {
	case !refRe.MatchString(h.Ref) || !invRe.MatchString(h.InvestigationID) || !corrRe.MatchString(h.CorrelationID) || !decRe.MatchString(h.DecisionID):
		return bad("a reference is not of its shape")
	case !hashRe.MatchString(h.IntentHash) || !principal.MatchString(h.RequestedBy) || !codeRe.MatchString(h.ReasonCode) || !policyRe.MatchString(h.PolicyVersion):
		return bad("the intent hash, the requester, the reason code or the policy version is not of its shape")
	case h.State != NotCommitted && h.State != NotSent && h.State != SentResultUnknown:
		return bad("the state is not one a hold is made in")
	case h.State == SentResultUnknown && h.Advice != AdviceDoNotResend:
		return bad("an unknown result says DO_NOT_RESEND")
	case h.Reason == "" || h.ReleaseCondition == "" || h.ActionText == "" || len(h.Evidence) == 0:
		return bad("a hold names its reason, its release condition, its action and its evidence")
	case h.CreatedAt.IsZero() || h.NotAfter.IsZero():
		return bad("the time it was made and its expiry are given, and have no default")
	case !h.NotAfter.After(h.CreatedAt):
		return bad("the expiry is after the time it was made")
	}
	return nil
}

// refLetters are the characters of a hold reference's body: letters only, so that no run of digits is in the Record (AGENT-13).
const refLetters = "abcdefghijklmnopqrstuvwxyz"

// NewRef reads one random byte for each character of the body from r and returns a hold reference: `hld_` and one lower-case letter for each letter of the alphabet (26), and no digit. A short read gives no
// reference. The body is far past what the contract's 2 to 32 characters need to be unguessable and unique.
func NewRef(r io.Reader) (string, error) {
	b := make([]byte, len(refLetters))
	if _, err := io.ReadFull(r, b); err != nil {
		return "", errors.New("held: no randomness")
	}
	out := make([]byte, len(b))
	for i, x := range b {
		out[i] = refLetters[int(x)%len(refLetters)]
	}
	return "hld_" + string(out), nil
}
