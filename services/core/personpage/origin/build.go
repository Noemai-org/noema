package origin

import (
	"context"
	"errors"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"net/http"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
	"github.com/Noemai-org/noema/services/core/personpage/server"
	"github.com/Noemai-org/noema/services/core/personpage/store"
)

// Ports are the pieces the deployment supplies: the enterprise's facts source, its own sign-in and session, its ceilings, and what it publishes. None has a default.
type Ports struct {
	Facts        connect.Records
	Session      func(*http.Request) (pages.Session, bool)
	SignIn       func(tenant, back string) string
	StrongSignIn func(back string) string
	Ceilings     func(tenant string) connection.Ceiling
	Device       func(tenant string) bool
	Vet          func(connect.Agent) error
	Now          func() time.Time
	// Mode2 is nil when the deployment does not take an enterprise's own tokens.
	Mode2 *server.Mode2

	// What the server publishes (Poppy 3.1 to 3.4): the issuer, the organisation's domain and name, the approved operations, the channels, and the fetch of an agent's metadata and keys.
	Issuer string
	Domain string
	Name   string
	Ops    []agentauth.Operation
	// Pack is the tenant's pack document. The channels the server publishes are the ones it names (pack.v4, R43) and nowhere else: a pack with none, or one that is not a pack.v4, composes nothing.
	Pack    []byte
	Resolve func(ctx context.Context, clientID string) (agentauth.Client, agentauth.KeySet, error)
	// Allow is the enterprise's check of an agent at the pushed request (publisher, deployment, key, list). Nil refuses every agent: an open door is never the default.
	Allow func(agentauth.Client) error
	// Issue makes the access token. It is nil until the Steward commits the signing identity (A2305); with none, the token endpoint issues nothing.
	Issue func(agentauth.Grant) (string, time.Duration, error)
}

// Compose joins the authorization server's routes (discovery, PAR, token) and the person pages on the one origin. Every lifetime comes from cfg; a port that is missing is a refusal.
func Compose(cfg Config, p Ports, st *store.Store) (http.Handler, error) {
	switch {
	case st == nil:
		return nil, errors.New("origin: a store is needed")
	case p.Issuer == "" || p.Domain == "" || strings.TrimSpace(p.Name) == "":
		return nil, errors.New("origin: the issuer, the domain and the name are needed")
	case p.Resolve == nil:
		return nil, errors.New("origin: the agent fetch is needed")
	case p.Now == nil:
		return nil, errors.New("origin: a clock is needed")
	}
	names, err := packdoc.Channels(p.Pack)
	if err != nil {
		return nil, errors.New("origin: the pack names no channel the server can offer")
	}
	channels := make([]agentauth.Channel, len(names))
	for i, n := range names {
		channels[i] = agentauth.Channel(n)
	}
	allow := p.Allow
	if allow == nil {
		allow = refuseEveryAgent
	}
	auth := &agentauth.Authority{
		Server: agentauth.NewServer(agentauth.Config{RequestLifetime: Seconds(cfg.RequestLifetimeSeconds), CodeLifetime: Seconds(cfg.CodeLifetimeSeconds), MaxHeld: cfg.MaxHeld}, agentauth.Vetting{Allow: allow}),
		Issuer: p.Issuer, Domain: p.Domain, Name: p.Name, Ops: p.Ops, Channels: channels,
		Resolve: p.Resolve, Replay: agentauth.NewReplayCache(cfg.ReplayCacheEntries), Now: p.Now, Issue: p.Issue,
		Cfg: agentauth.HTTPConfig{AssertionMaxLife: Seconds(cfg.AssertionMaxLifeSecond), Skew: Seconds(cfg.SkewSeconds), DPoPWindow: Seconds(cfg.DPoPWindowSeconds)},
	}
	pagesH, err := server.New(server.Config{Origin: cfg.Origin, CallTimeout: Seconds(cfg.CallTimeoutSeconds),
		Flow: connect.Config{MismatchAlertCount: cfg.MismatchAlertCount, ConsentFreshness: Seconds(cfg.ConsentFreshnessSecond)}},
		server.Deps{Store: st, Auth: auth, Facts: p.Facts, Session: p.Session, SignIn: p.SignIn, StrongSignIn: p.StrongSignIn, Ceilings: p.Ceilings, Device: p.Device, Vet: p.Vet,
			PolicyVersion: cfg.PolicyVersion, Now: p.Now, Mode2: p.Mode2})
	if err != nil {
		return nil, err
	}
	authH := auth.Handler()
	mux := http.NewServeMux()
	mux.Handle("/connect/", pagesH)
	mux.Handle("/me/", pagesH)
	mux.Handle("/assets/", pagesH)
	mux.Handle("/logo/", pagesH)
	mux.Handle("/.well-known/poppy.json", authH)
	mux.Handle("/par", authH)
	mux.Handle("/token", authH)
	return mux, nil
}

// refuseEveryAgent is the vetting of a deployment that supplied none: an open door is never the default.
func refuseEveryAgent(agentauth.Client) error { return agentauth.ErrAgentNotApproved }
