package pages

import (
	"html/template"

	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/assets"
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
	// Profile is personal, shared or workforce (8.8); it says only which sentence of a security report applies.
	Profile              string
	Expiry, LastActivity string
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
	Flow      *connect.Flow
	Agents    Agents
	Directory Directory
	Pending   Pending
	Changes   Changes
	// Activity and Security are optional: a page whose port is nil is not served.
	Activity     Activity
	Security     Security
	Finish       func(ctx context.Context, c connect.Consent, conn connection.Connection) (string, error)
	Session      func(*http.Request) (Session, bool)
	SignIn       func(tenant, back string) string
	StrongSignIn func(back string) string
	Device       func(tenant string) bool
	// Words gives the plain words of a scope the deployment knows; nil, or no words, means the copy file's (`scope.<id>`), and then its generic sentence. An id is never shown.
	Words func(scope string) (string, bool)
	Now   func() time.Time
}

// Config has no default for either member: the handler refuses to start without them.
type Config struct {
	Origin string
}

// Actions are the only controls there are.
var actions = []string{"pause", "always_ask"}

type server struct {
	cfg Config
	p   Ports
	tpl *template.Template
}

// Handler returns the pages.
func Handler(cfg Config, p Ports) (http.Handler, error) {
	if !strings.HasPrefix(cfg.Origin, "https://") || strings.HasSuffix(cfg.Origin, "/") {
		return nil, errors.New("pages: an https origin is needed and has no default")
	}
	if p.Now == nil {
		return nil, errors.New("pages: a clock is needed (time only through the clock interface)")
	}
	tpl, err := pageTemplate(p.Words)
	if err != nil {
		return nil, err
	}
	s := &server{cfg: cfg, p: p, tpl: tpl}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /connect/start", s.start(connect.EntryAgentFirst))
	mux.HandleFunc("GET /connect/portal", s.start(connect.EntryPortal))
	mux.HandleFunc("GET /connect/invitation/{handle}", s.invitation)
	mux.HandleFunc("POST /connect/consent", s.consent)
	mux.HandleFunc("GET /connect/device", s.device)
	mux.HandleFunc("GET /me/agents", s.agents)
	mux.Handle("GET /assets/", assets.Handler())
	mux.Handle("GET /logo/", assets.Handler())
	mux.HandleFunc("POST /me/agents/act", s.act)
	if p.Activity != nil {
		mux.HandleFunc("GET /me/activity", s.activity)
	}
	if p.Security != nil {
		mux.HandleFunc("GET /me/security", s.security)
		mux.HandleFunc("POST /me/security/report", s.report)
	}
	return mux, nil
}

func headers(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
}

type view struct {
	Title, Message, Enterprise, Token, Reference, Link, LinkText, Name string
	Head, BrandHTML                                                    template.HTML
	Steps                                                              []string
	Offer                                                              connection.Offer
	Agent                                                              string
	Cards, OperatorCards                                               []Card
	Actions                                                            []string
	Operator, ShowAgent                                                bool
	Summary                                                            string
	Groups                                                             []activityGroup
	Committed                                                          []string
}

func (s *server) render(w http.ResponseWriter, code int, name string, v view) {
	v.Name, v.Head, v.BrandHTML = texts.T("frame.brand_name"), template.HTML(assets.Head), assets.Brand("/me/agents", s.t("connect.frame.surface"))
	headers(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = s.tpl.ExecuteTemplate(w, name, v)
}

// failure is the one page of a connect failure (8.3C.8): what happened, that nothing was connected, what is known, the next step and a reference. The reason of the Record is never shown.
func (s *server) failure(w http.ResponseWriter, ss Session, known, next string) {
	s.render(w, http.StatusOK, "failure", view{Title: s.t("connect.failure.title"), Message: s.t("connect.failure.message"), Steps: []string{s.t("connect.failure.nothing"), known, next}, Reference: s.reference(ss)})
}

func (s *server) reference(ss Session) string {
	sum := sha256.Sum256([]byte(ss.Tenant + "|" + ss.Subject + "|" + s.now().Format(time.RFC3339Nano)))
	b := make([]byte, 8)
	for i := range b {
		b[i] = 'a' + sum[i]%16
	}
	return "ref-" + string(b)
}

// t is the person copy: a missing key is an error.
func (s *server) t(key string, kv ...string) string { return texts.T(key, kv...) }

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
			s.failure(w, ss, s.t("connect.known.request_missing"), s.t("connect.next.start_again"))
			return
		}
		handle := r.URL.Query().Get("invitation")
		e := entry
		if handle != "" {
			pk, perr := s.p.Flow.Peek(ctx, handle, s.now())
			if perr != nil {
				s.failure(w, ss, s.t("connect.known.invitation_unusable"), s.t("connect.next.new_invitation"))
				return
			}
			e = connect.EntryOpenLink
			if pk.Kind == connect.InvitationBound {
				e = connect.EntryBoundInvitation
			}
		}
		c, err := s.p.Flow.Begin(ctx, connect.Request{Tenant: ss.Tenant, Subject: ss.Subject, Entry: e, Invitation: handle, Agent: agent, Offer: offer, PolicyVersion: policy, Device: false, RequestRef: r.URL.Query().Get("request")}, s.now())
		if err != nil {
			s.failure(w, ss, s.t("connect.known.no_record"), s.t("connect.next.ask_org"))
			return
		}
		tok, err := s.p.Pending.Put(ctx, c)
		if err != nil {
			s.failure(w, ss, s.t("connect.known.answer_not_kept"), s.t("connect.next.start_again"))
			return
		}
		agentName := ""
		if c.ShowAgentBeforeApproval {
			agentName = c.Agent.Publisher
		}
		s.render(w, http.StatusOK, "consent", view{Title: s.t("connect.consent.title"), Token: tok, Offer: c.Offered, Agent: agentName, ShowAgent: agentName != "", Enterprise: s.p.Directory.EnterpriseName(ctx, ss.Tenant)})
	}
}

func (s *server) invitation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pk, err := s.p.Flow.Peek(ctx, r.PathValue("handle"), s.now())
	if err != nil {
		s.render(w, http.StatusOK, "failure", view{Title: s.t("connect.invitation.unusable.title"), Message: s.t("connect.invitation.unusable.message"), Steps: []string{s.t("connect.failure.nothing"), s.t("connect.next.new_invitation_only")}})
		return
	}
	back := "/connect/start?invitation=" + url.QueryEscape(r.PathValue("handle")) + "&request=" + url.QueryEscape(r.URL.Query().Get("request"))
	s.render(w, http.StatusOK, "invitation", view{Title: s.t("connect.invitation.title"), Enterprise: s.p.Directory.EnterpriseName(ctx, pk.Tenant), Link: s.p.SignIn(pk.Tenant, back), LinkText: s.t("connect.invitation.continue")})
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
		s.failure(w, ss, s.t("connect.known.answer_unusable"), s.t("connect.next.start_again"))
		return
	}
	if r.PostForm.Get("decision") != "connect" {
		s.render(w, http.StatusOK, "failure", view{Title: s.t("connect.failure.title"), Message: s.t("connect.declined.message"), Steps: []string{s.t("connect.failure.nothing"), s.t("connect.declined.no_access"), s.t("connect.declined.later")}, Reference: s.reference(ss)})
		return
	}
	choice := connection.Choice{Look: r.PostForm["look"], Change: r.PostForm["change"], Sensitive: r.PostForm["sensitive"]}
	if !within(choice.Look, c.Offered.Look) || !within(choice.Change, c.Offered.Change) || !within(choice.Sensitive, c.Offered.Sensitive) {
		s.failure(w, ss, s.t("connect.known.choice_not_offered"), s.t("connect.next.start_again"))
		return
	}
	if len(choice.Sensitive) > 0 && !ss.Strong {
		s.failure(w, ss, s.t("connect.known.needs_strong"), s.t("connect.next.strong"))
		return
	}
	conn, err := s.p.Flow.Complete(ctx, c, choice, s.now())
	if err != nil {
		s.failure(w, ss, s.t("connect.known.changed"), s.t("connect.next.start_again_asked"))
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
		s.render(w, http.StatusOK, "done", view{Title: s.t("connect.done.title"), Message: s.t("connect.done.message"), Steps: []string{s.t("connect.done.limits"), s.t("connect.done.change")}, Link: back, LinkText: s.t("connect.return.link")})
		return
	}
	s.render(w, http.StatusOK, "done", view{Title: s.t("connect.done.title"), Message: s.t("connect.done.message"), Steps: []string{s.t("connect.done.limits"), s.t("connect.done.change")}, Link: "/me/agents", LinkText: s.t("connect.agents.title"), Agent: conn.Ref})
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
	s.render(w, http.StatusOK, "invitation", view{Title: s.t("connect.device.title"), Enterprise: s.p.Directory.EnterpriseName(r.Context(), ss.Tenant), Message: s.t("connect.device.message")})
}

func (s *server) agents(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.session(w, r, "")
	if !ok {
		return
	}
	cards, err := s.p.Directory.Connections(r.Context(), ss.Tenant, ss.Subject)
	if err != nil {
		s.failure(w, ss, s.t("connect.known.agents_unread"), s.t("connect.next.retry"))
		return
	}
	v := view{Title: s.t("connect.agents.title"), Cards: cards, Actions: actions, Operator: ss.Operator}
	if ss.Operator {
		if v.OperatorCards, err = s.p.Directory.OperatorList(r.Context(), ss.Tenant); err != nil {
			s.failure(w, ss, s.t("connect.known.list_unread"), s.t("connect.next.retry"))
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
	_, err := s.p.Changes.Change(r.Context(), ss, r.PostForm.Get("ref"), r.PostForm.Get("action"))
	if err != nil {
		s.failure(w, ss, s.t("connect.act.failed"), s.t("connect.next.retry_or_ask"))
		return
	}
	s.render(w, http.StatusOK, "done", view{Title: s.t("connect.agents.title"), Message: s.t("connect.act.done"), Link: "/me/agents", LinkText: s.t("connect.agents.back")})
}
