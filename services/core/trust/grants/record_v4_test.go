package grants_test

// OUT-04 (A2315, ruling of 29 Dec 2026): a Decision Record v4 is signed with the grant keys over its own domain label, noema/decision-record/v4, one 0x00 byte and the JCS form of the
// record without sig.value (sig.key_id kept). A signature made under another version's label never verifies as v4's, and a v4 signature never verifies as another version's
// (REQ-TRU-001, REQ-SEC-005, AGENT-15). Every key, ID and value here is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func recordV4(t *testing.T, name string) contracts.DecisionRecordV4 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v4/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV4
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestADecisionRecordV4IsSignedAndVerifiedUnderItsOwnLabel(t *testing.T) {
	k := keys(t)
	for _, name := range []string{"allow_without_new_members.json", "allow_all_ten_members.json", "escalate_evaluation_failed.json", "reject_capability_mode_not_set.json"} {
		r := recordV4(t, name)
		sig, err := k.SignRecordV4(r)
		if err != nil || sig.KeyId != "trust.ed25519.2" || sig.Value == "" {
			t.Fatalf("%s: sign: %+v %v", name, sig, err)
		}
		r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
		if err := k.VerifyRecordV4(r); err != nil {
			t.Fatalf("%s: a record signed by the active key does not verify: %v", name, err)
		}
		if !k.VerifyBytes(sig, underLabel("noema/decision-record/v4", signedBody(t, r, sig.KeyId))) {
			t.Fatalf("%s: the signature is not over label noema/decision-record/v4, a 0x00 byte and the JCS bytes with the key_id", name)
		}
		for _, other := range []string{"noema/decision-record/v2", "noema/decision-record/v3"} {
			if k.VerifyBytes(sig, underLabel(other, signedBody(t, r, sig.KeyId))) {
				t.Fatalf("%s: a v4 signature verifies under %s", name, other)
			}
		}
	}
}

func TestAV4RecordIsRefusedWhenAnyMemberChangesAfterSigning(t *testing.T) {
	k := keys(t)
	r := recordV4(t, "escalate_evaluation_failed.json")
	sig, err := k.SignRecordV4(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	tampered := r
	tampered.PackVersion = r.PackVersion + "x"
	if err := k.VerifyRecordV4(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed pack_version verified: %v", err)
	}
	tampered = r
	tampered.Outcome = contracts.EnumsV6DecisionOutcomeALLOW
	if err := k.VerifyRecordV4(tampered); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed outcome verified: %v", err)
	}
}

func TestOnlyContractMajorFourIsSignedAsV4(t *testing.T) {
	k := keys(t)
	r := recordV4(t, "escalate_evaluation_failed.json")
	r.SchemaVersion = "3.0"
	if _, err := k.SignRecordV4(r); !errors.Is(err, grants.ErrRecordVersion) {
		t.Fatalf("a major 3 record was signed as v4: %v", err)
	}
	r = recordV4(t, "escalate_evaluation_failed.json")
	r.IntentId = ""
	if _, err := k.SignRecordV4(r); !errors.Is(err, grants.ErrRecordIncomplete) {
		t.Fatalf("a record with no intent was signed: %v", err)
	}
}

func TestAV4RecordIsRefusedOutsideItsWindow(t *testing.T) {
	k := keys(t)
	r := recordV4(t, "allow_without_new_members.json")
	sig, _ := k.SignRecordV4(r)
	r.Sig = contracts.CommonV2Sig{KeyId: sig.KeyId, Value: sig.Value}
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	if err := k.VerifyRecordV4At(r, issued.Add(-time.Second)); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("before issued_at: %v", err)
	}
	if err := k.VerifyRecordV4At(r, expires); !errors.Is(err, grants.ErrRecordExpired) {
		t.Fatalf("at expires_at: %v", err)
	}
	if err := k.VerifyRecordV4At(r, issued); err != nil {
		t.Fatalf("at issued_at: %v", err)
	}
}
