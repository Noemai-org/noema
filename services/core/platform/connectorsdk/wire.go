package connectorsdk

import (
	"context"
	"errors"
	"net"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrNotSent marks a transport error for a request that never left the connector (a credential file that cannot be read, an address outside the configured host). Wrap it with %w. It is the
// one transport error that may be answered as a refusal, because nothing reached the target.
var ErrNotSent = errors.New("sdk: the request was not sent")

// Wire is what the transport saw of one write: the status, an error, and two facts the connector's own parsing found. BodyUnusable is a 2xx whose body is an error, empty or unreadable
// (a 200 with an error body). Cached is an answer the target replayed for the key (a replay header), which proves nothing about this request.
type Wire struct {
	Status       int
	Err          error
	BodyUnusable bool
	Cached       bool
}

// WireClass is what the wire lets a connector say.
type WireClass int

// The four classes.
const (
	WireNotSent  WireClass = iota // nothing was sent: REFUSED, definite
	WireRejected                  // a fresh 4xx: refused before the target's store, REFUSED, definite
	WireUnknown                   // the outcome is unknown: TRANSPORT_UNKNOWN with a class
	WireAccepted                  // a 2xx: a transport fact; the effect must be read back
)

// WireVerdict is the result of ClassifyWire.
type WireVerdict struct {
	Class     WireClass
	Code      string                                                        // WireNotSent and WireRejected
	Transport contracts.ActionConnectorV1ApplyResponseOption5TransportClass // WireUnknown
	// NeedsReadBack is true for every WireAccepted: the effect is read from the target's own record before anything is called applied (AGENT-21, INV-04).
	NeedsReadBack bool
	// BodyTrusted is false when the 2xx body is not usable. The read-back still decides; the body is never read as an effect.
	BodyTrusted bool
	// Replayed is true when the target replayed an earlier answer for the key: an effect found by the read-back is then a DUPLICATE, not an APPLIED.
	Replayed bool
}

// ClassifyWire maps what a write saw to what the connector may say. No status and no error produces a success without a read-back (AGENT-21): a 2xx is WireAccepted with
// NeedsReadBack. A timeout, a reset, a 408, 409, 425, 429, 5xx, a redirect and any status outside 100 to 599 are unknown outcomes (INV-07); a fresh 4xx is a refusal, and a cached one is not
// (the refusal was of an earlier request with the key, which need not be this one).
func ClassifyWire(w Wire) WireVerdict {
	unknown := func(c contracts.ActionConnectorV1ApplyResponseOption5TransportClass) WireVerdict {
		return WireVerdict{Class: WireUnknown, Transport: c}
	}
	const (
		timeout = contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT
		reset   = contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET
		server  = contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR
		garbled = contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE
		silence = contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE
	)
	if w.Err != nil {
		var ne net.Error
		switch {
		case errors.Is(w.Err, ErrNotSent):
			return WireVerdict{Class: WireNotSent, Code: "NOT_SENT"}
		case errors.Is(w.Err, context.DeadlineExceeded) || (errors.As(w.Err, &ne) && ne.Timeout()):
			return unknown(timeout)
		}
		return unknown(reset)
	}
	s := w.Status
	switch {
	case s >= 200 && s < 300:
		return WireVerdict{Class: WireAccepted, NeedsReadBack: true, BodyTrusted: !w.BodyUnusable, Replayed: w.Cached}
	case s == 425:
		return unknown(silence)
	case s == 408 || s == 409 || s == 429 || (s >= 500 && s <= 599):
		return unknown(server)
	case s >= 400 && s < 500:
		if w.Cached {
			return unknown(garbled)
		}
		if s == 401 || s == 403 {
			return WireVerdict{Class: WireRejected, Code: "AUTH_REJECTED"}
		}
		return WireVerdict{Class: WireRejected, Code: "TARGET_REFUSED"}
	}
	return unknown(garbled)
}
