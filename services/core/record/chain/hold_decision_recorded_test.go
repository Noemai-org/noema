package chain

import "testing"

func holdDecisionRecorded() Event {
	return Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "admin", Actor: "operator:op_synth_7", EventType: "HOLD_DECISION_RECORDED",
		ObjectRef: "hld_synthaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SchemaVersion: "4.19"}
}

// UI-08, O9 of docs#485; REQ-TRU-017, REQ-AUD-001; INV-12; AGENT-15: an operator's decision on a held action is a Record event of its own type at the record-event.v4 minor that defines its payload
// (4.19). The test runs no database: the writer's own checks, before any statement, decide it.
func TestAHeldActionDecisionIsAppendedAsItsOwnEventType(t *testing.T) {
	ev := holdDecisionRecorded()
	if err := validate(ev); err != nil {
		t.Fatalf("the writer refuses a hold decision (field %q): %v", InvalidField(err), err)
	}
	if err := checkVersion(ev); err != nil {
		t.Fatalf("the writer refuses a hold decision at its minor: %v", err)
	}
	if !eventTypesV4["HOLD_DECISION_RECORDED"] || eventTypes["HOLD_DECISION_RECORDED"] {
		t.Fatal("HOLD_DECISION_RECORDED is a type of record-event.v4 only (a minor of v4, never a v3 type)")
	}
}

// O9, INV-12: the event proves that an authenticated operator decided. An event of the type that names a service, an end user, an approver or an agent, or that another power writes, would let the
// core record an override or a refusal with no person, so the writer refuses it before any statement. The requester is not an operator either: maker-checker is the caller's, and this is the floor.
func TestOnlyAnOperatorDecidesAHeldAction(t *testing.T) {
	for name, mutate := range map[string]func(*Event){
		"a service": func(e *Event) { e.Actor = "admin" }, "an operator with no name": func(e *Event) { e.Actor = "operator:" }, "an approver": func(e *Event) { e.Actor = "approver:a_synth_1" },
		"an auditor": func(e *Event) { e.Actor = "auditor:a_synth_1" }, "an agent": func(e *Event) { e.Actor = "agent:ag_synth_1" }, "an end user": func(e *Event) { e.Actor = "end_user:usr_synth1" },
		"outcome": func(e *Event) { e.WrittenBy = "core-outcome" }, "trust": func(e *Event) { e.WrittenBy = "core-trust" }, "execution": func(e *Event) { e.WrittenBy = "core-execution" },
	} {
		ev := holdDecisionRecorded()
		mutate(&ev)
		if err := validate(ev); err == nil {
			t.Errorf("%s: the writer admits HOLD_DECISION_RECORDED written by %q for %q", name, ev.WrittenBy, ev.Actor)
		}
	}
}
