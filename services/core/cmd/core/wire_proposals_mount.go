package main

// BEN-39 P6: the Mode 2 mount (the Architect's ruling A1679; A1499, A1685, A1674, A1677; INV-12, INV-30, AGENT-16). The two agent routes are mounted whenever the
// edge is, in the proposals area that only agent routes hold, and refuse every request until Mode 2 is composed. Mode 2's own settings are two files: the
// Founder-owned agent-ingress-settings.v1 document (A1518) and the directory of the tenants' agent key lists. With both, the composition builds the agent key
// Reloader with its Record-first change recorder, seeds every served tenant from its own Record before the first check (a tenant whose seed fails is refused,
// and only that tenant), and hands the seeded list to every Controller's spend, so the E8 spend reads it. The body limit and the timeout of the agent routes are
// the existing intake's (A1685): no number here is the code's own.

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/agentnonce"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// Mode 2's settings (A1499: Mode 2 is on only when they are given). Both, or neither.
const (
	// EnvAgentIngressSettings is the agent-ingress-settings.v1 document: the agent token lifetime, the signature window and skew, the key list bounds (A1518).
	EnvAgentIngressSettings = "NOEMA_AGENT_INGRESS_SETTINGS_FILE"
	// EnvAgentKeyListDir is the directory of the tenants' agent key lists, one <tenant>.json each (agent-key-list.v1).
	EnvAgentKeyListDir = "NOEMA_AGENT_KEY_LIST_DIR"
	// EnvPublicAddress is Noema's public address for this deployment: one origin, such as https://noema.example. With Mode 2 it is required, with no default,
	// and the agent request signature is checked against it, never against the address a request claims (A2214, A2245; ING-01 release 2).
	EnvPublicAddress = "NOEMA_PUBLIC_ADDRESS"
	// EnvAgentEdgeLimits is the file of the agent-edge limits (proposalgateway.LoadLimits): the per-agent rate, the per-target denial throttle and the security-event rate,
	// each with its window. Required when Mode 2 is on; no value has a default (A2101, AGENT-16).
	EnvAgentEdgeLimits = "NOEMA_AGENT_EDGE_LIMITS_FILE"
	// EnvAgentReadLimits is the file of the status read's token buckets (proposalgateway.LoadReadLimits): per session, per agent and per tenant, each a rate per minute and a
	// burst. Required when Mode 2 is on; no value has a default (R27, AGENT-16).
	EnvAgentReadLimits = "NOEMA_AGENT_READ_LIMITS_FILE"
)

// proposalRoutes is the two agent routes: c.Proposals when Mode 2 is composed, otherwise a handler that refuses every request (A1679).
func proposalRoutes(c Components, ids session.IDs) []edge.Route {
	h := c.Proposals
	if h == nil {
		h = proposalgateway.Disabled(ids)
	}
	return []edge.Route{{Pattern: proposalgateway.RoutePropose, Handler: h, Agent: true}, {Pattern: proposalgateway.RouteStatus, Handler: h, Agent: true}}
}

// proposalLimits is the agent routes' body limit and per-request timeout: exactly the intake's NOEMA_MAX_BODY_BYTES and NOEMA_INPUT_RECORD_TIMEOUT (A1685). Either
// missing or not positive is an error: Mode 2 is then not composed.
func proposalLimits(env Env) (int64, time.Duration, error) {
	maxBody, err := strconv.ParseInt(env.Getenv(edge.EnvMaxBody), 10, 64)
	if err != nil || maxBody < 1 {
		return 0, 0, fmt.Errorf("cmd/core: Mode 2 takes the intake's body limit, and %s is not a positive integer", edge.EnvMaxBody)
	}
	timeout, err := positiveDuration(env, EnvInputRecordTimeout)
	if err != nil {
		return 0, 0, fmt.Errorf("cmd/core: Mode 2 takes the intake's timeout: %w", err)
	}
	return maxBody, timeout, nil
}

// errNotSeeded refuses a tenant whose agent key list could not be seeded from its Record: its held generation and digest are unknown, so no list of it is used.
var errNotSeeded = errors.New("cmd/core: the tenant's agent key list was not seeded from its Record; Mode 2 is refused for the tenant")

// tenantAgentKeys is the seeded Reloader: every tenant whose seed failed is refused (no list; every agent spend reads INVALID), every other is the Reloader's.
// It implements proposalgateway.Keys and the spend's AgentKeys, with the Reloader's Settle. refused is written once, before it is shared.
type tenantAgentKeys struct {
	r       *agentkeys.Reloader
	refused map[string]bool
}

// seedAgentKeys seeds each tenant through seed before the first check (A1674); a seed error refuses that tenant only, and is logged with the tenant (no value).
// A seeded tenant's list is then loaded once (Current, Record first), so the first E8 spend reads it: the spend's check loads nothing itself (SR on noema#1584).
// A list that is INVALID at that load is held INVALID, as at any later check; the tenant is not refused for it.
func seedAgentKeys(ctx context.Context, r *agentkeys.Reloader, tenants []string, seed func(context.Context, string) error) *tenantAgentKeys {
	k := &tenantAgentKeys{r: r, refused: map[string]bool{}}
	for _, t := range tenants {
		if err := seed(ctx, t); err != nil {
			k.refused[t] = true
			slog.Warn("agent key list not seeded from the Record; Mode 2 is refused for the tenant", "tenant_id", t)
			continue
		}
		k.Settle(ctx, t)
	}
	return k
}

func (k *tenantAgentKeys) Current(ctx context.Context, tenant string) (*agentkeys.List, error) {
	if k.refused[tenant] {
		return nil, errNotSeeded
	}
	return k.r.Current(ctx, tenant)
}

func (k *tenantAgentKeys) DelegationStatus(ctx context.Context, tenant, ref, principalID, capability string, now time.Time) (bool, bool) {
	if k.refused[tenant] {
		return false, false
	}
	return k.r.DelegationStatus(ctx, tenant, ref, principalID, capability, now)
}

func (k *tenantAgentKeys) Settle(ctx context.Context, tenant string) {
	if !k.refused[tenant] {
		k.r.Settle(ctx, tenant)
	}
}

// agentIngress is what Mode 2's settings compose: the seeded key list (for the gateway and the E8 spend), the agent verifier, the signature checker, the Record
// journal, and the intake's limits. The gateway itself needs the admission and the run as well (proposalHandler).
type agentIngress struct {
	Keys     *tenantAgentKeys
	Verifier *session.AgentVerifier
	Checker  *proposalsig.Checker
	Requests proposalgateway.TenantVerifiers
	Journal  *proposalgateway.RecordJournal
	Audience string
	MaxBody  int64
	Timeout  time.Duration
	Reads    proposalgateway.ReadLimits
}

// buildAgentIngress composes Mode 2's parts from its two settings, the session settings, the edge's Record logins and ring, and the record_read logins. With
// neither setting it returns nothing (Mode 2 off). With one, or any part that cannot be built, it returns an error and the core does not start, as for every
// other setting. The returned function closes the pools it opened.
func buildAgentIngress(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, readers map[string]*pgxpool.Pool) (*agentIngress, func(), error) {
	noop := func() {}
	file, dir := env.Getenv(EnvAgentIngressSettings), env.Getenv(EnvAgentKeyListDir)
	if file == "" && dir == "" {
		return nil, noop, nil
	}
	if file == "" || dir == "" {
		return nil, nil, fmt.Errorf("cmd/core: Mode 2 needs both %s and %s", EnvAgentIngressSettings, EnvAgentKeyListDir)
	}
	raw, err := env.ReadFile(file)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: cannot read the file", EnvAgentIngressSettings)
	}
	settings, err := agentkeys.LoadSettings(strings.NewReader(string(raw)))
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: %w", EnvAgentIngressSettings, err)
	}
	address := env.Getenv(EnvPublicAddress)
	if err := proposalsig.CheckPublicAddress(address); err != nil {
		return nil, nil, fmt.Errorf("cmd/core: Mode 2 needs %s, Noema's public address, with no default (A2214): %w", EnvPublicAddress, err)
	}
	maxBody, timeout, err := proposalLimits(env)
	if err != nil {
		return nil, nil, err
	}
	edgeLimits, err := agentEdgeLimitsOf(env)
	if err != nil {
		return nil, nil, err
	}
	readLimits, err := agentReadLimitsOf(env)
	if err != nil {
		return nil, nil, err
	}
	verifier, tenants, err := agentVerifierOf(env, clk, settings)
	if err != nil {
		return nil, nil, err
	}
	checker, err := proposalsig.NewChecker(proposalsig.Config{FreshnessWindow: settings.FreshnessWindow, Skew: settings.SignatureSkew, Clock: clk})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: %w", EnvAgentIngressSettings, err)
	}
	appender, pools, closer, err := edgeAppender(ctx, env, clk, ids)
	if err != nil {
		return nil, nil, err
	}
	requests, err := agentRequestVerifiers(address, tenants, settings, clk, pools, timeout)
	if err != nil {
		closer()
		return nil, nil, err
	}
	keys, err := seededKeys(ctx, dir, tenants, settings, appender, pools, readers, ids, timeout)
	if err != nil {
		closer()
		return nil, nil, err
	}
	return &agentIngress{Keys: keys, Verifier: verifier, Checker: checker, Requests: requests, Audience: env.Getenv(edge.EnvAudience), MaxBody: maxBody, Timeout: timeout, Reads: readLimits,
		Journal: &proposalgateway.RecordJournal{Append: pools, Read: readers, Appender: appender, Timeout: timeout, Limits: edgeLimits}}, closer, nil
}

// agentRequestVerifiers is the RFC 9421 check of each tenant (ING-01 release 2): the configured public address, the settings' signature window and skew, and that
// tenant's own nonce memory over its core-edge login (migration 0240 takes the tenant from the login, never from the request).
func agentRequestVerifiers(address string, tenants []string, s agentkeys.Settings, clk clock.Clock, pools map[string]*pgxpool.Pool, timeout time.Duration) (proposalgateway.TenantVerifiers, error) {
	out := proposalgateway.TenantVerifiers{}
	for _, tenant := range tenants {
		pool, ok := pools[tenant]
		if !ok {
			return nil, fmt.Errorf("cmd/core: Mode 2: tenant %s has no core-edge login for its nonce memory", tenant)
		}
		v, err := proposalsig.NewVerifier(proposalsig.VerifierConfig{PublicAddress: address, FreshnessWindow: s.FreshnessWindow, Skew: s.SignatureSkew, Clock: clk,
			Nonces: &agentnonce.Memory{Pool: pool, Timeout: timeout}})
		if err != nil {
			return nil, fmt.Errorf("cmd/core: Mode 2: %w", err)
		}
		out[tenant] = v
	}
	return out, nil
}

// agentVerifierOf is the agent token verifier over the session settings' IdP key, kid, audience, tenants and skew (A1518: the agent token's skew is the session
// skew), with the agent token lifetime of the settings.
func agentVerifierOf(env Env, clk clock.Clock, s agentkeys.Settings) (*session.AgentVerifier, []string, error) {
	keyBytes, err := env.ReadFile(env.Getenv(edge.EnvKeyFile))
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: Mode 2 needs the session settings: %s cannot be read", edge.EnvKeyFile)
	}
	pub, err := session.ParsePublicKeyPEM(keyBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: %w", edge.EnvKeyFile, err)
	}
	limitsBytes, err := env.ReadFile(env.Getenv(edge.EnvLimitsFile))
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: Mode 2 needs the session settings: %s cannot be read", edge.EnvLimitsFile)
	}
	limits, err := session.LoadLimits(strings.NewReader(string(limitsBytes)))
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: %w", edge.EnvLimitsFile, err)
	}
	tenants := strings.Split(env.Getenv(edge.EnvTenants), ",")
	v, err := session.NewAgentVerifier(session.AgentConfig{Keys: map[string]*ecdsa.PublicKey{env.Getenv(edge.EnvKid): pub}, Audience: env.Getenv(edge.EnvAudience),
		Tenants: tenants, MaxLifetime: s.TokenLifetimeMax, Skew: limits.ClockSkew, Clock: clk})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the agent verifier: %w", err)
	}
	return v, tenants, nil
}

// agentEdgeLimitsOf reads the agent-edge limits file Mode 2 requires. An unset name, an unreadable file or a document that is not complete is an error naming the setting,
// and the core does not start: there is no default (A2101, AGENT-16).
func agentEdgeLimitsOf(env Env) (proposalgateway.Limits, error) {
	path := env.Getenv(EnvAgentEdgeLimits)
	if path == "" {
		return proposalgateway.Limits{}, fmt.Errorf("cmd/core: Mode 2 needs %s: the agent-edge limits have no default", EnvAgentEdgeLimits)
	}
	raw, err := env.ReadFile(path)
	if err != nil {
		return proposalgateway.Limits{}, fmt.Errorf("cmd/core: %s: cannot read the file", EnvAgentEdgeLimits)
	}
	l, err := proposalgateway.LoadLimits(strings.NewReader(string(raw)))
	if err != nil {
		return proposalgateway.Limits{}, fmt.Errorf("cmd/core: %s: %w", EnvAgentEdgeLimits, err)
	}
	return l, nil
}

// agentReadLimitsOf reads the status read's limits file Mode 2 requires. An unset name, an unreadable file or an incomplete document is an error naming the setting, and the
// core does not start: there is no default (R27, AGENT-16).
func agentReadLimitsOf(env Env) (proposalgateway.ReadLimits, error) {
	path := env.Getenv(EnvAgentReadLimits)
	if path == "" {
		return proposalgateway.ReadLimits{}, fmt.Errorf("cmd/core: Mode 2 needs %s: the status read limits have no default", EnvAgentReadLimits)
	}
	raw, err := env.ReadFile(path)
	if err != nil {
		return proposalgateway.ReadLimits{}, fmt.Errorf("cmd/core: %s: cannot read the file", EnvAgentReadLimits)
	}
	l, err := proposalgateway.LoadReadLimits(strings.NewReader(string(raw)))
	if err != nil {
		return proposalgateway.ReadLimits{}, fmt.Errorf("cmd/core: %s: %w", EnvAgentReadLimits, err)
	}
	return l, nil
}

// edgeAppender is the core-edge Record writer of every tenant: the edge's ring and its per-tenant logins, as the Input Gateway's.
func edgeAppender(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource) (*chain.Appender, map[string]*pgxpool.Pool, func(), error) {
	maxActive, err := parseKeyOverlap(EnvEdgeKeyMaxActive, env.Getenv(EnvEdgeKeyMaxActive))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cmd/core: Mode 2 writes the Record as the edge: %w", err)
	}
	ring, err := signing.LoadRing(edgeIdentity, env.Getenv(EnvEdgeKeyDir), signing.Options{MaxActive: maxActive})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded: %w", EnvEdgeKeyDir, err)
	}
	pools, closer, err := loginPools(ctx, env, EnvEdgeDSNDir)
	if err != nil {
		return nil, nil, nil, err
	}
	return &chain.Appender{Clock: clk, IDs: ids, Signers: map[string]chain.Signer{edgeIdentity: ring}}, pools, closer, nil
}

// seededKeys builds the Reloader with its Record-first change recorder and seeds every tenant from its own record_read login before the first check (A1674).
func seededKeys(ctx context.Context, dir string, tenants []string, s agentkeys.Settings, appender *chain.Appender, pools, readers map[string]*pgxpool.Pool,
	ids chain.IDSource, timeout time.Duration) (*tenantAgentKeys, error) {
	changes := &agentkeys.RecordChanges{Pools: pools, Appender: appender, Timeout: timeout, Correlation: func() (string, error) { return ids.ID("corr") }}
	r, err := agentkeys.NewReloader(dir, tenants, s.Bounds(), changes)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: %w", EnvAgentKeyListDir, err)
	}
	return seedAgentKeys(ctx, r, tenants, func(ctx context.Context, tenant string) error {
		pool, ok := readers[tenant]
		if !ok {
			return fmt.Errorf("cmd/core: tenant %s has no record_read login", tenant)
		}
		sctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return r.SeedFromRecord(sctx, tenant, pool)
	}), nil
}

// proposalHandler is the agent API over the ingress: nil, with the reason, while the admission or the run is not composed (the routes then refuse every request).
func proposalHandler(in *agentIngress, admit proposalgateway.Admitter, run proposalgateway.Runner, gwIDs proposalgateway.IDs, ids session.IDs, clk clock.Clock) (http.Handler, error) {
	if in == nil {
		return nil, nil
	}
	if admit == nil || run == nil {
		return nil, errors.New("cmd/core: Mode 2's admission and run are not composed; the proposal routes refuse every request")
	}
	g, err := proposalgateway.New(proposalgateway.Config{Enabled: true, Audience: in.Audience, Keys: in.Keys, Signatures: in.Checker, Requests: in.Requests, Journal: in.Journal,
		Admit: admit, Run: run, IDs: gwIDs, Now: clk.Now})
	if err != nil {
		return nil, err
	}
	return proposalgateway.Routes(g, in.Verifier, ids, in.MaxBody, in.Timeout)
}

// agentKeysOf is the E8 spend's view of the seeded list: nil (not a typed nil) without Mode 2.
func agentKeysOf(in *agentIngress) controller.AgentKeys {
	if in == nil || in.Keys == nil {
		return nil
	}
	return in.Keys
}

// recordReadPools is the tenants' record_read logins of the Record reader, or none.
func recordReadPools(r reconstruct.TenantDBs) map[string]*pgxpool.Pool {
	if p, ok := r.(*recordPools); ok && p != nil {
		return p.pools
	}
	return nil
}
