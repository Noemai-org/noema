package receiptsig_test

// SEC-24 (A2130, A2016; REQ-AUD-006, REQ-SEC-005; INV-04): Outcome verifies a receipt in the form its own schema_version names, with core-execution's public key only. A receipt of major 2 is signed over
// `noema/receipt/v1+sha256`, a newline and the SHA-256 of its bytes; a signature of the other form is INVALID, in each direction. Keys are generated for the run and are SYNTHETIC (AGENT-25).

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func TestAReceiptIsCheckedInTheFormOfItsOwnVersion(t *testing.T) {
	for _, tc := range []struct {
		version string
		digest  bool // the form the receipt is signed in
		want    verifier.Authenticity
	}{
		{"1.0", false, verifier.AuthValid}, {"2.0", true, verifier.AuthValid}, {"2.9", true, verifier.AuthValid},
		{"2.0", false, verifier.AuthInvalid}, {"1.0", true, verifier.AuthInvalid}, {"3.0", true, verifier.AuthInvalid},
	} {
		f := newFixture(t)
		f.doc["schema_version"] = tc.version
		jcs, err := crypto.CanonicalJSON(f.doc)
		if err != nil {
			t.Fatal(err)
		}
		msg := append([]byte(tagRecpt), jcs...)
		if tc.digest {
			sum := sha256.Sum256(jcs)
			msg = append([]byte("noema/receipt/v1+sha256\n"), sum[:]...)
		}
		r := f.receipt(t, keyID, ed25519.Sign(f.priv, msg))
		got, err := f.checker(receiptsig.Active).Check(context.Background(), r)
		if err != nil || got != tc.want {
			t.Errorf("version %s, digest form %v: %v %v, want %v", tc.version, tc.digest, got, err, tc.want)
		}
	}
}
