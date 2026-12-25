package qualsig_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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

// SEC-21 qualsig (A2010; REQ-OPS-006, REQ-SEC-005; INV-34, INV-29, INV-03; SYNTHETIC keys and records, AGENT-25): the verifying half. The core holds the PUBLIC keys of the qualification identity and
// nothing else (A2012-style); a record signed under Ed25519 verifies for its tenant, and an HMAC record (the old form, label noema/connector-qualification/v1) authorises nothing: it replays
// read-only and is no qualification until it is posted again. Written before the verifier is Ed25519.

const tenant = "ten_aa"

func record() contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "conn-a", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA,
		QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{},
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

func signed(t *testing.T, ring *sigtest.Ring, id, ten string, r contracts.ConnectorQualificationRecordV1) contracts.ConnectorQualificationRecordV1 {
	t.Helper()
	canon, err := qualsig.Canonical(ten, r)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := ring.SignWith(id, append([]byte(signing.QualificationTag), canon...))
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV1Sig{KeyId: id, Value: sig}
	return r
}

func TestARecordSignedForATenantVerifiesForThatTenantOnly(t *testing.T) { // INV-34, A2010
	ring := sigtest.NewRing(t, "qualsig-v", "qualification.ed25519.1")
	v, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	r := signed(t, ring, "qualification.ed25519.1", tenant, record())
	if err := v.Verify(tenant, &r); err != nil {
		t.Fatalf("a signed record was refused: %v", err)
	}
	if err := v.Verify("ten_bb", &r); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("another tenant: %v", err)
	}
	if err := v.Verify("", &r); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("no tenant: %v", err)
	}
	forged := map[string]func(*contracts.ConnectorQualificationRecordV1){
		"tier raised C to A": func(x *contracts.ConnectorQualificationRecordV1) {
			x.Tier = contracts.ConnectorQualificationRecordV1TierC
		},
		"another connector": func(x *contracts.ConnectorQualificationRecordV1) { x.ConnectorId = "conn-b" },
		"another command":   func(x *contracts.ConnectorQualificationRecordV1) { x.Command = "y.cmd" },
		"a later valid_until": func(x *contracts.ConnectorQualificationRecordV1) {
			x.ValidUntil = "2027-12-05T10:00:00Z"
		},
		"a guarantee dropped": func(x *contracts.ConnectorQualificationRecordV1) {
			x.MissingGuarantees = []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{contracts.ConnectorQualificationRecordV1MissingGuaranteesItemFINALITYUNKNOWN}
		},
		"an unknown key id":         func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.KeyId = "qualification.ed25519.9" },
		"another identity's key id": func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.KeyId = "trust.ed25519.1" },
		"an emptied signature":      func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.Value = "-" },
		"an upper-case signature":   func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.Value = strings.ToUpper(x.Sig.Value) },
		"a short signature":         func(x *contracts.ConnectorQualificationRecordV1) { x.Sig.Value = x.Sig.Value[:64] },
	}
	for name, mutate := range forged {
		x := r
		mutate(&x)
		if err := v.Verify(tenant, &x); !errors.Is(err, qualsig.ErrSignature) {
			t.Errorf("%s: got %v, want ErrSignature", name, err)
		}
	}
	if err := v.Verify(tenant, nil); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("nil record: %v", err)
	}
	var none *qualsig.Verifier
	if err := none.Verify(tenant, &r); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("nil verifier: %v", err)
	}
	r2 := r
	r2.SchemaVersion = "2.0"
	if err := v.Verify(tenant, &r2); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("another contract major: %v", err)
	}
	if _, err := qualsig.NewVerifier(nil); err == nil {
		t.Error("a verifier with no registry was built")
	}
}

// Every other kind's signature, made over the same canonical bytes by the key that owns that kind, is no qualification.
func TestNoOtherKindsSignatureVerifiesAsAQualification(t *testing.T) { // A2010 cross-kind
	ring := sigtest.NewRing(t, "qualsig-x", "qualification.ed25519.1", "trust.ed25519.1", "core-execution.ed25519.1", "core-outcome.ed25519.1", "core-trust.ed25519.1")
	v, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	canon, err := qualsig.Canonical(tenant, record())
	if err != nil {
		t.Fatal(err)
	}
	kinds := []sigverify.Kind{sigverify.GrantV1, sigverify.GrantV2, sigverify.ConfirmationRequestV1, sigverify.DecisionRecordV2, sigverify.DecisionRecordV3, sigverify.ReceiptV1, sigverify.RecordEventV1,
		sigverify.RecordEventV6, sigverify.OutcomeVerdictV1, sigverify.ConnectorQualificationV1}
	tried := 0
	for _, k := range kinds {
		msg, err := sigverify.SigningMessage(k, canon)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"qualification.ed25519.1", "trust.ed25519.1", "core-execution.ed25519.1", "core-outcome.ed25519.1", "core-trust.ed25519.1"} {
			sig, err := ring.SignWith(id, msg)
			if err != nil {
				t.Fatal(err)
			}
			r := record()
			r.Sig = contracts.CommonV1Sig{KeyId: id, Value: sig}
			if err := v.Verify(tenant, &r); err == nil {
				t.Errorf("a %s signature by %s verified as a qualification", k, id)
			}
			tried++
		}
	}
	if tried != 50 {
		t.Fatalf("tried %d pairs", tried)
	}
}

func hmacRecord(t *testing.T, secret []byte, r contracts.ConnectorQualificationRecordV1) contracts.ConnectorQualificationRecordV1 {
	t.Helper()
	canon, err := qualsig.LegacyCanonical(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = contracts.CommonV1Sig{KeyId: "qualification.hmac.1", Value: crypto.Sign(secret, crypto.SigningMessage("noema/connector-qualification/v1", canon))}
	return r
}

func hmacDir(t *testing.T, secret []byte) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "qualification.hmac.1.key")
	if err := os.WriteFile(p, []byte(hex.EncodeToString(secret)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	return dir
}

func pubDir(t *testing.T, ring *sigtest.Ring, ids ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, id := range ids {
		p := filepath.Join(dir, id+".pub")
		if err := os.WriteFile(p, []byte(hex.EncodeToString(ring.Public(id))+"\n"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// An old HMAC record is no qualification: the live verifier refuses it whatever key it holds (REQ-SEC-005, SoT §47.4). The same record replays, read-only, in the audit path.
func TestAnHMACRecordAuthorisesNothingAndReplaysReadOnly(t *testing.T) { // A2010 (2)
	secret := sha256.Sum256([]byte("SYNTHETIC qualification hmac secret (AGENT-25)"))
	ring := sigtest.NewRing(t, "qualsig-h", "qualification.ed25519.1")
	live, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	old := hmacRecord(t, secret[:], record())
	if err := live.Verify(tenant, &old); !errors.Is(err, qualsig.ErrSignature) {
		t.Fatalf("an HMAC record authorised: %v", err)
	}
	// even a live verifier whose registry holds the HMAC secret refuses it
	hreg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "qualification.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: secret[:], Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	liveWithSecret, err := qualsig.NewVerifier(hreg)
	if err != nil {
		t.Fatal(err)
	}
	if err := liveWithSecret.Verify(tenant, &old); !errors.Is(err, qualsig.ErrSignature) {
		t.Fatalf("a live verifier holding the HMAC secret authorised: %v", err)
	}
	rp, err := qualsig.LoadReplay(pubDir(t, ring, "qualification.ed25519.1"), hmacDir(t, secret[:]), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := rp.Replay(tenant, &old); err != nil {
		t.Fatalf("an old HMAC record did not replay: %v", err)
	}
	tampered := old
	tampered.Tier = contracts.ConnectorQualificationRecordV1TierC
	if err := rp.Replay(tenant, &tampered); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("a tampered HMAC record replayed: %v", err)
	}
	// a new record replays too; nothing replayed is a qualification: the replayer has no Verify and no way to give a tier
	fresh := signed(t, ring, "qualification.ed25519.1", tenant, record())
	if err := rp.Replay(tenant, &fresh); err != nil {
		t.Errorf("an Ed25519 record did not replay: %v", err)
	}
	if err := rp.Replay("ten_bb", &fresh); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("an Ed25519 record replayed for another tenant: %v", err)
	}
	typ := reflect.TypeOf(rp)
	for i := 0; i < typ.NumMethod(); i++ {
		if m := typ.Method(i).Name; m != "Replay" {
			t.Errorf("the replayer has a method %s: it only replays", m)
		}
	}
	var _ interface {
		Verify(string, *contracts.ConnectorQualificationRecordV1) error
	} = live
	if _, ok := any(rp).(interface {
		Verify(string, *contracts.ConnectorQualificationRecordV1) error
	}); ok {
		t.Error("the replayer can be used as the gate's verifier")
	}
}

func TestTheReplayerLoadsTheOldRingOnlyAsAMode0400RegularFile(t *testing.T) { // INV-29: key material hygiene survives for the read-only path
	secret := sha256.Sum256([]byte("SYNTHETIC qualification hmac secret (AGENT-25)"))
	ring := sigtest.NewRing(t, "qualsig-h2", "qualification.ed25519.1")
	pub := pubDir(t, ring, "qualification.ed25519.1")
	good := hmacDir(t, secret[:])
	if _, err := qualsig.LoadReplay(pub, good, 1); err != nil {
		t.Fatal(err)
	}
	two := hmacDir(t, secret[:])
	s2 := sha256.Sum256([]byte("SYNTHETIC second qualification hmac secret (AGENT-25)"))
	_ = os.WriteFile(filepath.Join(two, "qualification.hmac.2.key"), []byte(hex.EncodeToString(s2[:])+"\n"), 0o400)
	if _, err := qualsig.LoadReplay(pub, two, 2); err != nil {
		t.Errorf("two old keys within the overlap were refused: %v", err)
	}
	if _, err := qualsig.LoadReplay(pub, two, 1); err == nil {
		t.Error("more old keys than the overlap were accepted")
	}
	dup := hmacDir(t, secret[:])
	_ = os.WriteFile(filepath.Join(dup, "qualification.hmac.2.key"), []byte(hex.EncodeToString(secret[:])+"\n"), 0o400)
	if _, err := qualsig.LoadReplay(pub, dup, 2); err == nil {
		t.Error("two old keys with one secret were accepted")
	}
	if _, err := qualsig.LoadReplay(pub, "", 1); err != nil {
		t.Errorf("a replayer with no old ring was refused: %v", err)
	}
	bad := map[string]func() string{
		"a mode other than 0400": func() string {
			d := hmacDir(t, secret[:])
			_ = os.Chmod(filepath.Join(d, "qualification.hmac.1.key"), 0o440)
			return d
		},
		"a link": func() string {
			d := t.TempDir()
			real := filepath.Join(t.TempDir(), "k")
			_ = os.WriteFile(real, []byte(hex.EncodeToString(secret[:])), 0o400)
			_ = os.Symlink(real, filepath.Join(d, "qualification.hmac.1.key"))
			return d
		},
		"not hex": func() string { return hmacDir(t, []byte(strings.Repeat("z", 32))[:0]) },
		"a wrong name": func() string {
			d := t.TempDir()
			_ = os.WriteFile(filepath.Join(d, "grant.hmac.1.key"), []byte(hex.EncodeToString(secret[:])), 0o400)
			return d
		},
		"no such directory": func() string { return filepath.Join(t.TempDir(), "missing") },
	}
	for name, mk := range bad {
		_, err := qualsig.LoadReplay(pub, mk(), 1)
		if err == nil {
			t.Errorf("%s: loaded", name)
		} else if strings.Contains(err.Error(), hex.EncodeToString(secret[:])) {
			t.Errorf("%s: the error holds key material", name)
		}
	}
}

func TestTheVerifyingKeysHaveNoDefaultAndAreAPublicDirectory(t *testing.T) { // A2010, AGENT-16, INV-29
	ring := sigtest.NewRing(t, "qualsig-env", "qualification.ed25519.1")
	good := pubDir(t, ring, "qualification.ed25519.1")
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if v, err := qualsig.FromEnv(env(map[string]string{qualsig.EnvPublicKeyDir: good, qualsig.EnvKeyMaxActive: "1"})); err != nil || v == nil {
		t.Fatalf("a complete setting was refused: %v", err)
	}
	for name, m := range map[string]map[string]string{
		"nothing set":                      {},
		"no directory":                     {qualsig.EnvKeyMaxActive: "1"},
		"no overlap":                       {qualsig.EnvPublicKeyDir: good},
		"overlap zero":                     {qualsig.EnvPublicKeyDir: good, qualsig.EnvKeyMaxActive: "0"},
		"overlap not int":                  {qualsig.EnvPublicKeyDir: good, qualsig.EnvKeyMaxActive: "two"},
		"only the old private-key setting": {"NOEMA_QUALIFICATION_KEY_DIR": good, qualsig.EnvKeyMaxActive: "1"},
	} {
		if v, err := qualsig.FromEnv(env(m)); err == nil || v != nil {
			t.Errorf("%s: a verifier was built (%v)", name, err)
		}
	}
	bad := map[string]func() (string, int){
		"no such directory": func() (string, int) { return filepath.Join(t.TempDir(), "missing"), 1 },
		"no key":            func() (string, int) { return t.TempDir(), 1 },
		"too many keys": func() (string, int) {
			r := sigtest.NewRing(t, "qualsig-two", "qualification.ed25519.1", "qualification.ed25519.2")
			return pubDir(t, r, "qualification.ed25519.1", "qualification.ed25519.2"), 1
		},
		"another identity's public key": func() (string, int) {
			r := sigtest.NewRing(t, "qualsig-trust", "trust.ed25519.1")
			return pubDir(t, r, "trust.ed25519.1"), 1
		},
		"a private key in the public directory": func() (string, int) {
			d := pubDir(t, ring, "qualification.ed25519.1")
			_ = os.WriteFile(filepath.Join(d, "qualification.ed25519.2.key"), []byte(strings.Repeat("a", 64)+"\n"), 0o400)
			return d, 2
		},
		"a public key others can write": func() (string, int) {
			d := pubDir(t, ring, "qualification.ed25519.1")
			_ = os.Chmod(filepath.Join(d, "qualification.ed25519.1.pub"), 0o666)
			return d, 1
		},
	}
	for name, mk := range bad {
		dir, n := mk()
		if v, err := qualsig.Load(dir, n); err == nil || v != nil {
			t.Errorf("%s: a verifier was built", name)
		}
	}
}

// Rotation: two keys active in the overlap; a retired key authorises nothing and replays; a revoked key neither; after a retirement a record under the older key is refused for a write.
func TestTheRotationDrillRejectsNoValidQualificationAndAcceptsNoForgery(t *testing.T) { // A2010 (6), SEC-09
	r := sigtest.NewRing(t, "qualsig-drill", "qualification.ed25519.2", "qualification.ed25519.1")
	attacker := sigtest.NewRing(t, "qualsig-attacker", "qualification.ed25519.2", "qualification.ed25519.1")
	type item struct {
		rec    contracts.ConnectorQualificationRecordV1
		forged bool
	}
	var all []item
	for _, id := range []string{"qualification.ed25519.1", "qualification.ed25519.2"} {
		for n := 0; n < 5; n++ {
			rec := record()
			rec.Command = fmt.Sprintf("x.cmd%d", n)
			all = append(all, item{rec: signed(t, r, id, tenant, rec)}, item{rec: signed(t, attacker, id, tenant, rec), forged: true})
		}
	}
	standing := func(status map[string]sigverify.Status, id string, replay bool) bool {
		switch status[id] {
		case sigverify.StatusRetired:
			return replay
		case sigverify.StatusRevoked:
			return false
		}
		return true
	}
	count := func(status map[string]sigverify.Status, replay bool) (rejectedValid, acceptedWrongly int) {
		reg := r.Registry(t, status)
		v, err := qualsig.NewVerifier(reg)
		if err != nil {
			t.Fatal(err)
		}
		rp := qualsig.NewReplayer(reg, nil)
		for _, x := range all {
			x := x
			var err error
			if replay {
				err = rp.Replay(tenant, &x.rec)
			} else {
				err = v.Verify(tenant, &x.rec)
			}
			stands := !x.forged && standing(status, x.rec.Sig.KeyId, replay)
			switch {
			case stands && err != nil:
				rejectedValid++
			case !stands && err == nil:
				acceptedWrongly++
			}
		}
		return
	}
	retired := map[string]sigverify.Status{"qualification.ed25519.1": sigverify.StatusRetired}
	revoked := map[string]sigverify.Status{"qualification.ed25519.1": sigverify.StatusRevoked}
	for name, c := range map[string]struct {
		status map[string]sigverify.Status
		replay bool
	}{
		"overlap, two active keys": {nil, false}, "older retired, authorise": {retired, false}, "older retired, replay": {retired, true}, "older revoked, authorise": {revoked, false},
	} {
		if rv, aw := count(c.status, c.replay); rv != 0 || aw != 0 {
			t.Errorf("%s: %d valid records rejected, %d accepted that must not be", name, rv, aw)
		}
	}
}

// The archive of the public-key directory retires a key the way Trust's does: the archive wins over a still-mounted file.
func TestAnArchivedQualificationKeyAuthorisesNothingEvenIfItsFileIsMounted(t *testing.T) { // A2010 (6) revocation through the real loader
	ring := sigtest.NewRing(t, "qualsig-arch", "qualification.ed25519.1", "qualification.ed25519.2")
	dir := pubDir(t, ring, "qualification.ed25519.1", "qualification.ed25519.2")
	line := fmt.Sprintf(`{"key_id":"qualification.ed25519.1","public_key":"%s","status":"REVOKED","compromised_since":"2026-12-05T07:00:00Z"}`+"\n", hex.EncodeToString(ring.Public("qualification.ed25519.1")))
	if err := os.WriteFile(filepath.Join(dir, "archive.jsonl"), []byte(line), 0o444); err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	old := signed(t, ring, "qualification.ed25519.1", tenant, record())
	if err := v.Verify(tenant, &old); !errors.Is(err, qualsig.ErrSignature) {
		t.Errorf("a revoked key authorised: %v", err)
	}
	cur := signed(t, ring, "qualification.ed25519.2", tenant, record())
	if err := v.Verify(tenant, &cur); err != nil {
		t.Errorf("the newer key was refused: %v", err)
	}
}

// Concurrency and replay: many goroutines verify one record while others verify forgeries; every answer is right, and replaying a stored record any number of times changes nothing.
func TestOneVerifierVerifiesConcurrentlyAndAReplayChangesNothing(t *testing.T) { // A2010 concurrency, replay; run under -race
	ring := sigtest.NewRing(t, "qualsig-conc", "qualification.ed25519.1")
	v, err := qualsig.NewVerifier(ring.Registry(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	good := signed(t, ring, "qualification.ed25519.1", tenant, record())
	bad := good
	bad.Tier = contracts.ConnectorQualificationRecordV1TierC
	var wg sync.WaitGroup
	errs := make(chan error, 128)
	for i := 0; i < 64; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			x := good
			if err := v.Verify(tenant, &x); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			x := bad
			if err := v.Verify(tenant, &x); err == nil {
				errs <- errors.New("a forged record verified")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// The signing half and the verifying half agree through the real key files (a ring, its public directory): what cmd/ops seals, the core verifies; nothing but public keys is in the core's directory.
func TestWhatTheSignerSealsTheCoreVerifiesThroughPublicKeyFiles(t *testing.T) { // A2010, A2012-style
	ring := sigtest.NewRing(t, "qualsig-files", "qualification.ed25519.1")
	s, err := sign.New(ring, ring.Public("qualification.ed25519.1"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.Seal(context.Background(), tenant, record())
	if err != nil {
		t.Fatal(err)
	}
	var back contracts.ConnectorQualificationRecordV1
	if err := back.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	v, err := qualsig.Load(pubDir(t, ring, "qualification.ed25519.1"), 1)
	if err != nil || v.Verify(tenant, &back) != nil {
		t.Fatalf("the core did not verify what the signer sealed: %v", err)
	}
	if ed25519.PublicKeySize != 32 {
		t.Fatal("unreachable")
	}
}
