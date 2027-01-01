package signing_test

// SEC-21-2 (REQ-SEC-005, REQ-AUD-006, REQ-EXE-001, REQ-VER-001; INV-03, INV-29; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). Written before receipts and verdicts are signed through the one Signer
// interface (platform/signer, which trust/grants.Signer is): a key service is a Signer that signs a message and hands out nothing else, so a ring of key files and a key service sign through
// the same code, under the same rules: the key ID names an Ed25519 key of an identity, and the identity may sign only the kinds it owns (a receipt is Execution's, a verdict is Outcome's, a
// Record event is any emitter's own).

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// ringOf loads a SYNTHETIC ring of any identity from key files the way the deploy step writes them (0400).
func ringOf(t *testing.T, identity string, versions ...int) *signing.Ring {
	t.Helper()
	dir := t.TempDir()
	for _, v := range versions {
		sum := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC seam %s %d (AGENT-25)", identity, v)))
		p := filepath.Join(dir, fmt.Sprintf("%s.ed25519.%d.key", identity, v))
		if err := os.WriteFile(p, []byte(hex.EncodeToString(sum[:])+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	r, err := signing.LoadRing(identity, dir, signing.Options{MaxActive: len(versions)})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var seamDoc = map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1"}

// REQ-SEC-005: an identity signs only the kinds it owns. A receipt is Execution's, a verdict is Outcome's; neither may be signed by any other identity, whatever key it holds, and a Record
// event may be signed by any emitter's own key.
func TestAnIdentitySignsOnlyTheKindsItOwns(t *testing.T) {
	exe, out, trust := ringOf(t, "core-execution", 1), ringOf(t, "core-outcome", 1), ringOf(t, "core-trust", 1)
	if _, _, _, err := exe.SignReceipt(context.Background(), seamDoc); err != nil {
		t.Errorf("Execution signs a receipt: %v", err)
	}
	if _, err := out.Sign(context.Background(), signing.OutcomeVerdictTag, seamDoc); err != nil {
		t.Errorf("Outcome signs a verdict: %v", err)
	}
	for name, r := range map[string]*signing.Ring{"outcome": out, "trust": trust} {
		if _, _, _, err := r.SignReceipt(context.Background(), seamDoc); err == nil {
			t.Errorf("%s signed a receipt", name)
		}
	}
	for name, r := range map[string]*signing.Ring{"execution": exe, "trust": trust} {
		if _, err := r.Sign(context.Background(), signing.OutcomeVerdictTag, seamDoc); err == nil {
			t.Errorf("%s signed a verdict", name)
		}
	}
	for name, r := range map[string]*signing.Ring{"execution": exe, "outcome": out, "trust": trust} {
		if _, _, _, err := r.SignRecordEvent(context.Background(), map[string]any{"schema_version": "4.0", "tenant_id": "ten_aa"}); err != nil {
			t.Errorf("%s signs a Record event of its own: %v", name, err)
		}
	}
}

// REQ-SEC-005: the signing path of a ring and of a key service is one path. A Signer that holds its key and hands out signatures only signs a receipt that verifies through the registry of public
// keys, under the key ID the Signer names.
func TestAKeyServiceShapedSignerSignsThroughTheSamePath(t *testing.T) {
	kms := sigtest.NewRing(t, "kms", "core-execution.ed25519.3")
	s, err := signing.SignWith(context.Background(), kms, signing.ReceiptTag, seamDoc)
	if err != nil {
		t.Fatal(err)
	}
	if s.KeyID != "core-execution.ed25519.3" || len(s.Value) != 128 {
		t.Fatalf("signed under %q, value of %d characters", s.KeyID, len(s.Value))
	}
	reg := kms.Registry(t, nil)
	if err := reg.Authorise(sigverify.Signed{Kind: sigverify.ReceiptV1, Tenant: "ten_aa", KeyID: s.KeyID, Value: s.Value, Canon: s.SignedJCS}); err != nil {
		t.Fatalf("the registry refuses what the Signer signed: %v", err)
	}
	if !signing.Verify(kms.Public(s.KeyID), signing.ReceiptTag, s.SignedJCS, s.Value) {
		t.Fatal("the package's own verifier refuses it")
	}
}

type fixedSigner struct {
	id, alg, sig string
	err          error
}

func (f fixedSigner) KeyID() string                                { return f.id }
func (f fixedSigner) Algorithm() string                            { return f.alg }
func (f fixedSigner) Sign(context.Context, []byte) (string, error) { return f.sig, f.err }

// INV-03 (fail closed): a Signer that is down, slow past its deadline or wrong gives no signature, so there is no receipt, no verdict and no Record event: an error, an empty value, a
// value that is not 128 lower-case hex characters, an algorithm other than Ed25519, a key ID that is not an identity's Ed25519 key and a nil Signer each sign nothing.
func TestASignerThatFailsOrIsWrongSignsNothing(t *testing.T) {
	good := hex.EncodeToString(make([]byte, 64))
	for name, s := range map[string]signer.Signer{
		"down":                             fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", err: errors.New("the key service is down")},
		"error with a valid-looking value": fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: good, err: errors.New("the key service timed out")},
		"empty":                            fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519"},
		"short":                            fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: good[:126]},
		"upper case":                       fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: "AB" + good[2:]},
		"not hex":                          fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: "zz" + good[2:]},
		"hmac":                             fixedSigner{id: "core-execution.ed25519.1", alg: "hmac-sha256", sig: good},
		"key ID of another form":           fixedSigner{id: "core-execution.hmac.1", alg: "ed25519", sig: good},
		"leading zero":                     fixedSigner{id: "core-execution.ed25519.01", alg: "ed25519", sig: good},
		"no identity":                      fixedSigner{id: "ed25519.1", alg: "ed25519", sig: good},
		"nil":                              nil,
	} {
		got, err := signing.SignWith(context.Background(), s, signing.ReceiptTag, seamDoc)
		if err == nil || got.Value != "" || got.KeyID != "" || len(got.SignedJCS) != 0 {
			t.Errorf("%s: signed %+v (%v)", name, got, err)
		}
	}
	// a well-formed Signer of the wrong identity for the kind
	if _, err := signing.SignWith(context.Background(), fixedSigner{id: "core-outcome.ed25519.1", alg: "ed25519", sig: good}, signing.ReceiptTag, seamDoc); err == nil {
		t.Error("an Outcome key signed a receipt")
	}
	if _, err := signing.SignWith(context.Background(), fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: good}, signing.Tag("noema/other/v1\n"), seamDoc); err == nil {
		t.Error("an unknown tag was signed")
	}
	if _, err := signing.SignWith(context.Background(), fixedSigner{id: "core-execution.ed25519.1", alg: "ed25519", sig: good}, signing.ReceiptTag, map[string]any{"sig": "x"}); err == nil {
		t.Error("a document that carries sig was signed")
	}
}

// REQ-SEC-005, SEC-09 (rotation drill as a test): two Execution keys are active during the overlap, a receipt under either authorises, once the older is retired a receipt under it authorises
// nothing and replays, a revoked key does neither, and a forged receipt (a signature under another key, or over another document) is refused throughout. Zero valid receipts are rejected
// and zero forged ones accepted.
func TestTheRotationDrillRejectsNoValidReceiptAndAcceptsNoForgery(t *testing.T) {
	r := sigtest.NewRing(t, "drill", "core-execution.ed25519.2", "core-execution.ed25519.1")
	attacker := sigtest.NewRing(t, "attacker", "core-execution.ed25519.2", "core-execution.ed25519.1")
	type receipt struct {
		s      signing.Signed
		forged bool
	}
	var all []receipt
	for _, id := range []string{"core-execution.ed25519.1", "core-execution.ed25519.2"} {
		for n := 0; n < 5; n++ {
			doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": fmt.Sprintf("rcp_%s_%d", id, n)}
			s, err := signing.SignWith(context.Background(), keyOf{r, id}, signing.ReceiptTag, doc)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, receipt{s: s})
			f, err := signing.SignWith(context.Background(), keyOf{attacker, id}, signing.ReceiptTag, doc)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, receipt{s: f, forged: true})
		}
	}
	// count returns the valid receipts the registry refused though the key's standing lets them stand, and the receipts it accepted though they are forged or the standing forbids them.
	count := func(status map[string]sigverify.Status, p sigverify.Purpose) (rejectedValid, acceptedWrongly int) {
		reg := r.Registry(t, status)
		for _, x := range all {
			err := reg.Verify(p, sigverify.Signed{Kind: sigverify.ReceiptV1, Tenant: "ten_aa", KeyID: x.s.KeyID, Value: x.s.Value, Canon: x.s.SignedJCS})
			stands := !x.forged && statusAllows(status, x.s.KeyID, p)
			switch {
			case stands && err != nil:
				rejectedValid++
			case !stands && err == nil:
				acceptedWrongly++
			}
		}
		return
	}
	for name, c := range map[string]struct {
		status map[string]sigverify.Status
		p      sigverify.Purpose
	}{
		"overlap, two active keys": {nil, sigverify.PurposeAuthorise},
		"older retired, authorise": {map[string]sigverify.Status{"core-execution.ed25519.1": sigverify.StatusRetired}, sigverify.PurposeAuthorise},
		"older retired, replay":    {map[string]sigverify.Status{"core-execution.ed25519.1": sigverify.StatusRetired}, sigverify.PurposeReplay},
		"older revoked, authorise": {map[string]sigverify.Status{"core-execution.ed25519.1": sigverify.StatusRevoked}, sigverify.PurposeAuthorise},
	} {
		if rv, aw := count(c.status, c.p); rv != 0 || aw != 0 {
			t.Errorf("%s: %d valid receipts rejected, %d accepted that must not be", name, rv, aw)
		}
	}
}

type keyOf struct {
	r  *sigtest.Ring
	id string
}

func (k keyOf) KeyID() string                                      { return k.id }
func (k keyOf) Algorithm() string                                  { return "ed25519" }
func (k keyOf) Sign(ctx context.Context, m []byte) (string, error) { return k.r.SignWith(k.id, m) }

// statusAllows says whether the registry state lets a valid receipt under keyID stand for the purpose: a retired or revoked key authorises nothing, and only a retired key replays.
func statusAllows(status map[string]sigverify.Status, keyID string, p sigverify.Purpose) bool {
	switch status[keyID] {
	case sigverify.StatusRetired:
		return p == sigverify.PurposeReplay
	case sigverify.StatusRevoked:
		return false
	}
	return true
}

// REQ-AUD-006: the Record event of major 6 has its own label (A1680) and the verifier knows it: a v6 event a ring signs verifies through the registry under the v6 kind and under no other.
func TestAVersion6RecordEventVerifiesThroughTheRegistryUnderItsOwnKind(t *testing.T) {
	ring := ringOf(t, "core-trust", 1)
	keyID, sig, signed, err := ring.SignRecordEvent(context.Background(), map[string]any{"schema_version": "6.0", "tenant_id": "ten_aa"})
	if err != nil {
		t.Fatal(err)
	}
	pub := ring.PublicKeys()[keyID]
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: keyID, Algorithm: sigverify.Ed25519, Public: ed25519.PublicKey(pub), Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	s := sigverify.Signed{Kind: sigverify.RecordEventV6, Tenant: "ten_aa", KeyID: keyID, Value: sig, Canon: signed}
	if err := reg.Authorise(s); err != nil {
		t.Fatalf("under the v6 kind: %v", err)
	}
	s.Kind = sigverify.RecordEventV1
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("a v6 event verified under the v1 label: %v", err)
	}
	msg, err := sigverify.SigningMessage(sigverify.RecordEventV6, []byte(`{"a":1}`))
	if err != nil || string(msg) != string(signing.RecordEventV6Tag)+`{"a":1}` {
		t.Fatalf("the v6 message is %q (%v)", msg, err)
	}
}

// REQ-SEC-005: no HMAC key authorises a Record event of any major: the v6 kind is Ed25519 only, as the v1 kind is.
func TestNoHMACKeyAuthorisesAVersion6RecordEvent(t *testing.T) {
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "core-trust.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: make([]byte, 32), Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []sigverify.Kind{sigverify.RecordEventV1, sigverify.RecordEventV6} {
		err := reg.Verify(sigverify.PurposeReplay, sigverify.Signed{Kind: k, Tenant: "ten_aa", KeyID: "core-trust.hmac.1", Value: "00", Canon: []byte(`{"tenant_id":"ten_aa"}`)})
		if !errors.Is(err, sigverify.ErrAlgorithm) {
			t.Errorf("%s: an HMAC key was not refused: %v", k, err)
		}
	}
}

// EL's P2 on noema#1691 (REQ-SEC-005, INV-29): Ring.Newest hands a Key to its caller, and a Key must not be able to sign a raw message. Only the ring's own tagged signing (Sign, SignJCS) and SignWith,
// which check the tag's owner, may reach the private key; a holder of a Key has its ID and algorithm and nothing else.
func TestAKeyTheRingHandsOutCannotSignARawMessage(t *testing.T) {
	r := ringOf(t, "core-execution", 1)
	k := r.Newest()
	if _, isSigner := any(k).(signer.Signer); isSigner {
		t.Fatal("a Key handed out by Ring.Newest is a signer.Signer: it signs any bytes under the private key, with no tag and no owner check")
	}
	if _, has := reflect.TypeOf(k).MethodByName("Sign"); has {
		t.Fatal("Key has an exported Sign method over raw bytes")
	}
	if got := k.ID(); got != "core-execution.ed25519.1" {
		t.Fatalf("Key.ID %q", got)
	}
	if _, err := r.Sign(context.Background(), signing.ReceiptTag, seamDoc); err != nil {
		t.Fatalf("the ring no longer signs a receipt: %v", err)
	}
}
