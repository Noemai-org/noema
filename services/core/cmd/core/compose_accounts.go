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
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/argon2hasher"
	"github.com/Noemai-org/noema/services/core/accounts/httpapi"
	"github.com/Noemai-org/noema/services/core/accounts/pgstore"
	"github.com/Noemai-org/noema/services/core/accounts/resendmail"
	"github.com/Noemai-org/noema/services/core/accounts/totp"
	"github.com/Noemai-org/noema/services/core/accounts/totp/otpgen"
	"github.com/Noemai-org/noema/services/core/accounts/totp/seal"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/pquerna/otp"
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
	// Provisioner makes a workspace for an open sign-up; it is needed only while sandbox_open_signup is on.
	Provisioner accounts.WorkspaceProvisioner
}

// builtAccounts is what buildAccounts makes: the handler (nil when not mounted), the /readyz gaps and a function that closes the pool.
type builtAccounts struct {
	Handler http.Handler
	Gaps    []string
	Close   func()
	// Start runs the mailer's delivery worker until the context ends; nil when the mailer is a seam that brings its own.
	Start func(ctx context.Context)
}

// originJSON is one surface the accounts routes serve: the session origin, the host names the core is reached by for it, and the browser origins whose pages may call it (E18).
type originJSON struct {
	Origin         string   `json:"origin"`
	Hosts          []string `json:"hosts"`
	AllowedOrigins []string `json:"allowed_origins"`
}

// secondFactorJSON sets the second factor up (R55, R42): the service's name in the person's app, the period, skew, digits and algorithm (Founder values), and the file-mounted sealing keys.
type secondFactorJSON struct {
	Issuer        string `json:"issuer"`
	PeriodMS      int64  `json:"period_ms"`
	Skew          *int   `json:"skew"`
	Digits        int    `json:"digits"`
	Algorithm     string `json:"algorithm"`
	SealingKeyDir string `json:"sealing_key_dir"`
	CurrentKeyID  string `json:"current_sealing_key_id"`
}

// operatorTokenJSON is the proof-to-operator exchange's Founder values (R54). Absent, no operator token is minted.
type operatorTokenJSON struct {
	Issuer         string              `json:"issuer"`
	LifetimeMS     int64               `json:"lifetime_ms"`
	Permissions    map[string][]string `json:"permissions_by_role"`
	AMR            map[string]string   `json:"amr"`
	AllowedOrigins []string            `json:"allowed_origins"`
}

// mailerJSON is the Resend mailer's configuration (OD-P-364): the endpoint, the file that holds the API key, and the product's words. Absent, the mailer is a seam.
type mailerJSON struct {
	Endpoint         string `json:"endpoint"`
	APIKeyFile       string `json:"api_key_file"`
	From             string `json:"from"`
	QueueSize        int    `json:"queue_size"`
	TimeoutMS        int64  `json:"timeout_ms"`
	MaxResponseBytes int64  `json:"max_response_bytes"`
	RecoverySubject  string `json:"recovery_subject"`
	RecoveryBody     string `json:"recovery_body"`
	RecoveryLinkBase string `json:"recovery_link_base"`
	InviteSubject    string `json:"invite_subject"`
	InviteBody       string `json:"invite_body"`
	InviteLinkBase   string `json:"invite_link_base"`
}

type limitJSON struct {
	WindowMS int64 `json:"window_ms"`
	Max      int   `json:"max"`
	MaxKeys  int   `json:"max_keys"`
}

type accountsSettingsJSONDoc struct {
	Origins            []originJSON `json:"origins"`
	MaxBodyBytes       int64        `json:"max_body_bytes"`
	TrustedProxyHeader string       `json:"trusted_proxy_header"`
	SessionLifetimeMS  int64        `json:"session_lifetime_ms"`
	ProofLifetimeMS    int64        `json:"proof_lifetime_ms"`
	RecoveryLifetimeMS int64        `json:"recovery_lifetime_ms"`
	LockoutDurationMS  int64        `json:"lockout_duration_ms"`
	LockoutThreshold   int          `json:"lockout_threshold"`
	MinPasswordLength  int          `json:"min_password_length"`
	MaxPasswordLength  int          `json:"max_password_length"`
	MaxEmailLength     int          `json:"max_email_length"`
	InviteLifetimeMS   int64        `json:"invite_lifetime_ms"`
	// OpenSignUp is false when absent: an invitation is needed (OD-P-367). BreachListFile is a local file of lowercase hex SHA-256 lines; absent means no breached check, which
	// the status file names as a gap. Neither reaches a network.
	OpenSignUp          bool               `json:"sandbox_open_signup"`
	BreachListFormat    string             `json:"breach_list_format"`
	SessionIdleMS       int64              `json:"session_idle_ms"`
	MaxSessions         int                `json:"max_sessions_per_account"`
	RecoveryEmailLimits []limitJSON        `json:"recovery_email_limits"`
	BreachListFile      string             `json:"breach_list_file"`
	CodeDigits          int                `json:"recovery_code_digits"`
	CodeAttempts        int                `json:"recovery_code_attempts"`
	DelayBaseMS         int64              `json:"sign_in_delay_base_ms"`
	DelayCapMS          int64              `json:"sign_in_delay_cap_ms"`
	SignUpLimit         *limitJSON         `json:"sign_up_limit"`
	SecondFactor        *secondFactorJSON  `json:"second_factor"`
	Mailer              *mailerJSON        `json:"mailer"`
	OperatorToken       *operatorTokenJSON `json:"operator_token"`
	SignInLimit         limitJSON          `json:"sign_in_limit"`
	RecoveryLimit       limitJSON          `json:"recovery_limit"`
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
		MaxPasswordLength: doc.MaxPasswordLength, MaxEmailLength: doc.MaxEmailLength, InviteLifetime: ms(doc.InviteLifetimeMS), OpenSignUp: doc.OpenSignUp, CodeDigits: doc.CodeDigits, CodeAttempts: doc.CodeAttempts, DelayBase: ms(doc.DelayBaseMS), DelayCap: ms(doc.DelayCapMS), SessionIdle: ms(doc.SessionIdleMS), MaxSessions: doc.MaxSessions,
	}
	if err := settings.Validate(); err != nil {
		return none, err
	}
	hasher, err := argon2hasher.New(argon2hasher.Params{MemoryKiB: doc.Argon2.MemoryKiB, Iterations: doc.Argon2.Iterations, Parallelism: doc.Argon2.Parallelism, SaltBytes: doc.Argon2.SaltBytes, KeyBytes: doc.Argon2.KeyBytes, MaxConcurrent: doc.Argon2.MaxConcurrent})
	if err != nil {
		return none, err
	}
	if len(doc.Origins) == 0 {
		return none, errors.New("accounts: origins is a Founder value and has no default (console, developer, website)")
	}
	keys, err := readAccountsPublicKeys(env, env.Getenv(EnvAccountsPublicKeyDir))
	if err != nil {
		return none, err
	}
	mailer, start := seams.Mailer, (func(context.Context))(nil)
	if mailer == nil && doc.Mailer != nil {
		mm, err := buildResendMailer(env, *doc.Mailer, func(reason string) { accountsEvent(seams.Log)("mail_delivery_failed", "", reason) })
		if err != nil {
			return none, err
		}
		mailer, start = mm, mm.Run
	}
	var gaps []string
	if seams.Signer == nil {
		gaps = append(gaps, "accounts: signer")
	}
	if mailer == nil {
		gaps = append(gaps, "accounts: mailer")
	}
	if settings.OpenSignUp && seams.Provisioner == nil {
		gaps = append(gaps, "accounts: workspace provisioner")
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
	var second accounts.SecondFactor = noSecondFactor{}
	var setup accounts.SecondFactorSetup
	if doc.SecondFactor != nil {
		if second, setup, err = buildSecondFactor(env, *doc.SecondFactor, store); err != nil {
			closeDB()
			return none, err
		}
	}
	var operatorCfg *accounts.OperatorTokenConfig
	if o := doc.OperatorToken; o != nil {
		c := accounts.OperatorTokenConfig{Issuer: o.Issuer, Lifetime: ms(o.LifetimeMS), Permissions: map[accounts.Role][]string{}, AMR: o.AMR}
		for role, perms := range o.Permissions {
			c.Permissions[accounts.Role(role)] = perms
		}
		for _, origin := range o.AllowedOrigins {
			c.AllowedOrigins = append(c.AllowedOrigins, accounts.Origin(origin))
		}
		if err := c.Validate(); err != nil {
			closeDB()
			return none, err
		}
		operatorCfg = &c
	}
	svc, err := accounts.New(accounts.Deps{
		Settings: settings, Clock: clk, IDs: ids.New(clk, nil),
		Accounts: store, Failures: store, Sessions: store, Spent: store, Resets: store, Invites: store, Codes: store,
		Hasher: hasher, Breached: breached, Event: accountsEvent(seams.Log), Second: second, SecondSetup: setup, Operator: operatorCfg, Provisioner: seams.Provisioner, Mailer: mailer, Signer: seams.Signer, ProofKeys: keys,
		MailFailed: func(string) {}, // the outbox owner reports a failed delivery; here there is nothing to tell a caller (recovery.go)
	})
	if err != nil {
		closeDB()
		return none, err
	}
	byHost := map[string]http.Handler{}
	seen := map[string]bool{}
	for _, o := range doc.Origins {
		if seen[o.Origin] || len(o.Hosts) == 0 {
			closeDB()
			return none, errors.New("accounts: every origin needs a name that appears once and at least one host")
		}
		seen[o.Origin] = true
		h, err := originHandler(clk, doc, o, svc, settings.OpenSignUp)
		if err != nil {
			closeDB()
			return none, err
		}
		for _, host := range o.Hosts {
			if byHost[strings.ToLower(host)] != nil {
				closeDB()
				return none, errors.New("accounts: a host is named by two origins")
			}
			byHost[strings.ToLower(host)] = h
		}
	}
	return builtAccounts{Handler: hostDispatch(byHost), Close: closeDB, Start: start}, nil
}

func newLimiter(clk clock.Clock, l limitJSON, name string) (httpapi.Limiter, error) {
	w := httpapi.NewFixedWindow(clk, ms(l.WindowMS), l.Max, l.MaxKeys)
	if w == nil {
		return nil, fmt.Errorf("accounts: %s needs a window, a maximum and a maximum number of keys (Founder values, no default)", name)
	}
	return w, nil
}

// originHandler is the routes of one surface. Each surface has its own limiter state, so one surface's traffic does not spend another's allowance.
func originHandler(clk clock.Clock, doc accountsSettingsJSONDoc, o originJSON, svc *accounts.Service, openSignUp bool) (http.Handler, error) {
	signIn, err := newLimiter(clk, doc.SignInLimit, "sign_in_limit")
	if err != nil {
		return nil, err
	}
	recovery, err := newLimiter(clk, doc.RecoveryLimit, "recovery_limit")
	if err != nil {
		return nil, err
	}
	var emailCaps []httpapi.Limiter
	for _, l := range doc.RecoveryEmailLimits {
		w, err := newLimiter(clk, l, "every recovery email limit")
		if err != nil {
			return nil, err
		}
		emailCaps = append(emailCaps, w)
	}
	if len(emailCaps) == 0 {
		return nil, errors.New("accounts: recovery_email_limits is a Founder value and has no default")
	}
	cfg := httpapi.Config{Origin: accounts.Origin(o.Origin), AllowedOrigins: o.AllowedOrigins, MaxBodyBytes: doc.MaxBodyBytes,
		SignInLimiter: signIn, RecoveryLimiter: recovery, TrustedProxyHeader: doc.TrustedProxyHeader, EmailLimiters: emailCaps, Clock: clk}
	if openSignUp {
		if doc.SignUpLimit == nil {
			return nil, errors.New("accounts: sign_up_limit is a Founder value and has no default (it is needed while sandbox_open_signup is on)")
		}
		if cfg.SignUpLimiter, err = newLimiter(clk, *doc.SignUpLimit, "sign_up_limit"); err != nil {
			return nil, err
		}
	}
	return httpapi.New(svc, cfg)
}

// hostDispatch sends a request to the surface named by its Host. An unknown host is not found: no surface answers for another.
func hostDispatch(byHost map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		h, ok := byHost[host]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// buildResendMailer reads the API key from its file (never from the settings) and builds the mailer.
func buildResendMailer(env Env, m mailerJSON, onFailed func(string)) (*resendmail.Mailer, error) {
	key, err := env.ReadFile(m.APIKeyFile)
	if err != nil || len(bytes.TrimSpace(key)) == 0 {
		return nil, errors.New("accounts: the mailer's api_key_file cannot be read")
	}
	return resendmail.New(resendmail.Config{Endpoint: m.Endpoint, APIKey: strings.TrimSpace(string(key)), From: m.From, QueueSize: m.QueueSize, Timeout: ms(m.TimeoutMS), MaxResponseBytes: m.MaxResponseBytes,
		RecoverySubject: m.RecoverySubject, RecoveryBody: m.RecoveryBody, RecoveryLinkBase: m.RecoveryLinkBase, InviteSubject: m.InviteSubject, InviteBody: m.InviteBody, InviteLinkBase: m.InviteLinkBase}, onFailed)
}

// buildSecondFactor makes the verifier and the setup for the second factor: the approved library computes codes, the secrets are sealed with AES-256-GCM under file-mounted keys (R55), and
// a code is single use.
func buildSecondFactor(env Env, c secondFactorJSON, rows totp.Rows) (accounts.SecondFactor, accounts.SecondFactorSetup, error) {
	digits := otp.Digits(c.Digits)
	var alg otp.Algorithm
	switch c.Algorithm {
	case "sha1":
		alg = otp.AlgorithmSHA1
	case "sha256":
		alg = otp.AlgorithmSHA256
	case "sha512":
		alg = otp.AlgorithmSHA512
	default:
		return nil, nil, errors.New(`accounts: second_factor.algorithm must be "sha1", "sha256" or "sha512" (a Founder value)`)
	}
	gen, err := otpgen.New(digits, alg)
	if err != nil {
		return nil, nil, err
	}
	entries, err := env.ReadDir(c.SealingKeyDir)
	if err != nil {
		return nil, nil, errors.New("accounts: second_factor.sealing_key_dir cannot be read")
	}
	keys := map[string][]byte{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := env.ReadFile(filepath.Join(c.SealingKeyDir, e.Name()))
		if err != nil {
			return nil, nil, errors.New("accounts: a sealing key file cannot be read")
		}
		k, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(k) != 32 {
			return nil, nil, errors.New("accounts: a sealing key file is not a 32-byte key in hex")
		}
		keys[e.Name()] = k
	}
	sealer, err := seal.New(c.CurrentKeyID, keys)
	if err != nil {
		return nil, nil, err
	}
	vault, err := totp.NewSealedVault(rows, sealer)
	if err != nil {
		return nil, nil, err
	}
	cfg := totp.Config{Period: ms(c.PeriodMS), Skew: c.Skew}
	checker, err := totp.New(cfg, gen, vault, vault)
	if err != nil {
		return nil, nil, err
	}
	enroller, err := totp.NewEnroller(cfg, gen, vault, totp.EnrolConfig{Issuer: c.Issuer}, nil)
	if err != nil {
		return nil, nil, err
	}
	return checker, enrollAdapter{enroller}, nil
}

// enrollAdapter presents the totp enroller as the accounts setup port.
type enrollAdapter struct{ e *totp.Enroller }

func (a enrollAdapter) Begin(ctx context.Context, accountID, label string) (accounts.SecondFactorStart, error) {
	st, err := a.e.Begin(ctx, accountID, label)
	return accounts.SecondFactorStart{Secret: st.Secret, URI: st.URI}, err
}
func (a enrollAdapter) Confirm(ctx context.Context, accountID, code string, at time.Time) (bool, error) {
	return a.e.Confirm(ctx, accountID, code, at)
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
