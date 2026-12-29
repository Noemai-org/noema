package signing_test

// SEC-24 step 2 (A2016; REQ-SEC-005, REQ-EXE-001, REQ-VER-001; INV-03; SYNTHETIC keys, AGENT-25): the digest tags of a receipt and a verdict. The Signer is handed a fixed-size message however large the
// document is, the signature verifies under the digest tag only, and the full tags still verify what they signed.

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

type lenSigner struct {
	ctxSigner
	lens *[]int
}

func (l lenSigner) Sign(ctx context.Context, msg []byte) (string, error) {
	*l.lens = append(*l.lens, len(msg))
	return l.ctxSigner.Sign(ctx, msg)
}

func TestADigestTagGivesTheSignerAFixedSizeMessage(t *testing.T) {
	var lens []int
	var seen context.Context
	var calls int
	s := lenSigner{ctxSigner: ctxSigner{id: "core-execution.ed25519.1", seen: &seen, calls: &calls}, lens: &lens}
	small := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1", "external_ack": "a"}
	huge := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1", "external_ack": strings.Repeat("a", 1<<20)}
	for _, d := range []map[string]any{small, huge} {
		if _, err := signing.SignWith(context.Background(), s, signing.ReceiptDigestTag, d); err != nil {
			t.Fatal(err)
		}
	}
	if len(lens) != 2 || lens[0] != lens[1] || lens[0] > 128 {
		t.Fatalf("message sizes handed to the Signer: %v; want two equal sizes under 128 bytes", lens)
	}
	lens = nil
	if _, err := signing.SignWith(context.Background(), s, signing.ReceiptTag, huge); err != nil {
		t.Fatal(err)
	}
	if lens[0] < 1<<20 {
		t.Fatalf("the full tag sent %d bytes for a 1 MiB document", lens[0])
	}
}

func TestADigestTagSignatureVerifiesOnlyUnderItsOwnTag(t *testing.T) {
	exe := ringOf(t, "core-execution", 1)
	pub := exe.PublicKeys()["core-execution.ed25519.1"]
	doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1", "external_ack": strings.Repeat("a", 100000)}
	s, err := exe.Sign(context.Background(), signing.ReceiptDigestTag, doc)
	if err != nil {
		t.Fatal(err)
	}
	if !signing.Verify(pub, signing.ReceiptDigestTag, s.SignedJCS, s.Value) {
		t.Fatal("a digest-tag receipt does not verify")
	}
	if signing.Verify(pub, signing.ReceiptTag, s.SignedJCS, s.Value) {
		t.Fatal("a digest-tag signature verified under the full tag")
	}
	full, err := exe.Sign(context.Background(), signing.ReceiptTag, doc)
	if err != nil {
		t.Fatal(err)
	}
	if signing.Verify(pub, signing.ReceiptDigestTag, full.SignedJCS, full.Value) || !signing.Verify(pub, signing.ReceiptTag, full.SignedJCS, full.Value) {
		t.Fatal("the full tag's signature must verify under the full tag only")
	}
	if _, err := ringOf(t, "core-trust", 1).Sign(context.Background(), signing.OutcomeVerdictDigestTag, doc); err == nil {
		t.Fatal("a verdict digest tag was signed by an identity that does not own verdicts")
	}
}

// Fold of #1691, #1692, #1777 and #1847 (attack by hand mutant): a receipt in the digest form is core-execution's alone, as the full form is. Dropping ReceiptDigestTag from the owner table let any
// identity's ring sign a digest receipt and no test noticed (REQ-SEC-005, INV-29).
func TestADigestReceiptIsSignedByTheExecutionIdentityAlone(t *testing.T) {
	doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1"}
	for _, id := range []string{"core-trust", "core-outcome", "core-record"} {
		if _, err := ringOf(t, id, 1).Sign(context.Background(), signing.ReceiptDigestTag, doc); err == nil {
			t.Fatalf("%s signed a receipt in the digest form", id)
		}
	}
	if _, err := ringOf(t, "core-execution", 1).Sign(context.Background(), signing.ReceiptDigestTag, doc); err != nil {
		t.Fatalf("core-execution cannot sign its own digest receipt: %v", err)
	}
}
