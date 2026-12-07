package trustport

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// A802 (REQ-RES-002; INV-12, INV-20): the freeze an operator resolves through the ops listener is read as cleared, but only when the CLEARED row was written by `admin` and names, by its
// event ID, the latest SET row of the target. A CLEARED that names no SET row, another target's row, an older SET, or that was written by anyone else clears nothing.

func freezeSetRow(seq int64, id, target string) chain.Row {
	return setRowCause(seq, id, target, "REVERSAL")
}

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
	rows := []chain.Row{freezeSetRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_S1", "admin")}
	state, err := freezeStateOf(rows, "fin.tx:T1")
	if err != nil || state != reconcile.FreezeCleared {
		t.Fatalf("state %v, err %v; want cleared", state, err)
	}
}

func TestAClearingThatDoesNotNameTheLatestSetRowOfTheTargetClearsNothing(t *testing.T) {
	for name, rows := range map[string][]chain.Row{
		"another target's row":        {freezeSetRow(1, "recev_S1", "fin.tx:T1"), freezeSetRow(2, "recev_S2", "fin.tx:T2"), adminCleared(3, "recev_C1", "recev_S2", "admin")},
		"an older SET":                {freezeSetRow(1, "recev_S1", "fin.tx:T1"), freezeSetRow(2, "recev_S2", "fin.tx:T1"), adminCleared(3, "recev_C1", "recev_S1", "admin")},
		"no SET row at all":           {freezeSetRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_NOPE", "admin")},
		"a writer that is not admin":  {freezeSetRow(1, "recev_S1", "fin.tx:T1"), adminCleared(2, "recev_C1", "recev_S1", "core-edge")},
		"a SET with no cause":         {setRowCause(1, "recev_S1", "fin.tx:T1", ""), adminCleared(2, "recev_C1", "recev_S1", "admin")},
		"a SET of another cause":      {setRowCause(1, "recev_S1", "fin.tx:T1", "CONTRADICTION"), adminCleared(2, "recev_C1", "recev_S1", "admin")},
		"an admin with no actor name": {freezeSetRow(1, "recev_S1", "fin.tx:T1"), withActor(adminCleared(2, "recev_C1", "recev_S1", "admin"), "admin")},
	} {
		state, err := freezeStateOf(rows, "fin.tx:T1")
		if err == nil && state == reconcile.FreezeCleared {
			t.Errorf("%s: the freeze was read as cleared", name)
		}
	}
}

func TestACoreTrustClearingStillClearsAsBefore(t *testing.T) {
	p := `{"target_ref":"fin.tx:T1","cleared_by":"ESCALATION","decision_id":"dec_A1"}`
	rows := []chain.Row{setRowCause(1, "recev_S1", "fin.tx:T1", "CONTRADICTION"), {Seq: 2, EventID: "recev_C1", EventType: eventCleared, WrittenBy: "core-trust", ObjectRef: freezeObjectRef("fin.tx:T1"), Payload: &p}}
	if state, err := freezeStateOf(rows, "fin.tx:T1"); err != nil || state != reconcile.FreezeCleared {
		t.Fatalf("state %v, err %v", state, err)
	}
}

func withActor(r chain.Row, actor string) chain.Row { r.Actor = actor; return r }

// A831 (REQ-RES-002; INV-12, INV-20): every clearing an admin wrote goes through the admin rules, whatever object reference it carries, and a freeze row counts only from the Trust emitter
// (or, for a clearing, `admin`). A CLEARED that borrows the target's own reference but was not written by the Trust emitter, or an admin one that does not meet the admin rules, clears nothing.
func TestAnAdminClearingOnTheTargetsOwnReferenceFollowsTheAdminRules(t *testing.T) {
	p := `{"target_ref":"fin.tx:T1","cleared_by":"ESCALATION","decision_id":"dec_A1"}`
	onTarget := func(writer, actor string) chain.Row {
		return chain.Row{Seq: 2, EventID: "recev_C1", EventType: eventCleared, WrittenBy: writer, Actor: actor, ObjectRef: freezeObjectRef("fin.tx:T1"), Payload: &p}
	}
	for name, rows := range map[string][]chain.Row{
		"an admin clearing on the target's reference that names no SET row": {freezeSetRow(1, "recev_S1", "fin.tx:T1"), onTarget("admin", "admin:ops-certificate-name")},
		"an admin clearing on a SET of another cause":                       {setRowCause(1, "recev_S1", "fin.tx:T1", "CONTRADICTION"), onTarget("admin", "admin:ops-certificate-name")},
		"a clearing from a writer that is neither core-trust nor admin":     {freezeSetRow(1, "recev_S1", "fin.tx:T1"), onTarget("core-edge", "core-edge")},
	} {
		if state, err := freezeStateOf(rows, "fin.tx:T1"); err == nil && state == reconcile.FreezeCleared {
			t.Errorf("%s: the freeze was read as cleared", name)
		}
	}
}

func TestAFreezeSetFromAnotherWriterThanTheTrustEmitterFreezesNothing(t *testing.T) {
	forged := freezeSetRow(1, "recev_S1", "fin.tx:T1")
	forged.WrittenBy = "core-edge"
	if state, err := freezeStateOf([]chain.Row{forged}, "fin.tx:T1"); err == nil && state == reconcile.FreezeRecorded {
		t.Fatal("a SET from another writer was read as a freeze")
	}
}

// freezeStateOf is the recorded state of the target's freeze rows as the union reads them (A831).
func freezeStateOf(rows []chain.Row, target string) (reconcile.RecordedFreeze, error) {
	v, err := freezeViewOf(rows, target)
	if err != nil {
		return reconcile.FreezeUnknown, err
	}
	return v.State(), nil
}
