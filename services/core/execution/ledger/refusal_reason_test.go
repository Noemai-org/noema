package ledger_test

// REC-20 (A1154, A1182; REQ-EXE-003, REQ-EXE-010, REQ-AUD-001; INV-03; AGENT-08; record-event.v4 minor 4.5, OD-P-191; SYNTHETIC): both of Execution's refusal paths write one contract-defined reason on the
// Record, at the minor the contract's table gives the event, and the signed body and the column agree. At bind the void is GRANT_VOIDED with refusal_reason and capability_id; at E7 the event is
// REVALIDATION_FAILED with reason and capability_id.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestTheVoidOfATierRefusalAtBindWritesItsReasonAndCapabilityAtMinor45(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Void(ctx(t), g, controller.VoidBindingMismatch, &controller.Refusal{Reason: "CONNECTOR_TIER_INSUFFICIENT", CapabilityID: capab}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND schema_version = '4.5' AND body->>'schema_version' = '4.5' AND payload->>'refusal_reason' = 'CONNECTOR_TIER_INSUFFICIENT'`: 1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND payload->>'capability_id' = '` + capab + `'`:                                                                               1,
		`SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND payload->>'reason' = 'BINDING_MISMATCH' AND payload->>'to_status' = 'VOID' AND body->>'reason' = 'BINDING_MISMATCH'`:       1,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
}

func TestAVoidThatIsNotARefusalCarriesNoRefusalReasonButIsAtMinor45(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Void(ctx(t), g, controller.VoidPolicySuperseded, nil); err != nil {
		t.Fatal(err)
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND schema_version = '4.5' AND NOT (payload::jsonb ? 'refusal_reason') AND NOT (payload::jsonb ? 'capability_id')`); got != 1 {
		t.Fatalf("the plain void: %d events, want 1", got)
	}
}

func TestRevalidationFailedWritesItsReasonAndCapabilityAtMinor45AndNoFreeText(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "CONNECTOR_TIER_INSUFFICIENT", CapabilityID: capab, PolicyVersion: g.PolicyVersion}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND schema_version = '4.5' AND body->>'schema_version' = '4.5' AND payload->>'reason' = 'CONNECTOR_TIER_INSUFFICIENT' AND payload->>'capability_id' = '` + capab + `' AND payload->>'policy_version' = '` + g.PolicyVersion + `'`: 1,
		`SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload::jsonb ? 'detail'`: 0,
	} {
		if got := w.count(t, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	verifyChain(t, w)
}
