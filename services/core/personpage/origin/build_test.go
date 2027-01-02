package origin_test

// PGE-02 (REQ-PGE-003, REQ-SEC-003, INV-12): the composition refuses a missing port, and with every port serves the authorization server's routes and the pages on one origin.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/origin"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
	"github.com/Noemai-org/noema/services/core/personpage/server"
	"github.com/Noemai-org/noema/services/core/personpage/store"
)

type facts struct{}

func (facts) Lookup(context.Context, string, string) ([]string, error) { return nil, nil }

var t0 = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)

func ports() origin.Ports {
	return origin.Ports{
		Facts: facts{}, Now: func() time.Time { return t0 },
		Session:  func(*http.Request) (pages.Session, bool) { return pages.Session{}, false },
		SignIn:   func(string, string) string { return "https://idp.example.test/in" },
		Ceilings: func(string) connection.Ceiling { return connection.Ceiling{} },
		Issuer:   "https://me.example.test", Domain: "me.example.test", Name: "Example",
		Resolve: func(context.Context, string) (agentauth.Client, agentauth.KeySet, error) {
			return agentauth.Client{}, nil, agentauth.ErrRefused
		},
		Channels: []agentauth.Channel{agentauth.ChannelAgent},
		Ops:      []agentauth.Operation{{Scope: "orders:read", Hint: "Look at an order", Changes: "none"}},
		Device:   func(string) bool { return false },
	}
}

func cfg(t *testing.T) origin.Config {
	c, err := origin.Parse(raw(t, full()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheCompositionRefusesEachMissingPort(t *testing.T) {
	for name, drop := range map[string]func(*origin.Ports){
		"facts": func(p *origin.Ports) { p.Facts = nil }, "now": func(p *origin.Ports) { p.Now = nil }, "session": func(p *origin.Ports) { p.Session = nil },
		"sign-in": func(p *origin.Ports) { p.SignIn = nil }, "ceilings": func(p *origin.Ports) { p.Ceilings = nil }, "resolve": func(p *origin.Ports) { p.Resolve = nil },
		"channels": func(p *origin.Ports) { p.Channels = nil }, "issuer": func(p *origin.Ports) { p.Issuer = "" }, "domain": func(p *origin.Ports) { p.Domain = "" },
	} {
		p := ports()
		drop(&p)
		if _, err := origin.Compose(cfg(t), p, &store.Store{}); err == nil {
			t.Errorf("composed without %s", name)
		}
	}
}

func TestTheComposedHandlerServesTheDiscoveryFileAndThePagesAndNothingElse(t *testing.T) {
	h, err := origin.Compose(cfg(t), ports(), &store.Store{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/.well-known/poppy.json": 200, "/logo/decurrent-logo.svg": 200, "/assets/tokens.css": 200, "/nothing": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d want %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/connect/start?request=none", nil))
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "https://idp.example.test/in") {
		t.Errorf("a page with no session does not go to the enterprise's own sign-in: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

var _ connect.Records = facts{}

func TestACompositionWithAnIncompleteMode2RefusesToBuild(t *testing.T) {
	p := ports()
	p.Mode2 = &server.Mode2{}
	if _, err := origin.Compose(cfg(t), p, &store.Store{}); err == nil {
		t.Fatal("composed with an incomplete Mode 2")
	}
	p.Mode2 = nil
	if _, err := origin.Compose(cfg(t), p, &store.Store{}); err != nil {
		t.Fatal(err)
	}
}
