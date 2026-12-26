package controller_test

// SEC-20 (P2 slice 2; REQ-EXE-001, REQ-SEC-005; INV-03, INV-29; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). Written before E1 verifies with public keys: Execution holds an Authoriser over
// Trust's public keys and can verify with nothing else. A grant under a wrong, retired, revoked or unregistered key, one that names another tenant, one signed under an HMAC-looking key ID
// or the wrong label, and a replayed grant are each void with the reason SIGNATURE_INVALID or spent, with no dispatch and a GRANT_VOIDED event in the Record. SoT §47.4: "a verification failure
// fails closed".

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

const trustKey = "trust.ed25519.1"

// edSetup is setup with Trust's real shape: grants signed by an Ed25519 ring, a Controller that holds only the registry of its public keys.
func edSetup(t *testing.T, status map[string]sigverify.Status) (*World, *controller.Controller, *sigtest.Ring) {
	t.Helper()
	w, c, _ := setup(t)
	ring := sigtest.NewRing(t, t.Name(), trustKey, "trust.ed25519.2")
	c.Keys = ring.Registry(t, status) // Execution holds the registry of Trust's public keys and nothing else
	return w, c, ring
}

// edGrant is the grant of the simulation signed the way Trust signs it: label, a 0x00 byte, JCS, under keyID of ring.
func edGrant(t *testing.T, w *World, ring *sigtest.Ring, keyID string, msg func([]byte) []byte) controller.SignedGrant {
	t.Helper()
	now := w.Clock.Now()
	g := w.IssueGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute))
	canon, err := crypto.CanonicalJSON(g.Grant)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := ring.SignWith(keyID, msg(canon))
	if err != nil {
		t.Fatal(err)
	}
	g.Sig = controller.Sig{KeyID: keyID, Value: sig}
	w.Store(g)
	return g
}

func voidedWith(t *testing.T, w *World, grantID string, want controller.VoidReason) {
	t.Helper()
	s := w.Snapshot()
	if s.Voids[grantID] != want || len(s.Dispatches) != 0 || s.Spent[grantID] {
		t.Fatalf("void %q (want %q), dispatches %d, spent %v", s.Voids[grantID], want, len(s.Dispatches), s.Spent[grantID])
	}
	found := false
	for _, e := range s.Record {
		if e.Type == "GRANT_VOIDED" && e.GrantID == grantID {
			found = true
		}
	}
	if !found {
		t.Fatalf("no GRANT_VOIDED in the Record: %+v", s.Record)
	}
}

// REQ-EXE-001: a grant signed by Trust's Ed25519 key runs through E1 to a receipt, for both majors.
func TestAnEd25519GrantRunsAndBothMajorsVerify(t *testing.T) {
	for name, label := range map[string]func([]byte) []byte{"v1": crypto.GrantSigningMessage} {
		w, c, ring := edSetup(t, nil)
		g := edGrant(t, w, ring, trustKey, label)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged {
			t.Fatalf("%s: %+v %v", name, out, err)
		}
	}
	w, c, ring := edSetup(t, nil)
	now := w.Clock.Now()
	g := w.IssueSlotGrant(2, now.Add(-time.Minute), now.Add(10*time.Minute), "sim.slot:TX1", 1)
	canon, _ := crypto.CanonicalJSON(g.Grant)
	sig, _ := ring.SignWith(trustKey, crypto.GrantV2SigningMessage(canon))
	g.Sig = controller.Sig{KeyID: trustKey, Value: sig}
	w.Store(g)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("v2: %+v %v", out, err)
	}
}

// SoT §47.4: E1 fails closed for every way a signature can be wrong, and each one is a GRANT_VOIDED SIGNATURE_INVALID with nothing dispatched.
func TestE1FailsClosedForEveryWrongSignature(t *testing.T) {
	good := crypto.GrantSigningMessage
	other := func() *sigtest.Ring { return sigtest.NewRing(t, "someone else", trustKey, "trust.ed25519.2") }
	cases := map[string]struct {
		status map[string]sigverify.Status
		sign   func(t *testing.T, w *World, ring *sigtest.Ring) controller.SignedGrant
	}{
		"wrong key": {nil, func(t *testing.T, w *World, _ *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, other(), trustKey, good)
		}},
		"retired key": {map[string]sigverify.Status{trustKey: sigverify.StatusRetired}, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, r, trustKey, good)
		}},
		"revoked key": {map[string]sigverify.Status{trustKey: sigverify.StatusRevoked}, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, r, trustKey, good)
		}},
		"a key that is not registered": {nil, func(t *testing.T, w *World, _ *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, sigtest.NewRing(t, "x", "trust.ed25519.7"), "trust.ed25519.7", good)
		}},
		"bare JCS": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, r, trustKey, func(b []byte) []byte { return b })
		}},
		"another label": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, r, trustKey, crypto.ConfirmationRequestSigningMessage)
		}},
		"the v2 label on a v1 grant": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			return edGrant(t, w, r, trustKey, crypto.GrantV2SigningMessage)
		}},
		"an HMAC-length signature under an Ed25519 key ID": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			g.Sig.Value = crypto.Sign([]byte("0123456789abcdef0123456789abcdef"), good([]byte("{}")))
			w.Store(g)
			return g
		}},
		"an HMAC key ID": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			g.Sig.KeyID = "grant.hmac.1"
			w.Store(g)
			return g
		}},
		"a signature that is not hex": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			g.Sig.Value = "zz" + g.Sig.Value[2:]
			w.Store(g)
			return g
		}},
		"an upper-case signature": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			raw, _ := hex.DecodeString(g.Sig.Value)
			g.Sig.Value = hex.EncodeToString(raw)
			g.Sig.Value = upper(g.Sig.Value)
			w.Store(g)
			return g
		}},
		"no signature": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			g.Sig = controller.Sig{}
			w.Store(g)
			return g
		}},
		"a tampered grant": {nil, func(t *testing.T, w *World, r *sigtest.Ring) controller.SignedGrant {
			g := edGrant(t, w, r, trustKey, good)
			g.Grant.PlanStep = 9
			w.Store(g)
			return g
		}},
	}
	for name, c := range cases {
		w, ctl, ring := edSetup(t, c.status)
		g := c.sign(t, w, ring)
		out, err := ctl.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Void != controller.VoidSignatureInvalid {
			t.Errorf("%s: void %q err %v", name, out.Void, err)
			continue
		}
		voidedWith(t, w, g.Grant.GrantID, controller.VoidSignatureInvalid)
	}
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// INV-12, REQ-SEC-004: a grant that Trust signed for another tenant is not a bad signature: it is void as a binding mismatch, before anything is read or written for it. A grant whose
// signed body names no tenant at all is refused at E1, because the verifier binds the body to a tenant.
func TestAGrantOfAnotherTenantOrOfNoTenantIsVoid(t *testing.T) {
	w, c, ring := edSetup(t, nil)
	g := edGrant(t, w, ring, trustKey, crypto.GrantSigningMessage)
	out, err := c.Execute(ctx(t), "ten_other", g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
		t.Fatalf("another tenant's caller: %+v %v", out, err)
	}
	voidedWith(t, w, g.Grant.GrantID, controller.VoidBindingMismatch)

	w, c, ring = edSetup(t, nil)
	g = edGrant(t, w, ring, trustKey, crypto.GrantSigningMessage)
	g.Grant.TenantID = ""
	canon, err := crypto.CanonicalJSON(g.Grant)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := ring.SignWith(trustKey, crypto.GrantSigningMessage(canon))
	g.Sig.Value = sig
	w.Store(g)
	out, err = c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidSignatureInvalid {
		t.Fatalf("a signed grant that names no tenant: %+v %v", out, err)
	}
	voidedWith(t, w, g.Grant.GrantID, controller.VoidSignatureInvalid)
}

// INV-03: replay. The same grant executed twice dispatches once; the second is refused as spent, whatever its signature.
func TestAReplayedEd25519GrantIsSpentOnce(t *testing.T) {
	w, c, ring := edSetup(t, nil)
	g := edGrant(t, w, ring, trustKey, crypto.GrantSigningMessage)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	again, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err == nil && again.Receipt != nil && !again.Raced {
		t.Fatalf("a replay produced a second receipt: %+v", again)
	}
	if n := len(w.Snapshot().Dispatches); n != 1 {
		t.Fatalf("%d dispatches", n)
	}
}

// Execution holds no way to sign: its verifier is an Authoriser, which the compiler checks, and a nil one fails closed rather than skipping E1.
func TestANilAuthoriserVoidsEverything(t *testing.T) {
	w, c, ring := edSetup(t, nil)
	g := edGrant(t, w, ring, trustKey, crypto.GrantSigningMessage)
	c.Keys = nil
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err == nil && out.Void != controller.VoidSignatureInvalid {
		t.Fatalf("a controller without a verifier executed: %+v", out)
	}
}
