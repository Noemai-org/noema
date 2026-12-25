package investigations_test

// OUT-04 (A1964, A1850; PERD 28.2, BLOCKED_UNKNOWN: "Audit: DECISION_MADE, OPS_ALERT_RAISED"; EC-E16, AGENT-13): the operator is told in the transaction of the move. Real PostgreSQL. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestAContradictedEvaluationTellsTheOperatorWithItsMove(t *testing.T) {
	w := newStoreWorld(t)
	if _, _, err := w.storeA.Start(ctx(t), withRef(sessA, authnA), start("inv_AA11", "recev_AA11")); err != nil {
		t.Fatal(err)
	}
	version := int64(0)
	step := func(from, to orchestrator.State, contradicted bool) error {
		err := w.storeA.AppendChange(ctx(t), sessA, orchestrator.Change{ID: "inv_AA11", From: from, To: to, FromVersion: version, ToVersion: version + 1, Contradicted: contradicted})
		if err == nil {
			version++
		}
		return err
	}
	alerts := func() (out []string) {
		for _, e := range w.events(t, tenantA) {
			if strings.HasPrefix(e, "OPS_ALERT_RAISED|") {
				out = append(out, e)
			}
		}
		return out
	}
	if err := errors.Join(step("RECEIVED", "INTERPRETING", false), step("INTERPRETING", "EVALUATING", false), step("EVALUATING", "BLOCKED_UNKNOWN", false)); err != nil || len(alerts()) != 0 {
		t.Fatalf("%v, alerts %v: an UNKNOWN that is not contradicted raises none", err, alerts())
	}
	if err := step("BLOCKED_UNKNOWN", "EVALUATING", true); !errors.Is(err, investigations.ErrRequest) {
		t.Errorf("an alert with another move: %v", err)
	}
	if err := step("BLOCKED_UNKNOWN", "EVALUATING", false); err != nil {
		t.Fatal(err)
	}
	if err := step("EVALUATING", "BLOCKED_UNKNOWN", true); err != nil {
		t.Fatal(err)
	}
	if got := alerts(); len(got) != 1 || !strings.HasPrefix(got[0], "OPS_ALERT_RAISED|core-workflows|corr_AA11|") || !strings.HasSuffix(got[0], `|{"reason": "RECORD_CONFLICT"}`) {
		t.Errorf("alerts %v; want one of core-workflows with the fixed reason and nothing else", got)
	}
	if err := w.storeA.AppendChange(ctx(t), sessA, orchestrator.Change{ID: "inv_AA11", From: "EVALUATING", To: "BLOCKED_UNKNOWN", FromVersion: version - 1, ToVersion: version, Contradicted: true}); !errors.Is(err, orchestrator.ErrStaleVersion) || len(alerts()) != 1 {
		t.Errorf("the same move again: %v, alerts %v", err, alerts())
	}
	var object string
	if err := w.admin.QueryRow(ctx(t), `SELECT object_ref FROM record_event WHERE event_type = 'OPS_ALERT_RAISED'`).Scan(&object); err != nil || object != "inv_AA11" {
		t.Errorf("the alert names %q, %v; want the investigation", object, err)
	}
}

// oneMore gives one ID and then fails: the move's own event has one, the alert has none.
type oneMore struct {
	chain.IDSource
	given *bool
}

func (o oneMore) ID(prefix string) (string, error) {
	if *o.given {
		return "", errors.New("synthetic id failure")
	}
	*o.given = true
	return o.IDSource.ID(prefix)
}

func TestAnAlertThatCannotBeRecordedStopsTheMove(t *testing.T) {
	w := newStoreWorld(t)
	if _, _, err := w.storeA.Start(ctx(t), withRef(sessA, authnA), start("inv_AA11", "recev_AA11")); err != nil {
		t.Fatal(err)
	}
	for v, to := range []orchestrator.State{"INTERPRETING", "EVALUATING"} {
		if err := w.storeA.AppendChange(ctx(t), sessA, orchestrator.Change{ID: "inv_AA11", From: []orchestrator.State{"RECEIVED", "INTERPRETING"}[v], To: to, FromVersion: int64(v), ToVersion: int64(v) + 1}); err != nil {
			t.Fatal(err)
		}
	}
	app := *w.storeA.Appender
	app.IDs = oneMore{IDSource: app.IDs, given: new(bool)}
	failing := &investigations.Store{Pool: w.orchA, Appender: &app, Inputs: w.inputs}
	at := len(w.events(t, tenantA))
	err := failing.AppendChange(ctx(t), sessA, orchestrator.Change{ID: "inv_AA11", From: "EVALUATING", To: "BLOCKED_UNKNOWN", FromVersion: 2, ToVersion: 3, Contradicted: true})
	if st, v := w.row(t, tenantA, "inv_AA11"); err == nil || st != "EVALUATING" || v != 2 || len(w.events(t, tenantA)) != at {
		t.Errorf("%v: row %s v%d, events %v; want nothing moved and nothing recorded", err, st, v, w.events(t, tenantA))
	}
}
