package effectverify

import (
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// Kind is what find_effect returned.
type Kind string

// The three answers of find_effect (PERD 39.5).
const (
	Found               Kind = "FOUND"
	AbsentAuthoritative Kind = "ABSENT_AUTHORITATIVE"
	NotYetKnown         Kind = "NOT_YET_KNOWN"
)

// Finding is one find_effect answer read under the read credential.
type Finding struct {
	Kind    Kind
	AsOf    time.Time
	Matches *bool
}

// Input is everything the decision reads. There is deliberately no receipt, acknowledgement or write response here (REQ-VER-006).
type Input struct {
	Finding       Finding
	ReadErr       error
	Now           time.Time
	SettleUntil   time.Time
	WatchDeadline time.Time
}

// Decision is the verdict and whether absence was proven. Stub.
type Decision struct {
	Verdict       verifier.Verdict
	Reason        verifier.Reason
	AbsenceProven bool
}

// Decide is stubbed in the red head.
func Decide(in Input) (Decision, error) { return Decision{}, nil }
