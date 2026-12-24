package grants_test

// TRU-05 slice 1: a Decision Grant is built only from an ALLOW decision, one per write plan step, with every SoT 43.2 field, a nonce from a
// CSPRNG, and a signature over the canonical JSON (JCS) with a key_id (REQ-TRU-008, INV-03, INV-25). Keys: the newest signs, either of
// two verifies during rotation, a retired key is rejected (REQ-SEC-005). All keys, IDs and values here are SYNTHETIC. Since SEC-20 (SoT §47.4, F-5) the signature is Ed25519 under the
// key ID trust.ed25519.<N>; these tests were HMAC tests (keys k1 and k2) and keep their assertions.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"os"

	"bytes"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

var (
	epoch = time.Date(2026, 11, 4, 16, 0, 0, 0, time.UTC)
	sha   = func(c string) contracts.CommonV1Hash {
		return contracts.CommonV1Hash("sha256:" + strings.Repeat(c, 64))
	}
)

func basis() decide.Basis {
	return decide.Basis{PackVersion: "sim.pack@1.0.0", PolicyRules: []decide.PolicyRuleVersion{{RuleID: "sim.pol.default.permit_case_writes", PolicyID: "sim.pol", Version: "3.1"}},
		EvidenceSnapshotID: "snap_01", EvidenceFreshness: []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: epoch.Unix() - 30, Source: "sim.src.ledger", AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitBySource}}, EvaluatedAt: epoch.Unix()}
}

func decision(t *testing.T, o decide.Outcome) decide.Decision {
	t.Helper()
	adm := decide.Admit(decide.IntentView{Version: 2})
	r, _ := adm.Resolved()
	pass := decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass}
	reason, err := decide.Core("NOT_AUTHORIZED")
	if err != nil {
		t.Fatal(err)
	}
	var d decide.Decision
	switch o {
	case decide.Allow:
		d, err = r.Allow(pass)
	case decide.Confirm:
		d, err = r.Confirm(pass)
	case decide.Reject:
		d, err = r.Reject(decide.Authority{Technical: decide.Pass, Policy: decide.Fail, Business: decide.NotEvaluated}, reason)
	case decide.Wait:
		d, err = r.Wait(pass, epoch.Unix()+60, reason)
	default:
		u, _ := decide.Admit(decide.IntentView{Version: 2, MaterialFlags: []string{"X"}}).Unresolved()
		if o == decide.Clarify {
			d, err = u.Clarify(decide.Clarification{}, reason)
		} else {
			d, err = u.Escalate(reason)
		}
	}
	if err != nil {
		t.Fatalf("%s: %v", o, err)
	}
	d, err = d.WithBasis(basis())
	if err != nil {
		t.Fatalf("%s basis: %v", o, err)
	}
	return d
}

func decisionWithRules(t *testing.T, rules ...decide.PolicyRuleVersion) decide.Decision {
	t.Helper()
	r, _ := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	d, err := r.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		t.Fatal(err)
	}
	b := basis()
	b.PolicyRules = rules
	d, err = d.WithBasis(b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// permit is the freeze Permission for a capability on a target that is not frozen: the only way to get one is the gate.
func permit(t testing.TB, capability string) reconcile.Permission {
	t.Helper()
	return mustPermit(capability)
}

func step() grants.Step {
	return grants.Step{Permission: mustPermit("sim.cap.create_escalation_case"),
		TenantID: "ten_aa", CorrelationID: "corr_ABC123", DecisionID: "dec_01", PrincipalID: "usr_88213", IntentHash: sha("1"), CapabilityID: "sim.cap.create_escalation_case",
		TargetRef: "sim.transaction:TX88213", ParamsHash: sha("2"), EvidenceSetHash: sha("3"), PlanHash: sha("4"), PlanStep: 1,
		TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: "sim.transaction:TX88213", Source: "sim.src.ledger", VersionToken: "v7"}},
	}
}

func issuer(t *testing.T, signer grants.Signer) *grants.Issuer {
	t.Helper()
	i, err := grants.NewIssuer(signer, ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// testKeys is granttest's ring (trust.ed25519.2 signs, trust.ed25519.1 is still active: a rotation overlap) with an independent standard-library check of a signature.
type testKeys struct{ *granttest.Keys }

func keys(t *testing.T) *testKeys {
	t.Helper()
	return &testKeys{granttest.New(t, "grants")}
}

// VerifyBytes verifies msg under the public key the signature names, with the standard library: an independent check of what the registry accepts.
func (k *testKeys) VerifyBytes(sig contracts.CommonV1Sig, msg []byte) bool {
	pub := k.Ring.Public(sig.KeyId)
	raw, err := hex.DecodeString(sig.Value)
	return len(pub) == ed25519.PublicKeySize && err == nil && ed25519.Verify(pub, msg, raw)
}

func TestAnAllowDecisionGivesAGrantThatBindsEveryField(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	s := step()
	if string(g.TenantId) != s.TenantID || string(g.DecisionId) != s.DecisionID || string(g.PrincipalId) != s.PrincipalID || g.IntentHash != s.IntentHash ||
		string(g.CapabilityId) != s.CapabilityID || string(g.TargetRef) != s.TargetRef || g.ParamsHash != s.ParamsHash || g.EvidenceSetHash != s.EvidenceSetHash || g.PlanHash != s.PlanHash || g.PlanStep != s.PlanStep ||
		len(g.TargetVersions) != 1 || g.TargetVersions[0] != s.TargetVersions[0] || g.PolicyVersion != "sim.pol@3.1" || g.PackVersion != "sim.pack@1.0.0" || !g.SingleUse {
		t.Fatalf("%+v", g)
	}
	if string(g.NotBefore) != "2026-11-04T16:00:00Z" || string(g.ExpiresAt) != "2026-11-04T16:10:00Z" {
		t.Fatalf("validity window: %s to %s", g.NotBefore, g.ExpiresAt)
	}
	if !strings.HasPrefix(string(g.GrantId), "grt_") || !strings.HasPrefix(g.Nonce, "n_") || len(g.Nonce) != 2+32 {
		t.Fatalf("ids: %s %s", g.GrantId, g.Nonce)
	}
	if g.Sig.KeyId != "trust.ed25519.2" { // the newest key signs
		t.Fatalf("signed with %s", g.Sig.KeyId)
	}
	if err := k.Verify(g); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var back contracts.DecisionGrantV1
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the grant does not satisfy its contract: %v", err)
	}
}

// REQ-TRU-008: only an ALLOW issues a grant (grants where the decision is not ALLOW: 0).
func TestOnlyAnAllowDecisionIssuesAGrant(t *testing.T) {
	i := issuer(t, keys(t))
	for _, o := range []decide.Outcome{decide.Confirm, decide.Reject, decide.Wait, decide.Clarify, decide.Escalate} {
		if g, err := i.Issue(context.Background(), decision(t, o), step()); !errors.Is(err, grants.ErrNotAllow) || g.GrantId != "" {
			t.Errorf("%s: %v %+v", o, err, g)
		}
	}
	if _, err := i.Issue(context.Background(), decide.Decision{}, step()); !errors.Is(err, grants.ErrNotAllow) {
		t.Errorf("a zero decision: %v", err)
	}
	// an ALLOW that was never given its basis rests on nothing and issues nothing
	r, _ := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	bare, err := r.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.Issue(context.Background(), bare, step()); !errors.Is(err, grants.ErrNotAllow) {
		t.Errorf("an ALLOW without a basis: %v", err)
	}
	minimal, err := bare.WithBasis(decide.Basis{PackVersion: "sim.pack@1.0.0", EvaluatedAt: epoch.Unix()})
	if err == nil {
		if _, err := i.Issue(context.Background(), minimal, step()); !errors.Is(err, grants.ErrNotAllow) {
			t.Errorf("an ALLOW with a minimal basis: %v", err)
		}
	}
}

func TestAStepThatDoesNotMatchTheDecisionIsRefused(t *testing.T) {
	i := issuer(t, keys(t))
	d := decision(t, decide.Allow)
	for name, mod := range map[string]func(*grants.Step){
		"no tenant":            func(s *grants.Step) { s.TenantID = "" },
		"no principal":         func(s *grants.Step) { s.PrincipalID = "" },
		"a negative plan step": func(s *grants.Step) { s.PlanStep = -1 },
		"no params hash":       func(s *grants.Step) { s.ParamsHash = "" },
		"no evidence set hash": func(s *grants.Step) { s.EvidenceSetHash = "" },
		"no plan hash":         func(s *grants.Step) { s.PlanHash = "" },
		"no capability":        func(s *grants.Step) { s.CapabilityID = "" },
		"no target":            func(s *grants.Step) { s.TargetRef = "" },
	} {
		s := step()
		mod(&s)
		if g, err := i.Issue(context.Background(), d, s); !errors.Is(err, grants.ErrStep) || g.GrantId != "" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Ruling committed by the Repo Steward (Architect, 5 Nov 2026): a grant binds the exact policy_id and version it was decided under.
// Versions compare only within the same policy_id (as dotted numbers: 3.10 is newer than 3.9); the newest across policy IDs is never picked.
// A basis that names more than one policy ID needs the step to say which one the grant is for; a policy ID the basis does not name is refused.
func TestAGrantBindsTheExactPolicyItWasDecidedUnder(t *testing.T) {
	i := issuer(t, keys(t))
	rule := func(id, pol, ver string) decide.PolicyRuleVersion {
		return decide.PolicyRuleVersion{RuleID: id, PolicyID: pol, Version: ver}
	}
	for name, c := range map[string]struct {
		rules  []decide.PolicyRuleVersion
		policy string // Step.PolicyID; empty when the basis names one policy
		want   string
	}{
		"one version": {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.1")}, "", "sim.pol@3.1"},
		"two versions of one policy, newest last":  {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.1"), rule("b", "sim.pol", "3.2")}, "", "sim.pol@3.2"},
		"two versions of one policy, newest first": {[]decide.PolicyRuleVersion{rule("b", "sim.pol", "3.2"), rule("a", "sim.pol", "3.1")}, "", "sim.pol@3.2"},
		"numeric, not text":                        {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.9"), rule("b", "sim.pol", "3.10")}, "", "sim.pol@3.10"},
		"three parts":                              {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.1"), rule("b", "sim.pol", "3.1.2")}, "", "sim.pol@3.1.2"},
		"repeated version":                         {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.1"), rule("b", "sim.pol", "3.1")}, "", "sim.pol@3.1"},
		"two policies: the named one, though the other has a higher version":      {[]decide.PolicyRuleVersion{rule("a", "sim.aaa", "9.0"), rule("b", "sim.zzz", "1.0")}, "sim.zzz", "sim.zzz@1.0"},
		"two policies: the named one, in the other order":                         {[]decide.PolicyRuleVersion{rule("b", "sim.zzz", "1.0"), rule("a", "sim.aaa", "9.0")}, "sim.zzz", "sim.zzz@1.0"},
		"the same version string under two policy IDs: naming one gives that one": {[]decide.PolicyRuleVersion{rule("a", "sim.aaa", "1.0"), rule("b", "sim.zzz", "1.0")}, "sim.zzz", "sim.zzz@1.0"},
		"the same version string under two policy IDs: naming the other gives it": {[]decide.PolicyRuleVersion{rule("a", "sim.aaa", "1.0"), rule("b", "sim.zzz", "1.0")}, "sim.aaa", "sim.aaa@1.0"},
		"a leading-zero version is schema-valid (Codex P2)":                       {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "03.01")}, "", "sim.pol@03.01"},
		"leading zeros compare as numbers: 3.010 is newer than 3.9":               {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.9"), rule("b", "sim.pol", "3.010")}, "", "sim.pol@3.010"},
		"two policies: the named one with two versions":                           {[]decide.PolicyRuleVersion{rule("a", "sim.aaa", "9.0"), rule("b", "sim.zzz", "1.0"), rule("c", "sim.zzz", "1.1")}, "sim.zzz", "sim.zzz@1.1"},
	} {
		s := step()
		s.PolicyID = c.policy
		g, err := i.Issue(context.Background(), decisionWithRules(t, c.rules...), s)
		if err != nil || g.PolicyVersion != c.want {
			t.Errorf("%s: got %q, %v, want %q", name, g.PolicyVersion, err, c.want)
		}
	}
	// refused, never guessed: two policies and none named; a policy the basis does not name; a version the contract cannot carry
	two := []decide.PolicyRuleVersion{rule("a", "sim.aaa", "9.0"), rule("b", "sim.zzz", "1.0")}
	for name, c := range map[string]struct {
		rules  []decide.PolicyRuleVersion
		policy string
	}{
		"two policies and none named":          {two, ""},
		"a policy the basis does not name":     {two, "sim.mmm"},
		"a policy named but none in the basis": {[]decide.PolicyRuleVersion{rule("a", "sim.pol", "3.1")}, "sim.other"},
	} {
		s := step()
		s.PolicyID = c.policy
		if g, err := i.Issue(context.Background(), decisionWithRules(t, c.rules...), s); !errors.Is(err, grants.ErrStep) || g.GrantId != "" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range []string{"three", "3..1", "3.", "-1.0", "3.1-rc1", "+3.1", "3.1 ", "\u0663.\u0661"} {
		if g, err := i.Issue(context.Background(), decisionWithRules(t, rule("a", "sim.pol", bad)), step()); !errors.Is(err, grants.ErrStep) || g.GrantId != "" {
			t.Errorf("a malformed version %q: %v", bad, err)
		}
	}
}

func TestEveryGrantHasItsOwnIDAndNonceAndAnEntropyFailureIsAnError(t *testing.T) {
	i := issuer(t, keys(t))
	d := decision(t, decide.Allow)
	seenID, seenNonce := map[contracts.CommonV1GrantId]bool{}, map[string]bool{}
	for n := 0; n < 500; n++ {
		g, err := i.Issue(context.Background(), d, step())
		if err != nil {
			t.Fatal(err)
		}
		if seenID[g.GrantId] || seenNonce[g.Nonce] {
			t.Fatalf("a repeated id or nonce at %d", n)
		}
		seenID[g.GrantId], seenNonce[g.Nonce] = true, true
	}
	empty := bytes.NewReader(nil)
	broken, err := grants.NewIssuer(keys(t), ids.New(clock.NewManual(epoch), rand.New(rand.NewSource(1))), empty, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if g, err := broken.Issue(context.Background(), d, step()); err == nil || g.GrantId != "" {
		t.Fatalf("an entropy failure must be an error, not a grant: %v", err)
	}
}

// The signature binds every field: changing any one makes verification fail, 100% of the time (EC-X09).
func TestAnyChangeToAGrantBreaksItsSignature(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	mods := map[string]func(*contracts.DecisionGrantV1){
		"tenant":       func(x *contracts.DecisionGrantV1) { x.TenantId = "ten_bb" },
		"correlation":  func(x *contracts.DecisionGrantV1) { x.CorrelationId = "corr_OTHER" },
		"grant id":     func(x *contracts.DecisionGrantV1) { x.GrantId = "grt_OTHER" },
		"decision":     func(x *contracts.DecisionGrantV1) { x.DecisionId = "dec_02" },
		"principal":    func(x *contracts.DecisionGrantV1) { x.PrincipalId = "usr_99999" },
		"intent":       func(x *contracts.DecisionGrantV1) { x.IntentHash = sha("9") },
		"capability":   func(x *contracts.DecisionGrantV1) { x.CapabilityId = "sim.cap.log_complaint_reference" },
		"target":       func(x *contracts.DecisionGrantV1) { x.TargetRef = "sim.transaction:TX00001" },
		"params":       func(x *contracts.DecisionGrantV1) { x.ParamsHash = sha("9") },
		"evidence":     func(x *contracts.DecisionGrantV1) { x.EvidenceSetHash = sha("9") },
		"plan":         func(x *contracts.DecisionGrantV1) { x.PlanHash = sha("9") },
		"plan step":    func(x *contracts.DecisionGrantV1) { x.PlanStep++ },
		"version":      func(x *contracts.DecisionGrantV1) { x.TargetVersions[0].VersionToken = "v8" },
		"extra target": func(x *contracts.DecisionGrantV1) { x.TargetVersions = append(x.TargetVersions, x.TargetVersions[0]) },
		"policy":       func(x *contracts.DecisionGrantV1) { x.PolicyVersion = "sim.pol@3.2" },
		"pack":         func(x *contracts.DecisionGrantV1) { x.PackVersion = "sim.pack@1.0.1" },
		"not before":   func(x *contracts.DecisionGrantV1) { x.NotBefore = "2026-11-04T15:00:00Z" },
		"expiry":       func(x *contracts.DecisionGrantV1) { x.ExpiresAt = "2026-11-04T17:00:00Z" },
		"nonce":        func(x *contracts.DecisionGrantV1) { x.Nonce = "n_" + strings.Repeat("0", 32) },
		"single use":   func(x *contracts.DecisionGrantV1) { x.SingleUse = false },
		"confirmation": func(x *contracts.DecisionGrantV1) {
			c := contracts.CommonV1ConfirmationEventId("cfe_01")
			x.ConfirmationEventId = &c
		},
		"key id":       func(x *contracts.DecisionGrantV1) { x.Sig.KeyId = "trust.ed25519.1" },
		"signature":    func(x *contracts.DecisionGrantV1) { x.Sig.Value = strings.Repeat("0", 128) },
		"no signature": func(x *contracts.DecisionGrantV1) { x.Sig.Value = "" },
	}
	for name, mod := range mods {
		c := g
		c.TargetVersions = append([]contracts.DecisionGrantV1TargetVersionsItem(nil), g.TargetVersions...)
		mod(&c)
		if err := k.Verify(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := k.Verify(g); err != nil {
		t.Fatalf("the unmodified grant must verify: %v", err)
	}
}

// REQ-SEC-005: two keys are active during a rotation: the newest signs, either verifies; after retirement the old key is rejected.
func TestRotationAcceptsBothKeysThenRejectsTheRetiredOne(t *testing.T) {
	old := sigtest.NewRing(t, "grants", "trust.ed25519.1")
	gOld, err := issuer(t, old).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil || gOld.Sig.KeyId != "trust.ed25519.1" {
		t.Fatalf("%v %s", err, gOld.Sig.KeyId)
	}
	overlap := keys(t) // trust.ed25519.2 newest, trust.ed25519.1 still active
	gNew, err := issuer(t, overlap).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil || gNew.Sig.KeyId != "trust.ed25519.2" {
		t.Fatalf("%v %s", err, gNew.Sig.KeyId)
	}
	if overlap.Verify(gOld) != nil || overlap.Verify(gNew) != nil {
		t.Fatal("during the overlap both keys must verify")
	}
	retired, err := grants.NewVerifier(overlap.Registry(t, map[string]sigverify.Status{"trust.ed25519.1": sigverify.StatusRetired}))
	if err != nil {
		t.Fatal(err)
	}
	if err := retired.VerifyGrant(gOld); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a grant under a retired key must be rejected: %v", err)
	}
	if err := retired.VerifyGrant(gNew); err != nil {
		t.Fatal(err)
	}
	// a grant that claims one key but was signed with another is rejected
	forged := gNew
	forged.Sig.KeyId = "trust.ed25519.1"
	if err := overlap.Verify(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("%v", err)
	}
}

// The Keys constructor and its refusals (a short secret, a repeated ID, two keys with one secret) are gone with the HMAC ring; the key directory's refusals are tested in trustkey, keydir
// and custody. What stays here is what the issuer refuses.
func TestTheIssuerRefusesWhatCannotBeUsedSafely(t *testing.T) {
	if _, err := grants.NewIssuer(nil, nil, nil, time.Minute); err == nil {
		t.Error("an issuer without keys, ids or entropy must not start")
	}
	if _, err := grants.NewIssuer(keys(t), ids.New(clock.NewManual(epoch), nil), bytes.NewReader(make([]byte, 64)), 0); err == nil {
		t.Error("an issuer with no validity must not start")
	}
	// Codex P2 on noema#163: the timestamps have whole seconds, so a window under one second would be written with expires_at equal to not_before
	// and E2 would treat the grant as expired on arrival.
	for _, d := range []time.Duration{time.Millisecond, 999 * time.Millisecond} {
		if _, err := grants.NewIssuer(keys(t), ids.New(clock.NewManual(epoch), nil), bytes.NewReader(make([]byte, 64)), d); err == nil {
			t.Errorf("an issuer with a validity of %s must not start", d)
		}
	}
	if _, err := grants.NewIssuer(keys(t), ids.New(clock.NewManual(epoch), nil), bytes.NewReader(make([]byte, 64)), time.Second); err != nil {
		t.Errorf("a validity of one second: %v", err)
	}
}

// The canonical form is what is signed: field order and whitespace in the JSON the grant travels in do not matter (REQ-TRU-008: JCS).
func TestTheSignatureIsOverTheCanonicalJSON(t *testing.T) {
	k := keys(t)
	g, _ := issuer(t, k).Issue(context.Background(), decision(t, decide.Allow), step())
	want, err := crypto.CanonicalJSON(withoutSig(t, g))
	if err != nil {
		t.Fatal(err)
	}
	if !k.VerifyBytes(g.Sig, crypto.GrantSigningMessage(want)) {
		t.Fatal("the signature is not over the grant label, a 0x00 byte and the JCS form of the grant without sig")
	}
	pretty, _ := json.MarshalIndent(g, "", "    ")
	var back contracts.DecisionGrantV1
	if err := json.Unmarshal(pretty, &back); err != nil {
		t.Fatal(err)
	}
	if err := k.Verify(back); err != nil {
		t.Fatalf("a re-spelled but equal grant must verify: %v", err)
	}
}

func withoutSig(t *testing.T, g contracts.DecisionGrantV1) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(g)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	delete(m, "sig")
	return m
}

// Tamper fuzzing (TRU-05 done-when): random byte changes to a grant's JSON are rejected 100% of the time: the text no longer parses as a
// grant, or the signature does not verify, or the grant is unchanged. Seeded.
func TestTamperFuzzingIsRejected(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	orig, _ := json.Marshal(g)
	rng := rand.New(rand.NewSource(20261104))
	parsed, accepted := 0, 0
	for n := 0; n < 20_000; n++ {
		b := append([]byte(nil), orig...)
		for flips := 1 + rng.Intn(3); flips > 0; flips-- {
			b[rng.Intn(len(b))] = byte(32 + rng.Intn(95))
		}
		var back contracts.DecisionGrantV1
		if json.Unmarshal(b, &back) != nil {
			continue
		}
		parsed++
		again, _ := json.Marshal(back)
		if bytes.Equal(again, orig) {
			continue // the change did not alter the grant (for example inside whitespace or an equal respelling)
		}
		if k.Verify(back) == nil {
			accepted++
		}
	}
	if accepted != 0 {
		t.Fatalf("%d of %d parsed mutations verified", accepted, parsed)
	}
	if parsed < 2000 {
		t.Fatalf("only %d mutations parsed: the fuzz is too narrow to prove anything", parsed)
	}
}

// Codex P1 on noema#163 (REQ-RES-002): a grant cannot be built for a frozen target and a capability that is not allowed under a freeze. The
// proof is a Permission, whose only constructor is FreezeGate.Permit; the issuer must require one bound to the step's own capability.
func TestAGrantNeedsAFreezePermissionForItsOwnCapability(t *testing.T) {
	gate := reconcile.NewFreezeGate([]string{"sim.cap.attach_evidence"})
	i := issuer(t, keys(t))
	d := decision(t, decide.Allow)
	own, err := gate.PermitTarget(false, "sim.cap.create_escalation_case", "sim.transaction:TX88213")
	if err != nil {
		t.Fatal(err)
	}
	other, err := gate.PermitTarget(false, "sim.cap.attach_evidence", "sim.transaction:TX88213")
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]reconcile.Permission{"no permission (the zero value)": {}, "a permission for another capability": other} {
		st := step()
		st.Permission = p
		if g, err := i.Issue(context.Background(), d, st); !errors.Is(err, grants.ErrNoPermission) {
			t.Errorf("%s: err %v, grant %+v; want ErrNoPermission and no grant", name, err, g)
		}
	}
	st := step()
	st.Permission = own
	if _, err := i.Issue(context.Background(), d, st); err != nil {
		t.Fatalf("a permission for the step's own capability: %v", err)
	}
	// and on a frozen target the gate itself refuses the capability that is not allowed, so there is no permission to present
	if _, err := gate.Permit(true, "sim.cap.create_escalation_case"); err == nil {
		t.Fatal("the gate gave a permission for a frozen target and a capability that is not allowed under a freeze")
	}
}

// Codex P2 on noema#163: the pack version is copied into the signed grant, so it must match the grant contract's pattern, like the policy
// version; a basis only guarantees that it is not empty.
func TestAGrantIsNotSignedForAMalformedPackVersion(t *testing.T) {
	i := issuer(t, keys(t))
	for _, bad := range []string{"fintech", "sim.pack@1", "Fin.Pack@1.0", "sim.pack@1.x", "sim.pack@1.0.0.0", "sim.pack@", "@1.0", "fin pack@1.0", "sim.pack@1.0\n"} {
		r, _ := decide.Admit(decide.IntentView{Version: 2}).Resolved()
		d, err := r.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
		if err != nil {
			t.Fatal(err)
		}
		b := basis()
		b.PackVersion = bad
		if d, err = d.WithBasis(b); err != nil {
			t.Fatal(err)
		}
		st := step()
		st.Permission = permit(t, st.CapabilityID)
		if g, err := i.Issue(context.Background(), d, st); !errors.Is(err, grants.ErrStep) {
			t.Errorf("pack version %q: err %v, grant %+v; want ErrStep and no grant", bad, err, g)
		}
	}
}

func mustPermit(capability string) reconcile.Permission {
	p, err := reconcile.NewFreezeGate(nil).PermitTarget(false, capability, "sim.transaction:TX88213")
	if err != nil {
		panic(err)
	}
	return p
}

// Codex P1 on noema#163 at 4546400: a permission obtained for one target must not open a grant for another. The proof names the target as well as
// the capability; a permission that names no target (the older Permit) opens nothing.
func TestAFreezePermissionIsBoundToTheTargetOfTheGrant(t *testing.T) {
	gate := reconcile.NewFreezeGate(nil)
	i := issuer(t, keys(t))
	d := decision(t, decide.Allow)
	const capability, target = "sim.cap.create_escalation_case", "sim.transaction:TX88213"
	other, err := gate.PermitTarget(false, capability, "sim.transaction:TX00001")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := gate.Permit(false, capability)
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]reconcile.Permission{"a permission for another target": other, "a permission that names no target": legacy} {
		st := step()
		st.Permission = p
		if g, err := i.Issue(context.Background(), d, st); !errors.Is(err, grants.ErrNoPermission) {
			t.Errorf("%s: err %v, grant %+v; want ErrNoPermission and no grant", name, err, g)
		}
	}
	own, err := gate.PermitTarget(false, capability, target)
	if err != nil {
		t.Fatal(err)
	}
	st := step()
	st.Permission = own
	if _, err := i.Issue(context.Background(), d, st); err != nil {
		t.Fatalf("a permission for the step's own capability and target: %v", err)
	}
	// the gate refuses a frozen target for a capability that is not allowed under a freeze, and a permission with no target
	if _, err := gate.PermitTarget(true, capability, target); err == nil {
		t.Fatal("the gate gave a permission for a frozen target and a capability that is not allowed under a freeze")
	}
	if _, err := gate.PermitTarget(false, capability, ""); err == nil {
		t.Fatal("the gate gave a permission that names no target")
	}
}

// Ruling A5 (6 Nov 2026): a Decision Record v2 is signed with the grant keys over a domain label, a newline and the JCS form of the record without
// its sig. The label keeps a record's signature from being a grant's, and the other way round.
func record(t *testing.T) contracts.DecisionRecordV2 {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/decision-record.v2/allow.json")
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV2
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestADecisionRecordIsSignedAndVerifiedWithTheGrantKeys(t *testing.T) {
	k := keys(t)
	r := record(t)
	sig, err := k.SignRecord(r)
	if err != nil || sig.KeyId == "" || sig.Value == "" {
		t.Fatalf("sign: %+v %v", sig, err)
	}
	r.Sig = sig
	if err := k.VerifyRecord(r); err != nil {
		t.Fatalf("a record signed by the active key does not verify: %v", err)
	}
	again, _ := k.SignRecord(r) // the signature does not cover sig itself, so signing a signed record gives the same value
	if again != sig {
		t.Fatalf("signing is not stable: %+v vs %+v", again, sig)
	}
	// any change to the record breaks the signature
	changes := map[string]func(*contracts.DecisionRecordV2){
		"outcome":   func(x *contracts.DecisionRecordV2) { x.Outcome = "REJECT" },
		"tenant":    func(x *contracts.DecisionRecordV2) { x.TenantId = "ten_other" },
		"decision":  func(x *contracts.DecisionRecordV2) { x.DecisionId = "dec_other" },
		"policy":    func(x *contracts.DecisionRecordV2) { x.PolicyVersion = strp("sim.pol@9.9") },
		"evaluated": func(x *contracts.DecisionRecordV2) { x.EvaluatedAt = "2030-01-01T00:00:00Z" },
		"intent":    func(x *contracts.DecisionRecordV2) { x.IntentHash = sha("changed") },
	}
	for name, mutate := range changes {
		c := r
		mutate(&c)
		if err := k.VerifyRecord(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a record with a changed %s verifies (%v)", name, err)
		}
	}
	// a record naming a key that is not active is refused
	c := r
	c.Sig.KeyId = "retired"
	if err := k.VerifyRecord(c); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("an unknown key verifies (%v)", err)
	}
	// a v1 record is not signed here
	c = r
	c.SchemaVersion = "1.0"
	if _, err := k.SignRecord(c); err == nil {
		t.Error("a record with major 1 was signed")
	}
}

func TestADecisionRecordSignatureIsNotAGrantSignatureAndTheOtherWayRound(t *testing.T) {
	k := keys(t)
	r := record(t)
	sig, err := k.SignRecord(r)
	if err != nil {
		t.Fatal(err)
	}
	// the same bytes signed without the domain label (what a grant signature would be over) do not verify as the record's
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
	bare, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	if k.VerifyBytes(sig, bare) {
		t.Fatal("the record signature verifies over the bare JCS bytes: there is no domain separation")
	}
	// ruling A13: label, one 0x00 byte, then the JCS bytes of the record without sig.value; sig.key_id stays in them
	m["sig"] = map[string]any{"key_id": sig.KeyId}
	bound, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	if !k.VerifyBytes(sig, append([]byte("noema/decision-record/v2\x00"), bound...)) {
		t.Fatal("the record signature is not over label, a 0x00 byte and the JCS bytes with the key_id")
	}
	if k.VerifyBytes(sig, append([]byte("noema/decision-record/v2\n"), bound...)) {
		t.Fatal("a newline separator verifies: ruling A13 says a 0x00 byte")
	}
	if k.VerifyBytes(sig, append([]byte("noema/decision-record/v2\x00"), bare...)) {
		t.Fatal("the signature verifies without the key_id in the signed bytes")
	}
}

// Ruling A13: a record missing any bound field is invalid, and is not signed. The window must be real: expires_at after issued_at.
func TestARecordMissingABoundFieldOrWithAnEmptyWindowIsNotSigned(t *testing.T) {
	k := keys(t)
	cases := map[string]func(*contracts.DecisionRecordV2){
		"no intent_id":             func(r *contracts.DecisionRecordV2) { r.IntentId = "" },
		"no correlation_id":        func(r *contracts.DecisionRecordV2) { r.CorrelationId = "" },
		"no policy_id@version":     func(r *contracts.DecisionRecordV2) { r.PolicyVersion = strp("") },
		"policy without a version": func(r *contracts.DecisionRecordV2) { r.PolicyVersion = strp("sim.pol") },
		"no issued_at":             func(r *contracts.DecisionRecordV2) { r.IssuedAt = "" },
		"no expires_at":            func(r *contracts.DecisionRecordV2) { r.ExpiresAt = "" },
		"expires before issued": func(r *contracts.DecisionRecordV2) {
			r.ExpiresAt, r.IssuedAt = "2026-10-01T09:00:00Z", "2026-10-01T10:00:00Z"
		},
		"expires when issued": func(r *contracts.DecisionRecordV2) { r.ExpiresAt = r.IssuedAt },
		"malformed issued_at": func(r *contracts.DecisionRecordV2) { r.IssuedAt = "yesterday" },
	}
	for name, mutate := range cases {
		r := record(t)
		mutate(&r)
		if sig, err := k.SignRecord(r); err == nil {
			t.Errorf("%s: signed (%+v)", name, sig)
		}
	}
	if _, err := k.SignRecord(record(t)); err != nil {
		t.Fatalf("the complete record: %v", err)
	}
}

// The independent vector (tools/decision_record_vector.py, written from rulings A5 and A13 with the Python JCS reference): Go and Python agree byte for
// byte on the signed bytes and on the signature.
func TestTheOldHMACSignatureMatchesTheIndependentVectorAndOnlyReplays(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/fixtures/decision_record_signing_vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		KeyID        string `json:"key_id"`
		SignedHex    string `json:"signed_bytes_hex"`
		SignatureHex string `json:"signature_hex"`
		TestKeyHex   string `json:"test_key_hex"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.TestKeyHex != hex.EncodeToString(bytes.Repeat([]byte{2}, 32)) || v.KeyID != "k2" {
		t.Fatalf("the vector's key is not the old test key k2: %s %s", v.KeyID, v.TestKeyHex)
	}
	// The vector is old HMAC material: an independent implementation signed it. It is not a signature Trust makes any more; it must still replay, read-only, and never authorise.
	r := record(t)
	r.Sig = contracts.CommonV1Sig{KeyId: "k2", Value: v.SignatureHex}
	s, err := grants.SignedRecordV2(r)
	if err != nil {
		t.Fatal(err)
	}
	signed, _ := hex.DecodeString(v.SignedHex)
	msg, err := sigverify.SigningMessage(sigverify.DecisionRecordV2, s.Canon)
	if err != nil || !bytes.Equal(msg, signed) {
		t.Fatalf("the bytes this build signs under the v2 label are not the vector's signed bytes: %v", err)
	}
	secret, _ := hex.DecodeString(v.TestKeyHex)
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "k2", LegacyID: true, Algorithm: sigverify.HMACSHA256, Secret: secret, Status: sigverify.StatusRetired}})
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Fatalf("the old HMAC record does not replay: %v", err)
	}
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrPurpose) {
		t.Fatalf("old HMAC material authorised: %v", err)
	}
}

// Ruling A13, tamper by field: every bound field, and the key_id, is covered by the signature.
func TestEveryBoundFieldIsCoveredByTheSignature(t *testing.T) {
	k := keys(t)
	r := record(t)
	sig, err := k.SignRecord(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	if err := k.VerifyRecord(r); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*contracts.DecisionRecordV2){
		"intent_id":                      func(x *contracts.DecisionRecordV2) { x.IntentId = "int_REPLAY" },
		"correlation_id":                 func(x *contracts.DecisionRecordV2) { x.CorrelationId = "corr_other1" },
		"policy_version":                 func(x *contracts.DecisionRecordV2) { x.PolicyVersion = strp("sim.pol@3.3") },
		"another policy":                 func(x *contracts.DecisionRecordV2) { x.PolicyVersion = strp("sim.other@3.2") },
		"issued_at":                      func(x *contracts.DecisionRecordV2) { x.IssuedAt = "2026-10-01T09:47:05.000Z" },
		"expires_at":                     func(x *contracts.DecisionRecordV2) { x.ExpiresAt = "2026-10-01T23:57:04.210Z" },
		"key_id to the other active key": func(x *contracts.DecisionRecordV2) { x.Sig.KeyId = "trust.ed25519.1" },
	} {
		c := r
		mutate(&c)
		if err := k.VerifyRecord(c); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a record with a changed %s verifies (%v)", name, err)
		}
	}
}

// A record signed for one intent cannot be replayed for another, and a signature under another label does not verify.
func TestAReplayWithAnotherIntentAndAWrongLabelAreRefused(t *testing.T) {
	k := keys(t)
	a := record(t)
	b := a
	b.IntentId = "int_SECOND"
	sa, _ := k.SignRecord(a)
	sb, _ := k.SignRecord(b)
	if sa == sb {
		t.Fatal("two intents, one signature")
	}
	b.Sig = sa // a's signature on b's content: the replay
	if err := k.VerifyRecord(b); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a replayed signature verifies: %v", err)
	}
	// the right bytes under the wrong label
	raw, _ := json.Marshal(a)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	_ = dec.Decode(&m)
	m["sig"] = map[string]any{"key_id": "trust.ed25519.2"}
	body, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"noema/decision-record/v1", "noema/grant/v1", "noema/decision-record/v2 ", ""} {
		wrong, _ := k.Ring.SignWith("trust.ed25519.2", append(append([]byte(label), 0), body...))
		a.Sig = contracts.CommonV1Sig{KeyId: "trust.ed25519.2", Value: wrong}
		if err := k.VerifyRecord(a); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a signature under the label %q verifies (%v)", label, err)
		}
	}
}

// Ruling A13: a record carries a window on the simulated clock. VerifyRecordAt refuses a record before it is issued and from the moment it expires.
func TestAnExpiredOrNotYetIssuedRecordIsRefusedAtThatTime(t *testing.T) {
	k := keys(t)
	r := record(t)
	sig, _ := k.SignRecord(r)
	r.Sig = sig
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	for name, c := range map[string]struct {
		at time.Time
		ok bool
	}{
		"one second before it was issued": {issued.Add(-time.Second), false},
		"when it was issued":              {issued, true},
		"one second before it expires":    {expires.Add(-time.Second), true},
		"when it expires":                 {expires, false},
		"long after":                      {expires.Add(48 * time.Hour), false},
	} {
		err := k.VerifyRecordAt(r, c.at)
		if c.ok && err != nil || !c.ok && !errors.Is(err, grants.ErrRecordExpired) {
			t.Errorf("%s: %v (want ok=%v)", name, err, c.ok)
		}
	}
	// a bad signature is a signature failure even inside the window
	bad := r
	bad.IntentId = "int_OTHER"
	if err := k.VerifyRecordAt(bad, issued.Add(time.Minute)); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a tampered record inside its window: %v", err)
	}
}

// There is no v1 signature rule: a v1 record is refused loudly, never accepted and never silently skipped.
func TestAV1RecordIsRefusedByNameAndNeverAccepted(t *testing.T) {
	k := keys(t)
	r := record(t)
	r.SchemaVersion = "1.0"
	r.Sig = contracts.CommonV1Sig{KeyId: "trust.ed25519.2", Value: "00"}
	if err := k.VerifyRecord(r); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v1 record: %v", err)
	}
	if _, err := k.SignRecord(r); !errors.Is(err, grants.ErrRecordVersion) {
		t.Fatalf("signing a v1 record: %v", err)
	}
}

// Ruling of 8 Nov 2026 on noema#292 (SR on noema#163, finding 1): a grant signature covers the domain label, a 0x00 byte and the JCS bytes. A signature over
// bare JCS, or under the confirmation-request label, is not a grant signature, so a signer for another object type under the same key cannot mint a grant.
func TestAGrantSignedOverBareJCSOrUnderAnotherLabelIsRefused(t *testing.T) {
	ks := keys(t)
	g, err := issuer(t, ks).Issue(context.Background(), decision(t, decide.Allow), step())
	if err != nil {
		t.Fatal(err)
	}
	if err := ks.Verify(g); err != nil {
		t.Fatalf("the issued grant must verify: %v", err)
	}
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
	for name, msg := range map[string][]byte{
		"bare JCS":                         canon,
		"the confirmation-request label":   crypto.ConfirmationRequestSigningMessage(canon),
		"the grant label without the 0x00": append([]byte(crypto.GrantLabel), canon...),
	} {
		sig, err := ks.Ring.SignWith(g.Sig.KeyId, msg)
		if err != nil {
			t.Fatal(err)
		}
		forged := g
		forged.Sig.Value = sig
		if err := ks.Verify(forged); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a grant signed over %s must be refused, got %v", name, err)
		}
	}
}

// strp is a pointer to a string: the policy version of a decision record is nullable (A574, A577).
func strp(s string) *string { return &s }
