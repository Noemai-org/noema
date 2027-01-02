package server

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

// Mode2 admits an agent that holds an access token from the enterprise's own Poppy server (design v3.4 8.3B; Poppy 3.2, 4.7). Noema issues nothing here: it checks, in order, the enterprise's discovery
// file (served from its own host), its protected-resource and authorization-server metadata, and then the token against the server's published keys, bound to the agent's own key. Every failed check is
// the same refusal to the caller; the subject it returns names no Noema record, and the connect flow resolves it to exactly one or refuses (E52).
type Mode2 struct {
	// Fetch reads one public HTTPS document. It follows no redirect and reaches only public addresses (the caller's port).
	Fetch func(ctx context.Context, url string) ([]byte, error)
	// KeysURL is where a server's key set is published, from its discovery file's issuer.
	KeysURL func(issuer string) string
	// Skew is the configured clock tolerance. Zero refuses.
	Skew time.Duration
	Now  func() time.Time
}

var errMode2Refused = errors.New("server: the enterprise's token cannot be admitted")

// Valid reports whether every part is present; a server with Mode 2 on refuses to build otherwise.
func (m *Mode2) Valid() error {
	if m == nil || m.Fetch == nil || m.KeysURL == nil || m.Skew <= 0 || m.Now == nil {
		return errors.New("server: Mode 2 needs a fetch, a key set address, a skew and a clock")
	}
	return nil
}

// Admit checks the enterprise at host and the access token it issued to clientID, bound to the key with thumbprint keyThumbprint, and returns what the token says.
func (m *Mode2) Admit(ctx context.Context, host, token, clientID, keyThumbprint string) (agentauth.EnterpriseToken, error) {
	if err := m.Valid(); err != nil {
		return agentauth.EnterpriseToken{}, err
	}
	fail := func() (agentauth.EnterpriseToken, error) { return agentauth.EnterpriseToken{}, errMode2Refused }
	disc, err := m.Fetch(ctx, "https://"+host+"/.well-known/poppy.json")
	if err != nil {
		return fail()
	}
	e, err := agentauth.CheckEnterpriseDiscovery(host, disc)
	if err != nil {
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
	raw, err := m.Fetch(ctx, m.KeysURL(e.Issuer))
	if err != nil {
		return fail()
	}
	set, err := agentauth.ParseJWKS(raw)
	if err != nil {
		return fail()
	}
	got, err := agentauth.VerifyEnterpriseToken(token, set, agentauth.TokenOptions{Issuer: e.Issuer, Resource: "https://" + e.Domain, ClientID: clientID, KeyThumbprint: keyThumbprint, Skew: m.Skew}, m.Now())
	if err != nil {
		return fail()
	}
	return got, nil
}
