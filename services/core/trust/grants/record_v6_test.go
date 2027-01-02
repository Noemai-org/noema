package grants_test

// TRU-14 (A2381, A2410): a Decision Record v6 is signed with the grant keys over its own domain label, noema/decision-record/v6, one 0x00 byte and the JCS form of the
// record without sig.value (sig.key_id kept). A signature made under another version's label never verifies as v6's, and a v6 signature never verifies as another version's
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

func recordV6(t *testing.T, name string) contracts.DecisionRecordV6 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v6/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV6
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestADecisionRecordV6IsSignedAndVerifiedUnderItsOwnLabel(t *testing.T) {
	k := keys(t)
	for _, name := range []string{"allow_without_new_members.json", "allow_all_ten_members.json", "escalate_evaluation_failed.json", "reject_capability_mode_not_set.json"} {
		r := recordV6(t, name)
		sig, err := k.SignRecordV6(r)
		if err != nil || sig.KeyId != "trust.ed25519.2" || sig.Value == "" {
			t.Fatalf("%s: sign: %+v %v", name, sig, err)
		}
		r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
		if err := k.VerifyRecordV6(r); err != nil {
			t.Fatalf("%s: a record signed by the active key does not verify: %v", name, err)
		}
		if !k.VerifyBytes(sig, underLabel("noema/decision-record/v6", signedBody(t, r, sig.KeyId))) {
			t.Fatalf("%s: the signature is not over label noema/decision-record/v6, a 0x00 byte and the JCS bytes with the key_id", name)
		}
		for _, other := range []string{"noema/decision-record/v2", "noema/decision-record/v3", "noema/decision-record/v4", "noema/decision-record/v5"} {
			if k.VerifyBytes(sig, underLabel(other, signedBody(t, r, sig.KeyId))) {
				t.Fatalf("%s: a v6 signature verifies under %s", name, other)
			}
		}
	}
}

func TestAV6RecordIsRefusedWhenAnyMemberChangesAfterSigning(t *testing.T) {
	k := keys(t)
	r := recordV6(t, "escalate_evaluation_failed.json")
	sig, err := k.SignRecordV6(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	tampered := r
	tampered.PackVersion = r.PackVersion + "x"
	if err := k.VerifyRecordV6(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed pack_version verified: %v", err)
	}
	tampered = r
	tampered.Outcome = contracts.EnumsV8DecisionOutcomeALLOW
	if err := k.VerifyRecordV6(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed outcome verified: %v", err)
	}
}

func TestOnlyContractMajorSixIsSignedAsV6(t *testing.T) {
	k := keys(t)
	r := recordV6(t, "escalate_evaluation_failed.json")
	r.SchemaVersion = "5.0"
	if _, err := k.SignRecordV6(r); !errors.Is(err, grants.ErrRecordVersion) {
		t.Fatalf("a major 5 record was signed as v6: %v", err)
	}
	r = recordV6(t, "escalate_evaluation_failed.json")
	r.IntentId = ""
	if _, err := k.SignRecordV6(r); !errors.Is(err, grants.ErrRecordIncomplete) {
		t.Fatalf("a record with no intent was signed: %v", err)
	}
}

func TestAV6RecordIsRefusedOutsideItsWindow(t *testing.T) {
	k := keys(t)
	r := recordV6(t, "allow_without_new_members.json")
	sig, _ := k.SignRecordV6(r)
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err := k.VerifyRecordV6At(r, issued.Add(-time.Second)); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("before issued_at: %v", err)
	}
	if err := k.VerifyRecordV6At(r, expires); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("at expires_at: %v", err)
	}
	if err := k.VerifyRecordV6At(r, issued); err != nil {
		t.Fatalf("at issued_at: %v", err)
	}
}

// A record that names CAPABILITY_NOT_ENABLED (ESCALATE) or SECURITY_SIGNAL is a v6 record, and it signs and verifies like the others (TRU-14, A2410).
func TestAV6RecordThatNamesCapabilityNotEnabledIsSignedAndVerified(t *testing.T) {
	k := keys(t)
	r := recordV6(t, "escalate_capability_not_enabled.json")
	sig, err := k.SignRecordV6(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	if err := k.VerifyRecordV6(r); err != nil {
		t.Fatalf("a signed v6 record that names CAPABILITY_NOT_ENABLED did not verify: %v", err)
	}
}

// A Decision Record v6 is signed with a context, as v4 is: the signing call takes the caller's context first (SEC-21-2), and a context that has ended signs nothing.
func TestSignRecordV6TakesTheCallersContextFirst(t *testing.T) {
	k := keys(t)
	r := recordV6(t, "escalate_capability_not_enabled.json")
	sig, err := grants.SignRecordV6(context.Background(), k.Ring, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	if err := k.VerifyRecordV6(r); err != nil {
		t.Fatalf("a record signed with a context did not verify: %v", err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := grants.SignRecordV6(ended, k.Ring, recordV6(t, "escalate_capability_not_enabled.json")); err == nil {
		t.Fatal("a record was signed under a context that had ended")
	}
}
