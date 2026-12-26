package trustpg_test

// RCV-02 (A1954, PERD 30.2; REQ-RCV-001; INV-07, AGENT-08; SYNTHETIC): what Trust's T12 is told about a key, through the adapter it really asks, over the real Record.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// countingReader counts the transactions a question opens.
type countingReader struct {
	trustpg.TxBeginner
	opened int
}

func (c *countingReader) BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	c.opened++
	return c.TxBeginner.BeginTx(ctx, o)
}

type oneReader struct{ db *countingReader }

func (o oneReader) For(string) (trustpg.TxBeginner, error) { return o.db, nil }

// A write the target acknowledged and did not make is never sent again, in a conversation that has sent nothing yet as well. The Record is read once for the whole answer (EL on noema#1659).
func TestA1954ANewConversationIsToldOfTheWriteThatWasNeverMade(t *testing.T) {
	l := newLied(t)
	l.sent(t, corr, "grt_first", "rcp_first", keyOf(capability, target))
	l.judged(t, corr, verdictOn("rcp_first", "NOT_ACHIEVED", unverified))
	db := &countingReader{TxBeginner: l.readerA}
	keys, err := trustpg.NewKeyDispatches(oneReader{db})
	if err != nil {
		t.Fatal(err)
	}
	d, err := trustport.NewDispatches(keys, 2)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		correlation, target string
		want                intake.DispatchCount
	}{
		"its own conversation":             {corr, target, intake.DispatchCount{Used: 1, Limit: 2, PostconditionUnverified: true}},
		"a new conversation":               {"corr_LATER1", target, intake.DispatchCount{Limit: 2, PostconditionUnverified: true}},
		"a new conversation, other target": {"corr_LATER1", "sim.transaction:OTHER", intake.DispatchCount{Limit: 2}},
	} {
		db.opened = 0
		got, err := d.Count(ctx(t), intake.DispatchKey{TenantID: tenantA, CorrelationID: tc.correlation, CapabilityID: capability, TargetRef: tc.target})
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, tc.want)
		}
		if db.opened != 1 {
			t.Errorf("%s: the whole Record was read %d times for one answer; want once", name, db.opened)
		}
	}
}
