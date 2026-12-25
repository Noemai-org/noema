package conformance

import (
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// IsWireKind reports whether a fault kind is one the wire proxy produces. The target-side kinds (Target*) are the target's own.
func IsWireKind(kind string) bool {
	switch wire.Effect(kind) {
	case wire.TimeoutAfterCommit, wire.TimeoutBeforeCommit, wire.DropResponse, wire.RefuseBeforeCommit, wire.HTTP429, wire.ServiceUnavailable, wire.HTTP5xx, wire.OKWithErrorBody,
		wire.AuthRejected, wire.SchemaDrift, wire.ContractVersion, wire.StaleRead:
		return true
	}
	return false
}

// ArmWire arms a fault on a proxy for a harness. The effects that happen to a write (a held answer, a drop, a 429, a 503, a 5xx, an error body, a changed contract) match writes only, and a
// stale read matches reads only; AUTH_REJECTED and SCHEMA_DRIFT match every request unless the fault's "scope" parameter says "write" or "read". A harness calls this from its Arm for a wire
// kind and answers ErrUnsupported for any other it cannot produce, ErrNotApplicable for one that does not apply to its target.
func ArmWire(p *wire.Proxy, f Fault) error {
	method := ""
	switch wire.Effect(f.Kind) {
	case wire.TimeoutAfterCommit, wire.TimeoutBeforeCommit, wire.DropResponse, wire.RefuseBeforeCommit, wire.HTTP429, wire.ServiceUnavailable, wire.HTTP5xx, wire.OKWithErrorBody, wire.ContractVersion:
		method = "WRITE"
	case wire.StaleRead:
		method = "GET"
	}
	switch f.Params["scope"] {
	case "write":
		method = "WRITE"
	case "read":
		method = "GET"
	}
	params := map[string]string{}
	for k, v := range f.Params {
		if k != "scope" {
			params[k] = v
		}
	}
	return p.Arm(wire.Rule{Effect: wire.Effect(f.Kind), Method: method, Count: f.Count, Params: params})
}

// CountAttempts turns a proxy's log since a mark into the suite's Attempts.
func CountAttempts(entries []wire.Entry) Attempts {
	var a Attempts
	for _, e := range entries {
		if e.Write {
			a.Writes++
			if e.Forwarded {
				a.Forwarded++
			}
		} else {
			a.Reads++
		}
	}
	return a
}
