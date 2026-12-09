package sign_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// EXE-15, ruling A1024 (REQ-OPS-006, REQ-SEC-005; INV-34, INV-29; SYNTHETIC keys and records): a connector qualification record is signed with HMAC-SHA-256 under the label
// noema/connector-qualification/v1, with a key ring set by NOEMA_QUALIFICATION_KEY_DIR and NOEMA_QUALIFICATION_KEY_MAX_ACTIVE and no default.

const secretA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
const secretB = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"

func writeKey(t *testing.T, dir, version, secret string) {
	t.Helper()
	p := filepath.Join(dir, "qualification.hmac."+version+".key")
	if err := os.WriteFile(p, []byte(secret+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
}

func ringDir(t *testing.T, keys map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for v, s := range keys {
		writeKey(t, dir, v, s)
	}
	return dir
}

func record() contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "ledger-a", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, ReadYourWrites: false, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{},
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

func TestTheLabelIsFixedByRulingA1024(t *testing.T) { // A1024
	if qualsig.Domain != "noema/connector-qualification/v1" {
		t.Fatalf("label = %q", qualsig.Domain)
	}
	if qualsig.EnvKeyDir != "NOEMA_QUALIFICATION_KEY_DIR" || qualsig.EnvKeyMaxActive != "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE" {
		t.Fatalf("settings = %q, %q", qualsig.EnvKeyDir, qualsig.EnvKeyMaxActive)
	}
}

func TestTheSignatureIsHMACSHA256OverTheLabelAZeroByteAndTheCanonicalRecord(t *testing.T) { // A1024, INV-34
	s, err := sign.Load(ringDir(t, map[string]string{"1": secretA}), 1)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	r := record()
	sig, err := s.Sign(r)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if sig.KeyId != "qualification.hmac.1" {
		t.Errorf("key id = %q", sig.KeyId)
	}
	// the independent recomputation (A1040): label, 0x00, JCS of the record WITHOUT its sig member; the stored bytes carry sig, the signature does not cover it
	body, err := crypto.CanonicalJSON(map[string]any{
		"schema_version": "1.0", "connector_id": "ledger-a", "command": "x.cmd", "tier": "A", "qualified_at": "2026-12-05T08:00:00Z", "valid_until": "2026-12-05T10:00:00Z",
		"absence_conditions": map[string]any{"in_flight_horizon_seconds": 30, "retry_horizon_seconds": 3600, "dedup_window_seconds": 86400, "read_your_writes": false, "lag_bound_seconds": 120},
		"missing_guarantees": []any{}, "kit_run_sha256": "sha256:" + strings.Repeat("c", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	secretBytes := make([]byte, 32)
	for i := range secretBytes {
		secretBytes[i] = 0xa1
	}
	want := crypto.Sign(secretBytes, append(append([]byte("noema/connector-qualification/v1"), 0), body...))
	if sig.Value != want {
		t.Fatalf("signature = %s, want %s", sig.Value, want)
	}
}

func TestASignedRecordVerifiesAndAnyChangeOrAnotherLabelDoesNot(t *testing.T) { // INV-34: a forged record is refused
	dir := ringDir(t, map[string]string{"1": secretA})
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	r := record()
	sig, err := s.Sign(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = sig
	if err := v.Verify(&r); err != nil {
		t.Fatalf("a signed record was refused: %v", err)
	}
	forged := map[string]func(*contracts.ConnectorQualificationRecordV1){
		"tier raised C to A": func(x *contracts.ConnectorQualificationRecordV1) {
			x.Tier = contracts.ConnectorQualificationRecordV1TierC
		},
		"another connector": func(x *contracts.ConnectorQualificationRecordV1) { x.ConnectorId = "ledger-b" },
		"another command":   func(x *contracts.ConnectorQualificationRecordV1) { x.Command = "y.cmd" },
		"a later valid_until": func(x *contracts.ConnectorQualificationRecordV1) {
			x.ValidUntil = "2027-12-05T10:00:00Z"
		},
		"a guarantee dropped": func(x *contracts.ConnectorQualificationRecordV1) {
			x.MissingGuarantees = []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{contracts.ConnectorQualificationRecordV1MissingGuaranteesItemFINALITYUNKNOWN}
		},
		"another key id":       func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.KeyId = "qualification.hmac.2" },
		"an emptied signature": func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.Value = "-" },
	}
	for name, mutate := range forged {
		x := r
		mutate(&x)
		if err := v.Verify(&x); !errors.Is(err, qualsig.ErrSignature) {
			t.Errorf("%s: got %v, want ErrSignature", name, err)
		}
	}
	// a signature made under another object's label never verifies as a qualification
	other := r
	other.Sig.Value = crypto.Sign(make([]byte, 32), []byte("noema/decision-record/v3\x00{}"))
	if err := v.Verify(&other); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("another label: got %v", err)
	}
	if err := v.Verify(nil); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("nil record: got %v", err)
	}
	var none *qualsig.Verifier
	if err := none.Verify(&r); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("nil verifier: got %v", err)
	}
	r2 := r
	r2.SchemaVersion = "2.0"
	if _, err := s.Sign(r2); err == nil {
		t.Error("a record of another contract major was signed")
	}
}

func TestARecordSignedUnderAnotherKeyOrARetiredKeyIsRefused(t *testing.T) { // REQ-SEC-005: rotation with a retired key absent
	both := ringDir(t, map[string]string{"1": secretA, "2": secretB})
	s, err := sign.Load(both, 2)
	if err != nil {
		t.Fatal(err)
	}
	r := record()
	sig, err := s.Sign(r)
	if err != nil || sig.KeyId != "qualification.hmac.2" {
		t.Fatalf("the newest key must sign: %+v %v", sig, err)
	}
	r.Sig = sig
	if v, err := qualsig.Load(both, 2); err != nil || v.Verify(&r) != nil {
		t.Fatalf("a record under the newest key was refused: %v", err)
	}
	old := record()
	oldSigner, err := sign.Load(ringDir(t, map[string]string{"1": secretA}), 1)
	if err != nil {
		t.Fatal(err)
	}
	old.Sig, _ = oldSigner.Sign(old)
	if v, err := qualsig.Load(both, 2); err != nil || v.Verify(&old) != nil {
		t.Errorf("during the overlap the old key still verifies: %v", err)
	}
	retired, err := qualsig.Load(ringDir(t, map[string]string{"2": secretB}), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := retired.Verify(&old); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("a retired key verified a record: %v", err)
	}
	foreign, err := qualsig.Load(ringDir(t, map[string]string{"1": secretB}), 1) // same id, another secret
	if err != nil {
		t.Fatal(err)
	}
	if err := foreign.Verify(&old); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("a key of another secret verified a record: %v", err)
	}
}

func TestTheKeyRingHasNoDefaultAndRefusesAnUnusableDirectory(t *testing.T) { // A1024, REQ-SEC-005, INV-29: nothing signs or verifies without a ring
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	good := ringDir(t, map[string]string{"1": secretA})
	if _, err := sign.FromEnv(env(map[string]string{"NOEMA_QUALIFICATION_KEY_DIR": good, "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "1"})); err != nil {
		t.Fatalf("a complete setting was refused: %v", err)
	}
	for name, m := range map[string]map[string]string{
		"nothing set":       {},
		"no directory":      {"NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "1"},
		"no overlap":        {"NOEMA_QUALIFICATION_KEY_DIR": good},
		"overlap zero":      {"NOEMA_QUALIFICATION_KEY_DIR": good, "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "0"},
		"overlap not a int": {"NOEMA_QUALIFICATION_KEY_DIR": good, "NOEMA_QUALIFICATION_KEY_MAX_ACTIVE": "two"},
	} {
		if s, err := sign.FromEnv(env(m)); err == nil || s != nil {
			t.Errorf("%s: a signer was built (%v)", name, err)
		}
		if v, err := qualsig.FromEnv(env(m)); err == nil || v != nil {
			t.Errorf("%s: a verifier was built (%v)", name, err)
		}
	}
	// a directory that is not a key ring
	bad := map[string]func(t *testing.T) (string, int){
		"no such directory": func(t *testing.T) (string, int) { return filepath.Join(t.TempDir(), "missing"), 1 },
		"no key":            func(t *testing.T) (string, int) { return t.TempDir(), 1 },
		"too many keys":     func(t *testing.T) (string, int) { return ringDir(t, map[string]string{"1": secretA, "2": secretB}), 1 },
		"a wrong name": func(t *testing.T) (string, int) {
			d := t.TempDir()
			if err := os.WriteFile(filepath.Join(d, "grant.hmac.1.key"), []byte(secretA), 0o400); err != nil {
				t.Fatal(err)
			}
			return d, 1
		},
		"a mode other than 0400": func(t *testing.T) (string, int) {
			d := ringDir(t, map[string]string{"1": secretA})
			if err := os.Chmod(filepath.Join(d, "qualification.hmac.1.key"), 0o440); err != nil {
				t.Fatal(err)
			}
			return d, 1
		},
		"a link": func(t *testing.T) (string, int) {
			d := t.TempDir()
			real := filepath.Join(t.TempDir(), "k")
			if err := os.WriteFile(real, []byte(secretA), 0o400); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Join(d, "qualification.hmac.1.key")); err != nil {
				t.Fatal(err)
			}
			return d, 1
		},
		"not hex": func(t *testing.T) (string, int) {
			return ringDir(t, map[string]string{"1": strings.Repeat("z", 64)}), 1
		},
		"a short secret": func(t *testing.T) (string, int) { return ringDir(t, map[string]string{"1": "abcd"}), 1 },
		"two equal secrets": func(t *testing.T) (string, int) {
			return ringDir(t, map[string]string{"1": secretA, "2": secretA}), 2
		},
	}
	for name, mk := range bad {
		dir, n := mk(t)
		if s, err := sign.Load(dir, n); err == nil || s != nil {
			t.Errorf("%s: a signer was built", name)
		}
		if v, err := qualsig.Load(dir, n); err == nil || v != nil {
			t.Errorf("%s: a verifier was built", name)
		} else if strings.Contains(err.Error(), secretA) || strings.Contains(err.Error(), secretB) {
			t.Errorf("%s: the error holds key material: %v", name, err)
		}
	}
}

func TestSealGivesTheBytesTheTableStoresAndTheyVerify(t *testing.T) { // A1024: the table stores the signed record bytes
	dir := ringDir(t, map[string]string{"1": secretA})
	s, err := sign.Load(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.Seal(record())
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
	v, err := qualsig.Load(dir, 1)
	if err != nil || v.Verify(&back) != nil {
		t.Fatalf("the sealed bytes do not verify: %v", err)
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
