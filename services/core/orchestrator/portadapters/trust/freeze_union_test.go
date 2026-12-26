package trustport

// A831 (interim, relayed; REQ-RES-002; INV-20): the effective freeze of a target is the union of its open SET rows. A later contradiction freeze does not mask an uncleared compensation
// freeze, and clearing a contradiction never clears a compensation. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const unionTarget = "sim.transaction:txn_union01"

func unionRow(seq int64, kind, id string, payload map[string]any) chain.Row {
	payload["target_ref"] = unionTarget
	b, _ := json.Marshal(payload)
	s := string(b)
	return chain.Row{Seq: seq, EventID: id, EventType: kind, WrittenBy: freezeEmitter, ObjectRef: freezeObjectRef(unionTarget), CorrelationID: "corr_union01", Payload: &s}
}

func unionSet(seq int64, id, cause string) chain.Row {
	p := map[string]any{}
	if cause != "" {
		p["cause"] = cause
	}
	return unionRow(seq, eventSet, id, p)
}

func unionClear(seq int64, id, cause, freezeEventID string) chain.Row {
	p := map[string]any{"cleared_by": "ESCALATION", "decision_id": "dec_union01"}
	if cause != "" {
		p["cause"] = cause
	}
	if freezeEventID != "" {
		p["freeze_event_id"] = freezeEventID
	}
	return unionRow(seq, eventCleared, id, p)
}

func unionView(t *testing.T, rows ...chain.Row) freezeView {
	t.Helper()
	v, err := freezeViewOf(rows, unionTarget)
	if err != nil {
		t.Fatalf("freezeViewOf: %v", err)
	}
	return v
}

func TestALaterContradictionFreezeDoesNotMaskAnUncleredReversalFreeze(t *testing.T) {
	v := unionView(t, unionSet(1, "evt_rev1", "REVERSAL"), unionSet(2, "evt_con1", "CONTRADICTION"))
	if v.State() != reconcile.FreezeCompensated {
		t.Fatalf("state %v; want compensated", v.State())
	}
	if r, ok := v.Open(reconcile.CauseCompensation); !ok || r.EventID != "evt_rev1" {
		t.Errorf("open compensation %v %v; want evt_rev1", r.EventID, ok)
	}
	if r, ok := v.Open(reconcile.CauseContradiction); !ok || r.EventID != "evt_con1" {
		t.Errorf("open contradiction %v %v; want evt_con1", r.EventID, ok)
	}
}

func TestClearingAContradictionNeverClearsACompensation(t *testing.T) {
	for name, clear := range map[string]chain.Row{
		"by the SET it names":           unionClear(3, "evt_clr1", "CONTRADICTION", "evt_con1"),
		"by its cause, naming no SET":   unionClear(3, "evt_clr1", "CONTRADICTION", ""),
		"with no cause, as before A794": unionClear(3, "evt_clr1", "", ""),
	} {
		v := unionView(t, unionSet(1, "evt_rev1", "REVERSAL"), unionSet(2, "evt_con1", "CONTRADICTION"), clear)
		if v.State() != reconcile.FreezeCompensated {
			t.Errorf("%s: state %v; want compensated (the compensation stays)", name, v.State())
		}
		if _, ok := v.Open(reconcile.CauseCompensation); !ok {
			t.Errorf("%s: the compensation freeze was cleared", name)
		}
		if _, ok := v.Open(reconcile.CauseContradiction); ok {
			t.Errorf("%s: the contradiction freeze is still open", name)
		}
	}
}

func TestAClearingNamingASetLiftsItAndTheEarlierOpenSetsOfItsCauseOnly(t *testing.T) {
	v := unionView(t, unionSet(1, "evt_con1", "CONTRADICTION"), unionSet(2, "evt_rev1", "REVERSAL"), unionSet(3, "evt_con2", "CONTRADICTION"), unionSet(4, "evt_con3", "CONTRADICTION"),
		unionClear(5, "evt_clr1", "CONTRADICTION", "evt_con3"))
	if _, ok := v.Open(reconcile.CauseContradiction); ok {
		t.Error("an earlier contradiction SET is still open")
	}
	if _, ok := v.Open(reconcile.CauseCompensation); !ok {
		t.Error("the compensation freeze was cleared by a contradiction clearing")
	}
	v = unionView(t, unionSet(1, "evt_con1", "CONTRADICTION"), unionSet(2, "evt_con2", "CONTRADICTION"), unionClear(3, "evt_clr1", "CONTRADICTION", "evt_con1"))
	if r, ok := v.Open(reconcile.CauseContradiction); !ok || r.EventID != "evt_con2" {
		t.Errorf("open contradiction %v %v; a clearing of an earlier SET must leave the later one open", r.EventID, ok)
	}
}

func TestTheStateOfTheUnionWithNoRowsAClearedRowAndAnUnknownCause(t *testing.T) {
	if s := unionView(t).State(); s != reconcile.FreezeNone {
		t.Errorf("no rows: %v; want none", s)
	}
	if s := unionView(t, unionSet(1, "evt_con1", ""), unionClear(2, "evt_clr1", "CONTRADICTION", "evt_con1")).State(); s != reconcile.FreezeCleared {
		t.Errorf("a cleared freeze: %v; want cleared", s)
	}
	if _, err := freezeViewOf([]chain.Row{unionSet(1, "evt_x", "SOMETHING_ELSE")}, unionTarget); err == nil {
		t.Error("an unknown cause is not an error: it must read as unknown, which is frozen")
	}
}

// A831 and A815 (interim, relayed): on the real Record, a Trust escalation lifts the contradiction freeze and not the compensation freeze beneath it, and the clearing names the SET row it lifts
// (`freeze_event_id`) with the cause.
func TestATrustClearingLiftsTheContradictionFreezeOnlyAndNamesTheSetRow(t *testing.T) {
	w := newFrzWorld(t)
	w.setCause(t, reconcile.CauseCompensation)
	w.setCause(t, reconcile.CauseContradiction)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 72))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.liftBy(t, reconcile.ClearedByEscalation, esc.DecisionID); err != nil {
		t.Fatalf("the contradiction freeze was not lifted: %v", err)
	}
	if got := w.state(t); got != reconcile.FreezeCompensated {
		t.Fatalf("state %v after lifting the contradiction; want FreezeCompensated (the compensation stays)", got)
	}
	var sets []chain.Row
	var cleared *chain.Row
	for _, r := range w.events(t) {
		r := r
		switch r.EventType {
		case eventSet:
			sets = append(sets, r)
		case eventCleared:
			cleared = &r
		}
	}
	if len(sets) != 2 || cleared == nil || cleared.Payload == nil {
		t.Fatalf("rows: %d SET, cleared %v", len(sets), cleared)
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(*cleared.Payload), &p); err != nil {
		t.Fatal(err)
	}
	if p["freeze_event_id"] != sets[1].EventID || p["cause"] != "CONTRADICTION" {
		t.Errorf("clearing payload %v; want freeze_event_id %s (the contradiction SET) and cause CONTRADICTION", p, sets[1].EventID)
	}
	if err := w.liftBy(t, reconcile.ClearedByEscalation, esc.DecisionID); !errors.Is(err, ErrClearingDecision) {
		t.Errorf("a second Trust lift with only the compensation open: %v; want ErrClearingDecision", err)
	}
}
