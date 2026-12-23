package adapters

import (
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// PortError is the bridge of EVD-07 slice 1 (A1766, A1800; design note in status/EVD-07.md): it answers the generic port's ReadError that this adapter error stands for, so evidence classifies
// on the port's closed failure set and imports nothing from this package. The mapping is the one evidence/layer.ClassifyError made on main before this slice, moved here unchanged: an
// unavailable read whose code starts TIMEOUT is a timeout; one whose code starts 429, or that carries a Retry-After, is rate-limited; any other is unavailable. Every other failure keeps
// its name, and a failure this package does not define is MALFORMED. RawCode, RetryAfter and RawHash pass through. A nil error answers nil: it carries no failure to read.
func (e *ReadError) PortError() *sourceread.ReadError {
	return nil // RED STUB (EVD-07 slice 1): replaced by the green commit
}

var _ sourceread.Carrier = (*ReadError)(nil)
