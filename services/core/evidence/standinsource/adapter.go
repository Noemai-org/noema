package standinsource

// The Evidence adapter of the composed core (A1000, A935; REQ-EVD-001, REQ-STM-001; INV-12, INV-14, AGENT-16): readseal.Adapter over the stand-in's read ports, the pack's source descriptors
// chosen by the role settings, and the parts other tasks build (the intent reader, the Reconciler, the Sealer, the Trust login, the evidence Recorder). Nothing here has a default.

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Parts are what Adapter is built from besides the Source itself. Every field is required.
type Parts struct {
	Roles       Roles
	Pack        []byte // the verified pack's bytes
	Intents     readseal.Intents
	Reconciler  readseal.Reconciler
	Sealer      readseal.Sealer
	Tx          readseal.TxSource
	Rec         portread.Recorder
	Clock       clock.Clock
	ReadTimeout time.Duration // the deadline of each port call
	SealTimeout time.Duration // the deadline of the seal transaction
}

// Adapter builds the tenant's Evidence adapter. A missing part, a timeout that is not positive or a source the pack does not give is an error, and nothing is built.
func (s *Source) Adapter(p Parts) (*readseal.Adapter, error) {
	return nil, errors.New("standinsource: the adapter is not built")
}
