package signing_test

// SEC-24 (A2130, A2016; REQ-SEC-005, REQ-EXE-001, REQ-VER-001; INV-03; AGENT-15): a receipt or a verdict is signed in the form its own schema_version names. Major 2 is the fixed-size digest form
// (execution-receipt.v2, outcome-verdict.v2), every other version the full form it has always had, for a key file and for a signer that calls a service alike. SYNTHETIC keys (AGENT-25).

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

func TestTheTagOfAReceiptAndAVerdictFollowsTheirSchemaVersion(t *testing.T) {
	for version, want := range map[string][2]signing.Tag{
		"1.0":  {signing.ReceiptTag, signing.OutcomeVerdictTag},
		"1.7":  {signing.ReceiptTag, signing.OutcomeVerdictTag},
		"2.0":  {signing.ReceiptDigestTag, signing.OutcomeVerdictDigestTag},
		"2.14": {signing.ReceiptDigestTag, signing.OutcomeVerdictDigestTag},
		"":     {signing.ReceiptTag, signing.OutcomeVerdictTag},
		"20.0": {signing.ReceiptTag, signing.OutcomeVerdictTag},
		"2":    {signing.ReceiptTag, signing.OutcomeVerdictTag},
		"2.x":  {signing.ReceiptTag, signing.OutcomeVerdictTag},
	} {
		if got := signing.ReceiptTagFor(version); got != want[0] {
			t.Errorf("receipt %q: %q, want %q", version, got, want[0])
		}
		if got := signing.OutcomeVerdictTagFor(version); got != want[1] {
			t.Errorf("verdict %q: %q, want %q", version, got, want[1])
		}
	}
}

// seedSigner is a SYNTHETIC signer.Signer of the test's own key: a ring's key signs only through the ring (the key does not sign raw bytes), so the service path is tried with a signer of its own.
type seedSigner struct{ priv ed25519.PrivateKey }

func (s seedSigner) KeyID() string     { return "core-execution.ed25519.1" }
func (s seedSigner) Algorithm() string { return "ed25519" }
func (s seedSigner) Sign(_ context.Context, msg []byte) (string, error) {
	return hex.EncodeToString(ed25519.Sign(s.priv, msg)), nil
}

// A receipt document of major 2 is signed in the digest form and verifies only there; major 1 is signed as it was. Both signers: the key file and the service.
func TestAReceiptIsSignedInTheFormOfItsVersionByBothSigners(t *testing.T) {
	ring := ringOf(t, "core-execution", 1)
	seed := sha256.Sum256([]byte("SYNTHETIC service signer seed (AGENT-25)"))
	own := seedSigner{priv: ed25519.NewKeyFromSeed(seed[:])}
	svc := signing.ServiceSigner{S: own}
	pubs := map[string]ed25519.PublicKey{"ring": ring.PublicKeys()["core-execution.ed25519.1"], "service": own.priv.Public().(ed25519.PublicKey)}
	for name, sign := range map[string]func(context.Context, map[string]any) (string, string, []byte, error){"ring": ring.SignReceipt, "service": svc.SignReceipt} {
		pub := pubs[name]
		for version, tag := range map[string]signing.Tag{"1.0": signing.ReceiptTag, "2.0": signing.ReceiptDigestTag} {
			other := signing.ReceiptTag
			if tag == signing.ReceiptTag {
				other = signing.ReceiptDigestTag
			}
			doc := map[string]any{"schema_version": version, "tenant_id": "ten_aa", "receipt_id": "rcp_1", "external_ack": nil}
			_, sig, jcs, err := sign(context.Background(), doc)
			if err != nil {
				t.Fatalf("%s %s: %v", name, version, err)
			}
			if !signing.Verify(pub, tag, jcs, sig) || signing.Verify(pub, other, jcs, sig) {
				t.Errorf("%s %s: the signature must verify under %q only", name, version, tag)
			}
		}
	}
}
