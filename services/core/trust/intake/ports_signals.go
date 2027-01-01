package intake

import "context"

// SignalState is what a deterministic detector says of a request (A2411; INV-01). The zero value is SignalNone; a value outside the three is an error, never "none".
type SignalState int

const (
	// SignalNone: no detector raised a signal on the principal, session, agent, channel, authority or evidence the decision relies on.
	SignalNone SignalState = iota
	// SignalProven: a signal that touches the request is proven. The request is refused, with a record (A2411).
	SignalProven
	// SignalUnresolved: it is unclear whether a signal touches the request. The request is held (A2411).
	SignalUnresolved
)

// SignalQuery is what a detector is asked: the session's own tenant and principal (INV-12) and the intent under evaluation. It carries no model output and no text from the request.
type SignalQuery struct {
	TenantID, PrincipalID, IntentID string
	IntentVersion                   int
}

// SecuritySignals is the typed input of deterministic detectors to Trust (A2411, OD-P-424). It answers one question. An answer that cannot be given is an error, and the evaluation fails closed: a
// detector that is down is never "no signal". No detector is named yet (OD-P-424), so nothing in the composition raises one, and a Service with no port asks nothing.
type SecuritySignals interface {
	Signal(ctx context.Context, q SignalQuery) (SignalState, error)
}
