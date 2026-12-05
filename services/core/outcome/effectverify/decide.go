package effectverify

import (
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// Kind is what find_effect returned.
type Kind string

// The three answers of find_effect (PERD 39.5, the Action Connector contract).
const (
	Found               Kind = "FOUND"
	AbsentAuthoritative Kind = "ABSENT_AUTHORITATIVE"
	NotYetKnown         Kind = "NOT_YET_KNOWN"
)

// Finding is one find_effect answer read under the read credential. Matches is the result of the outcome's predicate over the found effect; nil means it could not be evaluated.
type Finding struct {
	Kind    Kind
	AsOf    time.Time
	Matches *bool
}

// Input is everything the decision reads. There is deliberately no receipt, acknowledgement or write response here (REQ-VER-006): the write's answer is never evidence.
type Input struct {
	Finding       Finding
	ReadErr       error
	Now           time.Time
	SettleUntil   time.Time
	WatchDeadline time.Time
	// MaxAge is the pack's freshness limit for a read, from pack data and never a code default (AGENT-16). Zero declares no limit.
	MaxAge time.Duration
}

// Decision is the verdict, its reason, and whether absence was proven. Only a proven absence can lead, with a new Trust decision, to a retry or to the release of a slot (INV-37); the
// verdict alone never releases anything.
type Decision struct {
	Verdict       verifier.Verdict
	Reason        verifier.Reason
	AbsenceProven bool
}

// readIsUsable says whether a read that answers FOUND or ABSENT_AUTHORITATIVE can be believed as of now. The read's own instant (Finding.AsOf) must be present and not later than Now (MALFORMED_READ),
// must not precede the end of the settle window, because a read taken before the write could have settled proves neither the effect nor its absence, and, when the pack declares a freshness limit
// (MaxAge, pack data), must not be older than it (INCOMPLETE_READ). A read that fails any of these is UNKNOWN: it cannot give ACHIEVED and it cannot prove an absence (INV-04, INV-37, INV-38).
func (in Input) readIsUsable() (verifier.Reason, bool) {
	at := in.Finding.AsOf
	switch {
	case at.IsZero(), at.After(in.Now):
		return verifier.ReasonMalformedRead, false
	case at.Before(in.SettleUntil):
		return verifier.ReasonIncompleteRead, false
	case in.MaxAge > 0 && in.Now.Sub(at) > in.MaxAge:
		return verifier.ReasonIncompleteRead, false
	}
	return "", true
}

// Decide gives the verdict for one find_effect read. Nothing is decided inside the settle window (the error says when it ends). A failed read, an answer that is none of the three and a
// predicate that could not be evaluated are UNKNOWN. A FOUND or ABSENT_AUTHORITATIVE answer is believed only when its own instant is usable (readIsUsable). NOT_YET_KNOWN is never absence: it waits, as PENDING_EXTERNAL, until the watch deadline, and is UNKNOWN from then on, or at once when the
// watch has no usable deadline (INV-28).
func Decide(in Input) (Decision, error) {
	if in.Now.Before(in.SettleUntil) {
		return Decision{}, &verifier.ErrSettleWindowOpen{ReadyAt: in.SettleUntil}
	}
	if in.ReadErr != nil {
		return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonReadsExhausted}, nil
	}
	if in.Finding.Kind == Found || in.Finding.Kind == AbsentAuthoritative {
		if reason, ok := in.readIsUsable(); !ok {
			return Decision{Verdict: verifier.Unknown, Reason: reason}, nil
		}
	}
	switch in.Finding.Kind {
	case Found:
		switch {
		case in.Finding.Matches == nil:
			return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonPredicateUnknown}, nil
		case *in.Finding.Matches:
			return Decision{Verdict: verifier.Achieved, Reason: verifier.ReasonPredicateTrue}, nil
		default:
			return Decision{Verdict: verifier.NotAchieved, Reason: verifier.ReasonPredicateFalse}, nil
		}
	case AbsentAuthoritative:
		return Decision{Verdict: verifier.NotAchieved, Reason: verifier.ReasonVerifiedAbsent, AbsenceProven: true}, nil
	case NotYetKnown:
		switch {
		case in.WatchDeadline.IsZero():
			return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonWatchUnusable}, nil
		case in.Now.Before(in.WatchDeadline):
			return Decision{Verdict: verifier.PendingExternal, Reason: verifier.ReasonPendingCondition}, nil
		default:
			return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonIncompleteRead}, nil
		}
	}
	return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonMalformedRead}, nil
}
