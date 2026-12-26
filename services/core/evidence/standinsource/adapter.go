package standinsource

// The Evidence adapter of the composed core (A1000, A935; REQ-EVD-001, REQ-STM-001; INV-12, INV-14, AGENT-16): readseal.Adapter over the stand-in's read ports, the pack's source descriptors
// chosen by the role settings, and the parts other tasks build (the intent reader, the Reconciler, the Sealer, the Trust login, the evidence Recorder). Nothing here has a default.

import (
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe/targets"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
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
	// The record lists (A1250): the system they are read from, built from its read token only (A1094, A1252), and the size limit of one list. No default (AGENT-16).
	Records      ListSystem
	MaxListBytes int
	ReadTimeout  time.Duration // the deadline of each port call
	SealTimeout  time.Duration // the deadline of the seal transaction
	// Versions is optional (A1425): the target's own version token for the primary payload. Nil leaves the payload as it was.
	Versions sourceread.Versions
}

// ListSystem gives the generic list port under the pack's names for the two lists. RecordSystem is the real one.
type ListSystem interface {
	Lists(subject, attached sourceread.Target) sourceread.Lister
}

// RecordSystem is the read side of the system that keeps a subject's records: the generic list port for Evidence and the Interpreter's epoch, and Outcome's three target readers (A1047, A1250, A1316, A1949). It
// is made from the read token only (A1094); no execution credential is read here, and nothing it gives can write.
type RecordSystem struct{ client *synthetic_tushe.CaseClient }

// OpenRecords builds the record system from its two settings. With neither it returns none, no gap names and no error (the composition names its own gap); with one, the name of the missing one. A
// setting that cannot be applied is an error that names the settings and quotes no URL, path or token (AGENT-13). Nothing is dialled here.
func OpenRecords(getenv func(string) string) (*RecordSystem, []string, error) {
	url, token := getenv(EnvListURL), getenv(EnvListTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvListURL}, nil
	case token == "":
		return nil, []string{EnvListTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("standinsource: the list settings cannot be applied (%s, %s)", EnvListURL, EnvListTokenFile)
	}
	return &RecordSystem{client: c}, nil, nil
}

// Subjects is Outcome's read of the records themselves (A1047).
func (s *RecordSystem) Subjects() verifier.TargetReader { return targets.Cases{Cases: s.client} }

// Attached is Outcome's read of the evidence a record holds (A1316).
func (s *RecordSystem) Attached() verifier.TargetReader {
	return targets.Attachments{Records: s.client}
}

// Referenced is Outcome's read of the references logged on a record (A1949).
func (s *RecordSystem) Referenced() verifier.TargetReader {
	return targets.References{Records: s.client}
}

// Adapter builds the tenant's Evidence adapter. A missing part, a timeout that is not positive or a source the pack does not give is an error, and nothing is built.
func (s *Source) Adapter(p Parts) (*readseal.Adapter, error) {
	if s == nil || s.Client == nil || s.TenantID == "" {
		return nil, errors.New("standinsource: there is no stand-in source")
	}
	if len(p.Pack) == 0 || p.Roles.TransactionSlot == "" || p.Roles.ResourceKind == "" || p.Intents == nil || p.Reconciler == nil || p.Sealer == nil || p.Tx == nil || p.Rec == nil || p.Clock == nil || p.ReadTimeout <= 0 || p.Records == nil || p.MaxListBytes <= 0 || p.SealTimeout <= 0 {
		return nil, errors.New("standinsource: a part of the adapter is missing")
	}
	sources, err := SourcesFor(p.Pack, p.Roles)
	if err != nil {
		return nil, err
	}
	listSources, err := ListSourcesFor(p.Pack, p.Roles)
	if err != nil {
		return nil, err
	}
	transactions := &portread.TransactionReader{
		Source: synthetic_tushe.TransactionSource{Primary: s.Client, Switch: s.Client, Destination: s.Client, PrimaryID: sources.Primary.ID, SwitchID: sources.Switch.ID,
			DestinationID: sources.Destination.ID, FinalityID: sources.Finality.ID},
		Sources: sources, Rec: p.Rec, Clock: p.Clock, ReadBy: "TRUST", ReadTimeout: p.ReadTimeout, DataSource: "stand-in", Synthetic: true, SubjectKind: p.Roles.ResourceKind, Versions: p.Versions,
	}
	target := func(l portread.Source) sourceread.Target {
		return sourceread.Target{Source: l.ID, ResourceKind: l.ResourceKind}
	}
	lists := &portread.ListReader{
		Source: p.Records.Lists(target(listSources.Subject), target(listSources.Attached)), Sources: listSources, Rec: p.Rec, Clock: p.Clock, ReadBy: "TRUST", ReadTimeout: p.ReadTimeout,
		MaxPayloadBytes: p.MaxListBytes, DataSource: "stand-in", Synthetic: true, SubjectKind: p.Roles.ResourceKind,
	}
	a := &readseal.Adapter{
		TenantID: s.TenantID, TransactionSlot: p.Roles.TransactionSlot, ResourceKind: p.Roles.ResourceKind,
		Intents:      p.Intents,
		Transactions: transactions, Cases: lists,
		Reconciler: p.Reconciler, Sealer: p.Sealer, Tx: p.Tx, Timeout: p.SealTimeout,
	}
	return a, nil
}
