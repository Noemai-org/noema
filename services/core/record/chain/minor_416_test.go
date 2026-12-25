package chain

import (
	"testing"
)

// record-event.v4 minor 4.16 (TRU-RELEASE-2c; A2135; REQ-SEC-001, REQ-AUD-001; AGENT-15): the SecurityKind PRINCIPAL_REFUSED is a kind of record-event.v4 and v6 and not of "3.0", so a stored event of the
// older schema never has to verify a value it does not list. SYNTHETIC data only.
func TestThePrincipalRefusedKindNeedsVersion4(t *testing.T) {
	ev := Event{TenantID: "ten_synth01", CorrelationID: "corr_synth01", WrittenBy: "core-trust", Actor: "core-trust", EventType: "SECURITY_EVENT", ObjectRef: "ses_0123456789abcdef0123456789abcdef", Kind: "PRINCIPAL_REFUSED"}
	if err := validate(ev); err != nil {
		t.Fatalf("validate: %v", err)
	}
	for version, ok := range map[string]bool{"": false, "3.0": false, "4.14": false, "4.15": false, "4.16": true, "6.0": true, "5.0": false} {
		ev.SchemaVersion = version
		if err := checkVersion(ev); (err == nil) != ok {
			t.Errorf("PRINCIPAL_REFUSED at %q: %v, want admitted %v", version, err, ok)
		}
	}
}
