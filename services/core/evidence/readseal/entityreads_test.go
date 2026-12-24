package readseal_test

// A1396 (GW1; REQ-CTX-004; INV-12): an entity reader is the adapter's transaction read, as the session and for the subject the slot named.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type erConn struct{ asked []string }

func (c *erConn) ReadEntity(_ context.Context, tenant contracts.CommonV1TenantId, entity, ref string) (entityread.Reading, error) {
	c.asked = append(c.asked, string(tenant)+"|"+entity+"|"+ref)
	return entityread.Reading{}, context.DeadlineExceeded
}

type erRec struct{ got []layer.Observation }

func (r *erRec) Record(_ context.Context, o layer.Observation) (layer.Item, error) {
	r.got = append(r.got, o)
	return layer.Item{EvidenceID: "evd_x"}, nil
}

type erClock struct{}

func (erClock) Now() time.Time                       { return time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC) }
func (erClock) After(time.Duration) <-chan time.Time { return nil }

func TestAnEntityReaderIsTheAdaptersTransactionReadAsTheSessionsScope(t *testing.T) {
	conn, rec := &erConn{}, &erRec{}
	r := &entityread.Reader{Connector: conn, SubjectKind: "vert.subject", Rec: rec, Clock: erClock{}, ReadBy: "TRUST", ReadTimeout: time.Second, DataSource: "synthetic-target",
		Entities: []entityread.Entity{{Name: "thing", ScopePrefix: "vert.thing:", Source: portread.Source{ID: "vert.src.thing", Limit: time.Minute, Sensitivity: "S3_x", ResourceKind: "vert.subject"}}}}
	var tx readseal.Transactions = readseal.EntityReads{Reader: r}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	items, err := tx.ReadTransaction(ctx, sourceread.Scope{TenantID: "ten_a", PrincipalID: "usr_ab"}, "cor_1", "S1")
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v err %v", items, err)
	}
	if len(conn.asked) != 1 || conn.asked[0] != "ten_a|thing|vert.subject:S1" || rec.got[0].PrincipalScope != "usr_ab" {
		t.Errorf("asked %v, principal scope %q: want the session's tenant and principal and the subject of the slot", conn.asked, rec.got[0].PrincipalScope)
	}
}
