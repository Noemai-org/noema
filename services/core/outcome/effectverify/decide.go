package effectverify

import (
	"errors"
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
	Finding     Finding
	ReadErr     error
	Now         time.Time
	SettleUntil time.Time
	// InFlightUntil is the dispatch time plus the connector's in-flight horizon (`absence_conditions.in_flight_horizon_seconds` of its qualification record, or its describe answer), computed by the caller as
	// SettleUntil is (A945, A1013; INV-37). An absence is proven only by a read strictly after it. Zero means the caller supplied none, and an absence is then no verdict (ErrNoInFlightHorizon).
	InFlightUntil time.Time
	WatchDeadline time.Time
	// MaxAge is the pack's freshness limit for a read, from pack data and never a code default (AGENT-16). Zero declares no limit.
	MaxAge time.Duration
}

// ErrNoSettleTime is returned when the input carries no settle time. Without it there is no way to know that the write could have settled, so nothing is decided, whatever the finding says (fail closed;
// INV-04). The caller takes the settle time from the pack's settle window and the write's dispatch time and never defaults it.
var ErrNoSettleTime = errors.New("effectverify: the input has no settle time, so there is no verdict")

// ErrNoInFlightHorizon is returned when an ABSENT_AUTHORITATIVE answer comes with no in-flight horizon. Without it there is no way to know that the original write was no longer in flight when the absence was read,
// so no absence is proven and nothing is decided (fail closed; A945, A1013; INV-37). The caller takes the horizon from the connector's qualification record and never defaults it.
var ErrNoInFlightHorizon = errors.New("effectverify: an absence came with no in-flight horizon, so there is no verdict")

// Decision is the verdict, its reason, and whether absence was proven. Only a proven absence can lead, with a new Trust decision, to a retry or to the release of a slot (INV-37); the
// verdict alone never releases anything.
type Decision struct {
	Verdict       verifier.Verdict
	Reason        verifier.Reason
	AbsenceProven bool
	// Answer is the find_effect answer Outcome believes, the one a finding on the Record states. It is ABSENT_AUTHORITATIVE only when AbsenceProven; FOUND when a usable read after the settle window found the
	// effect, whatever the predicate said of it; NOT_YET_KNOWN when the read was not yet knowledge (NOT_YET_KNOWN itself, a FOUND or ABSENT_AUTHORITATIVE read from before the settle window, or an
	// absence not read strictly after the in-flight horizon). It is empty when the read gave nothing that can be stated: a failed read, an undated, future or stale read, an answer that is none of the three.
	Answer Kind
}

// readIsUsable says whether a read that answers FOUND or ABSENT_AUTHORITATIVE can be believed as of now. The read's own instant (Finding.AsOf) must be present and not later than Now (MALFORMED_READ) and,
// when the pack declares a freshness limit (MaxAge, pack data), must not be older than it (INCOMPLETE_READ). A read that fails either is UNKNOWN: it cannot give ACHIEVED and it cannot prove an absence
// (INV-04, INV-37, INV-38). A read from before the end of the settle window is not unusable but not yet knowledge either (see Decide).
func (in Input) readIsUsable() (verifier.Reason, bool) {
	at := in.Finding.AsOf
	switch {
	case at.IsZero(), at.After(in.Now):
		return verifier.ReasonMalformedRead, false
	case in.MaxAge > 0 && in.Now.Sub(at) > in.MaxAge:
		return verifier.ReasonIncompleteRead, false
	}
	return "", true
}

// readFailure keeps the cause of a failed read: a classified failure maps to its own reason (MALFORMED_READ, READ_REFUSED) and everything else, an unavailable read after its retry budget or an
// unclassified error, is READS_EXHAUSTED. The verdict is UNKNOWN in every case and no absence is proven.
func readFailure(err error) verifier.Reason {
	var re *verifier.ReadError
	if errors.As(err, &re) {
		switch re.Kind {
		case verifier.ReadMalformed:
			return verifier.ReasonMalformedRead
		case verifier.ReadRefused:
			return verifier.ReasonReadRefused
		}
	}
	return verifier.ReasonReadsExhausted
}

// notYetKnown is the verdict while the answer is not yet knowledge: PENDING_EXTERNAL until the watch deadline, UNKNOWN from then on, or at once when the watch has no usable deadline (INV-28).
func (in Input) notYetKnown() Decision {
	switch {
	case in.WatchDeadline.IsZero():
		return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonWatchUnusable, Answer: NotYetKnown}
	case in.Now.Before(in.WatchDeadline):
		return Decision{Verdict: verifier.PendingExternal, Reason: verifier.ReasonPendingCondition, Answer: NotYetKnown}
	}
	return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonIncompleteRead, Answer: NotYetKnown}
}

// Decide gives the verdict for one find_effect read. With no settle time there is no verdict (ErrNoSettleTime), and nothing is decided inside the settle window (the error says when it ends). A failed read
// is UNKNOWN with the cause it was classified with, an answer that is none of the three and a predicate that could not be evaluated are UNKNOWN. A FOUND or ABSENT_AUTHORITATIVE answer is believed only when its
// own instant is usable (readIsUsable) and not from before the end of the settle window: a read from before it could not have seen the settled write, so it is treated as NOT_YET_KNOWN. NOT_YET_KNOWN is never
// absence: it waits, as PENDING_EXTERNAL, until the watch deadline, and is UNKNOWN from then on, or at once when the watch has no usable deadline (INV-28). An ABSENT_AUTHORITATIVE answer is believed as an
// absence only when it was read strictly after the in-flight horizon (InFlightUntil); at or before it, it is NOT_YET_KNOWN too, and with no horizon at all there is no verdict (ErrNoInFlightHorizon).
func Decide(in Input) (Decision, error) {
	if in.SettleUntil.IsZero() {
		return Decision{}, ErrNoSettleTime
	}
	if in.Now.Before(in.SettleUntil) {
		return Decision{}, &verifier.ErrSettleWindowOpen{ReadyAt: in.SettleUntil}
	}
	if in.ReadErr != nil {
		return Decision{Verdict: verifier.Unknown, Reason: readFailure(in.ReadErr)}, nil
	}
	if in.Finding.Kind == AbsentAuthoritative && in.InFlightUntil.IsZero() {
		return Decision{}, ErrNoInFlightHorizon
	}
	if in.Finding.Kind == Found || in.Finding.Kind == AbsentAuthoritative {
		if reason, ok := in.readIsUsable(); !ok {
			return Decision{Verdict: verifier.Unknown, Reason: reason}, nil
		}
		if in.Finding.AsOf.Before(in.SettleUntil) {
			return in.notYetKnown(), nil
		}
		// An absence is proven only by a read strictly after the in-flight horizon: at it or before it the original write may still be in flight (A945, A1013; INV-37). Equal counts as a trip.
		if in.Finding.Kind == AbsentAuthoritative && !in.Finding.AsOf.After(in.InFlightUntil) {
			return in.notYetKnown(), nil
		}
	}
	switch in.Finding.Kind {
	case Found:
		switch {
		case in.Finding.Matches == nil:
			return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonPredicateUnknown, Answer: Found}, nil
		case *in.Finding.Matches:
			return Decision{Verdict: verifier.Achieved, Reason: verifier.ReasonPredicateTrue, Answer: Found}, nil
		default:
			return Decision{Verdict: verifier.NotAchieved, Reason: verifier.ReasonPredicateFalse, Answer: Found}, nil
		}
	case AbsentAuthoritative:
		return Decision{Verdict: verifier.NotAchieved, Reason: verifier.ReasonVerifiedAbsent, AbsenceProven: true, Answer: AbsentAuthoritative}, nil
	case NotYetKnown:
		return in.notYetKnown(), nil
	}
	return Decision{Verdict: verifier.Unknown, Reason: verifier.ReasonMalformedRead}, nil
}
