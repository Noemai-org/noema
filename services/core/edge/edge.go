package edge

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Route is one endpoint of the public API and the roles that may call it.
type Route struct {
	Pattern string // a Go 1.22 mux pattern with a method and a path under /v1/, for example "POST /v1/cases"
	Roles   []session.Role
	Handler http.Handler
	// Agent marks a Mode 2 agent route (BEN-39 P6, A1679): its Handler carries its own agent authentication (edge/session AgentMiddleware) and its own closed-body
	// bound, and it lists no role. No human session reaches it, and it is the only kind of route the proposals area holds.
	Agent bool
}

// Options is everything Protected needs. Nothing has a default (AGENT-16).
type Options struct {
	// Verifier is the session Authenticator (SEC-22, P6): the synthetic IdP's *session.Verifier today, an adapter to the enterprise's IdP behind the same interface later. The name
	// is kept so that no caller changes.
	Verifier session.Authenticator
	IDs      session.IDs
	MaxBody  int64 // the largest request body read, in bytes
	Routes   []Route
	// Refusals records the refusal of a verified principal whose id holds a colon (A2135, record-event.v4 minor 4.17); with Clock it wraps Verifier. A nil sink records nothing, and the principal is refused all the same.
	Refusals session.PrincipalRefusalSink
	// Clock is read by the refusal record's once-for-each-session memory. Required with Refusals.
	Clock clock.Clock
}

// apiPrefix is the only path space the edge serves; health endpoints stay outside it and public.
const apiPrefix = "/v1/"

// Protected composes the public API's edge (REQ-API-004, ruling A1). Every request passes, in this order: the session check (401 without a valid
// session), the role gate of its route (404 for a role the route does not list), and the body guard (400 for a body that names an identity or
// exceeds MaxBody); only then does the route's handler run, with the principal in its context (INV-12). A path or method no route registers
// is denied by default: 401 without a session, 404 with one. A configuration that cannot be applied safely returns an error and no handler.
func Protected(o Options) (http.Handler, error) {
	if session.NilAuthenticator(o.Verifier) || o.IDs == nil {
		return nil, errors.New("edge: a verifier and an ID source are required")
	}
	guard, err := session.RefuseBodyIdentity(o.IDs, o.MaxBody)
	if err != nil {
		return nil, fmt.Errorf("edge: %w", err)
	}
	auth := o.Verifier
	if o.Refusals != nil {
		if o.Clock == nil {
			return nil, errors.New("edge: a clock is required with a refusal sink")
		}
	}
	if o.Clock != nil {
		auth = session.WithPrincipalRefusals(o.Verifier, o.Refusals, o.Clock) // refuses and, with a sink, records any principal whose id holds a colon, whatever Authenticator it is
	}
	authenticate := session.Middleware(auth, o.IDs)
	mux := http.NewServeMux()
	seen := make(map[string]bool, len(o.Routes))
	for _, r := range o.Routes {
		if err := checkRoute(r, seen); err != nil {
			return nil, err
		}
		if err := mount(mux, r, authenticate, guard, o.IDs); err != nil {
			return nil, err
		}
	}
	mux.Handle("/", authenticate(session.RequireRole(o.IDs)(http.NotFoundHandler()))) // no allowed role: deny by default
	return mux, nil
}

// publicAreas are the first path segments of the public API: PERD 39.2 (conversations, confirmations, investigations) and the routes of the authorization matrix rows 8 to 12
// (PERD 39.4: ops, investigations, reconstructions, record, outcomes). Each route stays gated by its own role list.
// The public edge serves nothing else and denies by default, so no route of the admin listener (OD-P-79, ruling A54, matrix rows 1 to 7), no route of any other listener (row 13)
// and no key route can be mounted on it by mistake. A new public area is a decision of the Architect and a row of the matrix before it is a line here.
// proposals is the Mode 2 agent area (BEN-39 P6): the Architect's ruling A1679 on the open row here. It holds agent routes only (agentArea, Route.Agent).
var publicAreas = map[string]bool{"conversations": true, "confirmations": true, "investigations": true, "reconstructions": true, "ops": true, "record": true, "outcomes": true,
	agentArea: true}

// agentArea is the one public area of the agent API (A1679): every route in it is an agent route, and an agent route is in no other area.
const agentArea = "proposals"

// notPublic says why a path is not the public edge's to serve ("" when it is). Its first segment must be a public area (compared as written: the mux is case-sensitive, and an
// upper-case variant is not a public area). No segment may name a key or a rotation (matrix rule 7, D3a: key rotation is an operator step with no API in the POC); the test is
// on the word inside the segment and fails closed.
func notPublic(path string) string {
	segs := strings.Split(strings.TrimPrefix(path, apiPrefix), "/")
	if !publicAreas[segs[0]] {
		return "is not a public API route: the public edge serves the conversation, confirmation, investigation and reconstruction areas only (the control plane has its own listeners, OD-P-79)"
	}
	for _, s := range segs {
		s = strings.ToLower(s)
		if strings.Contains(s, "key") || strings.Contains(s, "rotat") {
			return "names a key or a rotation, which has no route in the POC (D3a)"
		}
	}
	return ""
}

func checkRoute(r Route, seen map[string]bool) error {
	_, path, ok := strings.Cut(r.Pattern, " ")
	if !ok || !strings.HasPrefix(path, apiPrefix) || strings.ContainsAny(r.Pattern, "\t\n\r") {
		return fmt.Errorf("edge: route %q is not \"METHOD /v1/...\"", r.Pattern)
	}
	if why := notPublic(path); why != "" {
		return fmt.Errorf("edge: route %q %s", r.Pattern, why)
	}
	if seen[r.Pattern] {
		return fmt.Errorf("edge: route %q is registered twice", r.Pattern)
	}
	seen[r.Pattern] = true
	if area, _, _ := strings.Cut(strings.TrimPrefix(path, apiPrefix), "/"); (area == agentArea) != r.Agent {
		return fmt.Errorf("edge: route %q: the %s area holds agent routes only, and an agent route is in no other area (A1679)", r.Pattern, agentArea)
	}
	if r.Agent {
		if r.Handler == nil || len(r.Roles) != 0 {
			return fmt.Errorf("edge: agent route %q needs a handler and lists no role: its handler authenticates the agent", r.Pattern)
		}
		return nil
	}
	if r.Handler == nil || len(r.Roles) == 0 {
		return fmt.Errorf("edge: route %q needs a handler and at least one role", r.Pattern)
	}
	for _, role := range r.Roles {
		if _, ok := session.ParseRole(string(role)); !ok {
			return fmt.Errorf("edge: route %q names a role that does not exist", r.Pattern)
		}
	}
	return nil
}

// mount registers one route. ServeMux panics on a pattern it cannot parse or one that conflicts with an earlier one; that becomes an error here.
func mount(mux *http.ServeMux, r Route, authenticate, guard func(http.Handler) http.Handler, ids session.IDs) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("edge: route %q cannot be registered: %v", r.Pattern, p)
		}
	}()
	if r.Agent { // its own agent authentication and its own closed-body bound; the human session, role gate and body guard never see it
		mux.Handle(r.Pattern, r.Handler)
		return nil
	}
	mux.Handle(r.Pattern, authenticate(session.RequireRole(ids, r.Roles...)(guard(r.Handler))))
	return nil
}

// LoadOption changes the Options that Load and LoadWith build.
type LoadOption func(*Options)

// WithPrincipalRefusals gives the edge the Record's sink for the refusal of a principal whose id holds a colon (A2135, record-event.v4 minor 4.17), and the clock its once-for-each-session memory reads.
func WithPrincipalRefusals(sink session.PrincipalRefusalSink, clk clock.Clock) LoadOption {
	return func(o *Options) { o.Refusals, o.Clock = sink, clk }
}
