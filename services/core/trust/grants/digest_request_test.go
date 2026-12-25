package grants_test

// SEC-24 slice A2130 (A2016; REQ-SEC-005, REQ-TRU-009; INV-03, INV-12; SoT §47.4; AGENT-15; SYNTHETIC, AGENT-25): confirmation-request.v2 is the new major of a confirmation request whose signature is
// over the fixed-size digest message (the label of the request, one 0x00 byte, the SHA-256 digest of the canonical bytes). Trust signs the form the ACTIVE signer needs (platform/signer.DigestFormFor):
// a managed signer, or one whose limit the full message would exceed, gets major 2; every other signer keeps major 1. A request of either major verifies as it always did, and no form verifies as the other.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

func requestV2(t *testing.T) contracts.ConfirmationRequestV2 {
	t.Helper()
	r, err := grants.ConfirmationRequestV2Of(confirmationRequest())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func canonOfRequestV2(t *testing.T, r contracts.ConfirmationRequestV2) []byte {
	t.Helper()
	raw, err := json.Marshal(r)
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

func TestAV2ConfirmationRequestIsSignedOverTheDigestMessageAndVerifies(t *testing.T) {
	k := keys(t)
	r := requestV2(t)
	if r.SchemaVersion != "2.0" {
		t.Fatalf("version %q", r.SchemaVersion)
	}
	sig, err := grants.SignConfirmationRequestV2(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	if err := k.V.VerifyConfirmationRequestV2(r); err != nil {
		t.Fatalf("a freshly signed v2 request does not verify: %v", err)
	}
	raw, _ := hex.DecodeString(sig.Value)
	pub := k.Ring.Public(sig.KeyId)
	canon := canonOfRequestV2(t, r)
	if !ed25519.Verify(pub, crypto.DigestSigningMessage(crypto.ConfirmationRequestLabel, canon), raw) {
		t.Fatal("not the digest message (independent check)")
	}
	if ed25519.Verify(pub, crypto.ConfirmationRequestSigningMessage(canon), raw) {
		t.Fatal("the signature also verifies over the full form")
	}
	reg := k.Registry(t, nil)
	whole, _ := json.Marshal(r)
	kind, ok := sigverify.KindForVersion(sigverify.FamilyConfirmationRequest, r.SchemaVersion)
	if !ok {
		t.Fatal("no kind for major 2")
	}
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, kind, "ten_aa", whole); err != nil {
		t.Fatalf("the registry: %v", err)
	}
}

func TestEveryFaultOfAV2ConfirmationRequestIsRefused(t *testing.T) {
	k := keys(t)
	r := requestV2(t)
	sig, err := grants.SignConfirmationRequestV2(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	for name, f := range map[string]func(*contracts.ConfirmationRequestV2){
		"tenant":            func(c *contracts.ConfirmationRequestV2) { c.TenantId = "ten_bb" },
		"decision":          func(c *contracts.ConfirmationRequestV2) { c.DecisionId = "dec_other" },
		"binding":           func(c *contracts.ConfirmationRequestV2) { c.BindingHash = contracts.CommonV3Hash("sha256:" + strings.Repeat("c", 64)) },
		"requirement":       func(c *contracts.ConfirmationRequestV2) { c.ApproverRequirement = "SELF" },
		"display":           func(c *contracts.ConfirmationRequestV2) { c.Display.Action = "Close a case record" },
		"expiry":            func(c *contracts.ConfirmationRequestV2) { c.ExpiresAt = "2030-01-01T00:00:00Z" },
		"version 1.0":       func(c *contracts.ConfirmationRequestV2) { c.SchemaVersion = "1.0" },
		"version 3.0":       func(c *contracts.ConfirmationRequestV2) { c.SchemaVersion = "3.0" },
		"version 20.0":      func(c *contracts.ConfirmationRequestV2) { c.SchemaVersion = "20.0" },
		"version no minor":  func(c *contracts.ConfirmationRequestV2) { c.SchemaVersion = "2" },
		"another key":       func(c *contracts.ConfirmationRequestV2) { c.Sig.KeyId = "trust.ed25519.1" },
		"a stranger's key":  func(c *contracts.ConfirmationRequestV2) { c.Sig.KeyId = "core-execution.ed25519.1" },
		"no signature":      func(c *contracts.ConfirmationRequestV2) { c.Sig.Value = "" },
		"a short signature": func(c *contracts.ConfirmationRequestV2) { c.Sig.Value = c.Sig.Value[:126] },
	} {
		c := r
		f(&c)
		if err := k.V.VerifyConfirmationRequestV2(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: %v, want ErrSignature", name, err)
		}
	}
	// the forms do not cross: a v1 request signed in the full form, relabelled 2.0, and a v2 signed in the full form
	v1 := confirmationRequest()
	s1, err := grants.SignConfirmationRequest(context.Background(), k, v1)
	if err != nil {
		t.Fatal(err)
	}
	asV2 := requestV2(t)
	asV2.Sig = contracts.CommonV3Sig(s1)
	if err := k.V.VerifyConfirmationRequestV2(asV2); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a full-form signature verifies as a v2 request: %v", err)
	}
	v1.Sig = contracts.CommonV1Sig(sig)
	if err := k.V.VerifyConfirmationRequest(v1); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a digest-form signature verifies as a v1 request: %v", err)
	}
	// only Trust's Ed25519 signer signs it
	if _, err := grants.SignConfirmationRequestV2(context.Background(), nil, requestV2(t)); err == nil {
		t.Fatal("a nil signer signed")
	}
	if _, err := grants.SignConfirmationRequestV2(context.Background(), keys2Other(t), requestV2(t)); err == nil {
		t.Fatal("a signer of another identity signed a confirmation request")
	}
}

func keys2Other(t *testing.T) grants.Signer {
	t.Helper()
	return sigtest.NewRing(t, "other identity", "core-execution.ed25519.1")
}

func TestTheRequestFormIsChosenFromTheActiveSigner(t *testing.T) {
	ctx := context.Background()
	k := keys(t)
	got, err := grants.SignConfirmationRequestFor(ctx, k, confirmationRequest())
	if err != nil || got.V1 == nil || got.V2 != nil || got.V1.SchemaVersion != "1.0" || k.V.VerifyConfirmationRequest(*got.V1) != nil {
		t.Fatalf("a ring keeps the full form: %+v %v", got, err)
	}
	m := granttest.NewManaged(t, "request")
	got, err = grants.SignConfirmationRequestFor(ctx, m.Signer, confirmationRequest())
	if err != nil || got.V2 == nil || got.V1 != nil || m.V.VerifyConfirmationRequestV2(*got.V2) != nil {
		t.Fatalf("a managed signer signs the digest form: %+v %v", got, err)
	}
	// oversize: a display larger than the key service accepts is signed in the digest form, and refused in the full form
	big := confirmationRequest()
	big.Display.Action = strings.Repeat("A long action. ", 400)
	if _, err := grants.SignConfirmationRequest(ctx, m.Signer, big); err == nil {
		t.Fatal("the full form of an oversize request was signed by a managed signer")
	} else if se := new(signer.Error); !errors.As(err, &se) || se.Kind != signer.FailureOversize {
		t.Fatalf("want oversize, got %v", err)
	}
	got, err = grants.SignConfirmationRequestFor(ctx, m.Signer, big)
	if err != nil || got.V2 == nil || m.V.VerifyConfirmationRequestV2(*got.V2) != nil {
		t.Fatalf("an oversize request through the managed signer: %+v %v", got, err)
	}
	// a signer with a limit that is not managed: the form follows the size
	lim := limitedRing{Signer: k, limit: 4096}
	small, err := grants.SignConfirmationRequestFor(ctx, lim, confirmationRequest())
	over, err2 := grants.SignConfirmationRequestFor(ctx, lim, big)
	if err != nil || err2 != nil || small.V1 == nil || over.V2 == nil {
		t.Fatalf("a limited signer: %+v %v / %+v %v", small, err, over, err2)
	}
	// a failing or lying managed signer gives no request, and a cancelled context reaches no service
	for name, f := range map[string]keyservicetest.Fault{"denied": keyservicetest.FaultDenied, "down": keyservicetest.FaultDropConnection, "another message signed": keyservicetest.FaultWrongMessage} {
		x := granttest.NewManaged(t, "request fault "+name)
		x.Service.SetFault(f)
		if got, err := grants.SignConfirmationRequestFor(ctx, x.Signer, confirmationRequest()); err == nil || got.V1 != nil || got.V2 != nil || !errors.Is(err, signer.ErrUnavailable) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	x := granttest.NewManaged(t, "request cancel")
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := grants.SignConfirmationRequestFor(cctx, x.Signer, confirmationRequest()); err == nil || got.V2 != nil || len(x.Service.Requests()) != 0 {
		t.Fatalf("a cancelled context signed: %+v %v", got, err)
	}
}
