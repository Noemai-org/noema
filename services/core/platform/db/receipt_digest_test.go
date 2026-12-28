package db_test

// SEC-24 (A2130, A2014, A2016; REQ-SEC-005, REQ-AUD-006, REQ-EXE-004; INV-04, INV-27; AGENT-15): the in-database signature check of a receipt gains the fixed-size digest form through a new migration
// (0013 is not edited). A receipt of schema_version major 2 is signed over `noema/receipt/v1+sha256`, a newline and the SHA-256 of its JCS form, and a receipt of major 1 is signed as it always was; a
// signature of one form never verifies as the other. These tests need the pgsodium extension (see sig_test.go: a cluster without it fails them, there is no skip). SYNTHETIC keys, generated in the test.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const (
	receiptDigestTag = "noema/receipt/v1+sha256\n"
	formFull         = "full"
	formDigest       = "digest"
)

// callOf is receipt_insert's argument list for r written as the given schema_version and signed in the given form by keyID.
func (w *sigWorld) callOf(t *testing.T, r receipt, keyID, version, form string) []any {
	t.Helper()
	return w.callWith(t, r, keyID, version, func(jcs []byte) []byte {
		if form == formDigest {
			sum := sha256.Sum256(jcs)
			return append([]byte(receiptDigestTag), sum[:]...)
		}
		return append([]byte(receiptTag), jcs...)
	})
}

// callWith is callOf with the signed message chosen by msgOf from the JCS bytes of the document.
func (w *sigWorld) callWith(t *testing.T, r receipt, keyID, version string, msgOf func(jcs []byte) []byte) []any {
	t.Helper()
	doc := r.doc()
	doc["schema_version"] = version
	jcs, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	sig := hex.EncodeToString(ed25519.Sign(w.keys[keyID], msgOf(jcs)))
	withSig := map[string]any{}
	for k, v := range doc {
		withSig[k] = v
	}
	withSig["sig"] = map[string]any{"key_id": keyID, "value": sig}
	body, err := crypto.CanonicalJSON(withSig)
	if err != nil {
		t.Fatal(err)
	}
	var ack *string
	if r.ack != "" {
		a := r.ack
		ack = &a
	}
	return []any{r.id, r.tenant, r.grant, int64(r.attempt), r.idk, r.action, r.state, r.raw, ack, r.dispatched, string(body), keyID, sig, jcs, r.dispatched}
}

// A receipt of major 2 signed in the digest form is stored; so is a receipt of major 1 in the full form, as before.
func TestAReceiptOfMajorTwoIsStoredWhenSignedInTheDigestForm(t *testing.T) {
	w := newSigWorld(t)
	k1 := w.register(t, "core-execution", 1)
	if err := w.insertAs(t, "execution_rw", w.callOf(t, goodReceipt(), k1, "2.0", formDigest)); err != nil {
		t.Fatalf("a genuine major 2 receipt in the digest form was refused: %v", err)
	}
	spend(t, w.pool, "ten_a", "grt_2", "n2", "idk_v1_b", 1)
	old := goodReceipt()
	old.id, old.grant, old.idk = "rcp_2", "grt_2", "idk_v1_b"
	if err := w.insertAs(t, "execution_rw", w.callOf(t, old, k1, "1.0", formFull)); err != nil {
		t.Fatalf("a genuine major 1 receipt in the full form was refused: %v", err)
	}
	if w.receipts(t) != 2 {
		t.Fatalf("receipts = %d, want 2", w.receipts(t))
	}
}

// The form follows the signed document's own schema_version, so neither form can stand in for the other: a major 2 receipt in the full form, a major 1 receipt in the digest form, a signature of
// another key and one over a different document are refused (NS001), and nothing is stored.
func TestAReceiptSignedInTheWrongFormOrByAStrangerIsRefused(t *testing.T) {
	w := newSigWorld(t)
	k1 := w.register(t, "core-execution", 1)
	stranger := newKey(t)
	w.keys["core-execution.ed25519.9"] = stranger
	for name, args := range map[string][]any{
		"major 2 in the full form":    w.callOf(t, goodReceipt(), k1, "2.0", formFull),
		"major 1 in the digest form":  w.callOf(t, goodReceipt(), k1, "1.0", formDigest),
		"major 2.7 in the full form":  w.callOf(t, goodReceipt(), k1, "2.7", formFull),
		"major 3 in the digest form":  w.callOf(t, goodReceipt(), k1, "3.0", formDigest),
		"a stranger's key, digest":    w.callOf(t, goodReceipt(), "core-execution.ed25519.9", "2.0", formDigest),
		"digest of other bytes":       digestOfOther(t, w, k1),
		"the digest message, no hash": rawDigestMessage(t, w, k1),
	} {
		wantCode(t, w.insertAs(t, "execution_rw", args), ns001, name)
	}
	if w.receipts(t) != 0 {
		t.Fatalf("%d receipts stored after only refused inserts", w.receipts(t))
	}
}

// digestOfOther signs the digest of a different document and stores the genuine one's bytes.
func digestOfOther(t *testing.T, w *sigWorld, keyID string) []any {
	t.Helper()
	other := goodReceipt()
	other.ack = "CASE-OTHER"
	otherJCS, err := crypto.CanonicalJSON(func() map[string]any { d := other.doc(); d["schema_version"] = "2.0"; return d }())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(otherJCS)
	return w.callWith(t, goodReceipt(), keyID, "2.0", func([]byte) []byte { return append([]byte(receiptDigestTag), sum[:]...) })
}

// rawDigestMessage signs the label and the JCS bytes themselves under the digest label, not their hash.
func rawDigestMessage(t *testing.T, w *sigWorld, keyID string) []any {
	t.Helper()
	return w.callWith(t, goodReceipt(), keyID, "2.0", func(jcs []byte) []byte { return append([]byte(receiptDigestTag), jcs...) })
}

// The signed message the trigger checks is chosen by one function from the document's own schema_version, and it is testable without a signature: a major 2 document is checked over the digest
// label, a newline and the SHA-256 of its bytes; a major 1 document is checked over the full tag and the bytes, as migration 0013 did; any other version is refused (NS001), so that a signature of one
// form never verifies as the other (EL on noema#1835: a version that is neither used to fall through to the full form).
func TestTheReceiptMessageIsChosenByTheDocumentsSchemaVersion(t *testing.T) {
	w := newSigWorld(t)
	jcs := []byte(`{"schema_version":"2.0","receipt_id":"rcp_1"}`)
	sum := sha256.Sum256(jcs)
	for version, want := range map[string][]byte{
		"2.0":  append([]byte(receiptDigestTag), sum[:]...),
		"2.14": append([]byte(receiptDigestTag), sum[:]...),
		"1.0":  append([]byte(receiptTag), jcs...),
		"1.23": append([]byte(receiptTag), jcs...),
	} {
		var got []byte
		if err := w.pool.QueryRow(ctx(t), `SELECT noema_sig.receipt_message($1, $2)`, version, jcs).Scan(&got); err != nil {
			t.Fatalf("version %q: %v", version, err)
		}
		if hex.EncodeToString(got) != hex.EncodeToString(want) {
			t.Errorf("version %q: the message is %x, want %x", version, got, want)
		}
	}
	for _, version := range []string{"3.0", "20.0", "2", "1", "", "0.0", "2.", ".0", "2.x", "v2.0", " 2.0", "2.0 ", "2.0.1", "02.0", "1.0\n"} {
		var got []byte
		err := w.pool.QueryRow(ctx(t), `SELECT noema_sig.receipt_message($1, $2)`, version, jcs).Scan(&got)
		wantCode(t, err, ns001, "version "+version)
	}
	var nullVersion []byte
	wantCode(t, w.pool.QueryRow(ctx(t), `SELECT noema_sig.receipt_message(NULL, $1)`, jcs).Scan(&nullVersion), ns001, "a NULL version")
	var digestLen int
	if err := w.pool.QueryRow(ctx(t), `SELECT octet_length(noema_sig.receipt_message('2.0', $1))`, make([]byte, 1<<20)).Scan(&digestLen); err != nil || digestLen != len(receiptDigestTag)+32 {
		t.Errorf("the digest form's message for a 1 MiB document is %d bytes (%v), want %d", digestLen, err, len(receiptDigestTag)+32)
	}
}
