package intentstore_test

// A1973 (REQ-INP-004, REQ-INT-004; INV-16): an answer is saved only while its investigation is where the answer found it. When a message or a lapse moved it first, neither the events nor the row stand.
// All data is SYNTHETIC.

import (
	"errors"
	"fmt"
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

// INV-11, REQ-SEC-004: a correlation is not unique across tenants, so the version read is the answer's own tenant's. The table's row-level security is off here: the read names its tenant itself.
func TestINP01TheInvestigationReadIsTheAnswersOwnTenants(t *testing.T) {
	w := newWorld(t)
	s := w.store(tenantA)
	if _, err := w.admin.Exec(ctx(t), `ALTER TABLE investigation DISABLE ROW LEVEL SECURITY`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx(t), actor, admitted(tenantA, "int_01J9X3", 1, corr1)); err != nil {
		t.Fatal(err)
	}
	for i, tenant := range []string{tenantB, tenantA} { // the other tenant's is stored and moved first, so a read of either finds it
		if _, err := w.admin.Exec(ctx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
			VALUES ($1, 'inv_synth0' || $3, 'recev_synth0' || $3, $2, 'RECEIVED', 0, 'usr_synth01', 'ops', 'ses_synth01', 'synthetic_idp')`, tenant, corr1, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
		for _, state := range []string{"INTERPRETING", "AWAITING_CLARIFICATION"}[:2*(1-i)] { // tenant B's is at version 2, tenant A's at 0
			if _, err := w.admin.Exec(ctx(t), `UPDATE investigation SET state = $3, state_version = state_version + 1 WHERE tenant_id = $1 AND correlation_id = $2`, tenant, corr1, state); err != nil {
				t.Fatal(err)
			}
		}
	}
	a := admitted(tenantA, "int_01J9X3", 2, corr1)
	if _, err := s.SaveAnswering(ctx(t), actor, a, intentstore.Answered{ClarificationID: clr, StateVersion: 2}); !errors.Is(err, intentstore.ErrMoved) {
		t.Errorf("another tenant's investigation is at the answer's version and its own is not: %v; want ErrMoved", err)
	}
}
