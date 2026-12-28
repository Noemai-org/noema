package recorder_test

// A2285 (REQ-TRU-017, REQ-TRU-001, REQ-AUD-001; INV-03, INV-25; AGENT-15; SYNTHETIC): the refusal of a write whose capability has no mode setting is on the Record with its closed reason: the signed Decision
// Record and its DECISION_MADE, in one transaction, and no grant.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func modeNotSet(t *testing.T, b *decide.BasisBuilder) decide.Decision {
	t.Helper()
	reason, err := decide.Core("CAPABILITY_MODE_NOT_SET")
	if err != nil {
		t.Fatalf("Trust has no closed reason for a capability with no mode setting: %v", err)
	}
	d, err := resolved(t).Reject(pass, reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestA2285TheRefusalOfACapabilityWithNoModeIsOnTheRecord(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, request(t, modeNotSet(t, b), b), true); err != nil {
		t.Fatal(err)
	}
	var version, outcome, reasons, payload string
	if err := w.admin.QueryRow(ctx(t), `SELECT d.json ->> 'schema_version', d.outcome, d.json ->> 'reason_codes', e.payload ->> 'reason_codes' FROM decision_record d
		JOIN record_event e ON e.object_ref = d.decision_id AND e.event_type = 'DECISION_MADE' WHERE d.outcome = 'REJECT'`).Scan(&version, &outcome, &reasons, &payload); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{"the Decision Record": reasons, "DECISION_MADE": payload} {
		var got []string
		if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got) != 1 || got[0] != "CAPABILITY_MODE_NOT_SET" {
			t.Errorf("%s says %s (%v), want the one closed reason", name, raw, err)
		}
	}
	if version != "2.1" { // the minor that added the code (AGENT-15)
		t.Errorf("the record says decision-record %s, want 2.1", version)
	}
	for _, q := range []string{`SELECT count(*) FROM decision_grant`, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_ISSUED'`} {
		if n := w.count(t, q); n != 0 {
			t.Errorf("%s: %d", q, n)
		}
	}
}

// Every other record keeps the version it had: the minor names what a record carries.
func TestA2285ARecordWithoutTheNewReasonKeepsItsVersion(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatal(err)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record WHERE outcome = 'REJECT' AND json ->> 'schema_version' = '2.0'`); n != 1 {
		t.Errorf("%d records at 2.0, want the one", n)
	}
}
