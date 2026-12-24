package intentstore_test

// A1973 (REQ-INP-004, REQ-INT-004; INV-16): an answer is saved only while its investigation is where the answer found it. When a message or a lapse moved it first, neither the events nor the row stand.
// All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

func TestINP01AnAnswerIsNotSavedAfterTheInvestigationMoved(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
		VALUES ($1, 'inv_synth01', 'recev_synth01', $2, 'RECEIVED', 0, 'usr_synth01', 'ops', 'ses_synth01', 'synthetic_idp')`, tenantA, corr1); err != nil {
		t.Fatal(err)
	}
	move := func(state string) {
		if _, err := w.admin.Exec(ctx(t), `UPDATE investigation SET state = $2, state_version = state_version + 1 WHERE correlation_id = $1`, corr1, state); err != nil {
			t.Fatal(err)
		}
	}
	move("INTERPRETING")
	move("AWAITING_CLARIFICATION") // version 2: where the answer found it
	move("INTERPRETING")           // a message took it
	events, rows := w.count("record_event"), w.count("admitted_intent")
	a := admitted(tenantA, "int_01J9X3", 2, corr1)
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr, StateVersion: 2}); !errors.Is(err, intentstore.ErrMoved) {
		t.Errorf("saved after the move: %v; want ErrMoved", err)
	}
	if w.count("record_event") != events || w.count("admitted_intent") != rows {
		t.Errorf("events %d (was %d), rows %d (was %d) after the refusal", w.count("record_event"), events, w.count("admitted_intent"), rows)
	}
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr, StateVersion: 3}); err != nil {
		t.Errorf("the investigation is where the answer found it: %v", err)
	}
}
