package grants_test

// SEC-24 slice A2130 (A2016, A2014; REQ-TRU-001, REQ-SEC-005; INV-03, INV-21; SoT §47.4; AGENT-15; SYNTHETIC, AGENT-25): decision-record.v5 is the new major of a Decision Record whose signature is over
// the fixed-size digest message (the label of decision-record.v3, one 0x00 byte, the SHA-256 digest of the canonical bytes with sig.key_id kept and sig.value removed). Trust signs a record in the
// form the ACTIVE signer needs (platform/signer.DigestFormFor): a managed signer, or one whose limit the full-form message would exceed, gets major 5; any other signer keeps major 2. Records of
// every major verify as they always did, and no form verifies as another.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func recordV5(t *testing.T, name string) contracts.DecisionRecordV5 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v5/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV5
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func recordV2(t *testing.T, name string) contracts.DecisionRecordV2 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v2/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV2
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// bigRecord is a v2 record whose full-form message is over the 4096 bytes of the key service double: many evidence freshness items, which the contract allows.
func bigRecord(t *testing.T) contracts.DecisionRecordV2 {
	r := recordV2(t, "allow.json")
	item := (*r.EvidenceFreshness)[0]
	items := make([]contracts.DecisionRecordV2EvidenceFreshnessItem, 80)
	for i := range items {
		items[i] = item
	}
	r.EvidenceFreshness = &items
	return r
}

func TestADecisionRecordV5IsSignedOverTheDigestMessageAndVerifies(t *testing.T) {
	k := keys(t)
	for _, name := range []string{"allow_without_new_members.json", "allow_all_nine_members.json", "allow_all_ten_members.json"} {
		r := recordV5(t, name)
		sig, err := grants.SignRecordV5(context.Background(), k, r)
		if err != nil || sig.KeyId != "trust.ed25519.2" || len(sig.Value) != 128 {
			t.Fatalf("%s: sign: %+v %v", name, sig, err)
		}
		r.Sig = sig
		if err := k.V.VerifyRecordV5(r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, _ := grants.SignRecordV5(context.Background(), k, r); again != sig {
			t.Fatalf("%s: signing is not stable", name)
		}
		raw, _ := hex.DecodeString(sig.Value)
		pub := k.Ring.Public(sig.KeyId)
		body := signedBody(t, r, sig.KeyId)
		if !ed25519.Verify(pub, crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, body), raw) {
			t.Fatalf("%s: the signature is not over the digest message of the body with the key_id (independent check)", name)
		}
		if ed25519.Verify(pub, underLabel("noema/decision-record/v3", body), raw) {
			t.Fatalf("%s: the signature also verifies over the full form", name)
		}
	}
}

func TestEveryFaultOfAV5RecordIsRefused(t *testing.T) {
	k := keys(t)
	good := recordV5(t, "allow_all_ten_members.json")
	sig, err := grants.SignRecordV5(context.Background(), k, good)
	if err != nil {
		t.Fatal(err)
	}
	good.Sig = sig
	slot := contracts.CommonV2SlotKey("ORIG:tx-999")
	epoch := int64(7)
	for name, f := range map[string]func(*contracts.DecisionRecordV5){
		"tenant":          func(r *contracts.DecisionRecordV5) { r.TenantId = "ten_other" },
		"outcome":         func(r *contracts.DecisionRecordV5) { r.Outcome = "REJECT" },
		"pack version":    func(r *contracts.DecisionRecordV5) { r.PackVersion = "synth@9.9.9" },
		"expiry":          func(r *contracts.DecisionRecordV5) { r.ExpiresAt = "2030-01-01T00:00:00Z" },
		"an added member": func(r *contracts.DecisionRecordV5) { r.SlotKey, r.SlotEpoch = &slot, &epoch },
		"a removed member": func(r *contracts.DecisionRecordV5) {
			r.ApprovalPacketHash = nil
		},
		"version 3.0":        func(r *contracts.DecisionRecordV5) { r.SchemaVersion = "3.0" },
		"version 2.0":        func(r *contracts.DecisionRecordV5) { r.SchemaVersion = "2.0" },
		"version 50.0":       func(r *contracts.DecisionRecordV5) { r.SchemaVersion = "50.0" },
		"version no minor":   func(r *contracts.DecisionRecordV5) { r.SchemaVersion = "5" },
		"another key id":     func(r *contracts.DecisionRecordV5) { r.Sig.KeyId = "trust.ed25519.1" },
		"a stranger's key":   func(r *contracts.DecisionRecordV5) { r.Sig.KeyId = "core-execution.ed25519.1" },
		"no signature":       func(r *contracts.DecisionRecordV5) { r.Sig.Value = "" },
		"an upper-case sig":  func(r *contracts.DecisionRecordV5) { r.Sig.Value = strings.ToUpper(r.Sig.Value) },
		"a window reversed":  func(r *contracts.DecisionRecordV5) { r.IssuedAt, r.ExpiresAt = r.ExpiresAt, r.IssuedAt },
		"an empty intent id": func(r *contracts.DecisionRecordV5) { r.IntentId = "" },
	} {
		c := good
		f(&c)
		if err := k.V.VerifyRecordV5(c); err == nil {
			t.Errorf("%s: verified", name)
		}
	}
	// a record that lacks a bound field is not signed
	missing := good
	missing.IntentId = ""
	if _, err := grants.SignRecordV5(context.Background(), k, missing); !errors.Is(err, grants.ErrRecordIncomplete) {
		t.Errorf("a record with no intent id was signed: %v", err)
	}
	notV5 := good
	notV5.SchemaVersion = "3.0"
	if _, err := grants.SignRecordV5(context.Background(), k, notV5); !errors.Is(err, grants.ErrRecordVersion) {
		t.Errorf("a record of major 3 was signed as v5: %v", err)
	}
	allowNoPolicy := good
	allowNoPolicy.PolicyVersion = nil
	if _, err := grants.SignRecordV5(context.Background(), k, allowNoPolicy); !errors.Is(err, grants.ErrRecordIncomplete) {
		t.Errorf("an ALLOW with no policy version was signed: %v", err)
	}
}

// The forms never cross: the v3 label in the full form over a v5 body does not verify as v5, and a v5 signature relabelled 3.0 does not verify as v3.
func TestTheFullAndTheDigestFormsOfARecordNeverCrossVerify(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "allow_all_nine_members.json")
	full, err := k.Ring.Sign(context.Background(), underLabel("noema/decision-record/v3", signedBody(t, r, "trust.ed25519.2")))
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV3Sig{KeyId: "trust.ed25519.2", Value: full}
	if err := k.V.VerifyRecordV5(r); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v5 record signed in the full form verifies: %v", err)
	}
	sig, err := grants.SignRecordV5(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	raw, _ := json.Marshal(r)
	back := strings.Replace(string(raw), `"schema_version":"5.0"`, `"schema_version":"3.0"`, 1)
	var asV3 contracts.DecisionRecordV3
	if err := json.Unmarshal([]byte(back), &asV3); err != nil {
		t.Fatal(err)
	}
	if err := k.VerifyRecordV3(asV3); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v5 record relabelled 3.0 verifies as v3: %v", err)
	}
	v3 := recordV3(t, "allow_all_nine_members.json")
	s3, _ := k.SignRecordV3(v3)
	v3.Sig = s3
	raw3, _ := json.Marshal(v3)
	up := strings.Replace(string(raw3), `"schema_version":"3.0"`, `"schema_version":"5.0"`, 1)
	var asV5 contracts.DecisionRecordV5
	if err := json.Unmarshal([]byte(up), &asV5); err != nil {
		t.Fatal(err)
	}
	if err := k.V.VerifyRecordV5(asV5); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a v3 record relabelled 4.0 verifies as v5: %v", err)
	}
}

// A clock jump or a window edge: the window is read from a document that was signed, on the clock the caller supplies.
func TestAV5RecordIsRefusedOutsideItsWindowOnTheCallersClock(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "allow_without_new_members.json")
	sig, err := grants.SignRecordV5(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	for name, c := range map[string]struct {
		now time.Time
		ok  bool
	}{
		"exactly at issued_at":         {issued, true},
		"one nanosecond before":        {issued.Add(-time.Nanosecond), false},
		"one nanosecond before expiry": {expires.Add(-time.Nanosecond), true},
		"exactly at expires_at":        {expires, false},
		"a day into the future":        {expires.Add(24 * time.Hour), false},
		"a day into the past":          {issued.Add(-24 * time.Hour), false},
	} {
		if err := k.V.VerifyRecordV5At(r, c.now); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	tampered := r
	tampered.ExpiresAt = "2031-01-01T00:00:00Z"
	if err := k.V.VerifyRecordV5At(tampered, issued); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a window read from an unsigned change: %v", err)
	}
}

func TestARecordV5CarriesEveryMemberOfTheV2RecordItWasMadeFrom(t *testing.T) {
	for _, name := range []string{"allow.json", "clarify_sot_example.json", "escalate_early_null_basis.json", "wait_with_reevaluate_at.json", "with_freeze_event_id.json", "action_decision_with_disposition.json", "reject_prohibited.json"} {
		v2 := recordV2(t, name)
		v5, err := grants.RecordV5Of(v2)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v5.SchemaVersion != "5.0" {
			t.Fatalf("%s: version %q", name, v5.SchemaVersion)
		}
		a, b := map[string]any{}, map[string]any{}
		r2, _ := json.Marshal(v2)
		r4, _ := json.Marshal(v5)
		_ = json.Unmarshal(r2, &a)
		_ = json.Unmarshal(r4, &b)
		delete(a, "schema_version")
		delete(b, "schema_version")
		delete(a, "sig")
		delete(b, "sig")
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if string(ja) != string(jb) {
			t.Errorf("%s: the members differ:\n%s\n%s", name, ja, jb)
		}
	}
	notV2 := recordV2(t, "allow.json")
	notV2.SchemaVersion = "3.0"
	if _, err := grants.RecordV5Of(notV2); !errors.Is(err, grants.ErrRecordVersion) {
		t.Fatalf("a record that is not major 2 was carried over: %v", err)
	}
}

func TestTheRecordFormIsChosenFromTheActiveSignerAndAnOversizeRecordIsSignedThroughTheManagedOne(t *testing.T) {
	ctx := context.Background()
	k := keys(t)
	got, err := grants.SignRecordFor(ctx, k, recordV2(t, "allow.json"))
	if err != nil || got.V2 == nil || got.V5 != nil || k.V.VerifyRecord(*got.V2) != nil {
		t.Fatalf("a ring keeps the full form: %+v %v", got, err)
	}
	m := newManaged(t, "record")
	got, err = grants.SignRecordFor(ctx, m.Signer, recordV2(t, "allow.json"))
	if err != nil || got.V5 == nil || got.V2 != nil || m.V.VerifyRecordV5(*got.V5) != nil {
		t.Fatalf("a managed signer signs the digest form: %+v %v", got, err)
	}
	if _, err := grants.SignRecordV2(ctx, m.Signer, bigRecord(t)); err == nil {
		t.Fatal("the full form of an oversize record was signed by a managed signer")
	} else if se := new(signer.Error); !errors.As(err, &se) || se.Kind != signer.FailureOversize {
		t.Fatalf("want oversize, got %v", err)
	}
	before := len(m.Service.Requests())
	got, err = grants.SignRecordFor(ctx, m.Signer, bigRecord(t))
	if err != nil || got.V5 == nil || m.V.VerifyRecordV5(*got.V5) != nil {
		t.Fatalf("an oversize record through the managed signer: %+v %v", got, err)
	}
	reqs := m.Service.Requests()
	if len(reqs) != before+1 || len(reqs[len(reqs)-1].Message) != len(crypto.DigestSigningMessage(crypto.DecisionRecordLabelV3, nil)) {
		t.Fatalf("the key service did not see exactly one message of the fixed size: %d requests", len(reqs))
	}
	lim := limitedRing{Signer: k, limit: 4096}
	small, err := grants.SignRecordFor(ctx, lim, recordV2(t, "allow.json"))
	over, err2 := grants.SignRecordFor(ctx, lim, bigRecord(t))
	if err != nil || err2 != nil || small.V2 == nil || over.V5 == nil || k.V.VerifyRecordV5(*over.V5) != nil {
		t.Fatalf("a limited signer: %+v %v / %+v %v", small, err, over, err2)
	}
	// a record that cannot be signed is not signed in either form
	bad := recordV2(t, "allow.json")
	bad.IntentId = ""
	for name, s := range map[string]grants.Signer{"ring": k, "managed": m.Signer} {
		if g, err := grants.SignRecordFor(ctx, s, bad); !errors.Is(err, grants.ErrRecordIncomplete) || g.V2 != nil || g.V5 != nil {
			t.Errorf("%s: %+v %v", name, g, err)
		}
	}
}

func TestAFailingLyingOrCancelledManagedSignerGivesNoRecordSignature(t *testing.T) {
	ctx := context.Background()
	for name, f := range map[string]keyservicetest.Fault{"denied": keyservicetest.FaultDenied, "down": keyservicetest.FaultDropConnection, "another message": keyservicetest.FaultWrongMessage, "another key": keyservicetest.FaultWrongKey} {
		m := newManaged(t, "record fault "+name)
		m.Service.SetFault(f)
		if got, err := grants.SignRecordFor(ctx, m.Signer, recordV2(t, "allow.json")); err == nil || got.V5 != nil || got.V2 != nil || !errors.Is(err, signer.ErrUnavailable) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	m := newManaged(t, "record cancel")
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := grants.SignRecordFor(cctx, m.Signer, recordV2(t, "allow.json")); err == nil || got.V5 != nil || len(m.Service.Requests()) != 0 {
		t.Fatalf("a cancelled context signed: %+v %v", got, err)
	}
}

// Mixed-version replay through the one registry: records of every major verify for replay by the kind their own version names.
func TestRecordsOfEveryMajorVerifyForReplayThroughTheOneRegistry(t *testing.T) {
	k := keys(t)
	ctx := context.Background()
	v2 := recordV2(t, "allow.json")
	s2, err := grants.SignRecordV2(ctx, k, v2)
	if err != nil {
		t.Fatal(err)
	}
	v2.Sig = s2
	v3 := recordV3(t, "allow_all_nine_members.json")
	s3, _ := k.SignRecordV3(v3)
	v3.Sig = s3
	v5 := recordV5(t, "allow_all_ten_members.json")
	s4, err := grants.SignRecordV5(ctx, k, v5)
	if err != nil {
		t.Fatal(err)
	}
	v5.Sig = s4
	reg := k.Registry(t, nil)
	var signed []sigverify.Signed
	for _, f := range []func() (sigverify.Signed, error){
		func() (sigverify.Signed, error) { return grants.SignedRecordV2(v2) },
		func() (sigverify.Signed, error) { return grants.SignedRecordV3(v3) },
		func() (sigverify.Signed, error) { return grants.SignedRecordV5(v5) },
	} {
		s, err := f()
		if err != nil {
			t.Fatal(err)
		}
		signed = append(signed, s)
	}
	for i, s := range signed {
		for _, p := range []sigverify.Purpose{sigverify.PurposeReplay, sigverify.PurposeAuthorise} {
			if err := reg.Verify(p, s); err != nil {
				t.Errorf("record %d purpose %v: %v", i+2, p, err)
			}
		}
		wrong := s
		wrong.Tenant = "ten_other"
		if err := reg.Verify(sigverify.PurposeReplay, wrong); !errors.Is(err, sigverify.ErrTenant) {
			t.Errorf("record %d: another tenant: %v", i+2, err)
		}
	}
	if kind, ok := sigverify.KindForVersion(sigverify.FamilyDecisionRecord, "5.0"); !ok || kind != signed[2].Kind {
		t.Fatalf("the kind of major 5 is %q", kind)
	}
}

func TestTheV5RecordVerifierIsSafeUnderConcurrentUse(t *testing.T) {
	k := keys(t)
	r := recordV5(t, "allow_without_new_members.json")
	sig, err := grants.SignRecordV5(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			x := r
			if n%2 == 1 {
				x.PackVersion += "x"
			}
			if got := k.V.VerifyRecordV5(x); (got == nil) != (n%2 == 0) {
				t.Errorf("goroutine %d: %v", n, got)
			}
		}(n)
	}
	wg.Wait()
}

// A2382 (SEC-24; AGENT-15): decision-record major 4 is another contract's (A2315, OD-P-326: reason codes of enums.v6, signed as v3 is). The digest form is major 5, so no kind reads a major 4 record
// as the digest form: a record signed in the old form and labelled 4.0, or a digest-form record labelled 4.0, is refused by the digest verifier and has no kind of its own here.
func TestMajorFourOfTheDecisionRecordIsNotTheDigestForm(t *testing.T) {
	if kind, ok := sigverify.KindForVersion(sigverify.FamilyDecisionRecord, "4.0"); ok {
		t.Fatalf("major 4 of decision-record reads as the digest form %q; the digest form is major 5", kind)
	}
	k := keys(t)
	r := recordV5(t, "allow_all_nine_members.json")
	sig, err := grants.SignRecordV5(context.Background(), k, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	r.SchemaVersion = "4.0"
	if err := k.V.VerifyRecordV5(r); err == nil {
		t.Fatal("a digest-form record relabelled 4.0 verifies as the digest form")
	}
}
