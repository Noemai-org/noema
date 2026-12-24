package chain

import "testing"

// EXE-13; A1768 (Interim), A1528; REQ-EXE-008, REQ-OPS-002; AGENT-15: a tripwire firing is a Record event of its own type, TRIPWIRE_FIRED, written by Execution (core-execution) at the
// record-event.v4 minor that defines its payload (4.9). Before the contract minor exists the writer refuses the append on the event type: that refusal is what A1528 asks to be shown.
// The test runs no database: the refusal it proves happens in the writer's own checks, before any statement.
func TestATripwireFiringIsAppendedAsItsOwnEventTypeByExecution(t *testing.T) {
	ev := Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-execution", Actor: "core-execution", EventType: "TRIPWIRE_FIRED",
		ObjectRef: "cap_synthapply", SchemaVersion: "4.9"}
	if err := validate(ev); err != nil {
		t.Fatalf("the writer refuses a tripwire firing (field %q): %v", InvalidField(err), err)
	}
	if err := checkVersion(ev); err != nil {
		t.Fatalf("the writer refuses a tripwire firing at its minor: %v", err)
	}
	if !eventTypesV4["TRIPWIRE_FIRED"] || eventTypes["TRIPWIRE_FIRED"] {
		t.Fatal("TRIPWIRE_FIRED is a type of record-event.v4 only (a minor of v4, never a v3 type)")
	}
}
