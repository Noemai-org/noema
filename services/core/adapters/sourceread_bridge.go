package adapters

import (
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// PortError is the bridge of EVD-07 slice 1 (A1766, A1800; design note in status/EVD-07.md): it answers the generic port's ReadError that this adapter error stands for, so evidence classifies
// on the port's closed failure set and imports nothing from this package. The mapping is the one evidence/layer.ClassifyError made on main before this slice, moved here unchanged: an
// unavailable read whose code starts TIMEOUT is a timeout; one whose code starts 429, or that carries a Retry-After, is rate-limited; any other is unavailable. Every other failure keeps
// its name, and a failure this package does not define is MALFORMED. RawCode, RetryAfter and RawHash pass through. A nil error answers nil: it carries no failure to read.
func (e *ReadError) PortError() *sourceread.ReadError {
	if e == nil {
		return nil
	}
	out := &sourceread.ReadError{RawCode: e.RawCode, RetryAfter: e.RetryAfter, RawHash: e.RawHash}
	switch e.Failure {
	case ReadUnavailable:
		switch {
		case strings.HasPrefix(e.RawCode, "TIMEOUT"):
			out.Failure = sourceread.FailureTimeout
		case strings.HasPrefix(e.RawCode, "429"), e.RetryAfter > 0:
			out.Failure = sourceread.FailureRateLimited
		default:
			out.Failure = sourceread.FailureUnavailable
		}
	case ReadNotFound:
		out.Failure = sourceread.FailureNotFound
	case ReadInvalid:
		out.Failure = sourceread.FailureInvalid
	case ReadUnauthorized:
		out.Failure = sourceread.FailureUnauthorized
	default: // MALFORMED and any failure nobody defined
		out.Failure = sourceread.FailureMalformed
	}
	return out
}

var _ sourceread.Carrier = (*ReadError)(nil)
