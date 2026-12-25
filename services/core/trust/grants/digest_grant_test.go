package grants_test

// SEC-24 slice A2130 (A2016, A2014; REQ-SEC-005, REQ-TRU-008; INV-03, INV-14; SoT §47.4; AGENT-15): decision-grant.v3 is the new major of a grant whose signature is over a fixed-size message (the
// label of decision-grant.v2, one 0x00 byte, the SHA-256 digest of the canonical bytes), so a managed key service can sign a grant of any size the contract allows. The Issuer chooses the form from
// the ACTIVE signer, in one place (platform/signer.DigestFormFor): a managed signer, or a signer whose limit the full message would exceed, gets major 3; every other signer keeps major 1 or 2.
// Old majors and old signatures verify exactly as before, and no form ever verifies as another. All keys and values are SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

// bigStep is a step whose full-form grant message is over the 4096 bytes of the key service double: many target versions, which the contract allows.
func bigStep() grants.Step {
	s := step()
	s.TargetVersions = nil
	for i := 0; i < 70; i++ {
		s.TargetVersions = append(s.TargetVersions, contracts.DecisionGrantV1TargetVersionsItem{ResourceRef: contracts.CommonV1ResourceRef(fmt.Sprintf("sim.transaction:TX%05d", i)), Source: "sim.src.ledger", VersionToken: "v7"})
	}
	return s
}

func jsonOf(v any) ([]byte, error)          { return json.Marshal(v) }
func jsonUnmarshal(raw []byte, v any) error { return json.Unmarshal(raw, v) }

// canonOfV3 is the JCS form of the grant without its sig, computed here and not by the code under test.
func canonOfV3(t *testing.T, g contracts.DecisionGrantV3) []byte {
	t.Helper()
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	delete(m, "sig")
	canon, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	return canon
}

func TestADigestGrantIsMajorThreeSignedOverTheDigestMessageAndVerifies(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueV3(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	if g.SchemaVersion != "3.0" || g.Sig.KeyId != "trust.ed25519.2" || len(g.Sig.Value) != 128 {
		t.Fatalf("version %q key %q sig length %d", g.SchemaVersion, g.Sig.KeyId, len(g.Sig.Value))
	}
	if err := k.V.VerifyGrantV3(g); err != nil {
		t.Fatalf("a freshly issued v3 grant does not verify: %v", err)
	}
	canon := canonOfV3(t, g)
	raw, _ := hex.DecodeString(g.Sig.Value)
	pub := k.Ring.Public(g.Sig.KeyId)
	if !ed25519.Verify(pub, crypto.DigestSigningMessage(crypto.GrantLabelV2, canon), raw) {
		t.Fatal("the signature is not over the digest message (an independent standard-library check)")
	}
	if ed25519.Verify(pub, crypto.GrantV2SigningMessage(canon), raw) {
		t.Fatal("the signature also verifies over the full form: the forms are not separated")
	}
}

func TestADigestGrantCarriesTheSlotAndTheAgentMembersAndTheyAreSigned(t *testing.T) {
	k := keys(t)
	s := step()
	s.Slot = &grants.GovernedSlot{Family: "zed.slot.original_debit", SubjectRef: "zed.transaction:TX88213", Epoch: 1}
	s.Agent = &grants.AgentActor{DelegationRef: "dlg_01J9X7"}
	g, err := issuer(t, k).IssueV3(context.Background(), decision(t, decide.Allow), s)
	if err != nil {
		t.Fatal(err)
	}
	if g.SlotKey == nil || g.SlotEpoch == nil || g.ActorKind == nil || g.DelegationRef == nil || g.Assurance == nil {
		t.Fatalf("the members of the governed and agent step are missing: %+v", g)
	}
	if err := k.V.VerifyGrantV3(g); err != nil {
		t.Fatal(err)
	}
	moved := g
	e := int64(2)
	moved.SlotEpoch = &e
	if err := k.V.VerifyGrantV3(moved); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v3 grant whose slot epoch was changed verifies: %v", err)
	}
	other := g
	d := contracts.CommonV2DelegationId("dlg_OTHER99")
	other.DelegationRef = &d
	if err := k.V.VerifyGrantV3(other); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v3 grant whose delegation was changed verifies: %v", err)
	}
	if _, err := issuer(t, k).IssueV3(context.Background(), decision(t, decide.Allow), func() grants.Step {
		x := step()
		x.Slot = &grants.GovernedSlot{Family: "zed.slot.f", SubjectRef: "zed.transaction:TX1"} // epoch 0
		return x
	}()); !errors.Is(err, grants.ErrSlot) {
		t.Fatalf("a slot that cannot be bound: %v", err)
	}
}

func TestEveryFaultOfAV3GrantIsRefused(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueV3(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	tamper := map[string]func(*contracts.DecisionGrantV3){
		"another tenant":    func(x *contracts.DecisionGrantV3) { x.TenantId = "ten_other" },
		"another principal": func(x *contracts.DecisionGrantV3) { x.PrincipalId = "usr_99999" },
		"another capability": func(x *contracts.DecisionGrantV3) {
			x.CapabilityId = "sim.cap.other"
		},
		"another nonce":   func(x *contracts.DecisionGrantV3) { x.Nonce = "n_" + strings.Repeat("0", 32) },
		"a longer window": func(x *contracts.DecisionGrantV3) { x.ExpiresAt = "2030-01-01T00:00:00Z" },
		"the version is made 2.0": func(x *contracts.DecisionGrantV3) {
			x.SchemaVersion = "2.0"
		},
		"the version is made 4.0": func(x *contracts.DecisionGrantV3) { x.SchemaVersion = "4.0" },
		"the version is made 30.0": func(x *contracts.DecisionGrantV3) {
			x.SchemaVersion = "30.0"
		},
		"the version has no minor": func(x *contracts.DecisionGrantV3) { x.SchemaVersion = "3" },
		"another key":              func(x *contracts.DecisionGrantV3) { x.Sig.KeyId = "trust.ed25519.1" },
		"a stranger's key":         func(x *contracts.DecisionGrantV3) { x.Sig.KeyId = "core-execution.ed25519.1" },
		"no signature":             func(x *contracts.DecisionGrantV3) { x.Sig.Value = "" },
		"a short signature":        func(x *contracts.DecisionGrantV3) { x.Sig.Value = x.Sig.Value[:126] },
		"an upper-case signature":  func(x *contracts.DecisionGrantV3) { x.Sig.Value = strings.ToUpper(x.Sig.Value) },
	}
	for name, f := range tamper {
		x := g
		f(&x)
		if err := k.V.VerifyGrantV3(x); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: err %v, want ErrSignature", name, err)
		}
	}
	// the verifier of another ring (a wrong tenant's keys) refuses it too
	if err := keys2(t).V.VerifyGrantV3(g); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a grant verified under another ring: %v", err)
	}
}

func keys2(t *testing.T) *testKeys { t.Helper(); return &testKeys{granttest.New(t, "another ring")} }

// A signature of one form never verifies as the other, in each direction, and a relabelled version does not move a document between forms.
func TestTheFullAndTheDigestFormsNeverCrossVerify(t *testing.T) {
	k := keys(t)
	ctx := context.Background()
	v3, err := issuer(t, k).IssueV3(ctx, decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	// a v3 body signed by hand over the FULL form message: refused
	canon := canonOfV3(t, v3)
	full, err := k.Ring.Sign(ctx, crypto.GrantV2SigningMessage(canon))
	if err != nil {
		t.Fatal(err)
	}
	x := v3
	x.Sig.Value = full
	if err := k.V.VerifyGrantV3(x); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v3 grant signed in the full form verifies: %v", err)
	}
	// a v2 grant relabelled 3.0 (its signature is the full form): refused
	v2, err := issuer(t, k).IssueV2(ctx, decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := v2.MarshalJSON()
	relabelled := strings.Replace(string(raw), `"schema_version":"2.0"`, `"schema_version":"3.0"`, 1)
	var asV3 contracts.DecisionGrantV3
	if err := asV3.UnmarshalJSON([]byte(relabelled)); err != nil {
		t.Fatal(err)
	}
	if err := k.V.VerifyGrantV3(asV3); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v2 grant relabelled 3.0 verifies as v3: %v", err)
	}
	// a v3 grant relabelled 2.0: refused by the v2 verifier
	raw3, _ := v3.MarshalJSON()
	back := strings.Replace(string(raw3), `"schema_version":"3.0"`, `"schema_version":"2.0"`, 1)
	var asV2 contracts.DecisionGrantV2
	if err := asV2.UnmarshalJSON([]byte(back)); err != nil {
		t.Fatal(err)
	}
	if err := k.V.VerifyGrantV2(asV2); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v3 grant relabelled 2.0 verifies as v2: %v", err)
	}
	// a v2 document is never accepted by the v3 verifier through its own signature, and a v3 verifier never takes a v1
	if err := k.V.VerifyGrantV2(v2); err != nil {
		t.Fatalf("the old form must still verify: %v", err)
	}
}

// Mixed-version replay: grants of every major, issued under one ring, verify through the one registry by the kind their own schema_version names, for the live purpose and the replay purpose.
func TestGrantsOfEveryMajorVerifyThroughTheOneRegistryByTheirOwnVersion(t *testing.T) {
	k := keys(t)
	ctx := context.Background()
	i := issuer(t, k)
	v1, err := i.Issue(ctx, decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	v2, err := i.IssueV2(ctx, decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	v3, err := i.IssueV3(ctx, decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	reg := k.Registry(t, nil)
	for name, doc := range map[string]any{"v1": v1, "v2": v2, "v3": v3} {
		raw, err := jsonOf(doc)
		if err != nil {
			t.Fatal(err)
		}
		var head struct {
			SchemaVersion string `json:"schema_version"`
		}
		_ = jsonUnmarshal(raw, &head)
		kind, ok := sigverify.KindForVersion(sigverify.FamilyGrant, head.SchemaVersion)
		if !ok {
			t.Fatalf("%s: no kind for %q", name, head.SchemaVersion)
		}
		for _, p := range []sigverify.Purpose{sigverify.PurposeAuthorise, sigverify.PurposeReplay} {
			if err := reg.VerifyDocument(p, kind, "ten_aa", raw); err != nil {
				t.Errorf("%s purpose %v: %v", name, p, err)
			}
			if err := reg.VerifyDocument(p, kind, "ten_other", raw); !errors.Is(err, sigverify.ErrTenant) {
				t.Errorf("%s purpose %v: a wrong expected tenant gave %v", name, p, err)
			}
		}
	}
}

func TestTheIssuerChoosesTheFormFromTheActiveSignerAndFromNothingElse(t *testing.T) {
	ctx := context.Background()
	d := decision(t, decide.Allow)
	k := keys(t) // a key-file ring: no backend, no limit
	g, err := issuer(t, k).IssueStep(ctx, d, step())
	if err != nil || g.V1 == nil || g.V2 != nil || g.V3 != nil {
		t.Fatalf("a ring signs a plain step as v1: %+v %v", g, err)
	}
	slotStep := step()
	slotStep.Slot = &grants.GovernedSlot{Family: "zed.slot.original_debit", SubjectRef: "zed.transaction:TX88213", Epoch: 1}
	if g, err = issuer(t, k).IssueStep(ctx, d, slotStep); err != nil || g.V2 == nil || g.V1 != nil || g.V3 != nil {
		t.Fatalf("a ring signs a governed step as v2: %+v %v", g, err)
	}
	big, err := issuer(t, k).IssueStep(ctx, d, bigStep())
	if err != nil || big.V1 == nil {
		t.Fatalf("a ring has no limit, so even an oversize grant keeps the full form: %+v %v", big, err)
	}
	m := granttest.NewManaged(t, "form")
	for name, s := range map[string]grants.Step{"plain": step(), "governed": slotStep, "big": bigStep()} {
		g, err := issuer(t, m.Signer).IssueStep(ctx, d, s)
		if err != nil || g.V3 == nil || g.V1 != nil || g.V2 != nil {
			t.Fatalf("%s: a managed signer signs the digest form: %+v %v", name, g, err)
		}
		if err := m.V.VerifyGrantV3(*g.V3); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// a signer with a limit that is not managed: the form follows the size of the full message
	lim := limitedRing{Signer: k, limit: 4096}
	small, err := issuer(t, lim).IssueStep(ctx, d, step())
	if err != nil || small.V1 == nil {
		t.Fatalf("a small grant under a limit keeps the full form: %+v %v", small, err)
	}
	over, err := issuer(t, lim).IssueStep(ctx, d, bigStep())
	if err != nil || over.V3 == nil {
		t.Fatalf("a grant over the limit takes the digest form: %+v %v", over, err)
	}
	if err := k.V.VerifyGrantV3(*over.V3); err != nil {
		t.Fatal(err)
	}
}

type limitedRing struct {
	grants.Signer
	limit int
}

func (l limitedRing) MessageLimit() int { return l.limit }

// A2016: an oversize grant is signed through the managed signer in the digest form, and the message the service saw is the fixed-size one; the full form of the same grant is refused by the
// signer as oversize, never split and never hashed by the signer.
func TestAnOversizeGrantIsSignedThroughTheManagedSignerInTheDigestForm(t *testing.T) {
	ctx := context.Background()
	d := decision(t, decide.Allow)
	m := granttest.NewManaged(t, "oversize")
	i := issuer(t, m.Signer)
	if _, err := i.Issue(ctx, d, bigStep()); err == nil {
		t.Fatal("the full form of an oversize grant was signed by a managed signer")
	} else {
		var se *signer.Error
		if !errors.As(err, &se) || se.Kind != signer.FailureOversize {
			t.Fatalf("the full form is refused as oversize, got %v", err)
		}
	}
	if n := len(m.Service.Requests()); n != 0 {
		t.Fatalf("an oversize message was sent to the service (%d requests)", n)
	}
	g, err := i.IssueStep(ctx, d, bigStep())
	if err != nil || g.V3 == nil {
		t.Fatalf("%+v %v", g, err)
	}
	if err := m.V.VerifyGrantV3(*g.V3); err != nil {
		t.Fatal(err)
	}
	reqs := m.Service.Requests()
	if len(reqs) != 1 || len(reqs[0].Message) != len(crypto.DigestSigningMessage(crypto.GrantLabelV2, nil)) {
		t.Fatalf("the service saw %d requests, message sizes %v: want one of the fixed size", len(reqs), sizes(reqs))
	}
	if m.Service.LargestMessage() > keyservicetest.MessageLimit {
		t.Fatalf("the largest message %d is over the limit", m.Service.LargestMessage())
	}
	// the same grant of the same step, under the key ring, verifies in both worlds: round trip under the ring-key path
	k := keys(t)
	rg, err := issuer(t, k).IssueV3(ctx, d, bigStep())
	if err != nil || k.V.VerifyGrantV3(rg) != nil {
		t.Fatalf("round trip under the ring key: %v", err)
	}
}

func sizes(r []keyservicetest.Request) []int {
	var out []int
	for _, x := range r {
		out = append(out, len(x.Message))
	}
	return out
}

// INV-03: a signer that fails or lies gives no grant, in the digest form as in the full.
func TestAFailingOrLyingManagedSignerGivesNoDigestGrant(t *testing.T) {
	ctx := context.Background()
	d := decision(t, decide.Allow)
	for name, f := range map[string]keyservicetest.Fault{"denied": keyservicetest.FaultDenied, "down": keyservicetest.FaultDropConnection, "disabled key": keyservicetest.FaultDisabled,
		"another message signed": keyservicetest.FaultWrongMessage, "another key's signature": keyservicetest.FaultWrongKey, "short signature": keyservicetest.FaultShortSignature} {
		m := granttest.NewManaged(t, "fault "+name)
		m.Service.SetFault(f)
		g, err := issuer(t, m.Signer).IssueStep(ctx, d, step())
		if err == nil || g.V3 != nil || g.V1 != nil || g.V2 != nil {
			t.Errorf("%s: a grant came out of a failing signer: %+v %v", name, g, err)
		}
		if !errors.Is(err, signer.ErrUnavailable) {
			t.Errorf("%s: %v is not a signer failure", name, err)
		}
	}
	// a cancelled context signs nothing
	m := granttest.NewManaged(t, "cancel")
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if g, err := issuer(t, m.Signer).IssueStep(cctx, d, step()); err == nil || g.V3 != nil {
		t.Fatalf("a cancelled context issued a grant: %+v %v", g, err)
	}
	if len(m.Service.Requests()) != 0 {
		t.Fatal("a cancelled context reached the service")
	}
}

// A signer that signs a different message than it was given is caught by the managed signer itself (it verifies under the pinned key); a ring that is made to sign the wrong form is caught here.
func TestAGrantSignedInTheWrongFormByTheActiveSignerDoesNotVerify(t *testing.T) {
	k := keys(t)
	wrong := wrongForm{Signer: k}
	g, err := issuer(t, wrong).IssueV3(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	if err := k.V.VerifyGrantV3(g); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a signer that signs the bytes it was not given produced a verifying grant: %v", err)
	}
}

// wrongForm signs the first byte flipped.
type wrongForm struct{ grants.Signer }

func (w wrongForm) Sign(ctx context.Context, msg []byte) (string, error) {
	m := append([]byte(nil), msg...)
	m[0] ^= 1
	return w.Signer.Sign(ctx, m)
}

func TestTheV3VerifierIsSafeUnderConcurrentUse(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueV3(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			x := g
			if n%2 == 1 {
				x.PlanStep++
			}
			if got := k.V.VerifyGrantV3(x); (got == nil) != (n%2 == 0) {
				t.Errorf("goroutine %d: %v", n, got)
			}
		}(n)
	}
	wg.Wait()
}

// Added after hand mutant M4 survived: a version guard whose only test changed the version after signing was caught by the signature, not by the guard. Here the document is SIGNED with its odd version, in
// the digest form, by a genuine Trust key; the verifier must still refuse it, because no kind reads that version.
func TestADocumentSignedByTrustUnderAVersionNoKindReadsIsRefused(t *testing.T) {
	k := keys(t)
	ctx := context.Background()
	g, err := issuer(t, k).IssueV3(ctx, decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"4.0", "30.0", "3", "3.", ".0", "03.0", "3.0.1", " 3.0", "2.0", "1.0", ""} {
		x := g
		x.SchemaVersion = v
		sig, err := k.Ring.Sign(ctx, crypto.DigestSigningMessage(crypto.GrantLabelV2, canonOfV3(t, x)))
		if err != nil {
			t.Fatal(err)
		}
		x.Sig = contracts.CommonV3Sig{KeyId: g.Sig.KeyId, Value: sig}
		if err := k.V.VerifyGrantV3(x); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a v3 grant signed by Trust under the version %q verifies: %v", v, err)
		}
	}
	// the same for a confirmation request and a Decision Record
	r := requestV2(t)
	for _, v := range []string{"3.0", "20.0", "2", "1.0", ""} {
		x := r
		x.SchemaVersion = v
		sig, err := k.Ring.Sign(ctx, crypto.DigestSigningMessage(crypto.ConfirmationRequestLabel, canonOfRequestV2(t, x)))
		if err != nil {
			t.Fatal(err)
		}
		x.Sig = contracts.CommonV3Sig{KeyId: "trust.ed25519.2", Value: sig}
		if err := k.V.VerifyConfirmationRequestV2(x); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a v2 request signed by Trust under the version %q verifies: %v", v, err)
		}
	}
	rec := recordV4(t, "allow_all_nine_members.json")
	for _, v := range []string{"3.0", "40.0", "4", "2.0", ""} {
		x := rec
		x.SchemaVersion = v
		sig, err := k.Ring.Sign(ctx, crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, signedBody(t, x, "trust.ed25519.2")))
		if err != nil {
			t.Fatal(err)
		}
		x.Sig = contracts.CommonV3Sig{KeyId: "trust.ed25519.2", Value: sig}
		if err := k.V.VerifyRecordV4(x); err == nil {
			t.Errorf("a v4 record signed by Trust under the version %q verifies", v)
		}
	}
}
