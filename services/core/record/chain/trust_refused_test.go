package chain

import "testing"

// TRU-14; A205 (Q4), A1136 (Interim); REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; AGENT-15: a Trust refusal is a Record event of its own type, TRUST_REFUSED, written by Trust (core-trust) at the
// record-event.v4 minor that last changed its payload (4.14, A2285). The test runs no database: the writer's own checks, before any statement, decide it.
func TestATrustRefusalIsAppendedAsItsOwnEventTypeByTrust(t *testing.T) {
	ev := Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-trust", Actor: "core-trust", EventType: "TRUST_REFUSED",
		ObjectRef: "dec_synth0001", SchemaVersion: "4.14"}
	if err := validate(ev); err != nil {
		t.Fatalf("the writer refuses a Trust refusal (field %q): %v", InvalidField(err), err)
	}
	if err := checkVersion(ev); err != nil {
		t.Fatalf("the writer refuses a Trust refusal at its minor: %v", err)
	}
	if !eventTypesV4["TRUST_REFUSED"] || eventTypes["TRUST_REFUSED"] {
		t.Fatal("TRUST_REFUSED is a type of record-event.v4 only (a minor of v4, never a v3 type)")
	}
}
