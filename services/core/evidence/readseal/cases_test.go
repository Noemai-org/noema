package readseal_test

// A1250 (2), A1252: the live evidence stage reads the case lists after the transaction and seals them with it. A failed case read is an error and nothing is sealed (INV-19, EC-E16).
// All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type caseReads struct {
	items []layer.Item
	err   error
	calls []string
	order *[]string
}

func (c *caseReads) ReadLists(_ context.Context, s sourceread.Scope, corr, tx string) ([]layer.Item, error) {
	c.calls = append(c.calls, s.TenantID+"/"+s.PrincipalID+"/"+corr+"/"+tx)
	if c.order != nil {
		*c.order = append(*c.order, "cases")
	}
	return c.items, c.err
}

func TestTheCaseListsAreReadAfterTheTransactionAndSealedWithIt(t *testing.T) { // A1250 (2)
	r := newRig()
	k := contracts.EnumsV1FactStatusKNOWN
	cr := &caseReads{items: []layer.Item{item("D", k), item("E", k)}}
	r.a.Cases = cr
	if _, err := r.a.Read(deadline(t), session, ref); err != nil {
		t.Fatal(err)
	}
	if len(cr.calls) != 1 || cr.calls[0] != tenant+"/"+user+"/"+corr+"/TX88213" {
		t.Fatalf("case reads %v, want one, as the session, under the intent's correlation, for the intent's transaction", cr.calls)
	}
	if len(r.cl.got) != 5 || len(r.se.calls) != 1 || len(r.se.calls[0].EvidenceIDs) != 5 || !strings.Contains(strings.Join(r.se.calls[0].EvidenceIDs, ","), "evd_E") {
		t.Errorf("classified %d items, sealed %v; want the five items read, case items included", len(r.cl.got), r.se.calls)
	}
}

func TestAFailedCaseReadIsAnErrorAndNothingIsClassifiedOrSealed(t *testing.T) { // INV-19, EC-E16
	r := newRig()
	r.a.Cases = &caseReads{err: errors.New("synthetic: the case read was refused")}
	if _, err := r.a.Read(deadline(t), session, ref); err == nil {
		t.Fatal("a failed case read gave no error")
	}
	if r.cl.calls != 0 || len(r.se.calls) != 0 || r.sr.begun != 0 {
		t.Errorf("classified %d, sealed %d, begun %d; want nothing", r.cl.calls, len(r.se.calls), r.sr.begun)
	}
}

func TestAnUnavailableCaseItemMakesTheAnswerUnavailableAndAnUnknownOneDoesNot(t *testing.T) { // INV-19; A1254 A3: UNKNOWN is Trust's to handle (T9, T10)
	for st, want := range map[contracts.EnumsV1FactStatus]bool{contracts.EnumsV1FactStatusUNAVAILABLE: true, contracts.EnumsV1FactStatusUNKNOWN: false} {
		r := newRig()
		r.a.Cases = &caseReads{items: []layer.Item{item("D", st)}}
		got, err := r.a.Read(deadline(t), session, ref)
		if err != nil || got.Unavailable != want {
			t.Errorf("%s: got %+v err %v, want Unavailable %v", st, got, err, want)
		}
	}
}
