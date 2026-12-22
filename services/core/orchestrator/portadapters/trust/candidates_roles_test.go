package trustport_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// A1108; INV-14, REQ-CTX-006, REQ-AMB-002. All data is SYNTHETIC. The search is asked under the pack's own field names, found by source role, and a node whose table gives no field for a
// role the search needs is not built.

type cdWire struct{ filters []string }

func (w *cdWire) Read(_ context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	for key := range req.Filters {
		w.filters = append(w.filters, key)
	}
	slices.Sort(w.filters)
	return contracts.CandidatesResponseV3{SchemaVersion: "3.0", TenantId: req.TenantId, CorrelationId: req.CorrelationId, Candidates: []contracts.CandidatesResponseV3Candidate{}}, nil
}

func cdTable(t *testing.T, pack string) candidatefields.Table {
	t.Helper()
	table, err := candidatefields.Parse([]byte(pack))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestTheSearchAsksUnderThePacksOwnFieldNames(t *testing.T) {
	r := newCdRig(t)
	renamed := strings.NewReplacer(`"amount_minor"`, `"xa"`, `"occurred_at"`, `"xc"`).Replace(fieldstest.Pack)
	r.node.Fields = cdTable(t, renamed)
	wire := &cdWire{}
	a, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: wire, Ranker: r.ranker, Labeller: r.label,
		Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(wire.filters, ","); got != "counterparty,xa,xc" {
		t.Fatalf("filters %q, want the pack's own names of the quantity and the time, and the party-name field for the slot's surface form (A1309)", got)
	}
}

func TestANodeWhoseTableLacksARoleTheSearchNeedsIsNotBuilt(t *testing.T) {
	without := func(role string) string { return strings.Replace(fieldstest.Pack, `,"source_role":"`+role+`"`, "", 1) }
	for name, table := range map[string]candidatefields.Table{
		"no table":                                 {},
		"no quantity role, with an amount slot":    cdTable(t, without("QUANTITY_MINOR")),
		"a quantity that is not searched by range": cdTable(t, strings.Replace(fieldstest.Pack, `"filter":"RANGE"`, `"filter":"EQUALS"`, 1)),
		"a time that is not searched by window":    cdTable(t, strings.Replace(fieldstest.Pack, `"filter":"WINDOW"`, `"filter":"EQUALS"`, 1)),
	} {
		r := newCdRig(t)
		r.node.Fields = table
		_, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: r.world, Ranker: r.ranker, Labeller: r.label,
			Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
		if !errors.Is(err, trustport.ErrConfig) {
			t.Errorf("%s: err = %v, want ErrConfig", name, err)
		}
	}
}
