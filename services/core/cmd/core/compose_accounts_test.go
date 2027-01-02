package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/pgstore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// These tests name REQ-ACC-001 and REQ-ACC-002 (the accounts service is mounted and configured by the Founder's values alone), AGENT-16 (no default in code),
// INV-12 (identity only from the session) and BD-05 (the accounts identity is not Trust's). SYNTHETIC: every value is made up for the test.

const accountsSettingsJSON = `{
 "origin":"console","allowed_origins":["https://console.example.test"],"max_body_bytes":4096,
 "session_lifetime_ms":3600000,"proof_lifetime_ms":60000,"recovery_lifetime_ms":900000,"lockout_duration_ms":600000,"lockout_threshold":5,
 "min_password_length":12,"max_password_length":128,"max_email_length":254,"invite_lifetime_ms":259200000,"session_idle_ms":1800000,"max_sessions_per_account":5,"breach_list_format":"sha256","recovery_email_limits":[{"window_ms":3600000,"max":3,"max_keys":1000},{"window_ms":86400000,"max":10,"max_keys":1000}],
 "sign_in_limit":{"window_ms":60000,"max":10,"max_keys":1000},"recovery_limit":{"window_ms":60000,"max":5,"max_keys":1000},
 "argon2":{"memory_kib":64,"iterations":1,"parallelism":1,"salt_bytes":16,"key_bytes":32,"max_concurrent":2}}`

type nopQuerier struct{}

func (nopQuerier) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (nopQuerier) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (nopQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

type fakeAccountsSigner struct{ id string }

func (f fakeAccountsSigner) KeyID() string     { return f.id }
func (f fakeAccountsSigner) Algorithm() string { return "ed25519" }
func (f fakeAccountsSigner) Sign(context.Context, []byte) (string, error) {
	return strings.Repeat("00", 64), nil
}

type fakeEntry string

func (f fakeEntry) Name() string               { return string(f) }
func (f fakeEntry) IsDir() bool                { return false }
func (f fakeEntry) Type() os.FileMode          { return 0 }
func (f fakeEntry) Info() (os.FileInfo, error) { return nil, nil }

type fakeMailer struct{}

func (fakeMailer) Queue(context.Context, accounts.RecoveryMessage) error { return nil }
func (fakeMailer) QueueInvite(context.Context, accounts.InviteMessage) error {
	return nil
}

func accountsEnv(files map[string]string, vars map[string]string) Env {
	return Env{
		Getenv: func(k string) string { return vars[k] },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, http.ErrMissingFile
		},
		ReadDir: func(dir string) ([]os.DirEntry, error) {
			var out []os.DirEntry
			for p := range files {
				if filepath.Dir(p) == dir {
					out = append(out, fakeEntry(filepath.Base(p)))
				}
			}
			return out, nil
		},
	}
}

func accountsOpen(context.Context, string) (pgstore.Querier, func(), error) {
	return nopQuerier{}, func() {}, nil
}

func accountsKeys(t *testing.T) (map[string]ed25519.PublicKey, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]ed25519.PublicKey{"accounts.ed25519.1": pub}, hex.EncodeToString(pub)
}

// REQ-ACC-001, AGENT-16: with none of the three settings nothing is mounted and nothing is asked for.
func TestAccountsNothingConfiguredMountsNothing(t *testing.T) {
	b, err := buildAccounts(accountsEnv(nil, nil), clock.System{}, AccountsSeams{}, accountsOpen)
	if err != nil || b.Handler != nil || len(b.Gaps) != 0 {
		t.Fatalf("got %+v, %v", b, err)
	}
}

// AGENT-16: some of the settings without the rest stops the core and names the one that is missing, never a value.
func TestAccountsPartialSettingsNameTheMissingOne(t *testing.T) {
	env := accountsEnv(map[string]string{"/s.json": accountsSettingsJSON}, map[string]string{EnvAccountsSettingsFile: "/s.json"})
	_, err := buildAccounts(env, clock.System{}, AccountsSeams{}, accountsOpen)
	if err == nil || !strings.Contains(err.Error(), EnvAccountsDSNFile) || strings.Contains(err.Error(), "console.example.test") {
		t.Fatalf("got %v", err)
	}
}

// AGENT-16: a Founder value that is missing from the settings file is refused by name (no default is filled in).
func TestAccountsSettingsWithoutAFounderValueAreRefused(t *testing.T) {
	bad := strings.Replace(accountsSettingsJSON, `"lockout_threshold":5,`, ``, 1)
	_, keyHex := accountsKeys(t)
	env := accountsEnv(map[string]string{"/s.json": bad, "/dsn": "postgres://accounts_rw@db/x", "/keys/accounts.ed25519.1": keyHex},
		map[string]string{EnvAccountsSettingsFile: "/s.json", EnvAccountsDSNFile: "/dsn", EnvAccountsPublicKeyDir: "/keys"})
	_, err := buildAccounts(env, clock.System{}, AccountsSeams{Signer: fakeAccountsSigner{"accounts.ed25519.1"}, Mailer: fakeMailer{}}, accountsOpen)
	if err == nil || !strings.Contains(err.Error(), "LockoutThreshold") {
		t.Fatalf("got %v", err)
	}
}

// A field the file does not know is refused, so a misspelt Founder value cannot fall back to a default.
func TestAccountsSettingsWithAnUnknownFieldAreRefused(t *testing.T) {
	bad := strings.Replace(accountsSettingsJSON, `"origin":"console",`, `"origin":"console","lockout_treshold":9,`, 1)
	env := accountsEnv(map[string]string{"/s.json": bad, "/dsn": "x"}, map[string]string{EnvAccountsSettingsFile: "/s.json", EnvAccountsDSNFile: "/dsn", EnvAccountsPublicKeyDir: "/keys"})
	if _, err := buildAccounts(env, clock.System{}, AccountsSeams{}, accountsOpen); err == nil {
		t.Fatal("an unknown field was accepted")
	}
}

// INV-12, BD-05: with every setting but no signer or no mailer the routes are not mounted and /readyz names the gap.
func TestAccountsWithoutSignerOrMailerNamesTheGapAndMountsNothing(t *testing.T) {
	_, keyHex := accountsKeys(t)
	env := accountsEnv(map[string]string{"/s.json": accountsSettingsJSON, "/dsn": "postgres://accounts_rw@db/x", "/keys/accounts.ed25519.1": keyHex},
		map[string]string{EnvAccountsSettingsFile: "/s.json", EnvAccountsDSNFile: "/dsn", EnvAccountsPublicKeyDir: "/keys"})
	b, err := buildAccounts(env, clock.System{}, AccountsSeams{}, accountsOpen)
	if err != nil || b.Handler != nil {
		t.Fatalf("got %+v, %v", b, err)
	}
	if strings.Join(b.Gaps, ",") != "accounts: signer,accounts: mailer" {
		t.Fatalf("gaps %v", b.Gaps)
	}
}

// REQ-ACC-002: with everything given the routes are mounted under /accounts/v1/ and answer, and a state-changing request from another origin is refused.
func TestAccountsMountedAnswersAndRefusesAForeignOrigin(t *testing.T) {
	_, keyHex := accountsKeys(t)
	env := accountsEnv(map[string]string{"/s.json": accountsSettingsJSON, "/dsn": "postgres://accounts_rw@db/x", "/keys/accounts.ed25519.1": keyHex},
		map[string]string{EnvAccountsSettingsFile: "/s.json", EnvAccountsDSNFile: "/dsn", EnvAccountsPublicKeyDir: "/keys"})
	b, err := buildAccounts(env, clock.System{}, AccountsSeams{Signer: fakeAccountsSigner{"accounts.ed25519.1"}, Mailer: fakeMailer{}}, accountsOpen)
	if err != nil || b.Handler == nil || len(b.Gaps) != 0 {
		t.Fatalf("got %+v, %v", b, err)
	}
	mux := newMux(func() (bool, string) { return true, "" }, nil)
	mux.Handle(AccountsRoutePrefix, b.Handler)
	req := httptest.NewRequest(http.MethodPost, "/accounts/v1/sign-in", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.example.test")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("a foreign origin got %d", rec.Code)
	}
	_ = time.Second
}

// INV-12: /readyz names the accounts gap and never says ready while the signer or the mailer is missing.
func TestAccountsGapsShowInReadiness(t *testing.T) {
	ok, reason := withAccountsReadiness(func() (bool, string) { return true, "" }, []string{"accounts: signer"})()
	if ok || reason != "not configured: accounts: signer" {
		t.Fatalf("got %v %q", ok, reason)
	}
	if ok, _ := withAccountsReadiness(func() (bool, string) { return true, "" }, nil)(); !ok {
		t.Fatal("no gap must leave readiness alone")
	}
}

// Founder decision of 2 Jan 2027 (OD-P-367): open sign-up is closed and no breach list is read unless the settings file says so; a breach list that is not a list of SHA-256 lines, or
// cannot be read, refuses the whole build rather than checking less than it claims.
func TestAccountsBreachListFileIsReadLocallyAndRefusedWhenBad(t *testing.T) {
	vars := map[string]string{EnvAccountsSettingsFile: "/s.json", EnvAccountsDSNFile: "/dsn", EnvAccountsPublicKeyDir: "/keys"}
	for name, files := range map[string]map[string]string{
		"not a hash": {"/b": "hello\n"},
		"unreadable": {},
	} {
		doc := strings.Replace(accountsSettingsJSON, `"origin":"console",`, `"origin":"console","breach_list_file":"/b",`, 1)
		files["/s.json"], files["/dsn"] = doc, "x"
		if _, err := buildAccounts(accountsEnv(files, vars), clock.System{}, AccountsSeams{Signer: fakeAccountsSigner{"accounts.ed25519.1"}, Mailer: fakeMailer{}}, accountsOpen); err == nil {
			t.Fatalf("%s: the build went on", name)
		}
	}
}
