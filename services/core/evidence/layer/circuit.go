package layer

import "errors"

// ErrCircuitOpen marks a read that was never made because the circuit of its read capability, for the session's tenant, refused it (CAP-01, A1548; REQ-CAP-003; EC-E08): the circuit is open,
// its one probe is in flight, or there is no circuit for that tenant and capability (fail closed). The evidence side defines it so that it never imports execution; the composition's
// circuits wrap it. ClassifyError reads it as CIRCUIT_OPEN, which is UNAVAILABLE.
var ErrCircuitOpen = errors.New("layer: the circuit of the read capability refused the read")

// Health is what one read says about the source, for its circuit: Healthy and Unhealthy count in the circuit's window; HealthNotCounted gives the call back, because the read says nothing
// about the source (it was never made, or our own request was invalid).
type Health int

const (
	HealthNotCounted Health = iota
	Healthy
	Unhealthy
)
