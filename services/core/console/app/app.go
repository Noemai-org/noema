// Package app composes the operator console's process: it reads every setting and file, connects, checks the database against the settings and binds the address (cmd/console is its main).
// The console's backend (UI-08 slice 1; REQ-UI-003, REQ-SEC-001, REQ-SEC-004; INV-03, INV-12, INV-25; A1901, A1905, A2022, A2028). It is a process of the core's image,
// beside cmd/ops, and serves one tenant: a real tenant has its own console process (A2028). It serves the page and its API from one origin over TLS, signs a person in through the
// enterprise's identity provider, holds the session in memory and reads through the tenant-isolated, read-only database role `console_read`.
//
// It holds no signing key, writes nothing itself and reaches no connector: there is no setting for a key or a connector, the build links none of the packages that sign, append, issue a grant or
// call an adapter (boundary_test.go), and its database login holds no privilege to write (platform/db/console_read_test.go). Every setting is required and has no default; a REAL tenant refuses to
// start on a missing value or on values labelled SYNTHETIC. An error names the setting and never a value or a path.
package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/definitions"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/secretfile"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/console/settings"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/console/words"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	maxDSN       = 4096
	maxSecret    = 4096
	maxPublicDoc = 1 << 20
)

// App is a console that passed every check at start.
type App struct {
	srv   *http.Server
	ln    net.Listener
	pool  *pgxpool.Pool
	grace time.Duration
}

// Addr is the address the console is listening on.
func (a *App) Addr() string { return a.ln.Addr().String() }

// Close releases the listener and the database pool. It is safe to call after Serve.
func (a *App) Close() {
	_ = a.ln.Close()
	a.pool.Close()
}

// Serve serves until the context ends, then shuts down within the write timeout.
func (a *App) Serve(ctx context.Context) error {
	errc := make(chan error, 1)
	go func() { errc <- a.srv.Serve(a.ln) }()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("the listener stopped")
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), a.grace)
		defer cancel()
		_ = a.srv.Shutdown(sctx)
		return nil
	}
}

func text(b []byte) string { return strings.TrimSpace(string(b)) }

// Build reads every setting and file, connects, checks the database against the settings and only then binds the address, so a refused start leaves nothing listening. idp is the HTTP client
// of the back channel to the identity provider; nil is the default client (the system's roots, TLS 1.2 or later).
func Build(ctx context.Context, getenv func(string) string, clk clock.Clock, idp *http.Client) (*App, error) {
	s, err := settings.Load(getenv)
	if err != nil {
		return nil, err
	}
	dsn, err := secretfile.ReadSecret(s.DSNFile, maxDSN)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvDSNFile, err)
	}
	clientSecret, err := secretfile.ReadSecret(s.OIDC.ClientSecretFile, maxSecret)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOIDCClientSecretFile, err)
	}
	keys, err := secretfile.ReadPublic(s.OIDC.KeysFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOIDCKeysFile, err)
	}
	mapDoc, err := secretfile.ReadPublic(s.OIDC.GroupMapFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOIDCGroupMapFile, err)
	}
	groups, err := access.Load(strings.NewReader(string(mapDoc)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOIDCGroupMapFile, err)
	}
	crt, err := secretfile.ReadPublic(s.TLSCertFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvTLSCertFile, err)
	}
	key, err := secretfile.ReadSecret(s.TLSKeyFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvTLSKeyFile, err)
	}
	pair, err := tls.X509KeyPair(crt, key)
	if err != nil {
		return nil, errors.New("the TLS certificate and key are not a pair")
	}
	// The write side: the ops process over mutual TLS. The client certificate is the console's transport identity (it names the backend, never a person); it is not a Noema signing key.
	opsCA, err := secretfile.ReadPublic(s.OpsCAFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOpsCAFile, err)
	}
	opsRoots := x509.NewCertPool()
	if !opsRoots.AppendCertsFromPEM(opsCA) {
		return nil, fmt.Errorf("%s holds no PEM certificate", settings.EnvOpsCAFile)
	}
	opsCrt, err := secretfile.ReadPublic(s.OpsClientCertFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOpsClientCertFile, err)
	}
	opsKey, err := secretfile.ReadSecret(s.OpsClientKeyFile, maxPublicDoc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settings.EnvOpsClientKeyFile, err)
	}
	opsPair, err := tls.X509KeyPair(opsCrt, opsKey)
	if err != nil {
		return nil, errors.New("the ops client certificate and key are not a pair")
	}
	ops, err := opsclient.New(opsclient.Config{BaseURL: s.OpsURL, TenantID: s.TenantID, Roots: opsRoots, Cert: opsPair, Timeout: s.OpsTimeout, Clock: clk})
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(s.BundleDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%s must name a directory", settings.EnvBundleDir)
	}
	var bundle fs.FS = os.DirFS(s.BundleDir)
	reasons, err := words.Load(s.Pack.Dir, s.Pack.Manifest, s.Pack.MaxBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: the pack cannot be loaded through its manifest", settings.EnvPackManifest)
	}

	if idp == nil {
		idp = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}}
	}
	login, err := oidc.New(oidc.Config{
		Issuer: s.OIDC.Issuer, ClientID: s.OIDC.ClientID, ClientSecret: text(clientSecret), RedirectURI: s.OIDC.RedirectURI, ActionRedirectURI: s.OIDC.ActionRedirectURI, AuthorizeURL: s.OIDC.AuthorizeURL, TokenURL: s.OIDC.TokenURL,
		Alg: s.OIDC.Alg, GroupsClaim: s.OIDC.GroupsClaim, TenantID: s.TenantID, Keys: keys, MaxLifetime: s.CredentialMaxLifetime, Skew: s.ClockSkew,
		PendingTTL: s.PendingLogin, MaxPending: s.MaxSessions, Timeout: s.IdPTimeout, HTTP: idp, Clock: clk,
	})
	if err != nil {
		return nil, err
	}
	store, err := session.New(session.Config{Clock: clk, Absolute: s.SessionAbsolute, Idle: s.SessionIdle, Max: s.MaxSessions, MaxPerPrincipal: s.MaxSessionsPerPrincipal})
	if err != nil {
		return nil, err
	}

	pool, err := read.NewPool(ctx, text(dsn))
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			pool.Close()
		}
	}()
	src, err := read.New(pool, s.DBTimeout)
	if err != nil {
		return nil, err
	}
	facts, err := src.WithFactBound(s.AnalyticsRowsMax)
	if err != nil {
		return nil, err
	}
	defs, err := definitions.Load()
	if err != nil {
		return nil, err
	}
	// One console per tenant (A2028), and the class is the database's (migration 0083): a disagreement between the settings and what the login reads is a refusal, never a guess.
	sh, err := src.Shell(ctx)
	if err != nil {
		return nil, errors.New("the database login cannot read the shell: it is not a console login of a tenant, or the database did not answer")
	}
	if sh.TenantID != s.TenantID {
		return nil, fmt.Errorf("%s does not name the tenant the database login is mapped to", settings.EnvTenantID)
	}
	if sh.Synthetic != (s.Class == settings.Synthetic) {
		return nil, fmt.Errorf("%s does not match the class the database holds for the tenant", settings.EnvTenantClass)
	}

	var core actions.Core // the core's confirmation route: all three settings or none (nil is "answering from the console is off")
	if s.CoreURL != "" {
		coreCA, err := secretfile.ReadPublic(s.CoreCAFile, maxPublicDoc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", settings.EnvCoreCAFile, err)
		}
		coreRoots := x509.NewCertPool()
		if !coreRoots.AppendCertsFromPEM(coreCA) {
			return nil, fmt.Errorf("%s holds no PEM certificate", settings.EnvCoreCAFile)
		}
		cc, err := coreclient.New(coreclient.Config{BaseURL: s.CoreURL, Roots: coreRoots, Timeout: s.CoreTimeout})
		if err != nil {
			return nil, err
		}
		core = cc
	}
	mgr, err := actions.New(actions.Config{Clock: clk, SignIn: login, Ops: ops, Core: core, TenantID: s.TenantID, Pending: s.ActionPending, FreshAge: s.FreshLoginMaxAge, AllowedAMR: s.FreshAllowedAMR, PossessionAMR: s.FreshPossessionAMR, MaxPending: s.MaxSessions})
	if err != nil {
		return nil, err
	}
	var heldSource web.HeldSource // the control on a held action: the enterprise's bound for the operator's words, or none (the routes are then the one 404; nothing is guessed)
	if s.HeldReasonMax > 0 {
		heldSource = web.NewHeldSource(src, clk)
	}
	var holdList web.HoldLister // the operator's list of open holds: the enterprise's page size, largest page, cursor life and cursor key, or none (the route is then the one 404; nothing is guessed)
	var holdKey []byte
	if s.HoldPageSize > 0 {
		k, err := secretfile.ReadSecret(s.HoldCursorKeyFile, maxSecret)
		if err != nil {
			return nil, fmt.Errorf("the hold cursor key: %w", err)
		}
		holdKey = []byte(k)
		holdList = web.NewHoldLister(src, clk)
	}
	ru, _ := url.Parse(s.OIDC.RedirectURI)
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	h, err := web.New(web.Config{
		Origin: ru.Scheme + "://" + ru.Host, TenantID: s.TenantID, Clock: clk, Sessions: store, Login: login, Access: groups, Shell: src, Handoffs: src, Health: src, Reasons: reasons, PageSize: s.PageSize, PageSizeMax: s.PageSizeMax, Bundle: bundle,
		Heartbeat: s.HeartbeatSeconds, Refresh: s.RefreshSeconds, SessionAbsolute: s.SessionAbsolute, PendingLogin: s.PendingLogin, Log: log,
		Actions: mgr, Ops: ops, Settings: src, HistoryPerCapability: s.PageSizeMax, Analytics: facts, Definitions: defs,
		Approvals: src, ActionItems: src, Labels: reasons, ActionScanMax: s.ActionScanMax, Held: heldSource, HeldReasonMax: s.HeldReasonMax, HoldList: holdList, HoldPageSize: s.HoldPageSize, HoldPageMax: s.HoldPageMax, HoldCursorKey: holdKey, HoldCursorTTL: s.HoldCursorTTL,
	})
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Handler: h, ReadHeaderTimeout: s.HeaderTimeout, ReadTimeout: s.ReadTimeout, WriteTimeout: s.WriteTimeout, IdleTimeout: s.IdleTimeout, MaxHeaderBytes: s.MaxHeaderBytes,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	raw, err := net.Listen("tcp", s.ListenAddr)
	if err != nil {
		return nil, errors.New("the address cannot be listened on")
	}
	ok = true
	return &App{srv: srv, ln: tls.NewListener(raw, srv.TLSConfig), pool: pool, grace: s.WriteTimeout}, nil
}
