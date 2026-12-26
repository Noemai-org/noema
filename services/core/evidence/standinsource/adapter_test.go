package standinsource

// A1000, A935 (REQ-EVD-001, REQ-STM-001; INV-12, AGENT-16): Adapter wires readseal.Adapter from the stand-in source, the pack's sources and the given parts, and refuses to build with any part
// missing. SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

type fIntents struct{}

func (fIntents) Get(context.Context, string, int) (intentstore.Admitted, error) {
	return intentstore.Admitted{}, nil
}

type fReconciler struct{}

func (fReconciler) Classify(context.Context, string, []layer.Item) (readseal.Classified, error) {
	return readseal.Classified{}, nil
}

type fSealer struct{}

func (fSealer) Seal(context.Context, pgx.Tx, snapshot.Input) (snapshot.Sealed, error) {
	return snapshot.Sealed{}, nil
}

type fTx struct{}

func (fTx) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

type fRec struct{}

func (fRec) Record(context.Context, layer.Observation) (layer.Item, error) { return layer.Item{}, nil }

// fRecords is a record system that says which two lists it was asked for.
type fRecords struct{}

type fLister struct {
	sourceread.Lister
	subject, attached sourceread.Target
}

func (fRecords) Lists(subject, attached sourceread.Target) sourceread.Lister {
	return fLister{subject: subject, attached: attached}
}

func fullParts() Parts {
	return Parts{Records: fRecords{}, MaxListBytes: 1 << 16, Roles: roles(), Pack: []byte(sourcesPack), Intents: fIntents{}, Reconciler: fReconciler{}, Sealer: fSealer{}, Tx: fTx{}, Rec: fRec{}, Clock: clock.NewManual(time.Unix(0, 0)),
		ReadTimeout: 2 * time.Second, SealTimeout: 3 * time.Second}
}

func theSource() *Source {
	return &Source{Client: &synthetic_tushe.StandinClient{}, TenantID: "ten_aa"}
}

func TestTheAdapterIsWiredFromTheSourceThePackAndTheGivenParts(t *testing.T) { // A1000
	src, p := theSource(), fullParts()
	a, err := src.Adapter(p)
	if err != nil || a == nil {
		t.Fatalf("adapter %v, err %v", a, err)
	}
	if a.TenantID != "ten_aa" || a.TransactionSlot != "slot_one" || a.ResourceKind != "acme.thing" || a.Timeout != 3*time.Second {
		t.Errorf("tenant %q slot %q kind %q timeout %v", a.TenantID, a.TransactionSlot, a.ResourceKind, a.Timeout)
	}
	if a.Intents != p.Intents || a.Reconciler != p.Reconciler || a.Sealer != p.Sealer || a.Tx != p.Tx {
		t.Error("a given part was replaced")
	}
	r, ok := a.Transactions.(*portread.TransactionReader) // the generic reader over the connector's port (EVD-07 slice 2)
	if !ok || r == nil {
		t.Fatalf("Transactions is %T; want a *portread.TransactionReader", a.Transactions)
	}
	want, _ := SourcesFor(p.Pack, p.Roles)
	if r.Sources != want || r.ReadBy != "TRUST" || r.ReadTimeout != 2*time.Second || r.Rec != p.Rec || r.Clock != p.Clock || !r.Synthetic || r.DataSource != "stand-in" || r.SubjectKind != "acme.thing" {
		t.Errorf("reader %+v", r)
	}
	if got, ok := r.Source.(synthetic_tushe.TransactionSource); !ok || got.Primary != src.Client || got.Switch != src.Client || got.Destination != src.Client ||
		got.PrimaryID != want.Primary.ID || got.SwitchID != want.Switch.ID || got.DestinationID != want.Destination.ID || got.FinalityID != want.Finality.ID || want.Finality.ID == "" {
		t.Errorf("the read ports are not the stand-in client under the pack's source ids: %+v", r.Source)
	}
	l, ok := a.Cases.(*portread.ListReader) // the generic reader over the connector's list port (EVD-07 slice 4)
	if !ok || l == nil {
		t.Fatalf("Cases is %T; want a *portread.ListReader", a.Cases)
	}
	wantLists, _ := ListSourcesFor(p.Pack, p.Roles)
	wantPort := fLister{subject: sourceread.Target{Source: "acme.src.case", ResourceKind: wantLists.Subject.ResourceKind}, attached: sourceread.Target{Source: wantLists.Attached.ID, ResourceKind: wantLists.Attached.ResourceKind}}
	if l.Sources != wantLists || l.Source != sourceread.Lister(wantPort) || l.MaxPayloadBytes != 1<<16 || l.ReadBy != "TRUST" || l.ReadTimeout != 2*time.Second ||
		l.Rec != p.Rec || l.Clock != p.Clock || !l.Synthetic || l.DataSource != "stand-in" || l.SubjectKind != "acme.thing" {
		t.Errorf("the case lists are not wired: %+v", l)
	}
}

func TestAnAdapterWithAnyPartMissingOrAnyTimeoutNotPositiveIsNotBuilt(t *testing.T) { // A1000, AGENT-16
	cases := map[string]func(*Parts){
		"no pack":         func(p *Parts) { p.Pack = nil },
		"no intents":      func(p *Parts) { p.Intents = nil },
		"no reconciler":   func(p *Parts) { p.Reconciler = nil },
		"no sealer":       func(p *Parts) { p.Sealer = nil },
		"no tx":           func(p *Parts) { p.Tx = nil },
		"no recorder":     func(p *Parts) { p.Rec = nil },
		"no clock":        func(p *Parts) { p.Clock = nil },
		"no read timeout": func(p *Parts) { p.ReadTimeout = 0 },
		"no seal timeout": func(p *Parts) { p.SealTimeout = -time.Second },
		"no slot":         func(p *Parts) { p.Roles.TransactionSlot = "" },
		"no case port":    func(p *Parts) { p.Records = nil },
		"no list limit":   func(p *Parts) { p.MaxListBytes = 0 }, // A1252: no default
		"an unknown role": func(p *Parts) { p.Roles.Switch = "acme.src.absent" },
	}
	for name, mutate := range cases {
		p := fullParts()
		mutate(&p)
		if a, err := theSource().Adapter(p); err == nil || a != nil {
			t.Errorf("%s: adapter %v, err %v; want neither", name, a, err)
		}
	}
	var none *Source
	if a, err := none.Adapter(fullParts()); err == nil || a != nil {
		t.Errorf("no source: adapter %v, err %v", a, err)
	}
	if a, err := (&Source{TenantID: "ten_aa"}).Adapter(fullParts()); err == nil || a != nil {
		t.Errorf("no client: adapter %v, err %v", a, err)
	}
}

type versionStub struct{}

func (versionStub) VersionToken(context.Context, sourceread.Scope, sourceread.Target, string) (string, error) {
	return "opaque", nil
}

func TestTheVersionPortIsGivenToTheReaderOnlyWhenPartsHaveOne(t *testing.T) { // A1425
	src, p := theSource(), fullParts()
	a, err := src.Adapter(p)
	if err != nil || a.Transactions.(*portread.TransactionReader).Versions != nil {
		t.Fatalf("no port was given, err %v", err)
	}
	p.Versions = versionStub{}
	a, err = src.Adapter(p)
	if err != nil || a.Transactions.(*portread.TransactionReader).Versions != p.Versions {
		t.Fatalf("the port was not handed to the reader, err %v", err)
	}
}
