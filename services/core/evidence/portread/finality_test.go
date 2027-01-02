package portread_test

// A1250 (1), A148, A1252: ReadTransaction records one more item from the same destination answer. It is KNOWN only when the answer's final state is terminal
// (the adapters' own IsTerminal), and it is as unavailable as the destination read is (INV-19). All data is SYNTHETIC.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func withFinality(r *portread.TransactionReader) *portread.TransactionReader {
	r.Sources.Finality = portread.Source{ID: finalSource, Fact: "final_state", Authority: layer.AuthAuthoritative, Limit: 300 * time.Second,
		Sensitivity: "S3_financial_pii", ResourceKind: "acme.transaction"}
	return r
}

func TestAFinalityItemIsRecordedFromTheDestinationAnswer(t *testing.T) { // A1250 (1)
	p, rec := healthy(), &recorder{}
	items, err := run(t, withFinality(reader(p, rec)))
	if err != nil || len(items) != 4 || len(rec.got) != 4 {
		t.Fatalf("items %d, observations %d, err %v; want 4, 4, nil", len(items), len(rec.got), err)
	}
	if len(p.calls) != 3 {
		t.Fatalf("ports called %v; the item comes from the destination answer, with no read of its own", p.calls)
	}
	o := rec.got[3]
	if o.Source != "acme.src.final" || o.AuthorityClass != "AUTHORITATIVE_FOR:final_state" || o.ResourceScope != "acme.transaction:TX1" || o.PrincipalScope != "usr_ab12" ||
		o.TenantID != "ten_aa" || o.RawHash != hash || o.SourceRecordID != "TX1" || !reflect.DeepEqual(o.Payload, rec.got[2].Payload) {
		t.Errorf("observation %+v", o)
	}
	if got := status(o); got != contracts.EnumsV1FactStatusKNOWN {
		t.Errorf("a terminal state: status %s, want KNOWN", got)
	}
}

func TestTheFinalityItemIsAsUnavailableAsTheDestinationRead(t *testing.T) { // INV-19
	p, rec := healthy(), &recorder{}
	p.dest = func(context.Context, finread.Scope, string) (finread.DestinationRead, error) {
		return finread.DestinationRead{Unavailable: true, Provenance: prov}, nil
	}
	if _, err := run(t, withFinality(reader(p, rec))); err != nil || len(rec.got) != 4 {
		t.Fatalf("err %v observations %d", err, len(rec.got))
	}
	if d, f := status(rec.got[2]), status(rec.got[3]); d != f || f == contracts.EnumsV1FactStatusKNOWN {
		t.Errorf("destination %s, finality %s; want the same status, not KNOWN", d, f)
	}
	if rec.got[3].Payload != nil {
		t.Error("an unavailable item carries a payload")
	}
}
