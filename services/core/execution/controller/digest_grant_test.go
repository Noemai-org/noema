package controller_test

// SEC-24 slice A2130 (A2016, A2014; REQ-EXE-001, REQ-SEC-005, REQ-EXE-009; INV-03, INV-17, INV-31; SoT §47.4; AGENT-15). SYNTHETIC data only.
//
// Execution reads a decision-grant.v3, the new major whose signature is over the fixed-size digest message of the grant, as it reads v1 and v2: the kind that verifies it follows the schema_version
// inside the signed document and nothing else, a signature of one form never verifies as the other, the members of v2 (slot, delegation, actor, assurance) are carried by v3, and every refusal is
// the one it always was. Old majors keep running unchanged.

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

const fixtureV3 = "../../../../contracts/fixtures/valid/decision-grant.v3/delegated_governed_write.json"

// digestGrant is the grant of the simulation as Trust issues a v3: major 3, signed over the digest message under the v2 label.
func digestGrant(w *World, n int, nb, exp time.Time, slotKey string, slotEpoch int64) controller.SignedGrant {
	g := w.IssueGrant(n, nb, exp)
	g.Grant.SchemaVersion, g.Grant.SlotKey, g.Grant.SlotEpoch = "3.0", slotKey, slotEpoch
	return w.SignWithMessage(g, func(c []byte) []byte { return crypto.DigestSigningMessage(crypto.GrantLabelV2, c) })
}

func TestAV3GrantRunsToAReceiptAndOldMajorsStillRun(t *testing.T) {
	w, c, _ := setup(t)
	now := w.Clock.Now()
	g := digestGrant(w, 1, now.Add(-time.Minute), now.Add(10*time.Minute), "", 0)
	w.Store(g)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged {
		t.Fatalf("a v3 grant: %+v %v", out, err)
	}
	// mixed-version replay: a v1 and a v2 grant of the same world still run
	for n, major := range map[int]string{2: "1", 3: "2"} {
		var old controller.SignedGrant
		if major == "1" {
			old = w.IssueGrant(n, now.Add(-time.Minute), now.Add(10*time.Minute))
		} else {
			old = w.IssueSlotGrant(n, now.Add(-time.Minute), now.Add(10*time.Minute), "sim.slot:TX1", 1)
		}
		w.Store(old)
		if o, err := c.Execute(ctx(t), TenantID, old.Grant.GrantID); err != nil || o.Receipt == nil {
			t.Fatalf("a v%s grant after a v3: %+v %v", major, o, err)
		}
	}
}

func TestAV3GrantSignedInTheWrongFormOrReadAsAnotherMajorIsVoid(t *testing.T) {
	now := func(w *World) (time.Time, time.Time) {
		n := w.Clock.Now()
		return n.Add(-time.Minute), n.Add(10 * time.Minute)
	}
	full := func(g controller.SignedGrant, w *World) controller.SignedGrant {
		return w.SignWithMessage(g, crypto.GrantV2SigningMessage)
	}
	digest := func(g controller.SignedGrant, w *World) controller.SignedGrant {
		return w.SignWithMessage(g, func(c []byte) []byte { return crypto.DigestSigningMessage(crypto.GrantLabelV2, c) })
	}
	cases := map[string]func(w *World) controller.SignedGrant{
		"major 3 signed in the full form": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			return full(g, w)
		},
		"major 2 signed in the digest form": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := w.IssueSlotGrant(1, nb, ex, "sim.slot:TX1", 1)
			return digest(g, w)
		},
		"major 1 signed in the digest form": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			return digest(w.IssueGrant(1, nb, ex), w)
		},
		"major 3 signed under the v1 label": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			return w.SignWithMessage(g, crypto.GrantSigningMessage)
		},
		"major 3 signed over the digest of another label": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			return w.SignWithMessage(g, func(c []byte) []byte { return crypto.DigestSigningMessage(crypto.GrantLabel, c) })
		},
		"major 4, which no kind reads": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			g.Grant.SchemaVersion = "4.0"
			return digest(g, w)
		},
		"a version that only looks like 3": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			g.Grant.SchemaVersion = "30.0"
			return digest(g, w)
		},
		"major 3 with no minor": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			g.Grant.SchemaVersion = "3"
			return digest(g, w)
		},
		"a v3 grant whose plan step was changed after signing": func(w *World) controller.SignedGrant {
			nb, ex := now(w)
			g := digestGrant(w, 1, nb, ex, "", 0)
			g.Grant.PlanStep = 9
			return g
		},
	}
	for name, mk := range cases {
		w, c, _ := setup(t)
		g := mk(w)
		w.Store(g)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Void != controller.VoidSignatureInvalid {
			t.Errorf("%s: void %q err %v", name, out.Void, err)
			continue
		}
		if s := w.Snapshot(); len(s.Dispatches) != 0 || s.Spent[g.Grant.GrantID] {
			t.Errorf("%s: dispatched or spent: %+v", name, s)
		}
	}
}

func TestAV3GrantOfAnotherTenantIsVoidAsABindingMismatch(t *testing.T) {
	w, c, _ := setup(t)
	now := w.Clock.Now()
	g := digestGrant(w, 1, now.Add(-time.Minute), now.Add(10*time.Minute), "", 0)
	w.Store(g)
	out, err := c.Execute(ctx(t), "ten_other", g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
		t.Fatalf("%+v %v", out, err)
	}
}

// A943 and A2130: a governed write needs the slot key and epoch, and major 3 carries them as major 2 does; major 1 still cannot.
func TestAV3GrantCarriesTheSlotOfAGovernedWrite(t *testing.T) {
	w, c := governedWorld(t)
	now := w.Clock.Now()
	g := digestGrant(w, 1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
	w.Store(g)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil {
		t.Fatalf("a v3 grant with a slot key and epoch: %+v %v", out, err)
	}
	for name, mk := range map[string]controller.SignedGrant{
		"no slot":     digestGrant(w, 2, now.Add(-time.Minute), now.Add(10*time.Minute), "", 0),
		"no epoch":    digestGrant(w, 3, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX2", 0),
		"no slot key": digestGrant(w, 4, now.Add(-time.Minute), now.Add(10*time.Minute), "", 1),
		"major 1 slots": func() controller.SignedGrant {
			x := w.IssueGrant(5, now.Add(-time.Minute), now.Add(10*time.Minute))
			x.Grant.SlotKey, x.Grant.SlotEpoch = "orig:TX3", 1
			return w.Resign(x)
		}(),
	} {
		w.Store(mk)
		o, err := c.Execute(ctx(t), TenantID, mk.Grant.GrantID)
		if err != nil || o.Void != controller.VoidBindingMismatch {
			t.Errorf("%s: void %q err %v, want a binding mismatch", name, o.Void, err)
		}
	}
}

// The stored form: a v3 grant document loads through its own generated type, with every member the contract defines, and what loads is what the signature covers.
func TestAStoredV3GrantLoadsWithEveryMemberAndIsWhatTheSignatureCovers(t *testing.T) {
	b, err := os.ReadFile(fixtureV3)
	if err != nil {
		t.Fatal(err)
	}
	doc := numbers(t, b)
	delete(doc, "sig")
	sg, err := controller.DecodeGrant(rawOf(t, doc), "k1", "ab")
	if err != nil {
		t.Fatalf("a v3 grant with actor_kind, delegation_ref, assurance and a slot must load: %v", err)
	}
	if !strings.HasPrefix(sg.Grant.SchemaVersion, "3.") || sg.Grant.SlotKey == "" || sg.Grant.SlotEpoch < 1 || sg.Grant.ActorKind == nil || sg.Grant.DelegationRef == nil {
		t.Fatalf("%+v", sg.Grant)
	}
	want, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := crypto.CanonicalJSON(sg.Grant)
	if err != nil || string(got) != string(want) {
		t.Fatalf("loaded %s (%v), stored %s", got, err, want)
	}
	// a member the contract does not define, and a v1-only reading of a v3 document, are refused
	doc["not_a_member"] = "x"
	if _, err := controller.DecodeGrant(rawOf(t, doc), "k1", "ab"); err == nil {
		t.Fatal("a v3 grant with a member the contract does not define loaded")
	}
	delete(doc, "not_a_member")
	doc["schema_version"] = "3"
	if _, err := controller.DecodeGrant(rawOf(t, doc), "k1", "ab"); err == nil {
		t.Fatal("a grant with a version of no minor loaded")
	}
}

type fileCreds struct{ c managed.Credentials }

func (f fileCreds) Credentials(context.Context) (managed.Credentials, error) { return f.c, nil }

// A2016, A2130: a grant whose full-form message is over the limit of the key service is signed through the managed signer (the in-process double of a key service) in the digest form, and Execution
// runs it: the registry it holds is of public keys only, the key is the managed one, and the key service never saw more than the fixed-size message. The full form of the same grant is refused by the
// managed signer as oversize and never sent. (The padding is in pack_version, which Execution reads and does not compare; the Trust side of an oversize grant by the contract's own bound is in trust/grants.)
func TestAnOversizeV3GrantSignedThroughTheManagedSignerRunsInExecution(t *testing.T) {
	const ref = "<provider-key-reference-trust-3>"
	const keyID = "trust.ed25519.3"
	svc := keyservicetest.New(t, "execution oversize", ref)
	ms, err := managed.NewForTest(managed.Config{KeyID: keyID, ProviderKey: ref, Public: svc.Public(ref), Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 5 * time.Second, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: keyservicetest.MessageLimit, CredentialMaxAge: time.Minute},
		Creds:    fileCreds{managed.Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)),
		HTTP: svc.Client(), Sleep: func(context.Context, time.Duration) error { return nil }}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	w, c, _ := setup(t)
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: keyID, Algorithm: sigverify.Ed25519, Public: svc.Public(ref), Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	c.Keys = reg
	now := w.Clock.Now()
	g := w.IssueGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute))
	g.Grant.SchemaVersion = "3.0"
	g.Grant.PackVersion = "sim@1.0.0" + strings.Repeat("0", 6000)
	canon, err := crypto.CanonicalJSON(g.Grant)
	if err != nil {
		t.Fatal(err)
	}
	if full := crypto.GrantV2SigningMessage(canon); len(full) <= keyservicetest.MessageLimit {
		t.Fatalf("the full message is %d bytes: the grant is not over the limit", len(full))
	} else if _, err := ms.Sign(ctx(t), full); err == nil {
		t.Fatal("the managed signer signed the full form of an oversize grant")
	}
	if n := len(svc.Requests()); n != 0 {
		t.Fatalf("the oversize message reached the key service (%d requests)", n)
	}
	sig, err := ms.Sign(ctx(t), crypto.DigestSigningMessage(crypto.GrantLabelV2, canon))
	if err != nil {
		t.Fatal(err)
	}
	g.Sig = controller.Sig{KeyID: keyID, Value: sig}
	w.Store(g)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged {
		t.Fatalf("an oversize v3 grant signed by the managed signer did not run: %+v %v", out, err)
	}
	if svc.LargestMessage() > keyservicetest.MessageLimit {
		t.Fatalf("the key service saw a message of %d bytes", svc.LargestMessage())
	}
}
