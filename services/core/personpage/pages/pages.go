package pages

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
)

// Session is what the enterprise's own sign-in says, from the authenticated session and from nowhere else. Strong says the sign-in was the stronger one a sensitive choice needs. Operator
// says the session also holds the operator role, which is derived by the caller from the session's roles and never from a request.
type Session struct {
	Tenant, Subject string
	Strong          bool
	Operator        bool
}

// Card is one connection as My agents shows it. Restrictions are the enterprise's and are shown apart from the person's own grants (8.6).
type Card struct {
	Ref, Agent, Publisher, State string
	Look, Change, Sensitive      []string
	Restrictions                 []string
	Expiry, LastActivity         string
}

// The ports. Each is the caller's.
type (
	// Agents turns the request the agent pushed (verified by the protocol layer) into the agent, what it offers and the policy version.
	Agents interface {
		Resolve(ctx context.Context, tenant, request, client string) (connect.Agent, connection.Offer, string, error)
	}
	// Directory names the enterprise and lists connections. Connections is of the signed-in person only: the caller maps the subject to the person's record.
	Directory interface {
		EnterpriseName(ctx context.Context, tenant string) string
		Connections(ctx context.Context, tenant, subject string) ([]Card, error)
		OperatorList(ctx context.Context, tenant string) ([]Card, error)
	}
	// Pending holds a consent between the page and the yes. Take burns it: a consent is one use.
	Pending interface {
		Put(ctx context.Context, c connect.Consent) (token string, err error)
		Take(ctx context.Context, token string) (connect.Consent, bool, error)
	}
	// Finish runs after a connection is made and returns the address the person goes back to, or "" for none: Mode 1 issues its one-time code here and returns the agent's own redirect.
	// The address carries the code, so it is a link and never printed.
	// Changes runs one of the person's own controls (pause, always ask). The rules of personpage/connection decide; this page only carries the request and says the result.
	Changes interface {
		Change(ctx context.Context, s Session, ref, action string) (result string, err error)
	}
)

// Ports are everything the pages read and write.
type Ports struct {
	Flow         *connect.Flow
	Agents       Agents
	Directory    Directory
	Pending      Pending
	Changes      Changes
	Finish       func(ctx context.Context, c connect.Consent, conn connection.Connection) (string, error)
	Session      func(*http.Request) (Session, bool)
	SignIn       func(tenant, back string) string
	StrongSignIn func(back string) string
	Device       func(tenant string) bool
	Now          func() time.Time
}

// Config has no default for either member: the handler refuses to start without them.
type Config struct {
	Brand  string
	Origin string
}

// Actions are the only controls there are.
var actions = []string{"pause", "always_ask"}

type server struct {
	cfg Config
	p   Ports
}

// Handler returns the pages.
func Handler(cfg Config, p Ports) (http.Handler, error) {
	if strings.TrimSpace(cfg.Brand) == "" || !strings.HasPrefix(cfg.Origin, "https://") || strings.HasSuffix(cfg.Origin, "/") {
		return nil, errors.New("pages: a brand and an https origin are needed, and neither has a default")
	}
	if p.Now == nil {
		return nil, errors.New("pages: a clock is needed (time only through the clock interface)")
	}
	s := &server{cfg: cfg, p: p}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /connect/start", s.start(connect.EntryAgentFirst))
	mux.HandleFunc("GET /connect/portal", s.start(connect.EntryPortal))
	mux.HandleFunc("GET /connect/invitation/{handle}", s.invitation)
	mux.HandleFunc("POST /connect/consent", s.consent)
	mux.HandleFunc("GET /connect/device", s.device)
	mux.HandleFunc("GET /me/agents", s.agents)
	mux.HandleFunc("POST /me/agents/act", s.act)
	mux.HandleFunc("GET /connect/page.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		headers(w)
		_, _ = w.Write([]byte(css))
	})
	return mux, nil
}

func headers(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
}

type view struct {
	Brand, Title, Message, Enterprise, Token, Reference, Link, LinkText string
	Steps                                                               []string
	Offer                                                               connection.Offer
	Agent                                                               string
	Cards, OperatorCards                                                []Card
	Actions                                                             []string
	Operator, ShowAgent                                                 bool
}

func (s *server) render(w http.ResponseWriter, code int, name string, v view) {
	v.Brand = s.cfg.Brand
	headers(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = tpl.ExecuteTemplate(w, name, v)
}

// failure is the one page of a connect failure (8.3C.8): what happened, that nothing was connected, what is known, the next step and a reference. The reason of the Record is never shown.
func (s *server) failure(w http.ResponseWriter, ss Session, known, next string) {
	s.render(w, http.StatusOK, "failure", view{Title: "Nothing was connected", Message: "We could not connect this agent.", Steps: []string{"Nothing was connected.", known, next}, Reference: s.reference(ss)})
}

func (s *server) reference(ss Session) string {
	sum := sha256.Sum256([]byte(ss.Tenant + "|" + ss.Subject + "|" + s.now().Format(time.RFC3339Nano)))
	b := make([]byte, 8)
	for i := range b {
		b[i] = 'a' + sum[i]%16
	}
	return "ref-" + string(b)
}

func (s *server) now() time.Time {
	return s.p.Now()
}

func (s *server) sameOrigin(r *http.Request) bool { return r.Header.Get("Origin") == s.cfg.Origin }

func (s *server) session(w http.ResponseWriter, r *http.Request, tenant string) (Session, bool) {
	ss, ok := s.p.Session(r)
	if ok && ss.Subject != "" && ss.Tenant != "" {
		return ss, true
	}
	back := r.URL.Path
	q := url.Values{}
	for _, k := range []string{"request", "invitation", "enterprise"} { // nothing else in the query travels: a person or a record named there is never read and never passed on
		if v := r.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	if len(q) > 0 {
		back += "?" + q.Encode()
	}
	http.Redirect(w, r, s.p.SignIn(tenant, back), http.StatusSeeOther)
	return Session{}, false
}

func (s *server) start(entry connect.Entry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ss, ok := s.session(w, r, r.URL.Query().Get("enterprise"))
		if !ok {
			return
		}
		ctx := r.Context()
		agent, offer, policy, err := s.p.Agents.Resolve(ctx, ss.Tenant, r.URL.Query().Get("request"), r.URL.Query().Get("client_id"))
		if err != nil {
			s.failure(w, ss, "We could not find the agent's request.", "Start again from the agent.")
			return
		}
		handle := r.URL.Query().Get("invitation")
		e := entry
		if handle != "" {
			pk, perr := s.p.Flow.Peek(ctx, handle, s.now())
			if perr != nil {
				s.failure(w, ss, "The invitation cannot be used.", "Ask your organisation for a new one, or start from the agent.")
				return
			}
			e = connect.EntryOpenLink
			if pk.Kind == connect.InvitationBound {
				e = connect.EntryBoundInvitation
			}
		}
		c, err := s.p.Flow.Begin(ctx, connect.Request{Tenant: ss.Tenant, Subject: ss.Subject, Entry: e, Invitation: handle, Agent: agent, Offer: offer, PolicyVersion: policy, Device: false, RequestRef: r.URL.Query().Get("request")}, s.now())
		if err != nil {
			s.failure(w, ss, "Your sign-in did not lead to one record, or the agent is not approved.", "Ask your organisation for help, or start again from the agent.")
			return
		}
		tok, err := s.p.Pending.Put(ctx, c)
		if err != nil {
			s.failure(w, ss, "We could not keep your answer.", "Start again from the agent.")
			return
		}
		agentName := ""
		if c.ShowAgentBeforeApproval {
			agentName = c.Agent.Publisher
		}
		s.render(w, http.StatusOK, "consent", view{Title: "Connect this agent", Token: tok, Offer: c.Offered, Agent: agentName, ShowAgent: agentName != "", Enterprise: s.p.Directory.EnterpriseName(ctx, ss.Tenant)})
	}
}

func (s *server) invitation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pk, err := s.p.Flow.Peek(ctx, r.PathValue("handle"), s.now())
	if err != nil {
		s.render(w, http.StatusOK, "failure", view{Title: "This invitation cannot be used", Message: "This invitation cannot be used.", Steps: []string{"Nothing was connected.", "Ask your organisation for a new invitation."}})
		return
	}
	back := "/connect/start?invitation=" + url.QueryEscape(r.PathValue("handle")) + "&request=" + url.QueryEscape(r.URL.Query().Get("request"))
	s.render(w, http.StatusOK, "invitation", view{Title: "Connect an agent", Enterprise: s.p.Directory.EnterpriseName(ctx, pk.Tenant), Link: s.p.SignIn(pk.Tenant, back), LinkText: "Continue to sign in"})
}

func (s *server) consent(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ss, ok := s.p.Session(r)
	if !ok || ss.Subject == "" || ss.Tenant == "" {
		http.Error(w, "sign in", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	c, found, err := s.p.Pending.Take(ctx, r.PostForm.Get("token"))
	if err != nil || !found || c.Tenant != ss.Tenant || c.Subject != ss.Subject {
		s.failure(w, ss, "This answer was not for this sign-in, or was already used.", "Start again from the agent.")
		return
	}
	if r.PostForm.Get("decision") != "connect" {
		s.render(w, http.StatusOK, "failure", view{Title: "Nothing was connected", Message: "You declined.", Steps: []string{"Nothing was connected.", "The agent has no access.", "You can connect it later from the agent."}, Reference: s.reference(ss)})
		return
	}
	choice := connection.Choice{Look: r.PostForm["look"], Change: r.PostForm["change"], Sensitive: r.PostForm["sensitive"]}
	if !within(choice.Look, c.Offered.Look) || !within(choice.Change, c.Offered.Change) || !within(choice.Sensitive, c.Offered.Sensitive) {
		s.failure(w, ss, "A choice was not one the agent offered.", "Start again from the agent.")
		return
	}
	if len(choice.Sensitive) > 0 && !ss.Strong {
		s.failure(w, ss, "A sensitive choice needs a stronger sign-in.", "Sign in again with the stronger step, then start from the agent.")
		return
	}
	conn, err := s.p.Flow.Complete(ctx, c, choice, s.now())
	if err != nil {
		s.failure(w, ss, "Something changed while you were choosing.", "Start again from the agent; you will be asked again.")
		return
	}
	back := ""
	if s.p.Finish != nil {
		var ferr error
		if back, ferr = s.p.Finish(ctx, c, conn); ferr != nil {
			back = ""
		}
	}
	if back != "" {
		s.render(w, http.StatusOK, "done", view{Title: "You are connected", Message: "You are connected.", Steps: []string{"The agent can do only what you chose.", "You can pause it or change this at any time."}, Link: back, LinkText: "Return to the agent"})
		return
	}
	s.render(w, http.StatusOK, "done", view{Title: "You are connected", Message: "You are connected.", Steps: []string{"The agent can do only what you chose.", "You can pause it or change this at any time."}, Link: "/me/agents", LinkText: "My agents", Agent: conn.Ref})
}

func within(chosen, offered []string) bool {
	for _, c := range chosen {
		if !slices.Contains(offered, c) {
			return false
		}
	}
	return true
}

func (s *server) device(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.session(w, r, "")
	if !ok {
		return
	}
	if s.p.Device == nil || !s.p.Device(ss.Tenant) {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "invitation", view{Title: "Connect an agent on another device", Enterprise: s.p.Directory.EnterpriseName(r.Context(), ss.Tenant), Message: "Check that this is the agent you started, then continue."})
}

func (s *server) agents(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.session(w, r, "")
	if !ok {
		return
	}
	cards, err := s.p.Directory.Connections(r.Context(), ss.Tenant, ss.Subject)
	if err != nil {
		s.failure(w, ss, "We could not read your agents.", "Try again in a moment.")
		return
	}
	v := view{Title: "My agents", Cards: cards, Actions: actions, Operator: ss.Operator}
	if ss.Operator {
		if v.OperatorCards, err = s.p.Directory.OperatorList(r.Context(), ss.Tenant); err != nil {
			s.failure(w, ss, "We could not read the list.", "Try again in a moment.")
			return
		}
	}
	s.render(w, http.StatusOK, "agents", v)
}

func (s *server) act(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ss, ok := s.p.Session(r)
	if !ok || ss.Subject == "" || ss.Tenant == "" || s.p.Changes == nil {
		http.Error(w, "sign in", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil || !slices.Contains(actions, r.PostForm.Get("action")) || r.PostForm.Get("ref") == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	res, err := s.p.Changes.Change(r.Context(), ss, r.PostForm.Get("ref"), r.PostForm.Get("action"))
	if err != nil {
		s.failure(w, ss, "That did not change.", "Try again, or ask your organisation.")
		return
	}
	s.render(w, http.StatusOK, "done", view{Title: "My agents", Message: res, Link: "/me/agents", LinkText: "Back to My agents"})
}
