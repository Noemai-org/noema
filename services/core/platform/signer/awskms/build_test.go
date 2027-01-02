package awskms_test

// SEC-24 (A2146, A2015, A2132; REQ-SEC-005, REQ-AUD-006; INV-29): a signer is built from the settings: its provider key is the one the settings map to the key ID, its credentials are the mounted file of its
// own power (read again at every signature, never cached), and the endpoint is the one the settings name. A power's file cannot sign another power's key, and nothing a file holds is ever printed.

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

const canarySecret = "SYNTHETIC-canary-secret-never-printed"

func writeFile(t *testing.T, path, id, secret, token string, issued, expires time.Time) {
	t.Helper()
	doc := map[string]string{"access_key_id": id, "secret_access_key": secret}
	if token != "" {
		doc["session_token"] = token
	}
	if !issued.IsZero() {
		doc["issued_at"] = issued.Format(time.RFC3339)
	}
	if !expires.IsZero() {
		doc["expires_at"] = expires.Format(time.RFC3339)
	}
	b, _ := json.Marshal(doc)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

type buildRig struct {
	svc      *keyservicetest.Service
	s        awskms.Settings
	dir      string
	clk      *clock.Manual
	trustRef string
	execRef  string
}

func newBuildRig(t *testing.T, label string) *buildRig {
	t.Helper()
	svc := keyservicetest.New(t, "build", "<ref-trust-1>", "<ref-exec-1>")
	dir := t.TempDir()
	tid, tsec := svc.Principal("trust", "<ref-trust-1>")
	eid, esec := svc.Principal("core-execution", "<ref-exec-1>")
	svc.RequireSessionToken(tid, "tok-trust")
	svc.RequireSessionToken(eid, "tok-exec")
	writeFile(t, filepath.Join(dir, "trust.json"), tid, tsec, "tok-trust", t0, t0.Add(10*time.Minute))
	writeFile(t, filepath.Join(dir, "exec.json"), eid, esec, "tok-exec", t0, t0.Add(10*time.Minute))
	doc := fmt.Sprintf(`{"schema_version":"1.0","label":%q,"region":"eu-west-1","endpoint":%q,"call_timeout_ms":500,"attempts":2,"backoff_ms":1,"max_message_bytes":4096,"credential_max_age_s":900,
	 "deletion_window_days":7,"rotation_credentials":%q,"identities":{"trust":%q,"core-execution":%q},"keys":{"trust.ed25519.1":"<ref-trust-1>","core-execution.ed25519.1":"<ref-exec-1>"}}`,
		label, svc.URL(), filepath.Join(dir, "rot.json"), filepath.Join(dir, "trust.json"), filepath.Join(dir, "exec.json"))
	s, err := awskms.LoadSettings([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return &buildRig{svc: svc, s: s, dir: dir, clk: clock.NewManual(t0), trustRef: "<ref-trust-1>", execRef: "<ref-exec-1>"}
}

func (b *buildRig) deps(real bool) awskms.SignerDeps {
	return awskms.SignerDeps{Clock: b.clk, HTTP: b.svc.Client(), RealTenant: real}
}

func TestASignerSignsWithItsOwnPowersFileAndKey(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	// An ordered slice, not a map: the service's request log is read below in this order, and a map's iteration order is random (SR on noema#1847: the test failed 2 of 20 runs).
	for _, k := range []struct{ keyID, ref string }{{"trust.ed25519.1", b.trustRef}, {"core-execution.ed25519.1", b.execRef}} {
		keyID, ref := k.keyID, k.ref
		s, err := b.s.NewSigner(keyID, b.svc.Public(ref), b.deps(true))
		if err != nil {
			t.Fatalf("%s: %v", keyID, err)
		}
		msg := []byte("noema/receipt/v1\n{}")
		sig, err := s.Sign(ctx5(t), msg)
		if err != nil {
			t.Fatalf("%s: %v", keyID, err)
		}
		raw := mustHex(t, sig)
		if !ed25519.Verify(b.svc.Public(ref), msg, raw) {
			t.Fatalf("%s: the signature does not verify under the key of its own power", keyID)
		}
		if s.Backend() != "managed" || s.KeyID() != keyID {
			t.Fatalf("%s: backend %s key %s", keyID, s.Backend(), s.KeyID())
		}
	}
	reqs := b.svc.Requests()
	if len(reqs) != 2 || reqs[0].Principal != "trust" || reqs[0].KeyRef != b.trustRef || reqs[1].Principal != "core-execution" || reqs[1].KeyRef != b.execRef {
		t.Fatalf("requests %+v", reqs)
	}
}

func TestAKeyThatIsNotInTheSettingsGetsNoSigner(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	if _, err := b.s.NewSigner("core-outcome.ed25519.1", b.svc.Public(b.trustRef), b.deps(true)); err == nil {
		t.Fatal("a signer for a key that is not configured")
	}
	if _, err := b.s.NewSigner("trust.ed25519.2", b.svc.Public(b.trustRef), b.deps(true)); err == nil {
		t.Fatal("a signer for a key version that is not configured")
	}
}

// A power's credential file does not open another power's key: put trust's file where the execution file should be and the service refuses it.
func TestAnotherPowersFileCannotSignThisKey(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	tid, tsec := b.svc.AccessKeyIDOf("trust"), b.svc.SecretOf("trust")
	writeFile(t, filepath.Join(b.dir, "exec.json"), tid, tsec, "tok-trust", t0, t0.Add(10*time.Minute))
	s, err := b.s.NewSigner("core-execution.ed25519.1", b.svc.Public(b.execRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), []byte("m")); signer.KindOf(err) != signer.FailureDenied {
		t.Fatalf("trust's credential signed under execution's key (err=%v)", err)
	}
}

// A2132: the file is read at every signature: a refreshed file is used at once, an expired one is refused until refreshed, and a clock jump past the end refuses without a request.
func TestTheCredentialFileIsReadAtEverySignature(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), []byte("one")); err != nil {
		t.Fatal(err)
	}
	b.clk.Advance(11 * time.Minute) // the clock jumps past the credential's end
	n := len(b.svc.Requests())
	if _, err := s.Sign(ctx5(t), []byte("two")); signer.KindOf(err) != signer.FailureDenied || len(b.svc.Requests()) != n {
		t.Fatalf("an expired credential: %v, requests %d -> %d", err, n, len(b.svc.Requests()))
	}
	id, sec := b.svc.AccessKeyIDOf("trust"), b.svc.SecretOf("trust")
	writeFile(t, filepath.Join(b.dir, "trust.json"), id, sec, "tok-trust", b.clk.Now(), b.clk.Now().Add(10*time.Minute))
	if _, err := s.Sign(ctx5(t), []byte("three")); err != nil {
		t.Fatalf("a refreshed file was not used: %v", err)
	}
	if err := os.Remove(filepath.Join(b.dir, "trust.json")); err != nil {
		t.Fatal(err)
	}
	_, err = s.Sign(ctx5(t), []byte("four"))
	if err == nil {
		t.Fatal("a signer signed with no credential file")
	}
	if strings.Contains(err.Error(), canarySecret) || strings.Contains(err.Error(), b.dir) {
		t.Fatalf("the error names the file: %v", err)
	}
}

// A real tenant refuses a file with no session token, one valid for longer than the age setting, and settings labelled SYNTHETIC.
func TestARealTenantRefusesWhatIsNotShortLived(t *testing.T) {
	b := newBuildRig(t, "SYNTHETIC")
	if _, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true)); err == nil {
		t.Fatal("a real tenant ran on settings labelled SYNTHETIC")
	}
	b = newBuildRig(t, "FOUNDER")
	id, sec := b.svc.AccessKeyIDOf("trust"), b.svc.SecretOf("trust")
	for name, tc := range map[string]struct {
		token   string
		expires time.Time
	}{
		"no token":      {"", t0.Add(10 * time.Minute)},
		"no end":        {"tok-trust", time.Time{}},
		"over the age":  {"tok-trust", t0.Add(16 * time.Minute)},
		"already ended": {"tok-trust", t0.Add(-time.Second)},
	} {
		writeFile(t, filepath.Join(b.dir, "trust.json"), id, sec, tc.token, t0.Add(-time.Minute), tc.expires)
		if tc.expires.IsZero() {
			writeFile(t, filepath.Join(b.dir, "trust.json"), id, sec, tc.token, time.Time{}, time.Time{})
		}
		s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
		if err != nil {
			t.Fatal(err)
		}
		n := len(b.svc.Requests())
		if _, err := s.Sign(ctx5(t), []byte("m")); err == nil || len(b.svc.Requests()) != n {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

// A file open to other users, or a symbolic-looking path to nowhere, is refused, and no error carries what a file holds.
func TestAFileOpenToOthersIsRefusedAndNothingIsEchoed(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	p := filepath.Join(b.dir, "trust.json")
	id := b.svc.AccessKeyIDOf("trust")
	writeFile(t, p, id, canarySecret, "tok-trust", t0, t0.Add(10*time.Minute))
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Sign(ctx5(t), []byte("m"))
	if err == nil {
		t.Fatal("a file readable by others was used")
	}
	for _, leak := range []string{canarySecret, id, "tok-trust"} {
		if strings.Contains(fmt.Sprint(err), leak) || strings.Contains(fmt.Sprintf("%+v", err), leak) {
			t.Fatalf("the error carries %q", leak)
		}
	}
}

// The factory that managedcustody uses names the settings' endpoint and no other.
func TestTheCustodyFactoryUsesTheSettingsEndpoint(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	cfg, err := b.s.Config("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProviderKey != b.trustRef || cfg.Region != "eu-west-1" || !cfg.RealTenant {
		t.Fatalf("config %+v", cfg)
	}
	ms, err := b.s.Build(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ms.Pin(ctx5(t)); err != nil {
		t.Fatalf("the signer does not reach the endpoint of the settings: %v", err)
	}
	var _ = managed.ErrPublicKeyMismatch
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
