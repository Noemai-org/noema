package managed

// SEC-24 (A2132; REQ-SEC-005; INV-29; SoT §47.4): key-service credentials come from a file the platform mounts and refreshes, never from the repository, an image, an environment file or chat. The file is read
// again for every signature, so a refreshed credential is used at once and a stale one is not kept. A credential with no end, one valid for longer than the required setting allows, and one issued longer ago
// than that setting are refused for a real tenant before any request is sent. SYNTHETIC: every value in these tests is made up for the test and no key is real.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

const sentinelSecret = "SYNTHETIC-secret-that-must-never-be-printed"

func writeCreds(t *testing.T, path, id, secret, token string, issued, expires time.Time) {
	t.Helper()
	doc := `{"access_key_id":"` + id + `","secret_access_key":"` + secret + `"`
	if token != "" {
		doc += `,"session_token":"` + token + `"`
	}
	if !issued.IsZero() {
		doc += `,"issued_at":"` + issued.Format(time.RFC3339) + `"`
	}
	if !expires.IsZero() {
		doc += `,"expires_at":"` + expires.Format(time.RFC3339) + `"`
	}
	if err := os.WriteFile(path, []byte(doc+"}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fileRig(t *testing.T, real bool) (*rig, string, *clock.Manual) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "creds.json")
	clk := clock.NewManual(epoch)
	r := newRig(t, func(c *Config, svc *keyservicetest.Service) {
		c.Creds = NewFileCredentials(path)
		c.Clock = clk
		c.RealTenant = real
		if real {
			c.Settings.Label = "FOUNDER"
		}
	})
	return r, path, clk
}

// A2132: a short-lived credential in the mounted file signs; the same file refreshed with a new credential is read at the next signature; a file that lapsed is refused until it is refreshed.
func TestTheCredentialFileIsReadAgainOnEveryRefresh(t *testing.T) {
	r, path, clk := fileRig(t, true)
	id, secret := r.svc.AccessKeyID(), r.svc.SecretAccessKey()
	writeCreds(t, path, id, secret, "t1", epoch, epoch.Add(10*time.Minute))
	if _, err := r.s.Sign(ctx5(t), []byte("one")); err != nil {
		t.Fatalf("a short-lived credential from the file must sign: %v", err)
	}
	clk.Advance(11 * time.Minute)
	if _, err := r.s.Sign(ctx5(t), []byte("two")); err == nil {
		t.Fatal("a credential that lapsed signed")
	}
	sent := len(r.svc.Requests())
	writeCreds(t, path, id, secret, "t2", clk.Now(), clk.Now().Add(10*time.Minute))
	if _, err := r.s.Sign(ctx5(t), []byte("three")); err != nil {
		t.Fatalf("the refreshed file was not read again: %v", err)
	}
	if len(r.svc.Requests()) != sent+1 {
		t.Errorf("want exactly one request after the refresh, got %d more", len(r.svc.Requests())-sent)
	}
}

// A2132: for a real tenant, a credential with no end (long-lived looking), one valid for longer than the setting, and one issued longer ago than the setting are each refused, and nothing is sent.
func TestARealTenantRefusesALongLivedOrOverAgeCredentialFromTheFile(t *testing.T) {
	max := settings().CredentialMaxAge
	for name, tc := range map[string]struct{ issued, expires time.Time }{
		"no end, no token (a long-lived key)": {epoch, time.Time{}},
		"valid for longer than the setting":   {epoch, epoch.Add(max + time.Second)},
		"issued longer ago than the setting":  {epoch.Add(-max - time.Second), epoch.Add(time.Minute)},
		"no issue time":                       {time.Time{}, epoch.Add(time.Minute)},
		"issued in the future":                {epoch.Add(time.Minute), epoch.Add(2 * time.Minute)},
	} {
		r, path, _ := fileRig(t, true)
		token := "t"
		if strings.HasPrefix(name, "no end") {
			token = ""
		}
		writeCreds(t, path, r.svc.AccessKeyID(), r.svc.SecretAccessKey(), token, tc.issued, tc.expires)
		if _, err := r.s.Sign(ctx5(t), []byte("m")); err == nil {
			t.Errorf("%s: signed", name)
		}
		if n := len(r.svc.Requests()); n != 0 {
			t.Errorf("%s: %d requests were sent with refused credentials", name, n)
		}
	}
	r, path, _ := fileRig(t, true)
	writeCreds(t, path, r.svc.AccessKeyID(), r.svc.SecretAccessKey(), "t", epoch.Add(-max), epoch.Add(time.Minute))
	if _, err := r.s.Sign(ctx5(t), []byte("m")); err != nil {
		t.Errorf("a credential issued exactly the setting ago is still allowed: %v", err)
	}
}

// A2015, A2132: a synthetic tenant may use a long-lived key from the file, and the file's own rules (a lapsed credential) still apply.
func TestASyntheticTenantMayUseALongLivedKeyFromTheFile(t *testing.T) {
	r, path, _ := fileRig(t, false)
	writeCreds(t, path, r.svc.AccessKeyID(), r.svc.SecretAccessKey(), "", time.Time{}, time.Time{})
	if _, err := r.s.Sign(ctx5(t), []byte("m")); err != nil {
		t.Fatalf("a synthetic tenant with a static key: %v", err)
	}
}

// A file that is missing, empty, not JSON, has a member the format does not name, or lacks a key is no credential: the signer is unavailable, nothing is sent, and no error carries a secret.
func TestAnUnreadableCredentialFileIsNoCredentialAndNeverLeaksASecret(t *testing.T) {
	for name, content := range map[string]string{
		"empty":               "",
		"not json":            "AKIA-not-json " + sentinelSecret,
		"unknown member":      `{"access_key_id":"a","secret_access_key":"` + sentinelSecret + `","extra":"x"}`,
		"no secret":           `{"access_key_id":"a"}`,
		"trailing data":       `{"access_key_id":"a","secret_access_key":"` + sentinelSecret + `"} {}`,
		"bad time":            `{"access_key_id":"a","secret_access_key":"` + sentinelSecret + `","expires_at":"soon"}`,
		"expiry before issue": `{"access_key_id":"a","secret_access_key":"` + sentinelSecret + `","issued_at":"2026-12-24T11:00:00Z","expires_at":"2026-12-24T10:00:00Z"}`,
	} {
		r, path, _ := fileRig(t, false)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := r.s.Sign(ctx5(t), []byte("m"))
		if err == nil {
			t.Errorf("%s: signed", name)
			continue
		}
		if strings.Contains(err.Error(), sentinelSecret) {
			t.Errorf("%s: the error carries the secret: %v", name, err)
		}
		if len(r.svc.Requests()) != 0 {
			t.Errorf("%s: a request was sent", name)
		}
		if _, direct := NewFileCredentials(path).Credentials(ctx5(t)); direct == nil || strings.Contains(direct.Error(), sentinelSecret) {
			t.Errorf("%s: the file source gave no refusal or leaked: %v", name, direct)
		}
	}
	missing := NewFileCredentials(filepath.Join(t.TempDir(), "absent.json"))
	if _, err := missing.Credentials(ctx5(t)); err == nil || !errors.Is(err, ErrNoCredentialFile) {
		t.Errorf("a missing file must give ErrNoCredentialFile, got %v", err)
	}
}

// A2132: a credential file that anyone but its owner can read is refused, so a long-lived key left in a shared mount does not work.
func TestACredentialFileOthersCanReadIsRefused(t *testing.T) {
	r, path, _ := fileRig(t, false)
	writeCreds(t, path, r.svc.AccessKeyID(), r.svc.SecretAccessKey(), "t", epoch, epoch.Add(time.Minute))
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Sign(ctx5(t), []byte("m")); err == nil {
		t.Fatal("a world-readable credential file signed")
	}
}
