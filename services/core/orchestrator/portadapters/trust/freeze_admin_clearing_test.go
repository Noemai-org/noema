package trustport

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// A802 (REQ-RES-002; INV-12, INV-20): the freeze an operator resolves through the ops listener is read as cleared, but only when the CLEARED row was written by `admin` and names, by its
// event ID, the latest SET row of the target. A CLEARED that names no SET row, another target's row, an older SET, or that was written by anyone else clears nothing.

func setRow(seq int64, id, target string) chain.Row { return setRowCause(seq, id, target, "REVERSAL") }

// setRowCause is a SET with the cause the freeze was set for (A811: the payload member is `cause`; an empty cause is a SET with none).
func setRowCause(seq int64, id, target, cause string) chain.Row {
	p := `{"target_ref":"` + target + `"}`
	if cause != "" {
		p = `{"target_ref":"` + target + `","cause":"` + cause + `"}`
	}
	return chain.Row{Seq: seq, EventID: id, EventType: eventSet, WrittenBy: "core-trust", ObjectRef: freezeObjectRef(target), Payload: &p}
}

func adminCleared(seq int64, id, freezeEvent, writer string) chain.Row {
	p := `{"freeze_event_id":"` + freezeEvent + `","decision_id":"dec_A1","cleared_by":"RESOLUTION"}`
	return chain.Row{Seq: seq, EventID: id, EventType: eventCleared, WrittenBy: writer, Actor: writer + ":ops-certificate-name", ObjectRef: freezeEvent, Payload: &p}
}

func TestAnAdminClearingThatNamesTheLatestSetRowClearsTheFreeze(t *testing.T) {
	rows := []chain.Row{setRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_S1", "admin")}
	state, _, err := freezeOf(rows, "fin.tx:T1")
	if err != nil || state != reconcile.FreezeCleared {
		t.Fatalf("state %v, err %v; want cleared", state, err)
	}
}

func TestAClearingThatDoesNotNameTheLatestSetRowOfTheTargetClearsNothing(t *testing.T) {
	for name, rows := range map[string][]chain.Row{
		"another target's row":        {setRow(1, "recev_S1", "fin.tx:T1"), setRow(2, "recev_S2", "fin.tx:T2"), adminCleared(3, "recev_C1", "recev_S2", "admin")},
		"an older SET":                {setRow(1, "recev_S1", "fin.tx:T1"), setRow(2, "recev_S2", "fin.tx:T1"), adminCleared(3, "recev_C1", "recev_S1", "admin")},
		"no SET row at all":           {setRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_NOPE", "admin")},
		"a writer that is not admin":  {setRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_S1", "core-edge")},
		"a SET with no cause":         {setRowCause(1, "recev_S1", "fin.tx:T1", ""), adminCleared(2, "recev_C1", "recev_S1", "admin")},
		"a SET of another cause":      {setRowCause(1, "recev_S1", "fin.tx:T1", "CONTRADICTION"), adminCleared(2, "recev_C1", "recev_S1", "admin")},
		"an admin with no actor name": {setRow(1, "recev_S1", "fin.tx:T1"), withActor(adminCleared(2, "recev_C1", "recev_S1", "admin"), "admin")},
	} {
		state, _, err := freezeOf(rows, "fin.tx:T1")
		if err == nil && state == reconcile.FreezeCleared {
			t.Errorf("%s: the freeze was read as cleared", name)
		}
	}
}

func TestACoreTrustClearingStillClearsAsBefore(t *testing.T) {
	p := `{"target_ref":"fin.tx:T1","cleared_by":"ESCALATION","decision_id":"dec_A1"}`
	rows := []chain.Row{setRow(1, "recev_S1", "fin.tx:T1"), {Seq: 2, EventID: "recev_C1", EventType: eventCleared, WrittenBy: "core-trust", ObjectRef: freezeObjectRef("fin.tx:T1"), Payload: &p}}
	if state, _, err := freezeOf(rows, "fin.tx:T1"); err != nil || state != reconcile.FreezeCleared {
		t.Fatalf("state %v, err %v", state, err)
	}
}

func withActor(r chain.Row, actor string) chain.Row { r.Actor = actor; return r }
