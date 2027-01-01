// Package confirmpage is the Principal's confirmation page (PGE-01, PGE-02; REQ-PGE-001, REQ-PGE-002; INV-12, INV-25, AGENT-09; design v3.2 8.4 and v3.4 E5, E10, E19, E27).
//
// It draws one packet, principal-confirmation-view.v1, which the server composed, and sends one answer, principal-confirmation-answer.v1. The page holds no rule about who may confirm: the
// view source refuses a request the session's person may not answer (ErrNotEligible) and the core refuses an answer whose digest is not the one shown, so the page only fails closed. It is never
// framed, shows at most five things above the fold, offers three equal, never preselected choices in plain words, has no countdown and no script, shows no text the agent wrote (every label comes
// from the pack through Label, and a value is escaped as text), and a stop screen has no choice at all. There is no sign-in, password or recovery screen here (A2305).
package confirmpage

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// State is where the core says a request stands.
type State string

const (
	Open     State = "open"
	Voided   State = "voided"
	Answered State = "answered"
)

// ErrNotEligible is the source's refusal: the person has no identity, authority or ownership for this request (E19). A confirmation cannot repair it.
var ErrNotEligible = errors.New("confirmpage: the person may not answer this request")

// Value is one labelled value, text only.
type Value struct{ LabelKey, Value string }

// Binding is what the yes is locked to.
type Binding struct {
	OperationVersion, TargetRef, AgentRef, PrincipalRef, TenantRef string
	PermissionVersion, PolicyVersion, ContractVersion              string
	SigninStrength                                                 string // standard or strong
	ExpiresAt                                                      time.Time
}

// View is principal-confirmation-view.v1 as the page reads it.
type View struct {
	RequestID, Mode, OwnerLabel, OperationLabelKey, ReasonLabelKey string
	Values                                                         []Value
	Binding                                                        Binding
	BindingDigest                                                  string
}

// Session is the authenticated session: the only source of identity (INV-12).
type Session struct {
	Tenant, Principal string
	Strong            bool
}

// Answer is principal-confirmation-answer.v1 with the session's own identity added by the page.
type Answer struct {
	RequestID, Decision, BindingDigest, TargetRef string
	Tenant, Principal                             string
}

// Ports are the caller's.
type Ports struct {
	Session func(*http.Request) (Session, bool)
	// View returns the request's view and state for the session's tenant, or ErrNotEligible.
	View func(ctx context.Context, tenant, requestID string) (View, State, error)
	// Label returns the pack's text for a label key; an unknown key is false and the page refuses to render.
	Label func(key string) (string, bool)
	// Answer sends the answer to the core, which recomputes the digest from its own record and refuses a mismatch.
	Answer       func(ctx context.Context, s Session, a Answer) error
	StrongSignIn func(back string) string
	Now          func() time.Time
}

// Config has no default for either member.
type Config struct{ Brand, Origin string }

type server struct {
	cfg Config
	p   Ports
}

// Handler returns the confirmation page.
func Handler(cfg Config, p Ports) (http.Handler, error) {
	if strings.TrimSpace(cfg.Brand) == "" || !strings.HasPrefix(cfg.Origin, "https://") || strings.HasSuffix(cfg.Origin, "/") {
		return nil, errors.New("confirmpage: a brand and an https origin are needed, and neither has a default")
	}
	if p.Now == nil {
		return nil, errors.New("confirmpage: a clock is needed (time only through the clock interface)")
	}
	s := &server{cfg: cfg, p: p}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /me/confirm/{id}", s.show)
	mux.HandleFunc("POST /me/confirm/{id}", s.answer)
	mux.HandleFunc("GET /me/confirm/page.css", func(w http.ResponseWriter, _ *http.Request) {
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

type page struct {
	Brand, Title, Message, Action, Digest, Owner, Reason, Operation, StrongLink string
	Steps                                                                       []string
	Values                                                                      []labelled
	Choices                                                                     bool
}

type labelled struct{ Label, Value string }

func (s *server) render(w http.ResponseWriter, code int, name string, v page) {
	v.Brand = s.cfg.Brand
	headers(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = tpl.ExecuteTemplate(w, name, v)
}

// stop is the one screen of every refusal. It says nothing about why (the reason is the Record's), offers no choice, and names the next step.
func (s *server) stop(w http.ResponseWriter, code int) {
	s.render(w, code, "stop", page{Title: "Nothing was confirmed", Message: "This request cannot be confirmed here.", Steps: []string{"Nothing was confirmed and nothing was done.", "If you still want this, ask your agent to start again."}})
}

func (s *server) now() time.Time {
	return s.p.Now()
}

func framed(r *http.Request) bool {
	switch strings.ToLower(r.Header.Get("Sec-Fetch-Dest")) {
	case "iframe", "frame", "embed", "object":
		return true
	}
	return false
}

// load is every check, run on the page and again on the answer against the present state.
func (s *server) load(r *http.Request) (Session, View, int) {
	ss, ok := s.p.Session(r)
	if !ok || ss.Tenant == "" || ss.Principal == "" {
		return Session{}, View{}, http.StatusUnauthorized
	}
	id := r.PathValue("id")
	v, st, err := s.p.View(r.Context(), ss.Tenant, id)
	if err != nil || st != Open || v.RequestID != id || v.Binding.TenantRef != ss.Tenant || v.Binding.PrincipalRef != ss.Principal || !s.now().Before(v.Binding.ExpiresAt) || v.BindingDigest == "" {
		return Session{}, View{}, http.StatusOK
	}
	return ss, v, 0
}

func (s *server) show(w http.ResponseWriter, r *http.Request) {
	if framed(r) {
		s.stop(w, http.StatusForbidden)
		return
	}
	ss, v, code := s.load(r)
	if code != 0 || v.RequestID == "" {
		s.stop(w, statusOrOK(code))
		return
	}
	if v.Binding.SigninStrength == "strong" && !ss.Strong {
		link := ""
		if s.p.StrongSignIn != nil {
			link = s.p.StrongSignIn(r.URL.Path)
		}
		s.render(w, http.StatusOK, "strong", page{Title: "Sign in again to confirm", Message: "This needs a stronger sign-in.", StrongLink: link, Steps: []string{"Nothing was confirmed yet."}})
		return
	}
	op, ok1 := s.p.Label(v.OperationLabelKey)
	reason, ok2 := s.p.Label(v.ReasonLabelKey)
	pg := page{Title: op, Operation: op, Reason: reason, Owner: v.OwnerLabel, Action: "/me/confirm/" + url.PathEscape(v.RequestID), Digest: v.BindingDigest, Choices: true}
	for _, x := range v.Values {
		l, ok := s.p.Label(x.LabelKey)
		if !ok {
			ok1 = false
		}
		pg.Values = append(pg.Values, labelled{Label: l, Value: x.Value})
	}
	if !ok1 || !ok2 || len(pg.Values) == 0 {
		s.stop(w, http.StatusOK)
		return
	}
	s.render(w, http.StatusOK, "confirm", pg)
}

func statusOrOK(c int) int {
	if c == 0 {
		return http.StatusOK
	}
	return c
}

var decisions = map[string]string{"CONFIRM": "You confirmed this.", "DECLINE": "You said no. Nothing was done.", "NONE_OF_THESE": "Nothing was done."}

func (s *server) answer(w http.ResponseWriter, r *http.Request) {
	if framed(r) || r.Header.Get("Origin") != s.cfg.Origin {
		s.stop(w, http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.stop(w, http.StatusBadRequest)
		return
	}
	done, ok := decisions[r.PostForm.Get("decision")]
	ss, v, code := s.load(r)
	if code != 0 || v.RequestID == "" || !ok || r.PostForm.Get("binding_digest") != v.BindingDigest {
		s.stop(w, statusOrOK(code))
		return
	}
	a := Answer{RequestID: v.RequestID, Decision: r.PostForm.Get("decision"), BindingDigest: v.BindingDigest, TargetRef: r.PostForm.Get("target_ref"), Tenant: ss.Tenant, Principal: ss.Principal}
	if err := s.p.Answer(r.Context(), ss, a); err != nil {
		s.stop(w, http.StatusOK)
		return
	}
	s.render(w, http.StatusOK, "done", page{Title: "Done", Message: done})
}

const layout = `{{define "top"}}<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title><link rel="stylesheet" href="/me/confirm/page.css"></head><body><header>{{.Brand}}</header><main>{{end}}
{{define "bottom"}}</main></body></html>{{end}}
{{define "stop"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Message}}</p><ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{template "bottom" .}}{{end}}
{{define "done"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Message}}</p>{{template "bottom" .}}{{end}}
{{define "strong"}}{{template "top" .}}<h1>{{.Title}}</h1><p>{{.Message}}</p><ul>{{range .Steps}}<li>{{.}}</li>{{end}}</ul>{{if .StrongLink}}<p><a class="link" href="{{.StrongLink}}">Sign in again</a></p>{{end}}{{template "bottom" .}}{{end}}
{{define "confirm"}}{{template "top" .}}<h1>{{.Operation}}</h1><dl>{{range .Values}}<dt>{{.Label}}</dt><dd>{{.Value}}</dd>{{end}}</dl><p>{{.Reason}}</p>
<form method="post" action="{{.Action}}"><input type="hidden" name="binding_digest" value="{{.Digest}}"><div class="choices"><button class="choice" type="submit" name="decision" value="CONFIRM">Yes, confirm</button><button class="choice" type="submit" name="decision" value="DECLINE">No, do not</button><button class="choice" type="submit" name="decision" value="NONE_OF_THESE">None of these</button></div></form>{{template "bottom" .}}{{end}}`

var tpl = template.Must(template.New("confirm").Parse(layout))

const css = `:root { color-scheme: light; }
body { margin: 0; font: 1.125rem/1.5 system-ui, sans-serif; color: #1a1a1a; background: #ffffff; }
header { padding: 1rem 1.5rem; border-bottom: 2px solid #1a1a1a; font-weight: 600; }
main { max-width: 36rem; margin: 0 auto; padding: 1.5rem; }
h1 { font-size: 1.5rem; line-height: 1.25; margin: 0 0 1rem; }
dl { margin: 0 0 1rem; } dt { font-weight: 600; } dd { margin: 0 0 .5rem; }
.choices { display: flex; flex-wrap: wrap; gap: 1rem; }
.choice { min-height: 44px; min-width: 44px; padding: .75rem 1.25rem; font: inherit; color: #1a1a1a; background: #ffffff; border: 2px solid #1a1a1a; border-radius: 6px; cursor: pointer; }
.link { display: inline-block; min-height: 44px; line-height: 44px; color: #0b3d91; }
:focus-visible { outline: 3px solid #0b3d91; outline-offset: 2px; }
@media (prefers-reduced-motion: reduce) { * { animation: none !important; transition: none !important; } }
`
