package rowreader_test

// EXP-07 (N7; INV-14, AGENT-04): the unknowns of an unresolved subject carry the configured fact kinds, not kinds written in the source. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
)

func TestTheUnresolvedSubjectIsUnknownUnderTheConfiguredKinds(t *testing.T) {
	rows := goodRows()
	rows.SubjectRef = ""
	f := newWorld(t, rows, func(c *rowreader.Config) {
		c.Facts.Kinds = factsource.Kinds{Amount: "order.total", Suffix: "order.holder", Time: "order.placed", CaseRef: "ticket.ref", CaseTeam: "ticket.team", CaseClock: "ticket.due"}
	}).facts(t)
	got := map[string]string{}
	for _, u := range f.Unknowns {
		got[u.Kind] = u.FactId
	}
	for kind, id := range map[string]string{"order.total": "unk_order_total", "order.holder": "unk_order_holder", "order.placed": "unk_order_placed"} {
		if got[kind] != id {
			t.Errorf("%s: unknowns %v", kind, got)
		}
	}
	for _, old := range []string{"payment.amount", "account", "payment.time"} {
		if _, has := got[old]; has {
			t.Errorf("a built-in kind %s is still emitted", old)
		}
	}
}
