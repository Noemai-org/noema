package server

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

// Mode2 admits an agent that holds an access token from the enterprise's own Poppy server (design v3.4 8.3B; Poppy 3.2, 4.7). Noema issues nothing here: it checks, in order, the enterprise's discovery
// file (served from its own host), its protected-resource and authorization-server metadata, and then the token against the server's published keys, bound to the agent's own key. Every failed check is
// the same refusal to the caller; the subject it returns names no Noema record, and the connect flow resolves it to exactly one or refuses (E52).
type Mode2 struct {
	// Domain is the tenant's configured enterprise domain. Every check binds to it: the discovery file must name it, and the issuer must be it or a subdomain of it (R48).
	Domain string
	// Fetch reads one public HTTPS document; NewFetcher builds the one to use. It follows no redirect.
	Fetch func(ctx context.Context, url string) ([]byte, error)
	// KeysURL is where a server's key set is published, from its discovery file's issuer.
	KeysURL func(issuer string) string
	// Skew is the configured clock tolerance. Zero refuses.
	Skew time.Duration
	// KeyTTL is how long a fetched key set serves (R48: 300 s). KeyRefresh is the least time between two fetches caused by an unknown key id (R48: 60 s). Both are configured; zero refuses.
	KeyTTL, KeyRefresh time.Duration
	Now                func() time.Time

	mu        sync.Mutex
	set       agentauth.KeySet
	fetchedAt time.Time
	lastFetch time.Time
}

var errMode2Refused = errors.New("server: the enterprise's token cannot be admitted")

// Valid reports whether every part is present; a server with Mode 2 on refuses to build otherwise.
func (m *Mode2) Valid() error {
	if m == nil || strings.TrimSpace(m.Domain) == "" || m.Fetch == nil || m.KeysURL == nil || m.Skew <= 0 || m.KeyTTL <= 0 || m.KeyRefresh <= 0 || m.Now == nil {
		return errors.New("server: Mode 2 needs a domain, a fetch, a key set address, a skew, a key cache time, a refresh interval and a clock")
	}
	return nil
}

// onDomain reports whether host is the tenant's domain or a subdomain of it.
func onDomain(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// keys returns the key set to check a token under key id kid. A cached set serves inside KeyTTL; a kid it lacks refetches at most once per KeyRefresh; a failed fetch refuses and a set past its time is never used.
func (m *Mode2) keys(ctx context.Context, url, kid string) (agentauth.KeySet, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.Now()
	if m.set != nil && now.Sub(m.fetchedAt) < m.KeyTTL {
		if _, known := m.set[kid]; known {
			return m.set, true
		}
		if now.Sub(m.lastFetch) < m.KeyRefresh {
			return nil, false
		}
	}
	m.set = nil
	m.lastFetch = now
	raw, err := m.Fetch(ctx, url)
	if err != nil {
		return nil, false
	}
	set, err := agentauth.ParseJWKS(raw)
	if err != nil {
		return nil, false
	}
	m.set, m.fetchedAt = set, now
	return set, true
}

// Admit checks the enterprise at the tenant's domain and the access token it issued to clientID, bound to the key with thumbprint keyThumbprint, and returns what the token says.
func (m *Mode2) Admit(ctx context.Context, token, clientID, keyThumbprint string) (agentauth.EnterpriseToken, error) {
	if err := m.Valid(); err != nil {
		return agentauth.EnterpriseToken{}, err
	}
	fail := func() (agentauth.EnterpriseToken, error) { return agentauth.EnterpriseToken{}, errMode2Refused }
	disc, err := m.Fetch(ctx, "https://"+m.Domain+"/.well-known/poppy.json")
	if err != nil {
		return fail()
	}
	e, err := agentauth.CheckEnterpriseDiscovery(m.Domain, disc)
	if err != nil || e.Domain != m.Domain {
		return fail()
	}
	if u, perr := url.Parse(e.Issuer); perr != nil || u.Scheme != "https" || !onDomain(u.Hostname(), m.Domain) {
		return fail()
	}
	res, err := m.Fetch(ctx, "https://"+e.Domain+"/.well-known/oauth-protected-resource")
	if err != nil {
		return fail()
	}
	srv, err := m.Fetch(ctx, e.Issuer+"/.well-known/oauth-authorization-server")
	if err != nil || agentauth.CheckEnterpriseMetadata(e, res, srv) != nil {
		return fail()
	}
	set, ok := m.keys(ctx, m.KeysURL(e.Issuer), agentauth.TokenKeyID(token))
	if !ok {
		return fail()
	}
	got, err := agentauth.VerifyEnterpriseToken(token, set, agentauth.TokenOptions{Issuer: e.Issuer, Resource: "https://" + e.Domain, ClientID: clientID, KeyThumbprint: keyThumbprint, Skew: m.Skew}, m.Now())
	if err != nil {
		return fail()
	}
	return got, nil
}
