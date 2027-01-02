// Package server composes the person origin (PGE-02; REQ-PGE-003, REQ-PGE-004, REQ-SEC-003; INV-12; design v3.4 8.3A to 8.3D): the pages, the connect rules, the store and, for Mode 1, the
// authorization server's browser leg. It holds no rule of its own: the agent's request is opened from the pushed request and the client that pushed it, the offer comes from the approved
// operations' own change hints, the return to the agent is made with the one-time code of the authorization server, and a person's control is applied by the rules of personpage/connection.
// Identity comes only from the caller's Session port, the enterprise's own sign-in. Noema holds no password and shows no login page (A2305).
package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
	"github.com/Noemai-org/noema/services/core/personpage/store"
)

// Config has no default for the origin or the flow's counts and lifetimes.
type Config struct {
	Origin string
	Flow   connect.Config
	// CallTimeout bounds every request, and so every database call under it (a deadline on every call). It is a Founder value with no default.
	CallTimeout time.Duration
}

// Deps are the caller's ports and the pieces it owns.
type Deps struct {
	Store *store.Store
	Auth  *agentauth.Authority
	// Facts is the enterprise's authority-facts source: the records a sign-in subject maps to. Exactly one, or the connection is refused.
	Facts        connect.Records
	Session      func(*http.Request) (pages.Session, bool)
	SignIn       func(tenant, back string) string
	StrongSignIn func(back string) string
	Ceilings     func(tenant string) connection.Ceiling
	Device       func(tenant string) bool
	// Vet is a second look at the agent when the page is built; the first is the push, which a blocked agent never passes. Nil means none.
	Vet func(connect.Agent) error
	// PolicyVersion is the version of the policy the consent is bound to. No default.
	PolicyVersion string
	Now           func() time.Time
	// Mode2 admits an enterprise's own access token (design v3.4 8.3B). Nil means Mode 2 is off; a value that lacks a part refuses to build. It offers no route that fetches a host a caller names:
	// the host comes from the agent's verified metadata inside the flow, never from a request.
	Mode2 *Mode2
}

var errUnusable = errors.New("server: the request cannot be used")

// New returns the person origin's handler.
func New(cfg Config, d Deps) (http.Handler, error) {
	if d.Store == nil || d.Auth == nil || d.Auth.Server == nil || d.Facts == nil || d.Session == nil || d.SignIn == nil || d.Ceilings == nil || d.Now == nil || d.PolicyVersion == "" {
		return nil, errors.New("server: a store, an authorization server, the facts source, a session, a sign-in, ceilings, a clock and a policy version are all needed")
	}
	if cfg.CallTimeout <= 0 {
		return nil, errors.New("server: the call timeout is a Founder value and is not set")
	}
	if d.Mode2 != nil {
		if err := d.Mode2.Valid(); err != nil {
			return nil, err
		}
	}
	vet := d.Vet
	if vet == nil {
		vet = func(connect.Agent) error { return nil }
	}
	a := &adapter{d: d, cfg: cfg}
	flow := connect.New(cfg.Flow, connect.Ports{Records: d.Facts, Keys: d.Store, Invites: d.Store, Store: d.Store, Record: d.Store, Vet: vet, Ceilings: d.Ceilings, Device: d.Device})
	h, err := pages.Handler(pages.Config{Origin: cfg.Origin}, pages.Ports{Flow: flow, Agents: a, Directory: a, Pending: d.Store, Changes: a, Finish: a.finish,
		Session: d.Session, SignIn: d.SignIn, StrongSignIn: d.StrongSignIn, Device: d.Device, Now: d.Now})
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), cfg.CallTimeout)
		defer cancel()
		h.ServeHTTP(w, r.WithContext(ctx))
	}), nil
}

type adapter struct {
	d   Deps
	cfg Config
}

// Resolve opens the agent's pushed request for the client that pushed it, and offers only the approved operations it asked for: an operation that changes nothing is a look, one that changes
// and can be undone is a change, one that cannot be undone is sensitive (the pack's own hints).
func (a *adapter) Resolve(ctx context.Context, _, request, client string) (connect.Agent, connection.Offer, string, error) {
	p, err := a.d.Auth.Server.Open(request, client, a.d.Now())
	if err != nil {
		return connect.Agent{}, connection.Offer{}, "", errUnusable
	}
	c, _, err := a.d.Auth.Resolve(ctx, client)
	if err != nil {
		return connect.Agent{}, connection.Offer{}, "", errUnusable
	}
	var o connection.Offer
	for _, op := range a.d.Auth.Ops {
		if !slices.Contains(p.Scopes, op.Scope) {
			continue
		}
		switch op.Changes {
		case "none":
			o.Look = append(o.Look, op.Scope)
		case "reversible":
			o.Change = append(o.Change, op.Scope)
		default:
			o.Sensitive = append(o.Sensitive, op.Scope)
		}
	}
	return connect.Agent{ID: client, Key: p.KeyThumbprint, Publisher: c.Name, Deployment: c.Host}, o, a.d.PolicyVersion, nil
}

// finish issues the one-time code and returns the agent's own redirect. The pushed request is used up, so a second finish for one request returns nothing.
func (a *adapter) finish(_ context.Context, c connect.Consent, conn connection.Connection) (string, error) {
	now := a.d.Now()
	p, err := a.d.Auth.Server.Open(c.RequestRef, c.Agent.ID, now)
	if err != nil {
		return "", err
	}
	code, err := a.d.Auth.Server.IssueCode(p, conn.Person, now)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(p.RedirectURI)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("code", code)
	q.Set("state", p.State)
	q.Set("iss", a.d.Auth.Issuer)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (a *adapter) EnterpriseName(context.Context, string) string { return a.d.Auth.Name }

func (a *adapter) person(ctx context.Context, tenant, subject string) (string, bool) {
	recs, err := a.d.Facts.Lookup(ctx, tenant, subject)
	if err != nil || len(recs) != 1 {
		return "", false
	}
	return recs[0], true
}

func card(c connection.Connection) pages.Card {
	return pages.Card{Ref: c.Ref, Agent: "Agent", State: string(c.State), Look: c.Grants.Look, Change: c.Grants.Change, Sensitive: c.Grants.Sensitive}
}

// Connections lists the connections of the person the signed-in subject maps to, and only that person's.
func (a *adapter) Connections(ctx context.Context, tenant, subject string) ([]pages.Card, error) {
	person, ok := a.person(ctx, tenant, subject)
	if !ok {
		return nil, nil
	}
	cs, err := a.d.Store.ConnectionsOf(ctx, person)
	out := make([]pages.Card, 0, len(cs))
	for _, c := range cs {
		out = append(out, card(c))
	}
	return out, err
}

// OperatorList lists every connection of the tenant. The pages call it only for an operator session.
func (a *adapter) OperatorList(ctx context.Context, _ string) ([]pages.Card, error) {
	cs, err := a.d.Store.AllConnections(ctx)
	out := make([]pages.Card, 0, len(cs))
	for _, c := range cs {
		out = append(out, card(c))
	}
	return out, err
}

// Change applies one of the person's own controls to one of the person's own connections, by the rules of personpage/connection, at the version it read, and records it with the change.
func (a *adapter) Change(ctx context.Context, s pages.Session, ref, action string) (string, error) {
	person, ok := a.person(ctx, s.Tenant, s.Subject)
	if !ok {
		return "", errUnusable
	}
	cs, err := a.d.Store.ConnectionsOf(ctx, person)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(cs, func(c connection.Connection) bool { return c.Ref == ref })
	if i < 0 {
		return "", errUnusable
	}
	old, now := cs[i], a.d.Now()
	var next connection.Connection
	var ch connection.Change
	switch action {
	case "pause":
		next, ch, err = old.Pause(connection.ByPerson, now)
	case "always_ask":
		next, ch, err = old.AlwaysAskMe(now)
	default:
		return "", errUnusable
	}
	if err != nil {
		return "", err
	}
	ev := connect.Event{Name: string(ch.What), Tenant: s.Tenant, Connection: old.Ref, Who: person, Before: string(old.State), After: string(next.State), At: now}
	saved, err := a.d.Store.Save(ctx, ev, next, old.Version)
	if err != nil || !saved {
		return "", errUnusable
	}
	return "Done.", nil
}
