package signing_test

// A1680 (BEN-39 P1d; REQ-AUD-006; INV-10, INV-11; DEC-2026-11-01 D6): record-event.v6, the new record major, is signed under its own domain label,
// "noema/record-event/v6\n", the existing record-event tag with the major. A body of every other version (3.x, 4.x, 5.x, or none) is signed under the
// existing tag "noema/record-event/v1\n" byte for byte as before, so every stored v3, v4 and v5 row still verifies. SYNTHETIC keys and bodies (AGENT-25).

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const (
	existingRecordLabel = "noema/record-event/v1\n"
	v6RecordLabel       = "noema/record-event/v6\n"
)

func recordBody(version string) map[string]any {
	b := map[string]any{"tenant_id": "ten_synth01", "event_id": "recev_synth01", "seq": int64(1), "event_type": "GRANT_SPENT", "written_by": "core-execution"}
	if version != "" {
		b["schema_version"] = version
	}
	return b
}

func TestAV6RecordEventIsSignedUnderItsOwnLabel(t *testing.T) {
	r, _ := ring(t, 1)
	for _, v := range []string{"6.0", "6.1", "6.12"} {
		_, sigHex, jcs, err := r.SignRecordEvent(context.Background(), recordBody(v))
		if err != nil {
			t.Fatal(err)
		}
		sig, _ := hex.DecodeString(sigHex)
		if !ed25519.Verify(publicOf(1), append([]byte(v6RecordLabel), jcs...), sig) {
			t.Errorf("%s: the signature does not verify under the v6 label", v)
		}
		if ed25519.Verify(publicOf(1), append([]byte(existingRecordLabel), jcs...), sig) {
			t.Errorf("%s: a v6 event verifies under the existing label", v)
		}
	}
}

func TestEveryOtherRecordEventIsSignedUnderTheExistingLabelByteForByte(t *testing.T) {
	r, _ := ring(t, 1)
	priv := ed25519.NewKeyFromSeed(syntheticSeed(1))
	for _, v := range []string{"3.0", "4.0", "4.6", "5.0", ""} {
		_, sigHex, jcs, err := r.SignRecordEvent(context.Background(), recordBody(v))
		if err != nil {
			t.Fatal(err)
		}
		canon, err := crypto.CanonicalJSON(recordBody(v))
		if err != nil {
			t.Fatal(err)
		}
		if want := hex.EncodeToString(ed25519.Sign(priv, append([]byte(existingRecordLabel), canon...))); sigHex != want || string(jcs) != string(canon) {
			t.Errorf("%q: the signature is not the existing label's signature of the same bytes", v)
		}
	}
}

// The same bytes signed under the two labels give two different signatures, and neither verifies under the other's label.
func TestTheTwoLabelsGiveDifferentSignaturesOverTheSameBytes(t *testing.T) {
	r, _ := ring(t, 1)
	_, sig6, jcs, err := r.SignRecordEvent(context.Background(), recordBody("6.0"))
	if err != nil {
		t.Fatal(err)
	}
	priv := ed25519.NewKeyFromSeed(syntheticSeed(1))
	if sigOld := hex.EncodeToString(ed25519.Sign(priv, append([]byte(existingRecordLabel), jcs...))); sigOld == sig6 {
		t.Fatal("a v6 event's signature equals the existing label's signature of the same bytes")
	}
}
