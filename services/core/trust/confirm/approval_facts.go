package confirm

import (
	"regexp"
	"time"
)

// ApprovalFacts is what the Record keeps of an approval CheckEvidence admitted (TRU-15; record-event.v4 minor 4.14): how the approver authenticated, when, the declared id of the approval channel,
// and the binding hash the token carried. It is built only from a VerifiedApproval, never from a request body.
type ApprovalFacts struct {
	Method          []string
	AuthenticatedAt time.Time
	Channel         string
	BindingHash     string
}

var (
	methodRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	channelRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	hashRe    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Valid reports whether the facts have the contract's form: at least one method, each once, a time, a channel and a binding hash. Facts that do not are recorded by nobody (fail closed).
func (f ApprovalFacts) Valid() bool {
	seen := make(map[string]bool, len(f.Method))
	for _, m := range f.Method {
		if !methodRe.MatchString(m) || seen[m] {
			return false
		}
		seen[m] = true
	}
	return len(seen) > 0 && !f.AuthenticatedAt.IsZero() && channelRe.MatchString(f.Channel) && hashRe.MatchString(f.BindingHash)
}
