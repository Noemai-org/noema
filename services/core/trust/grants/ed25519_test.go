package grants_test

// SEC-20 (P2 slice 2; REQ-SEC-005, REQ-TRU-008, REQ-EXE-001; INV-03, INV-29; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). Written before the Ed25519 signer is the only signer: Trust signs
// grants and Decision Records with a per-power Ed25519 key under the key ID trust.ed25519.<N>, and everything is verified through the registry of public keys. The old HMAC ring is gone.

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

const tenant = "ten_aa"

func edRing(t *testing.T) *sigtest.Ring {
	t.Helper()
	return sigtest.NewRing(t, "grants", "trust.ed25519.2", "trust.ed25519.1")
}

func edIssuer(t *testing.T, s grants.Signer) *grants.Issuer {
	t.Helper()
	i, err := grants.NewIssuer(s, ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func verifier(t *testing.T, r *sigtest.Ring, status map[string]sigverify.Status) (*grants.Verifier, *sigverify.Registry) {
	t.Helper()
	reg := r.Registry(t, status)
	v, err := grants.NewVerifier(reg)
	if err != nil {
		t.Fatal(err)
	}
	return v, reg
}

func doc(t *testing.T, g any) []byte {
	t.Helper()
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// REQ-TRU-008, REQ-SEC-005: a grant of either major is signed with Ed25519 under the newest key and verifies through the registry and through the Verifier.
func TestAnEd25519SignerIssuesGrantsThatAreAuthorised(t *testing.T) {
	r := edRing(t)
	v, reg := verifier(t, r, nil)
	i := edIssuer(t, r)
	g1, err := i.Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	g2, err := i.IssueV2(context.Background(), decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	if g1.Sig.KeyId != "trust.ed25519.2" || g2.Sig.KeyId != "trust.ed25519.2" || len(g1.Sig.Value) != 128 || len(g2.Sig.Value) != 128 {
		t.Fatalf("key IDs %q %q, signature lengths %d %d", g1.Sig.KeyId, g2.Sig.KeyId, len(g1.Sig.Value), len(g2.Sig.Value))
	}
	if err := v.VerifyGrant(g1); err != nil {
		t.Errorf("v1: %v", err)
	}
	if err := v.VerifyGrantV2(g2); err != nil {
		t.Errorf("v2: %v", err)
	}
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, tenant, doc(t, g1)); err != nil {
		t.Errorf("v1 document: %v", err)
	}
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV2, tenant, doc(t, g2)); err != nil {
		t.Errorf("v2 document: %v", err)
	}
	// each major has its own label: a v2 grant's document is no v1 grant
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, tenant, doc(t, g2)); err == nil {
		t.Error("a v2 grant verified as v1")
	}
}

// REQ-TRU-008, AGENT-22: the issuer starts only with a signer that is Ed25519 and carries a Trust key ID. HMAC, another identity's key, and an HMAC-looking ID are refused.
func TestTheIssuerRefusesAnySignerButATrustEd25519One(t *testing.T) {
	good := edRing(t)
	other := sigtest.NewRing(t, "grants", "core-execution.ed25519.1")
	legacy := sigtest.NewRing(t, "grants", "grant.hmac.1")
	for name, s := range map[string]grants.Signer{
		"nil":                      nil,
		"another identity":         other,
		"an HMAC-looking key ID":   legacy,
		"an HMAC algorithm":        algSigner{good, "hmac-sha256"},
		"no algorithm":             algSigner{good, ""},
		"an upper-case algorithm":  algSigner{good, "ED25519"},
		"no key ID":                idSigner{good, ""},
		"a leading zero in the ID": idSigner{good, "trust.ed25519.01"},
		"a longer identity":        idSigner{good, "trust-2.ed25519.1"},
		"a suffix":                 idSigner{good, "trust.ed25519.1.old"},
	} {
		if _, err := grants.NewIssuer(s, ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute); err == nil {
			t.Errorf("%s: an issuer started", name)
		}
	}
	for id, want := range map[string]bool{"trust.ed25519.1": true, "trust.ed25519.999999": true, "trust.ed25519.0": false, "trust.ed25519.1000000": false, "grant.hmac.1": false, "core-trust.ed25519.1": false, "": false, "trust.ed25519.1\n": false} {
		if grants.IsTrustKeyID(id) != want {
			t.Errorf("IsTrustKeyID(%q) = %v", id, !want)
		}
	}
}

type algSigner struct {
	*sigtest.Ring
	alg string
}

func (a algSigner) Algorithm() string { return a.alg }

type idSigner struct {
	*sigtest.Ring
	id string
}

func (a idSigner) KeyID() string { return a.id }

// A signer that fails issues no grant, for the three signing paths (v1, v2 and the agent's step).
func TestAnEd25519SignerThatFailsIssuesNoGrantOnAnyPath(t *testing.T) {
	boom := errors.New("boom")
	i := edIssuer(t, ringSigner{Ring: edRing(t), err: boom})
	if g, err := i.Issue(context.Background(), decision(t, decide.Allow), step()); !errors.Is(err, boom) || g.Sig.Value != "" {
		t.Errorf("v1: %+v %v", g, err)
	}
	if g, err := i.IssueV2(context.Background(), decision(t, decide.Allow), step(), slot()); !errors.Is(err, boom) || g.Sig.Value != "" {
		t.Errorf("v2: %+v %v", g, err)
	}
	st := step()
	st.Agent = &grants.AgentActor{DelegationRef: "dlg_01"}
	if g, err := i.IssueStepV2(context.Background(), decision(t, decide.Allow), st); !errors.Is(err, boom) || g.Sig.Value != "" {
		t.Errorf("agent: %+v %v", g, err)
	}
}

// INV-03: every member of a grant is under the signature. Changing, removing or adding any member breaks it; so does naming another key, another tenant or another major.
func TestEveryMemberOfAGrantIsCoveredByTheSignature(t *testing.T) {
	r := edRing(t)
	_, reg := verifier(t, r, nil)
	i := edIssuer(t, r)
	st := step()
	st.ConfirmationEventID = "cfe_01"
	st.Agent = &grants.AgentActor{DelegationRef: "dlg_01"}
	v1, err := i.Issue(context.Background(), decision(t, decide.Allow), withoutAgent(st))
	if err != nil {
		t.Fatal(err)
	}
	v2, err := i.IssueStepV2(context.Background(), decision(t, decide.Allow), withSlot(st))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		kind sigverify.Kind
		doc  []byte
	}{"v1": {sigverify.GrantV1, doc(t, v1)}, "v2 with a slot and an agent": {sigverify.GrantV2, doc(t, v2)}} {
		if err := reg.VerifyDocument(sigverify.PurposeAuthorise, c.kind, tenant, c.doc); err != nil {
			t.Fatalf("%s: the issued grant does not verify: %v", name, err)
		}
		var m map[string]any
		if err := json.Unmarshal(c.doc, &m); err != nil {
			t.Fatal(err)
		}
		members := 0
		for k, val := range m {
			if k == "sig" {
				continue
			}
			members++
			for how, mut := range map[string]func(map[string]any){
				"changed": func(d map[string]any) { d[k] = changed(val) },
				"removed": func(d map[string]any) { delete(d, k) },
			} {
				d := clone(t, m)
				mut(d)
				if err := reg.VerifyDocument(sigverify.PurposeAuthorise, c.kind, tenant, doc(t, d)); err == nil {
					t.Errorf("%s: member %q %s and the grant still verifies", name, k, how)
				}
			}
		}
		if members < 18 {
			t.Errorf("%s: only %d members under test", name, members)
		}
		d := clone(t, m)
		d["extra"] = "x"
		if err := reg.VerifyDocument(sigverify.PurposeAuthorise, c.kind, tenant, doc(t, d)); err == nil {
			t.Errorf("%s: an added member still verifies", name)
		}
		d = clone(t, m)
		d["sig"].(map[string]any)["key_id"] = "trust.ed25519.1"
		if err := reg.VerifyDocument(sigverify.PurposeAuthorise, c.kind, tenant, doc(t, d)); !errors.Is(err, sigverify.ErrSignature) {
			t.Errorf("%s: the same signature under the other key: %v", name, err)
		}
		if err := reg.VerifyDocument(sigverify.PurposeAuthorise, c.kind, "ten_bb", c.doc); !errors.Is(err, sigverify.ErrTenant) {
			t.Errorf("%s: another tenant: %v", name, err)
		}
	}
}

func withoutAgent(s grants.Step) grants.Step { s.Agent = nil; return s }

func withSlot(s grants.Step) grants.Step {
	s.Slot = &grants.GovernedSlot{Family: "zed.slot.original_debit", SubjectRef: s.TargetRef, Epoch: 1}
	return s
}

func clone(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(doc(t, m), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func changed(v any) any {
	switch x := v.(type) {
	case string:
		return x + "x"
	case bool:
		return !x
	case []any:
		return append(append([]any(nil), x...), "x")
	case map[string]any:
		out := map[string]any{"x": "y"}
		for k, e := range x {
			out[k] = e
		}
		return out
	}
	return "x"
}

// SoT §47.4: wrong key, retired key, revoked key and algorithm confusion all fail closed, and the refusal is a typed error.
func TestAGrantUnderAWrongRetiredRevokedOrConfusedKeyAuthorisesNothing(t *testing.T) {
	r := edRing(t)
	g, err := edIssuer(t, r).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	raw := doc(t, g)
	for name, c := range map[string]struct {
		status map[string]sigverify.Status
		want   error
	}{
		"retired": {map[string]sigverify.Status{"trust.ed25519.2": sigverify.StatusRetired}, sigverify.ErrKeyStatus},
		"revoked": {map[string]sigverify.Status{"trust.ed25519.2": sigverify.StatusRevoked}, sigverify.ErrKeyStatus},
	} {
		_, reg := verifier(t, r, c.status)
		if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, tenant, raw); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// the wrong key: the registry holds a different key under the same ID
	wrong := sigtest.NewRing(t, "another", "trust.ed25519.2", "trust.ed25519.1")
	if err := wrong.Registry(t, nil).VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, tenant, raw); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("wrong key: %v", err)
	}
	// algorithm confusion: an HMAC-length signature under an Ed25519 key ID, and an HMAC key under an Ed25519-looking ID
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["sig"] = map[string]any{"key_id": "trust.ed25519.2", "value": crypto.Sign([]byte(strings.Repeat("k", 32)), crypto.GrantSigningMessage([]byte(`{}`)))}
	_, reg := verifier(t, r, nil)
	if err := reg.VerifyDocument(sigverify.PurposeAuthorise, sigverify.GrantV1, tenant, doc(t, m)); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("an HMAC-looking signature under an Ed25519 key ID: %v", err)
	}
	if _, err := sigverify.NewRegistry([]sigverify.Key{{ID: "trust.ed25519.2", Algorithm: sigverify.HMACSHA256, Secret: []byte(strings.Repeat("k", 32)), Status: sigverify.StatusActive}}); err == nil {
		t.Error("an HMAC key was registered under an Ed25519 key ID")
	}
}

// REQ-AUD-006: a Decision Record v2 and v3 are signed with the same Trust key, under their own labels, with the key_id bound; the signature is stable and a record of another major is refused.
func TestARecordIsSignedWithTheTrustKeyAndVerifies(t *testing.T) {
	r := edRing(t)
	v, reg := verifier(t, r, nil)
	rec := record(t)
	sig, err := grants.SignRecordV2(context.Background(), r, rec)
	if err != nil || sig.KeyId != "trust.ed25519.2" || len(sig.Value) != 128 {
		t.Fatalf("%+v %v", sig, err)
	}
	rec.Sig = sig
	if err := v.VerifyRecord(rec); err != nil {
		t.Fatalf("v2: %v", err)
	}
	if again, _ := grants.SignRecordV2(context.Background(), r, rec); again != sig {
		t.Fatalf("signing a signed record is not stable")
	}
	s, err := grants.SignedRecordV2(rec)
	if err != nil || s.Kind != sigverify.DecisionRecordV2 || s.KeyID != sig.KeyId || s.Tenant != string(rec.TenantId) {
		t.Fatalf("%+v %v", s, err)
	}
	if err := reg.Authorise(s); err != nil {
		t.Errorf("v2 through the registry: %v", err)
	}
	rec3 := recordV3(t, "allow_without_new_members.json")
	sig3, err := grants.SignRecordV3(context.Background(), r, rec3)
	if err != nil {
		t.Fatal(err)
	}
	rec3.Sig = sig3
	if err := v.VerifyRecordV3(rec3); err != nil {
		t.Fatalf("v3: %v", err)
	}
	s3, _ := grants.SignedRecordV3(rec3)
	if err := reg.Authorise(s3); err != nil {
		t.Errorf("v3 through the registry: %v", err)
	}
	if err := v.VerifyRecord(rec); err != nil {
		t.Fatal(err)
	}
	// a v2 record's signature is no v3 signature
	asV3 := s
	asV3.Kind = sigverify.DecisionRecordV3
	if err := reg.Authorise(asV3); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("a v2 signature verified as v3: %v", err)
	}
	rec.SchemaVersion = "1.0"
	if _, err := grants.SignRecordV2(context.Background(), r, rec); !errors.Is(err, grants.ErrRecordVersion) {
		t.Errorf("a record of major 1 was signed: %v", err)
	}
}

// Ruling A13: a retired key's records still replay and never authorise; the window is checked after the signature.
func TestARecordUnderARetiredKeyReplaysButDoesNotAuthorise(t *testing.T) {
	r := edRing(t)
	rec := record(t)
	rec.Sig, _ = grants.SignRecordV2(context.Background(), sigtest.NewRing(t, "grants", "trust.ed25519.1"), rec)
	s, err := grants.SignedRecordV2(rec)
	if err != nil {
		t.Fatal(err)
	}
	reg := r.Registry(t, map[string]sigverify.Status{"trust.ed25519.1": sigverify.StatusRetired})
	if err := reg.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Errorf("replay: %v", err)
	}
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Errorf("authorise: %v", err)
	}
	v, _ := grants.NewVerifier(reg)
	if err := v.VerifyRecordAt(rec, time.Date(2026, 10, 1, 9, 47, 5, 0, time.UTC)); err == nil {
		t.Error("a record under a retired key verified for the live path")
	}
}
