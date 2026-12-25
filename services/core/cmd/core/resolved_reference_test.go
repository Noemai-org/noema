package main

import (
	"strings"
	"testing"
)

// A2159 (OD-P-314; US-02, REQ-AMB-002, REQ-AUD-003): the person names one of two transactions with references of five digits in a message over the mounted HTTP route. Trust's ranking resolves it, and its
// decision is recorded with the resolution that names it. Before, the event was refused and the decision was lost with it. followups_world_test.go says what is real. SYNTHETIC data.
func TestAResourceWithAReferenceOfFiveDigitsGetsItsDecisionOverHTTP(t *testing.T) {
	w := newFupWorld(t)
	for i, id := range []string{"TX88213", "TX88214"} {
		w.source.rows[clzUser][i]["transaction_ref"] = id
	}
	w.ask()
	w.apart()
	w.says(fupNames(w.kind+":TX88214", 500_000))
	n := len(w.events())
	w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "the smaller one"))
	w.idle()
	ev := w.since(n)
	if w.failed.all() != "" || w.decidedOn(2) != 1 || !strings.Contains(ev, "CANDIDATES_RESOLVED DECISION_MADE") {
		t.Fatalf("%d decisions on version 2, events %s, failed %q; want one decision with its resolution", w.decidedOn(2), ev, w.failed.all())
	}
	var target string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT COALESCE(payload ->> 'resolved_target', '') FROM record_event WHERE event_type = 'CANDIDATES_RESOLVED' ORDER BY seq DESC LIMIT 1`).Scan(&target); err != nil || target != w.kind+":TX88214" {
		t.Errorf("the resolution names %q (%v), want the resource the person named", target, err)
	}
}
