package grants_test

// TRU-14 (A2381, A2410): a Decision Record v5 is signed with the grant keys over its own domain label, noema/decision-record/v5, one 0x00 byte and the JCS form of the
// record without sig.value (sig.key_id kept). A signature made under another version's label never verifies as v5's, and a v5 signature never verifies as another version's
// (REQ-TRU-001, REQ-SEC-005, AGENT-15). Every key, ID and value here is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func recordV5(t *testing.T, name string) contracts.DecisionRecordV5 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v5/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV5
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestADecisionRecordV5IsSignedAndVerifiedUnderItsOwnLabel(t *testing.T) {
	k := keys(t)
	for _, name := range []string{"allow_without_new_members.json", "allow_all_ten_members.json", "escalate_evaluation_failed.json", "reject_capability_mode_not_set.json"} {
		r := recordV5(t, name)
		sig, err := k.SignRecordV5(r)
		if err != nil || sig.KeyId != "trust.ed25519.2" || sig.Value == "" {
			t.Fatalf("%s: sign: %+v %v", name, sig, err)
		}
		r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
		if err := k.VerifyRecordV5(r); err != nil {
			t.Fatalf("%s: a record signed by the active key does not verify: %v", name, err)
		}
		if !k.VerifyBytes(sig, underLabel("noema/decision-record/v5", signedBody(t, r, sig.KeyId))) {
			t.Fatalf("%s: the signature is not over label noema/decision-record/v5, a 0x00 byte and the JCS bytes with the key_id", name)
		}
		for _, other := range []string{"noema/decision-record/v2", "noema/decision-record/v3", "noema/decision-record/v4"} {
			if k.VerifyBytes(sig, underLabel(other, signedBody(t, r, sig.KeyId))) {
				t.Fatalf("%s: a v5 signature verifies under %s", name, other)
			}
		}
	}
}

func TestAV5RecordIsRefusedWhenAnyMemberChangesAfterSigning(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "escalate_evaluation_failed.json")
	sig, err := k.SignRecordV5(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	tampered := r
	tampered.PackVersion = r.PackVersion + "x"
	if err := k.VerifyRecordV5(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed pack_version verified: %v", err)
	}
	tampered = r
	tampered.Outcome = contracts.EnumsV7DecisionOutcomeALLOW
	if err := k.VerifyRecordV5(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed outcome verified: %v", err)
	}
}

func TestOnlyContractMajorFiveIsSignedAsV5(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "escalate_evaluation_failed.json")
	r.SchemaVersion = "4.0"
	if _, err := k.SignRecordV5(r); !errors.Is(err, grants.ErrRecordVersion) {
		t.Fatalf("a major 4 record was signed as v5: %v", err)
	}
	r = recordV5(t, "escalate_evaluation_failed.json")
	r.IntentId = ""
	if _, err := k.SignRecordV5(r); !errors.Is(err, grants.ErrRecordIncomplete) {
		t.Fatalf("a record with no intent was signed: %v", err)
	}
}

func TestAV5RecordIsRefusedOutsideItsWindow(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "allow_without_new_members.json")
	sig, _ := k.SignRecordV5(r)
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err := k.VerifyRecordV5At(r, issued.Add(-time.Second)); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("before issued_at: %v", err)
	}
	if err := k.VerifyRecordV5At(r, expires); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("at expires_at: %v", err)
	}
	if err := k.VerifyRecordV5At(r, issued); err != nil {
		t.Fatalf("at issued_at: %v", err)
	}
}

// A record that names CAPABILITY_NOT_ENABLED (ESCALATE) or SECURITY_SIGNAL is a v5 record, and it signs and verifies like the others (TRU-14, A2410).
func TestAV5RecordThatNamesCapabilityNotEnabledIsSignedAndVerified(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "escalate_capability_not_enabled.json")
	sig, err := k.SignRecordV5(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	if err := k.VerifyRecordV5(r); err != nil {
		t.Fatalf("a signed v5 record that names CAPABILITY_NOT_ENABLED did not verify: %v", err)
	}
}

// A Decision Record v5 is signed with a context, as v4 is: the signing call takes the caller's context first (SEC-21-2), and a context that has ended signs nothing.
func TestSignRecordV5TakesTheCallersContextFirst(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "escalate_capability_not_enabled.json")
	sig, err := grants.SignRecordV5(context.Background(), k.Ring, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	if err := k.VerifyRecordV5(r); err != nil {
		t.Fatalf("a record signed with a context did not verify: %v", err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := grants.SignRecordV5(ended, k.Ring, recordV5(t, "escalate_capability_not_enabled.json")); err == nil {
		t.Fatal("a record was signed under a context that had ended")
	}
}
