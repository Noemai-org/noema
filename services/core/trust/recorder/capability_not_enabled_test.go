package recorder_test

// TRU-14, A2381, A2410 (REQ-TRU-001, REQ-TRU-017, REQ-AUD-001; INV-03, INV-25; AGENT-15; SYNTHETIC): a write whose capability the tenant has not enabled is an ESCALATE (HANDOFF) that names
// CAPABILITY_NOT_ENABLED. That code exists from enums.v7, so the record is decision-record.v5: the signed Decision Record (its own label) and its DECISION_MADE, in one transaction, and no grant.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func notEnabled(t *testing.T, b *decide.BasisBuilder) decide.Decision {
	t.Helper()
	reason, err := decide.Core("CAPABILITY_NOT_ENABLED")
	if err != nil {
		t.Fatalf("Trust has no closed reason for a capability the tenant has not enabled: %v", err)
	}
	d, err := resolved(t).Escalate(pass, reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestA2410ACapabilityThatIsNotEnabledIsAV5RecordOnTheRecord(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	res, err := w.write(t, request(t, notEnabled(t, b), b), true)
	if err != nil {
		t.Fatal(err)
	}
	var raw, outcome, payload string
	if err := w.admin.QueryRow(ctx(t), `SELECT d.json::text, d.outcome, e.payload ->> 'reason_codes' FROM decision_record d
		JOIN record_event e ON e.object_ref = d.decision_id AND e.event_type = 'DECISION_MADE' WHERE d.outcome = 'ESCALATE'`).Scan(&raw, &outcome, &payload); err != nil {
		t.Fatal(err)
	}
	var rec contracts.DecisionRecordV5
	if err := rec.UnmarshalJSON([]byte(raw)); err != nil {
		t.Fatalf("the stored record is not a decision-record.v5 document: %v", err)
	}
	if string(rec.SchemaVersion) != "5.0" || rec.Outcome != contracts.EnumsV7DecisionOutcomeESCALATE || len(rec.ReasonCodes) != 1 || string(rec.ReasonCodes[0]) != "CAPABILITY_NOT_ENABLED" {
		t.Errorf("the record says %s %s %v", rec.SchemaVersion, rec.Outcome, rec.ReasonCodes)
	}
	if err := w.keys.VerifyRecordV5(rec); err != nil {
		t.Errorf("the stored v5 record does not verify under its own label: %v", err)
	}
	var got []string
	if err := json.Unmarshal([]byte(payload), &got); err != nil || len(got) != 1 || got[0] != "CAPABILITY_NOT_ENABLED" {
		t.Errorf("DECISION_MADE says %s (%v), want the one closed reason", payload, err)
	}
	if res.DecisionID() != string(rec.DecisionId) {
		t.Errorf("the result names decision %q, the record %q", res.DecisionID(), rec.DecisionId)
	}
	for _, q := range []string{`SELECT count(*) FROM decision_grant`, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_ISSUED'`} {
		if n := w.count(t, q); n != 0 {
			t.Errorf("%s: %d", q, n)
		}
	}
}

// A replay of the same decision is the same record, read back as v5 (the stored-decision path reads the version it was written with).
func TestA2410ASecondWriteOfTheSameDecisionReturnsTheStoredV5Record(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	first, err := w.write(t, request(t, notEnabled(t, b), b), true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.write(t, request(t, notEnabled(t, b), b), true)
	if err != nil {
		t.Fatal(err)
	}
	if first.DecisionID() != again.DecisionID() {
		t.Errorf("the replay wrote decision %q, want the stored %q", again.DecisionID(), first.DecisionID())
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record`); n != 1 {
		t.Errorf("%d records after a replay, want 1", n)
	}
}
