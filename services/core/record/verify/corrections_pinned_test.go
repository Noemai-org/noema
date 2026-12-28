package verify_test

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21; AGENT-16; SR on #1882, 28 Dec 2026): a correction is honoured only when it is signed by a key PINNED OUTSIDE THE DATABASE. The Record the
// anchor exists to defend lives in that database, so a key that the database alone vouches for (a row of signing_key) is not a root of trust: someone who can rewrite the database and holds the store's
// put credential could register a key of their own and void a truncation. With no pinned key nothing is honoured. Every key, tenant and anchor is SYNTHETIC.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// genuinePin is the pin of the SYNTHETIC core-record key of this test world, as a deployment would configure it.
func genuinePin() verify.PinnedKey {
	return verify.PinnedKey{KeyID: "core-record.ed25519.1", Identity: "core-record", Public: recordsig.Public("verify", "core-record")}
}

// worldWithEvidenceAndNoPin wires the anchors and a Record that holds the event of every correction, but pins no key: the case the safe default is for.
func (w *world) worldWithEvidenceAndNoPin(store *memStore) {
	w.withAnchors(store)
	w.v.Corrections = &recordEvidence{holds: true}
	w.v.PinnedCorrectionKeys = nil
}

// stillAFinding runs the verifier and reports whether the wrong anchor is still a finding (the correction voided nothing).
func (w *world) stillAFinding(t *testing.T) bool {
	t.Helper()
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	return rep.Results[0].Anchor.Findings > 0
}

// attackerCorrection stores a correction signed by a key the attacker generated, under the key ID the attacker registered in the database.
func attackerCorrection(t *testing.T, store *memStore, tenant, wrongKey, wrongVersion, keyID string, priv ed25519.PrivateKey) {
	t.Helper()
	c := anchor.Correction{Version: anchor.CorrectionVersion, TenantID: tenant, WrongKey: wrongKey, WrongVersionID: wrongVersion,
		Reason: "The head was written for another run by mistake.", CorrectedAt: "2026-11-03T02:00:00Z", KeyID: keyID}
	sb, err := c.SigningBytes()
	if err != nil {
		t.Fatal(err)
	}
	c.Sig = hex.EncodeToString(ed25519.Sign(priv, append([]byte(signing.AnchorCorrectionTag), sb...)))
	canon, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(ctx(t), c.Key(), canon); err != nil {
		t.Fatal(err)
	}
}

// With no pinned key, no correction is honoured, whatever the database and the Record hold: the safe default, and the reason an existing deployment changes nothing.
func TestWithNoPinnedKeyNoCorrectionIsHonoured(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.worldWithEvidenceAndNoPin(store)
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	if !w.stillAFinding(t) {
		t.Fatal("a correction was honoured with no key pinned outside the database")
	}
}

// The attack of SR on #1882: a database that can be rewritten gets a key of the attacker's own registered as a later version of core-record, and a correction signed by it, with the Record's event planted.
// The key is in signing_key and the signature verifies against it; only the pin, which the database cannot change, refuses it.
func TestAKeyAHostileDatabaseRegisteredIsNotHonouredBesideThePinnedOne(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var keyID string
	if err := w.admin.QueryRow(ctx(t), `SELECT key_register($1, 2, $2)`, "core-record", []byte(pub)).Scan(&keyID); err != nil {
		t.Fatalf("the attacker's key could not be registered in the test database: %v", err)
	}
	attackerCorrection(t, store, "ten_aa", key, version, keyID, priv)
	if !w.stillAFinding(t) {
		t.Fatal("a correction signed by a key only the database vouches for voided a finding")
	}
}

// A pinned key ID whose database row holds another public key (the row was rewritten) is refused: the pinned bytes and the database's must be the same key.
func TestAPinnedKeyIDWhoseDatabaseRowHoldsAnotherKeyIsRefused(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	w.v.PinnedCorrectionKeys = []verify.PinnedKey{{KeyID: "core-record.ed25519.1", Identity: "core-record", Public: other}}
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	if !w.stillAFinding(t) {
		t.Fatal("a correction was honoured though the pinned key is not the key of the database row")
	}
}

// A pin that names another identity is never a correction key: only core-record signs corrections.
func TestAPinnedKeyOfAnotherIdentityIsNeverACorrectionKey(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	p := genuinePin()
	p.Identity = "core-execution"
	w.v.PinnedCorrectionKeys = []verify.PinnedKey{p}
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	if !w.stillAFinding(t) {
		t.Fatal("a pin of another identity made a correction honoured")
	}
}

// The genuine, pinned correction still voids exactly the anchor it names (and a second wrong anchor stays a finding).
func TestAPinnedAndGenuineCorrectionVoidsExactlyTheAnchorItNames(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	if len(w.v.PinnedCorrectionKeys) != 1 {
		t.Fatalf("the test world pins %d keys, want the one genuine key", len(w.v.PinnedCorrectionKeys))
	}
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	if w.stillAFinding(t) {
		t.Fatal("a genuine, pinned correction did not void the anchor it names")
	}
}
