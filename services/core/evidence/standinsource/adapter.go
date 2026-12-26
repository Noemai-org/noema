package standinsource

// The Evidence adapter of the composed core (A1000, A935; REQ-EVD-001, REQ-STM-001; INV-12, INV-14, AGENT-16): readseal.Adapter over the stand-in's read ports, the pack's source descriptors
// chosen by the role settings, and the parts other tasks build (the intent reader, the Reconciler, the Sealer, the Trust login, the evidence Recorder). Nothing here has a default.

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// Parts are what Adapter is built from besides the Source itself. Every field is required.
type Parts struct {
	Roles      Roles
	Pack       []byte // the verified pack's bytes
	Intents    readseal.Intents
	Reconciler readseal.Reconciler
	Sealer     readseal.Sealer
	Tx         readseal.TxSource
	Rec        portread.Recorder
	Clock      clock.Clock
	// The case lists (A1250): the case adapter's read ports, built from the case read token only (A1094, A1252), and the size limit of one list. No default (AGENT-16).
	Cases        caseread.Lists
	MaxListBytes int
	ReadTimeout  time.Duration // the deadline of each port call
	SealTimeout  time.Duration // the deadline of the seal transaction
	// Versions is optional (A1425): the target's own version token for the primary payload. Nil leaves the payload as it was.
	Versions sourceread.Versions
	// Circuits is optional (CAP-01, A1580): the circuits that guard the three roles' reads, each by the read capability its role names. Nil consults no circuit.
	Circuits portread.Circuits
}

// Adapter builds the tenant's Evidence adapter. A missing part, a timeout that is not positive or a source the pack does not give is an error, and nothing is built.
func (s *Source) Adapter(p Parts) (*readseal.Adapter, error) {
	if s == nil || s.Client == nil || s.TenantID == "" {
		return nil, errors.New("standinsource: there is no stand-in source")
	}
	if len(p.Pack) == 0 || p.Roles.TransactionSlot == "" || p.Roles.ResourceKind == "" || p.Intents == nil || p.Reconciler == nil || p.Sealer == nil || p.Tx == nil || p.Rec == nil || p.Clock == nil || p.ReadTimeout <= 0 || p.Cases == nil || p.MaxListBytes <= 0 || p.SealTimeout <= 0 {
		return nil, errors.New("standinsource: a part of the adapter is missing")
	}
	sources, err := SourcesFor(p.Pack, p.Roles)
	if err != nil {
		return nil, err
	}
	caseSources, err := CaseSourcesFor(p.Pack, p.Roles)
	if err != nil {
		return nil, err
	}
	transactions := &portread.TransactionReader{
		Source: synthetic_tushe.TransactionSource{Primary: s.Client, Switch: s.Client, Destination: s.Client, PrimaryID: sources.Primary.ID, SwitchID: sources.Switch.ID,
			DestinationID: sources.Destination.ID, FinalityID: sources.Finality.ID},
		Sources: sources, Rec: p.Rec, Clock: p.Clock, ReadBy: "TRUST", ReadTimeout: p.ReadTimeout, DataSource: "stand-in", Synthetic: true, SubjectKind: p.Roles.ResourceKind, Versions: p.Versions,
		Circuits: p.Circuits,
	}
	lists := &portread.Reader{
		Rec: p.Rec, Clock: p.Clock, ReadBy: "TRUST", ReadTimeout: p.ReadTimeout, DataSource: "stand-in", Synthetic: true,
		Cases: p.Cases, CaseRecords: p.Cases, CaseSources: caseSources, MaxPayloadBytes: p.MaxListBytes, SubjectKind: p.Roles.ResourceKind,
	}
	a := &readseal.Adapter{
		TenantID: s.TenantID, TransactionSlot: p.Roles.TransactionSlot, ResourceKind: p.Roles.ResourceKind,
		Intents:      p.Intents,
		Transactions: transactions, Cases: portread.PortScoped{Reader: lists}, // the lists stay on the adapter-typed reader until slice 4 of EVD-07
		Reconciler: p.Reconciler, Sealer: p.Sealer, Tx: p.Tx, Timeout: p.SealTimeout,
	}
	return a, nil
}
