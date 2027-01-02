package main

// compose_accounts.go mounts the accounts service of ACC-01 (REQ-ACC-001, REQ-ACC-002; INV-12, BD-05, AGENT-16; OD-P-363, OD-P-402). Three settings switch it on, and with none of them
// nothing is built and /readyz says nothing: NOEMA_ACCOUNTS_SETTINGS_FILE (the Founder's values, one JSON file, every one required, none with a default, an unknown field refused),
// NOEMA_ACCOUNTS_DSN_FILE (the accounts_rw login, and nothing else) and NOEMA_ACCOUNTS_PUBLIC_KEY_DIR (one file for each accounts key ID, holding its public key in hex). With some and not all
// the core does not start and the error names the missing setting, never a value.
//
// Two parts are not decided and stay seams that /readyz names until they are given: the signer of the accounts identity (a managed key service; the Founder chooses the provider) and the
// mailer (OD-P-364). With either missing the routes are not mounted. The second factor has no library (OD-P-363 proposes none), so the seam is a verifier that accepts no code: an account
// with a second factor enrolled cannot sign in until a real one is approved, which fails closed.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/argon2hasher"
	"github.com/Noemai-org/noema/services/core/accounts/httpapi"
	"github.com/Noemai-org/noema/services/core/accounts/pgstore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

const (
	EnvAccountsSettingsFile = "NOEMA_ACCOUNTS_SETTINGS_FILE"
	EnvAccountsDSNFile      = "NOEMA_ACCOUNTS_DSN_FILE"
	EnvAccountsPublicKeyDir = "NOEMA_ACCOUNTS_PUBLIC_KEY_DIR"
	// AccountsRoutePrefix is where the accounts routes are mounted (contracts: /accounts/v1).
	AccountsRoutePrefix = "/accounts/v1/"
)

// AccountsSeams are the parts of accounts that no merged code supplies yet. The zero value names each as a gap.
type AccountsSeams struct {
	// Log is the redacted process logger; an account event (a session a person chose to end, a hash that could not be upgraded) is written to it, with the account ID and no secret.
	Log    *slog.Logger
	Signer signer.Signer
	Mailer accounts.Mailer
}

// builtAccounts is what buildAccounts makes: the handler (nil when not mounted), the /readyz gaps and a function that closes the pool.
type builtAccounts struct {
	Handler http.Handler
	Gaps    []string
	Close   func()
}

type limitJSON struct {
	WindowMS int64 `json:"window_ms"`
	Max      int   `json:"max"`
	MaxKeys  int   `json:"max_keys"`
}

type accountsSettingsJSONDoc struct {
	Origin             string   `json:"origin"`
	AllowedOrigins     []string `json:"allowed_origins"`
	MaxBodyBytes       int64    `json:"max_body_bytes"`
	TrustedProxyHeader string   `json:"trusted_proxy_header"`
	SessionLifetimeMS  int64    `json:"session_lifetime_ms"`
	ProofLifetimeMS    int64    `json:"proof_lifetime_ms"`
	RecoveryLifetimeMS int64    `json:"recovery_lifetime_ms"`
	LockoutDurationMS  int64    `json:"lockout_duration_ms"`
	LockoutThreshold   int      `json:"lockout_threshold"`
	MinPasswordLength  int      `json:"min_password_length"`
	MaxPasswordLength  int      `json:"max_password_length"`
	MaxEmailLength     int      `json:"max_email_length"`
	InviteLifetimeMS   int64    `json:"invite_lifetime_ms"`
	// OpenSignUp is false when absent: an invitation is needed (OD-P-367). BreachListFile is a local file of lowercase hex SHA-256 lines; absent means no breached check, which
	// the status file names as a gap. Neither reaches a network.
	OpenSignUp          bool        `json:"sandbox_open_signup"`
	BreachListFormat    string      `json:"breach_list_format"`
	SessionIdleMS       int64       `json:"session_idle_ms"`
	MaxSessions         int         `json:"max_sessions_per_account"`
	RecoveryEmailLimits []limitJSON `json:"recovery_email_limits"`
	BreachListFile      string      `json:"breach_list_file"`
	SignInLimit         limitJSON   `json:"sign_in_limit"`
	RecoveryLimit       limitJSON   `json:"recovery_limit"`
	Argon2              struct {
		MemoryKiB     uint32 `json:"memory_kib"`
		Iterations    uint32 `json:"iterations"`
		Parallelism   uint8  `json:"parallelism"`
		SaltBytes     uint32 `json:"salt_bytes"`
		KeyBytes      uint32 `json:"key_bytes"`
		MaxConcurrent int    `json:"max_concurrent"`
	} `json:"argon2"`
}

func ms(v int64) time.Duration { return time.Duration(v) * time.Millisecond }

// noSecondFactor accepts no code, so an enrolled account cannot sign in until a second-factor library is approved (OD-P-363).
type noSecondFactor struct{}

func (noSecondFactor) Verify(context.Context, string, string, time.Time) (bool, error) {
	return false, nil
}

// openAccountsPool is the production opener: a pool logged in as the accounts_rw login of the DSN. Nothing is dialled here.
func openAccountsPool(ctx context.Context, dsn string) (pgstore.Querier, func(), error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, nil, errors.New("the accounts login could not be configured")
	}
	return pool, pool.Close, nil
}

func buildAccounts(env Env, clk clock.Clock, seams AccountsSeams, open func(context.Context, string) (pgstore.Querier, func(), error)) (builtAccounts, error) {
	none := builtAccounts{Close: func() {}}
	names := []string{EnvAccountsSettingsFile, EnvAccountsDSNFile, EnvAccountsPublicKeyDir}
	var given, absent []string
	for _, n := range names {
		if env.Getenv(n) != "" {
			given = append(given, n)
		} else {
			absent = append(absent, n)
		}
	}
	if len(given) == 0 {
		return none, nil
	}
	if len(absent) > 0 {
		return none, fmt.Errorf("accounts: %s is not set", strings.Join(absent, ", "))
	}
	raw, err := env.ReadFile(env.Getenv(EnvAccountsSettingsFile))
	if err != nil {
		return none, fmt.Errorf("accounts: %s cannot be read", EnvAccountsSettingsFile)
	}
	var doc accountsSettingsJSONDoc
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return none, fmt.Errorf("accounts: %s is not valid: %v", EnvAccountsSettingsFile, jsonProblem(err))
	}
	settings := accounts.Settings{
		SessionLifetime: ms(doc.SessionLifetimeMS), ProofLifetime: ms(doc.ProofLifetimeMS), RecoveryLifetime: ms(doc.RecoveryLifetimeMS),
		LockoutDuration: ms(doc.LockoutDurationMS), LockoutThreshold: doc.LockoutThreshold, MinPasswordLength: doc.MinPasswordLength,
		MaxPasswordLength: doc.MaxPasswordLength, MaxEmailLength: doc.MaxEmailLength, InviteLifetime: ms(doc.InviteLifetimeMS), OpenSignUp: doc.OpenSignUp, SessionIdle: ms(doc.SessionIdleMS), MaxSessions: doc.MaxSessions,
	}
	if err := settings.Validate(); err != nil {
		return none, err
	}
	hasher, err := argon2hasher.New(argon2hasher.Params{MemoryKiB: doc.Argon2.MemoryKiB, Iterations: doc.Argon2.Iterations, Parallelism: doc.Argon2.Parallelism, SaltBytes: doc.Argon2.SaltBytes, KeyBytes: doc.Argon2.KeyBytes, MaxConcurrent: doc.Argon2.MaxConcurrent})
	if err != nil {
		return none, err
	}
	signIn := httpapi.NewFixedWindow(clk, ms(doc.SignInLimit.WindowMS), doc.SignInLimit.Max, doc.SignInLimit.MaxKeys)
	recovery := httpapi.NewFixedWindow(clk, ms(doc.RecoveryLimit.WindowMS), doc.RecoveryLimit.Max, doc.RecoveryLimit.MaxKeys)
	if signIn == nil || recovery == nil {
		return none, errors.New("accounts: both limiters need a window, a maximum and a maximum number of keys (Founder values, no default)")
	}
	var emailCaps []httpapi.Limiter
	for _, l := range doc.RecoveryEmailLimits {
		w := httpapi.NewFixedWindow(clk, ms(l.WindowMS), l.Max, l.MaxKeys)
		if w == nil {
			return none, errors.New("accounts: every recovery email limit needs a window, a maximum and a maximum number of keys (Founder values, no default)")
		}
		emailCaps = append(emailCaps, w)
	}
	if len(emailCaps) == 0 {
		return none, errors.New("accounts: recovery_email_limits is a Founder value and has no default")
	}
	keys, err := readAccountsPublicKeys(env, env.Getenv(EnvAccountsPublicKeyDir))
	if err != nil {
		return none, err
	}
	var gaps []string
	if seams.Signer == nil {
		gaps = append(gaps, "accounts: signer")
	}
	if seams.Mailer == nil {
		gaps = append(gaps, "accounts: mailer")
	}
	if len(gaps) > 0 {
		return builtAccounts{Gaps: gaps, Close: func() {}}, nil
	}
	var breached accounts.BreachList
	if doc.BreachListFile != "" {
		list, err := env.ReadFile(doc.BreachListFile)
		if err != nil {
			return none, fmt.Errorf("accounts: breach_list_file cannot be read")
		}
		newList := accounts.NewBreachList
		switch doc.BreachListFormat {
		case "sha256":
		case "pwned_sha1":
			newList = accounts.NewBreachListSHA1
		default:
			return none, errors.New(`accounts: breach_list_format must be "sha256" or "pwned_sha1"`)
		}
		if breached, err = newList(bytes.NewReader(list)); err != nil {
			return none, err
		}
	}
	dsn, err := env.ReadFile(env.Getenv(EnvAccountsDSNFile))
	if err != nil || len(bytes.TrimSpace(dsn)) == 0 {
		return none, fmt.Errorf("accounts: %s cannot be read", EnvAccountsDSNFile)
	}
	db, closeDB, err := open(context.Background(), strings.TrimSpace(string(dsn)))
	if err != nil {
		return none, err
	}
	store, err := pgstore.New(db)
	if err != nil {
		closeDB()
		return none, err
	}
	svc, err := accounts.New(accounts.Deps{
		Settings: settings, Clock: clk, IDs: ids.New(clk, nil),
		Accounts: store, Failures: store, Sessions: store, Spent: store, Resets: store, Invites: store,
		Hasher: hasher, Breached: breached, Event: accountsEvent(seams.Log), Second: noSecondFactor{}, Mailer: seams.Mailer, Signer: seams.Signer, ProofKeys: keys,
		MailFailed: func(string) {}, // the outbox owner reports a failed delivery; here there is nothing to tell a caller (recovery.go)
	})
	if err != nil {
		closeDB()
		return none, err
	}
	h, err := httpapi.New(svc, httpapi.Config{
		Origin: accounts.Origin(doc.Origin), AllowedOrigins: doc.AllowedOrigins, MaxBodyBytes: doc.MaxBodyBytes,
		SignInLimiter: signIn, RecoveryLimiter: recovery, TrustedProxyHeader: doc.TrustedProxyHeader, EmailLimiters: emailCaps, Clock: clk,
	})
	if err != nil {
		closeDB()
		return none, err
	}
	return builtAccounts{Handler: h, Close: closeDB}, nil
}

// jsonProblem names the kind of JSON failure without echoing any value.
func jsonProblem(err error) string {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		return "not JSON"
	case errors.As(err, &typ):
		return "field " + typ.Field + " has the wrong type"
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return "a field the core does not know"
	}
	return "unreadable"
}

// readAccountsPublicKeys reads one file for each accounts key ID in dir: its name is the key ID and it holds the 32-byte public key in hex. No private key is read here (AGENTS section 5).
func readAccountsPublicKeys(env Env, dir string) (map[string]ed25519.PublicKey, error) {
	if env.ReadDir == nil {
		return nil, errors.New("accounts: the public key directory cannot be read")
	}
	entries, err := env.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("accounts: %s cannot be read", EnvAccountsPublicKeyDir)
	}
	keys := map[string]ed25519.PublicKey{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "accounts.ed25519.") {
			continue
		}
		b, err := env.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("accounts: a public key file cannot be read")
		}
		pub, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return nil, errors.New("accounts: a public key file is not a 32-byte key in hex")
		}
		keys[e.Name()] = ed25519.PublicKey(pub)
	}
	if len(keys) == 0 {
		return nil, errors.New("accounts: no accounts public key is in the key directory")
	}
	return keys, nil
}

// withAccountsReadiness adds the accounts gaps (a missing signer or mailer) to a readiness check; with none it is the check unchanged.
func withAccountsReadiness(inner readiness, gaps []string) readiness {
	if len(gaps) == 0 {
		return inner
	}
	return func() (bool, string) {
		ok, reason := inner()
		if ok {
			return false, notConfigured(gaps)
		}
		return false, reason + ", " + strings.Join(gaps, ", ")
	}
}

// accountsEvent writes an account event to the process logger. With no logger it drops the event: the composition passes one.
func accountsEvent(l *slog.Logger) func(kind, accountID, detail string) {
	return func(kind, accountID, detail string) {
		if l != nil {
			l.Info("accounts event", "event", kind, "account_id", accountID, "detail", detail)
		}
	}
}
