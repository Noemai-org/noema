package ledger_test

// REC-20 (A1154, A1182; REQ-EXE-003, REQ-EXE-010, REQ-AUD-001; INV-03; AGENT-08; record-event.v4 minor 4.5, OD-P-191; SYNTHETIC): both of Execution's refusal paths write one contract-defined reason on the
// Record, at the minor the contract's table gives the event, and the signed body and the column agree. At bind the void is GRANT_VOIDED with refusal_reason and capability_id; at E7 the event is
// REVALIDATION_FAILED with reason and capability_id.

import (
	"regexp"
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

// A1193(a): every 4.5 writer sets capability_id on the two events that carry one. The refusal paths are the writers (the controller names the step's capability on both); a REVALIDATION_FAILED the
// ledger is asked to write without one is a writer's defect, so the ledger refuses it and nothing is recorded.
func TestTheLedgerRefusesARevalidationFailureWithNoCapabilityOrNoReason(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	for name, e := range map[string]controller.Event{
		"no capability": {Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE"},
		"no reason":     {Type: "REVALIDATION_FAILED", GrantID: g.GrantID, CapabilityID: capab},
	} {
		if err := w.led.Append(ctx(t), tenant, e); err == nil {
			t.Errorf("%s: the ledger wrote the event", name)
		}
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED'`); got != 0 {
		t.Fatalf("%d REVALIDATION_FAILED events, want 0", got)
	}
}

// A1193(c), A1202: the changed fact is written as a name and never as a value. A name the contract's pattern does not admit is not written as the member (the refusal itself still is).
func TestARevalidationFailureWritesTheChangedFactKindNameAndNeverAValue(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE", CapabilityID: capab, ChangedFact: "case_version"}); err != nil {
		t.Fatal(err)
	}
	if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND schema_version = '4.5' AND payload->>'changed_fact' = 'case_version' AND payload->>'reason' = 'EVIDENCE_STALE'`); got != 1 {
		t.Fatalf("the named fact: %d events, want 1", got)
	}
	verifyChain(t, w)
}

func TestAChangedFactThatIsAValueIsNotWrittenAsTheMember(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z][a-z_.]{0,63}$`) // A1207 (3): no digit at all
	for _, value := range []string{"1234", "250000.00", "NGN 5000", "0123456789", "****1234", "Case_Version", "case version", "acct_4521", "case_version_2", "a1", "balance is 5000", "", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		w := newWorld(t)
		g := w.issue(t, 1)
		if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "REVALIDATION_FAILED", GrantID: g.GrantID, Reason: "EVIDENCE_STALE", CapabilityID: capab, ChangedFact: value}); err != nil {
			t.Fatalf("%q: the refusal must still be recorded: %v", value, err)
		}
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload::jsonb ? 'changed_fact'`); got != 0 {
			t.Errorf("%q: written as the member, %d events", value, got)
		}
		if got := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND payload->>'reason' = 'EVIDENCE_STALE'`); got != 1 {
			t.Errorf("%q: the refusal itself: %d events, want 1", value, got)
		}
	}
	if pattern.MatchString("1234") || pattern.MatchString("NGN 5000") || pattern.MatchString("acct_4521") {
		t.Fatal("the pattern of A1202 admits a value")
	}
}
