package grants_test

// CON-10 (A942): a Decision Record v3 is signed with the grant keys over its own domain label, noema/decision-record/v3, one 0x00 byte and the
// JCS form of the record without sig.value (sig.key_id kept). Each version has its own label: a signature made under one version's label never
// verifies as another version's, in either direction (REQ-TRU-001, REQ-SEC-005, AGENT-15). Every key, ID and value here is SYNTHETIC.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

const fixtures = "../../../../contracts/fixtures/"

func recordV3(t *testing.T, name string) contracts.DecisionRecordV3 {
	t.Helper()
	raw, err := os.ReadFile(fixtures + "valid/decision-record.v3/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r contracts.DecisionRecordV3
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// signedBody is the JCS form of any record document with sig.value removed and sig.key_id kept: the bytes a label is put in front of.
func signedBody(t *testing.T, doc any, keyID string) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	m["sig"] = map[string]any{"key_id": keyID}
	body, err := crypto.CanonicalJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func underLabel(label string, body []byte) []byte { return append(append([]byte(label), 0), body...) }

// A record v3 is signed and verified with the grant keys, with and without the nine optional members.
func TestADecisionRecordV3IsSignedAndVerifiedWithTheGrantKeys(t *testing.T) {
	k := keys(t)
	for _, name := range []string{"allow_without_new_members.json", "allow_all_nine_members.json"} {
		r := recordV3(t, name)
		sig, err := k.SignRecordV3(r)
		if err != nil || sig.KeyId != "trust.ed25519.2" || sig.Value == "" {
			t.Fatalf("%s: sign: %+v %v", name, sig, err)
		}
		r.Sig = sig
		if err := k.VerifyRecordV3(r); err != nil {
			t.Fatalf("%s: a record signed by the active key does not verify: %v", name, err)
		}
		if again, _ := k.SignRecordV3(r); again != sig {
			t.Fatalf("%s: signing is not stable: %+v vs %+v", name, again, sig)
		}
		if !k.VerifyBytes(sig, underLabel("noema/decision-record/v3", signedBody(t, r, sig.KeyId))) {
			t.Fatalf("%s: the signature is not over label noema/decision-record/v3, a 0x00 byte and the JCS bytes with the key_id", name)
		}
	}
}

// Every optional member that is present is bound by the signature, and so is one that is added or removed afterwards.
func TestEveryV3MemberIsCoveredByTheSignature(t *testing.T) {
	k := keys(t)
	r := recordV3(t, "allow_all_nine_members.json")
	sig, err := k.SignRecordV3(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	change := func(key string, value any) contracts.DecisionRecordV3 {
		raw, _ := json.Marshal(r)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if value == nil {
			delete(m, key)
		} else {
			m[key] = value
		}
		raw, _ = json.Marshal(m)
		var c contracts.DecisionRecordV3
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return c
	}
	for key, value := range map[string]any{
		"actor_kind": "SERVICE", "delegation_ref": "dlg_01HZZZZZZZZZZZZZZZZZZZZZZY", "assurance": "SESSION", "effect_state": "EFFECT_CONFIRMED",
		"finality": "IRREVOCABLE", "slot_key": "ORIG:tx-124", "slot_epoch": 2, "connector_tier": "C",
		"approval_packet_hash": "sha256:cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdc",
	} {
		if err := k.VerifyRecordV3(change(key, value)); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a record with a changed %s verifies (%v)", key, err)
		}
		if err := k.VerifyRecordV3(change(key, nil)); !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a record with %s removed verifies (%v)", key, err)
		}
	}
	bare := recordV3(t, "allow_without_new_members.json")
	bsig, _ := k.SignRecordV3(bare)
	bare.Sig = bsig
	slot := "ORIG:tx-123"
	bare.SlotKey = (*contracts.CommonV2SlotKey)(&slot)
	if err := k.VerifyRecordV3(bare); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a member added after signing verifies (%v)", err)
	}
}

// The cross-version test (A942). v1 never had a signature, v2 signs under noema/decision-record/v2 and v3 under noema/decision-record/v3: the same
// record document, signed under each label, gives three different signatures, and each verifies under its own label only.
func TestASignatureUnderOneVersionsLabelNeverVerifiesAsAnotherVersions(t *testing.T) {
	k := keys(t)
	r := recordV3(t, "allow_all_nine_members.json")
	body := signedBody(t, r, "trust.ed25519.2")
	labels := []string{"noema/decision-record/v1", "noema/decision-record/v2", "noema/decision-record/v3"}
	sigs := map[string]string{}
	for _, label := range labels {
		s, err := k.Ring.SignWith("trust.ed25519.2", underLabel(label, body))
		if err != nil {
			t.Fatal(err)
		}
		sigs[label] = s
	}
	if sigs[labels[0]] == sigs[labels[1]] || sigs[labels[1]] == sigs[labels[2]] || sigs[labels[0]] == sigs[labels[2]] {
		t.Fatal("two versions' labels give one signature: there is no domain separation")
	}
	for _, signedUnder := range labels {
		r.Sig = contracts.CommonV1Sig{KeyId: "trust.ed25519.2", Value: sigs[signedUnder]}
		err := k.VerifyRecordV3(r)
		if signedUnder == "noema/decision-record/v3" {
			if err != nil {
				t.Errorf("a v3 signature under its own label does not verify: %v", err)
			}
			continue
		}
		if !errors.Is(err, grants.ErrSignature) {
			t.Errorf("a signature made under %q verifies as a v3 record's (%v)", signedUnder, err)
		}
	}
	// and the other way round: the v3 signature is not valid over the bytes of any other version's label
	own, err := k.SignRecordV3(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range labels[:2] {
		if k.VerifyBytes(own, underLabel(label, body)) {
			t.Errorf("the v3 signature verifies over the label %q", label)
		}
	}
}

// The typed entry points cannot be crossed. A v2 record's signature, moved onto the same content at major 3, does not verify as v3; a v3 record's
// signature, moved onto the same content at major 2, does not verify as v2; each version refuses to sign or verify another's major.
func TestTheV2AndV3EntryPointsRefuseEachOthersRecords(t *testing.T) {
	k := keys(t)
	v2 := record(t)
	s2, err := k.SignRecord(v2)
	if err != nil {
		t.Fatal(err)
	}
	asV3 := func(from any, version string) contracts.DecisionRecordV3 {
		raw, _ := json.Marshal(from)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["schema_version"] = version
		raw, _ = json.Marshal(m)
		var c contracts.DecisionRecordV3
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	moved := asV3(v2, "3.0")
	moved.Sig = s2
	if err := k.VerifyRecordV3(moved); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a v2 signature on v3 content verifies as v3 (%v)", err)
	}
	if _, err := k.SignRecordV3(asV3(v2, "2.0")); !errors.Is(err, grants.ErrRecordVersion) {
		t.Errorf("a v3 signer signed a record at major 2 (%v)", err)
	}
	if _, err := k.SignRecordV3(asV3(v2, "1.0")); !errors.Is(err, grants.ErrRecordVersion) {
		t.Errorf("a v3 signer signed a record at major 1 (%v)", err)
	}
	if _, err := k.SignRecordV3(asV3(v2, "30.0")); !errors.Is(err, grants.ErrRecordVersion) {
		t.Errorf("a v3 signer signed a record at major 30 (%v)", err)
	}

	v3 := recordV3(t, "allow_without_new_members.json")
	s3, err := k.SignRecordV3(v3)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v3)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["schema_version"] = "2.0"
	raw, _ = json.Marshal(m)
	var back contracts.DecisionRecordV2
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back.Sig = s3
	if err := k.VerifyRecord(back); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a v3 signature on v2 content verifies as v2 (%v)", err)
	}
	m["schema_version"] = "3.0"
	raw, _ = json.Marshal(m)
	var wrong contracts.DecisionRecordV2
	if err := json.Unmarshal(raw, &wrong); err == nil {
		if _, err := k.SignRecord(wrong); !errors.Is(err, grants.ErrRecordVersion) {
			t.Errorf("a v2 signer signed a record at major 3 (%v)", err)
		}
	}
}

// A13 carried to v3: a record missing a bound field, or with an empty window, is not signed; and the window is enforced by VerifyRecordV3At.
func TestAV3RecordMissingABoundFieldIsNotSignedAndItsWindowIsEnforced(t *testing.T) {
	k := keys(t)
	for name, mutate := range map[string]func(*contracts.DecisionRecordV3){
		"no intent":               func(x *contracts.DecisionRecordV3) { x.IntentId = "" },
		"no correlation":          func(x *contracts.DecisionRecordV3) { x.CorrelationId = "" },
		"an ALLOW with no policy": func(x *contracts.DecisionRecordV3) { x.PolicyVersion = nil },
		"a malformed policy":      func(x *contracts.DecisionRecordV3) { x.PolicyVersion = strp("not a policy") },
		"a bad issued_at":         func(x *contracts.DecisionRecordV3) { x.IssuedAt = "yesterday" },
		"an empty window":         func(x *contracts.DecisionRecordV3) { x.ExpiresAt = x.IssuedAt },
	} {
		r := recordV3(t, "allow_all_nine_members.json")
		mutate(&r)
		if sig, err := k.SignRecordV3(r); !errors.Is(err, grants.ErrRecordIncomplete) {
			t.Errorf("%s: signed (%+v, %v)", name, sig, err)
		}
	}
	r := recordV3(t, "allow_all_nine_members.json")
	sig, _ := k.SignRecordV3(r)
	r.Sig = sig
	issued, _ := time.Parse(time.RFC3339, string(r.IssuedAt))
	expires, _ := time.Parse(time.RFC3339, string(r.ExpiresAt))
	for name, c := range map[string]struct {
		at time.Time
		ok bool
	}{
		"before it was issued": {issued.Add(-time.Second), false},
		"when it was issued":   {issued, true},
		"when it expires":      {expires, false},
	} {
		err := k.VerifyRecordV3At(r, c.at)
		if c.ok && err != nil || !c.ok && !errors.Is(err, grants.ErrRecordExpired) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// a tampered record is a signature failure whatever the time
	r.Outcome = "REJECT"
	if err := k.VerifyRecordV3At(r, expires.Add(time.Hour)); !errors.Is(err, grants.ErrSignature) {
		t.Errorf("a tampered, expired record: %v", err)
	}
}

// The independent vector (tools/decision_record_vector.py): Go and Python agree byte for byte on the v3 signed bytes. The vector's signature is old HMAC material: it replays, read-only, and
// never authorises (since SEC-20 Trust signs with Ed25519, so a new signature is a different value over the same bytes).
func TestTheV3SignedBytesMatchTheIndependentVectorAndTheOldSignatureOnlyReplays(t *testing.T) {
	raw, err := os.ReadFile(fixtures + "decision_record_v3_signing_vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		KeyID        string `json:"key_id"`
		Label        string `json:"label"`
		Fixture      string `json:"record_fixture"`
		SignedHex    string `json:"signed_bytes_hex"`
		SignatureHex string `json:"signature_hex"`
		TestKeyHex   string `json:"test_key_hex"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.TestKeyHex != hex.EncodeToString(bytes.Repeat([]byte{2}, 32)) || v.KeyID != "k2" || v.Label != "noema/decision-record/v3" {
		t.Fatalf("the vector is not the v3 vector under the old test key k2: %s %s %s", v.KeyID, v.Label, v.TestKeyHex)
	}
	r := recordV3(t, "allow_all_nine_members.json")
	if v.Fixture != "valid/decision-record.v3/allow_all_nine_members.json" {
		t.Fatalf("the vector signs %s, not the all-members fixture", v.Fixture)
	}
	r.Sig = contracts.CommonV1Sig{KeyId: "k2", Value: v.SignatureHex}
	s, err := grants.SignedRecordV3(r)
	if err != nil {
		t.Fatal(err)
	}
	signed, _ := hex.DecodeString(v.SignedHex)
	msg, err := sigverify.SigningMessage(sigverify.DecisionRecordV3, s.Canon)
	if err != nil || !bytes.Equal(msg, signed) || !bytes.HasPrefix(signed, append([]byte("noema/decision-record/v3"), 0)) {
		t.Fatalf("the bytes this build signs under the v3 label are not the vector's: %v", err)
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
