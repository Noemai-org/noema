package chain

import "testing"

func connectionChanged() Event {
	return Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-edge", Actor: StoredKind(KindEndUser) + ":usr_synth_1", EventType: "CONNECTION_CHANGED",
		ObjectRef: "cnx_synth0001", SchemaVersion: "4.20"}
}

// PGE-02, design v3.4 8.3D; REQ-AUD-001, REQ-PGE-003; INV-12; AGENT-15: a change to an agent's connection is a Record event of its own type at the record-event.v4 minor that defines its payload
// (4.20). No database: the writer's own checks, before any statement, decide it.
func TestAConnectionChangeIsAppendedAsItsOwnEventType(t *testing.T) {
	ev := connectionChanged()
	if err := validate(ev); err != nil {
		t.Fatalf("the writer refuses a connection change (field %q): %v", InvalidField(err), err)
	}
	if err := checkVersion(ev); err != nil {
		t.Fatalf("the writer refuses a connection change at its minor: %v", err)
	}
	if !eventTypesV4["CONNECTION_CHANGED"] || eventTypes["CONNECTION_CHANGED"] {
		t.Fatal("CONNECTION_CHANGED is a type of record-event.v4 only (a minor of v4, never a v3 type)")
	}
}

// INV-12: the person's own step is written by the edge for the person who signed in, and a step of the service (a failure, a key change) is written by the edge as itself. No other power writes the
// type, and no administrator, operator or agent is named as the person: the person never comes from the agent or the console.
func TestOnlyTheEdgeWritesAConnectionChange(t *testing.T) {
	for name, mutate := range map[string]func(*Event){
		"trust": func(e *Event) { e.WrittenBy = "core-trust" }, "execution": func(e *Event) { e.WrittenBy = "core-execution" }, "outcome": func(e *Event) { e.WrittenBy = "core-outcome" },
		"admin": func(e *Event) { e.WrittenBy = "admin" }, "an operator": func(e *Event) { e.Actor = "operator:op_synth_7" }, "an agent": func(e *Event) { e.Actor = "agent:ag_synth_1" },
		"an end user with no name": func(e *Event) { e.Actor = StoredKind(KindEndUser) + ":" },
	} {
		ev := connectionChanged()
		mutate(&ev)
		if err := validate(ev); err == nil {
			t.Errorf("%s: the writer admits CONNECTION_CHANGED written by %q for %q", name, ev.WrittenBy, ev.Actor)
		}
	}
	ev := connectionChanged()
	ev.Actor = "core-edge"
	if err := validate(ev); err != nil {
		t.Errorf("a step of the service is refused: %v", err)
	}
}
