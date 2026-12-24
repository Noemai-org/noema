package signer

import "errors"

// Failure is why a Signer gave no signature (SEC-24, A2018; design note §4.2). The set is closed and every value is an enum label for the signing metric and the alert: the text of a provider's error never
// becomes a label, a log field or a message to a person.
type Failure string

// The failures. Every one of them is "not signed": the caller issues nothing, dispatches nothing and signs nothing under another key.
const (
	FailureTimeout      Failure = "timeout"       // no answer by the call's deadline
	FailureUnavailable  Failure = "unavailable"   // down, refused, a transport error, a server error
	FailureThrottled    Failure = "throttled"     // the service refused for rate
	FailureDenied       Failure = "denied"        // the service's policy refused the caller: a standing alert
	FailureKeyDisabled  Failure = "key_disabled"  // the key is disabled, scheduled for deletion, deleted or in a state that cannot sign: a standing alert
	FailureBadSignature Failure = "bad_signature" // the answer is malformed, of the wrong size, or does not verify under the pinned public key: a standing alert
	FailureOversize     Failure = "oversize"      // the message is over the limit the signer is configured with; it is refused, never split and never hashed
	FailureCancelled    Failure = "cancelled"     // the caller's context was done before or during the call
)

// ErrUnavailable is wrapped by every failure of a Signer: errors.Is(err, ErrUnavailable) is true for each of them, so a caller that only needs to know "no signature" asks that and nothing else.
var ErrUnavailable = errors.New("signer: no signature")

// Error is the error of a Signer that gave no signature. It wraps ErrUnavailable and says which Failure it was; it carries no provider text.
type Error struct {
	Kind Failure
	// Cause is the underlying error, for errors.Is and errors.As. It is never rendered in Error().
	Cause error
}

func (e *Error) Error() string { return "signer: no signature (" + string(e.Kind) + ")" }

// Unwrap returns ErrUnavailable and the cause.
func (e *Error) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrUnavailable}
	}
	return []error{ErrUnavailable, e.Cause}
}

// KindOf is the Failure of err, or "" when err is not a Signer's.
func KindOf(err error) Failure {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

// Observer is told what a managed Signer did, for the metric noema_signing_call_total and the alerts (design note §4.5). It receives enum labels only. Signed is called for each good signature and Failed for
// each failure, with the Noema key ID. A nil Observer is allowed.
type Observer interface {
	Signed(keyID string)
	Failed(keyID string, kind Failure)
}
