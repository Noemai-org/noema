package sign_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// SEC-21 qualsig (A2010; REQ-OPS-006, REQ-SEC-005; INV-34, INV-29, INV-03; SYNTHETIC keys and records, AGENT-25): a connector qualification record is signed with Ed25519 under its OWN label
// (noema/connector-qualification/v2, signing.QualificationTag) through execution/signing.SignWith and the one platform/signer interface, by the identity `qualification` alone. The signed bytes are
// the record without its sig member and the tenant it is stored for. Written before the signer exists.

const tenant = "ten_aa"
const keyID = "qualification.ed25519.1"

func record() contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "conn-a", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, ReadYourWrites: false, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{},
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

func newSigner(t *testing.T) (*sign.Signer, *sigtest.Ring) {
	t.Helper()
	ring := sigtest.NewRing(t, "qualsig-sign", keyID)
	s, err := sign.New(ring, ring.Public(keyID))
	if err != nil {
		t.Fatal(err)
	}
	return s, ring
}

func TestTheSettingsAndTheLabelAreTheirOwn(t *testing.T) { // A2010
	if sign.EnvKeyDir != "NOEMA_QUALIFICATION_KEY_DIR" || qualsig.EnvKeyMaxActive != "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE" || qualsig.EnvPublicKeyDir != "NOEMA_QUALIFICATION_PUBLIC_KEY_DIR" {
		t.Fatalf("settings %q %q %q", sign.EnvKeyDir, qualsig.EnvKeyMaxActive, qualsig.EnvPublicKeyDir)
	}
	if qualsig.Identity != "qualification" || signing.QualificationTag != "noema/connector-qualification/v2\n" {
		t.Fatalf("identity %q tag %q", qualsig.Identity, signing.QualificationTag)
	}
}

func TestTheSignatureIsEd25519OverTheTagTheTenantAndTheCanonicalRecord(t *testing.T) { // A2010, INV-34: independent recomputation
	s, ring := newSigner(t)
	sig, err := s.Sign(context.Background(), tenant, record())
	if err != nil {
		t.Fatal(err)
	}
	if sig.KeyId != keyID || len(sig.Value) != 128 {
		t.Fatalf("sig %+v", sig)
	}
	body, err := crypto.CanonicalJSON(map[string]any{
		"schema_version": "1.0", "connector_id": "conn-a", "command": "x.cmd", "tier": "A", "qualified_at": "2026-12-05T08:00:00Z", "valid_until": "2026-12-05T10:00:00Z",
		"absence_conditions": map[string]any{"in_flight_horizon_seconds": 30, "retry_horizon_seconds": 3600, "dedup_window_seconds": 86400, "read_your_writes": false, "lag_bound_seconds": 120},
		"missing_guarantees": []any{}, "kit_run_sha256": "sha256:" + strings.Repeat("c", 64), "tenant_id": tenant,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(sig.Value)
	if err != nil || !ed25519.Verify(ring.Public(keyID), append([]byte("noema/connector-qualification/v2\n"), body...), raw) {
		t.Fatalf("the signature is not Ed25519 over the tag and the tenant-bound canonical record (%v)", err)
	}
	canon, err := qualsig.Canonical(tenant, record())
	if err != nil || !bytes.Equal(canon, body) {
		t.Fatalf("Canonical = %s (%v), want %s", canon, err, body)
	}
}

func TestASealedRecordVerifiesForItsTenantAndForNoOther(t *testing.T) { // A2010 wrong tenant, INV-34
	s, ring := newSigner(t)
	raw, err := s.Seal(context.Background(), tenant, record())
	if err != nil {
		t.Fatal(err)
	}
	canon, err := crypto.CanonicalJSON(rawAsAny(t, raw))
	if err != nil || string(canon) != string(raw) {
		t.Fatalf("the sealed bytes are not the RFC 8785 form: %v", err)
	}
	var back contracts.ConnectorQualificationRecordV1
	if err := back.UnmarshalJSON(raw); err != nil {
		t.Fatalf("the sealed bytes are not a record: %v", err)
	}
	if strings.Contains(string(raw), tenant) {
		t.Errorf("the tenant is in the stored bytes: it is signed, not stored")
	}
	v, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Verify(tenant, &back); err != nil {
		t.Fatalf("the sealed bytes do not verify: %v", err)
	}
	if err := v.Verify("ten_bb", &back); !errors.Is(err, qualsig.ErrSignature) {
		t.Fatalf("another tenant's read verified the record: %v", err)
	}
}

func rawAsAny(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

type fixedSigner struct {
	id, alg string
	sign    func(ctx context.Context, msg []byte) (string, error)
}

func (f fixedSigner) KeyID() string     { return f.id }
func (f fixedSigner) Algorithm() string { return f.alg }
func (f fixedSigner) Sign(ctx context.Context, m []byte) (string, error) {
	return f.sign(ctx, m)
}

func TestOnlyAQualificationKeyBuildsASigner(t *testing.T) { // A2010 per-identity ownership; A2012-style: only public keys cross
	ring := sigtest.NewRing(t, "qualsig-owner", keyID, "core-execution.ed25519.1", "trust.ed25519.1", "admin.ed25519.1")
	for _, id := range []string{"core-execution.ed25519.1", "trust.ed25519.1", "admin.ed25519.1"} {
		if _, err := sign.New(fixedSigner{id: id, alg: "ed25519", sign: func(ctx context.Context, m []byte) (string, error) { return ring.SignWith(id, m) }}, ring.Public(id)); err == nil {
			t.Errorf("a signer of %s was built", id)
		}
	}
	for name, s := range map[string]fixedSigner{
		"an HMAC key id": {id: "qualification.hmac.1", alg: "ed25519"}, "another algorithm": {id: keyID, alg: "hmac-sha256"}, "no key id": {id: "", alg: "ed25519"},
	} {
		s.sign = func(context.Context, []byte) (string, error) { return strings.Repeat("0", 128), nil }
		if _, err := sign.New(s, ring.Public(keyID)); err == nil {
			t.Errorf("%s: a signer was built", name)
		}
	}
	if _, err := sign.New(nil, ring.Public(keyID)); err == nil {
		t.Error("a nil signer was accepted")
	}
	if _, err := sign.New(ring, nil); err == nil {
		t.Error("a signer with no public key to check its own signature against was accepted")
	}
	if w, err := sign.New(ring, ring.Public("trust.ed25519.1")); err != nil {
		t.Errorf("a public key is checked at every seal, not at construction: %v", err)
	} else if raw, err := w.Seal(context.Background(), tenant, record()); err == nil || raw != nil {
		t.Error("a signer sealed under a public key that is not its key's")
	}
	var none *sign.Signer
	if _, err := none.Seal(context.Background(), tenant, record()); !errors.Is(err, sign.ErrRecord) {
		t.Errorf("a nil signer sealed: %v", err)
	}
}

// A lying or failing signer gives no record: the signature is checked against the key's own public half before the bytes leave (INV-03: nothing is stored that the verifier would refuse).
func TestALyingOrFailingSignerSealsNothing(t *testing.T) { // A2010 lying signer, crash at the signing step
	ring := sigtest.NewRing(t, "qualsig-lie", keyID)
	other := sigtest.NewRing(t, "qualsig-other", keyID) // the same key ID, another key
	good := func(ctx context.Context, m []byte) (string, error) { return ring.Sign(ctx, m) }
	cases := map[string]func(context.Context, []byte) (string, error){
		"a signature by another key under this key ID": func(ctx context.Context, m []byte) (string, error) { return other.Sign(ctx, m) },
		"a valid signature over another message":       func(ctx context.Context, m []byte) (string, error) { return ring.Sign(ctx, append([]byte("x"), m...)) },
		"the signature of another kind": func(ctx context.Context, m []byte) (string, error) {
			return ring.Sign(ctx, append([]byte("noema/receipt/v1\n"), m[len("noema/connector-qualification/v2\n"):]...))
		},
		"a malformed value": func(context.Context, []byte) (string, error) { return strings.Repeat("g", 128), nil },
		"an upper-case value": func(ctx context.Context, m []byte) (string, error) {
			v, err := good(ctx, m)
			return strings.ToUpper(v), err
		},
		"an empty value": func(context.Context, []byte) (string, error) { return "", nil },
		"an error":       func(context.Context, []byte) (string, error) { return "", errors.New("the key service is down") },
	}
	for name, f := range cases {
		s, err := sign.New(fixedSigner{id: keyID, alg: "ed25519", sign: f}, ring.Public(keyID))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := s.Seal(context.Background(), tenant, record())
		if err == nil || raw != nil {
			t.Errorf("%s: sealed %q", name, raw)
		}
		if sig, err := s.Sign(context.Background(), tenant, record()); err == nil || sig != (contracts.CommonV1Sig{}) {
			t.Errorf("%s: signed %+v", name, sig)
		}
	}
}

func TestNothingIsSignedForACancelledContextAnEmptyTenantOrAnotherMajor(t *testing.T) { // A2013 ctx, INV-03
	s, _ := newSigner(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if raw, err := s.Seal(ctx, tenant, record()); err == nil || raw != nil {
		t.Errorf("a cancelled context sealed: %v", err)
	}
	if raw, err := s.Seal(context.Background(), "", record()); err == nil || raw != nil {
		t.Errorf("no tenant sealed: %v", err)
	}
	r := record()
	r.SchemaVersion = "2.0"
	if raw, err := s.Seal(context.Background(), tenant, r); !errors.Is(err, sign.ErrRecord) || raw != nil {
		t.Errorf("another contract major was sealed: %v", err)
	}
	r = record()
	r.Sig = contracts.CommonV1Sig{KeyId: "x", Value: "y"} // a record's own sig is never read
	a, err1 := s.Seal(context.Background(), tenant, record())
	b, err2 := s.Seal(context.Background(), tenant, r)
	if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
		t.Errorf("a record's own sig changed what is signed: %v %v", err1, err2)
	}
}

// Concurrency: one Signer used by many goroutines gives the same bytes (Ed25519 is deterministic) and every one verifies. Run under -race.
func TestOneSignerSealsConcurrently(t *testing.T) { // A2010 concurrency
	s, ring := newSigner(t)
	v, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	want, err := s.Seal(context.Background(), tenant, record())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, err := s.Seal(context.Background(), tenant, record())
			if err != nil || !bytes.Equal(raw, want) {
				errs <- errors.New("a concurrent seal differed")
				return
			}
			var back contracts.ConnectorQualificationRecordV1
			if err := back.UnmarshalJSON(raw); err != nil || v.Verify(tenant, &back) != nil {
				errs <- errors.New("a concurrent seal did not verify")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

var _ = sigverify.ConnectorQualificationV2
