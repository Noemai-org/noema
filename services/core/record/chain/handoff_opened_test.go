package chain

import "testing"

func handoffOpened() Event {
	return Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "admin", Actor: "operator:op_synth_7", EventType: "HANDOFF_OPENED",
		ObjectRef: "hof_01SYNTH0001", SchemaVersion: "4.13"}
}

// EXE-18; A1879, A1891; REQ-TRU-010, REQ-AUD-001; INV-12; AGENT-15: an operator's opening of a handoff is a Record event of its own type at the record-event.v4 minor that defines its payload
// (4.13). The test runs no database: the writer's own checks, before any statement, decide it.
func TestAnOpenedHandoffIsAppendedAsItsOwnEventType(t *testing.T) {
	ev := handoffOpened()
	if err := validate(ev); err != nil {
		t.Fatalf("the writer refuses an opened handoff (field %q): %v", InvalidField(err), err)
	}
	if err := checkVersion(ev); err != nil {
		t.Fatalf("the writer refuses an opened handoff at its minor: %v", err)
	}
	if !eventTypesV4["HANDOFF_OPENED"] || eventTypes["HANDOFF_OPENED"] {
		t.Fatal("HANDOFF_OPENED is a type of record-event.v4 only (a minor of v4, never a v3 type)")
	}
}

// A1891, INV-12: the event proves that an authenticated operator opened the item. An event of the type that names a service, an end user or an approver, or that another power writes, would let the
// core move an investigation to ESCALATED with no person, so the writer refuses it before any statement.
func TestOnlyAnOperatorOpensAHandoff(t *testing.T) {
	for name, mutate := range map[string]func(*Event){
		"a service": func(e *Event) { e.Actor = "admin" }, "an operator with no name": func(e *Event) { e.Actor = "operator:" }, "a customer": func(e *Event) { e.Actor = "customer:u_synth_1" }, "an approver": func(e *Event) { e.Actor = "approver:a_synth_1" },
		"an auditor": func(e *Event) { e.Actor = "auditor:a_synth_1" }, "outcome": func(e *Event) { e.WrittenBy = "core-outcome" }, "trust": func(e *Event) { e.WrittenBy = "core-trust" },
		"execution": func(e *Event) { e.WrittenBy = "core-execution" },
	} {
		ev := handoffOpened()
		mutate(&ev)
		if err := validate(ev); err == nil {
			t.Errorf("%s: the writer admits HANDOFF_OPENED written by %q for %q", name, ev.WrittenBy, ev.Actor)
		}
	}
}
