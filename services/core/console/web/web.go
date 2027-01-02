// Package web is the console's HTTP side: sign-in, the session cookie, the shell's one read and the bundle (UI-08 slice 1; REQ-UI-003, REQ-SEC-001, REQ-SEC-004; INV-12, INV-16, AGENT-13;
// A1905, A2022; design note 5 and 7).
//
// The routes are exactly (the dashboard's four are CONSOLE-5's, with the analytics source): GET /healthz; GET /console/v1/login and /login/callback; GET /console/v1/session; POST /console/v1/session/end; and the bundle (the page, its script, its style). Anything
// else, and any method a route does not list, is ONE 404 (design note 7.3), so a wrong tenant, a wrong role and a missing item cannot be told apart. A missing, expired or forged session is one 401.
// A refused sign-in, for any cause, is one redirect to /refused and no cookie. The page never receives a token: the session cookie is __Host-, Secure, HttpOnly and SameSite=Strict, the CSRF value
// travels only in a response header, and no log line holds a cookie, a code, a state, a nonce, a token or the person's identifier.
//
// Every answer carries the strict headers of the design (a CSP with no inline script or style, no framing, no sniffing, no referrer, no store) and no CORS header. Writes need the session, the CSRF
// header, the console's own Origin, a same-origin fetch and a JSON content type, in that order.
//
// May import: console/access, console/oidc (the Identity type), console/read, console/session, platform/clock, platform/ids, internal/contracts and the standard library.
//
// Must never: sign, write the Record, issue a grant or call a connector; show a value the database did not give; vary an answer by which of tenant, role or item was wrong; log a secret.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/definitions"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// Login is the sign-in the handler runs (the oidc.Client).
type Login interface {
	Begin() (loginID, redirect string, err error)
	Complete(ctx context.Context, loginID, state, code string) (oidc.Identity, error)
}

// HandoffSource is where the handoffs and their count are read from: the database through the console login (console/read), or a test's.
type HandoffSource interface {
	Handoffs(ctx context.Context, clk clock.Clock, unopened bool, before int64, size int) (read.HandoffPage, error)
	HandoffsWaiting(ctx context.Context) (int, error)
}

// ReasonSource gives the pack's plain words for a reason code (console/words).
type ReasonSource interface {
	Reason(code string) (string, bool)
}

// Config is everything the handler needs. All are required.
type Config struct {
	Origin          string // the console's own origin, https://host[:port]
	TenantID        string
	Clock           clock.Clock
	Sessions        *session.Store
	Login           Login
	Access          *access.Map
	Shell           read.Source
	Bundle          fs.FS
	Heartbeat       int // seconds: console-session.v1 live.heartbeat_interval_seconds
	Refresh         int // seconds: live.refresh_interval_seconds
	SessionAbsolute time.Duration
	PendingLogin    time.Duration
	Log             *slog.Logger

	// The handoffs (UI-08 slice 3): the list and its count are read through the console login; the page size and its maximum are the enterprise's values (A2028); the words are the pack's.
	Handoffs    HandoffSource
	Reasons     ReasonSource
	PageSize    int
	PageSizeMax int

	// The System health screen (UI-08 console slice 6): optional. Without it the route is the one 404 (AGENT-16: nothing is guessed).
	Health HealthSource
	// The approvals and the actions (UI-08 slice 4). Approvals, ActionItems and Labels are given together or none: without them the routes of both screens are the one 404 (AGENT-16: nothing is guessed). ActionScanMax is the
	// most rows one request of the actions list reads while it looks for a full page (the enterprise's value; no default).
	Approvals     ApprovalSource
	ActionItems   ActionItemSource
	Labels        PacketLabels
	ActionScanMax int

	// The write side (UI-08 slice 2). All four are given together or none: without them the capabilities and action routes are the one 404 (AGENT-16: nothing is guessed).
	Actions              *actions.Manager
	Ops                  actions.Ops
	Settings             read.SettingsSource
	HistoryPerCapability int // the versions of one capability the screen reads: the enterprise's page size maximum

	// The dashboard and the analytics (UI-08 CONSOLE-5): the facts they count come through the console's read-only login, and the one definitions file explains every figure. Both are given or neither: a figure
	// with no definition to link to is never shown. Without them the four routes are the one 404.
	Analytics   read.FactsSource
	Definitions *definitions.Set

	// The control on a held action (UI-08, O9 of docs#485; A2305, A2381). Held and HeldReasonMax are given together, with the actions screen and the actions (the decision is taken after a step-up for it), or
	// none: without them the routes are the one 404 (AGENT-16: nothing is guessed). HeldReasonMax is the most characters of the operator's reason: the enterprise's value, with no default in code.
	Held          HeldSource
	HeldReasonMax int
	// The operator's list of open holds (UI-08, R20 of 2 Jan 2027): HoldList reads one page and HoldPageSize is the enterprise's own page size, with no default (AGENT-16). Given together: without both the route is the one 404.
	HoldList     HoldLister
	HoldPageSize int
	// HoldPageMax is the largest page a request may ask for (a larger one is refused, never clamped); HoldCursorKey seals the cursors (at least 32 bytes, read from a secret file); HoldCursorTTL is how long a cursor
	// lives. All four and HoldList are given together or none, each a value of the enterprise's with no default (AGENT-16, R27 of 2 Jan 2027).
	HoldPageMax   int
	HoldCursorKey []byte
	HoldCursorTTL time.Duration
}

const (
	sessionCookieName = "__Host-noema_console"
	loginCookieName   = "__Host-noema_login"
	actionCookieName  = "__Host-noema_action"
	csrfHeader        = "X-Noema-CSRF"
	backgroundHeader  = "X-Noema-Background"
	maxWriteBody      = 64 << 10
	maxAsset          = 4 << 20

	// the CSP of design note 3: nothing inline, nothing from elsewhere, no framing.
	csp = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

type handler struct {
	c      Config
	ids    *ids.Generator
	assets map[string]asset
	pages  map[string]bool
	cookie cookieAttrs
}

type asset struct {
	body []byte
	typ  string
}

type cookieAttrs struct{ sessionMaxAge, loginMaxAge int }

// New builds the handler or refuses a configuration with a value missing. It reads the bundle once: a bundle without its page, script and style does not start.
func New(c Config) (http.Handler, error) {
	if c.Clock == nil || c.Sessions == nil || c.Login == nil || c.Access == nil || c.Shell == nil || c.Bundle == nil || c.Log == nil || c.TenantID == "" ||
		c.Heartbeat <= 0 || c.Refresh <= 0 || c.SessionAbsolute <= 0 || c.PendingLogin <= 0 {
		return nil, errors.New("web: a clock, the sessions, the sign-in, the group map, the shell source, the bundle, a log, the tenant, both intervals and both lengths are required")
	}
	if c.Handoffs == nil || c.Reasons == nil || c.PageSize <= 0 || c.PageSizeMax < c.PageSize {
		return nil, errors.New("web: the handoff source, the reason words and both page sizes are required")
	}
	if wired := []bool{c.Approvals != nil, c.ActionItems != nil, c.Labels != nil, c.ActionScanMax > 0}; slices.Contains(wired, true) && slices.Contains(wired, false) {
		return nil, errors.New("web: the approvals source, the actions source, the packet labels and the scan bound are all given or none")
	}
	if wired := []bool{c.Actions != nil, c.Ops != nil, c.Settings != nil, c.HistoryPerCapability > 0}; slices.Contains(wired, true) && slices.Contains(wired, false) {
		return nil, errors.New("web: the actions, the ops client, the settings source and the history bound are all given or none")
	}
	if err := heldConfigOK(c); err != nil {
		return nil, err
	}
	if err := holdListConfigOK(c); err != nil {
		return nil, err
	}
	if (c.Analytics == nil) != (c.Definitions == nil) {
		return nil, errors.New("web: the analytics source and the definitions are both given or none")
	}
	u, err := url.Parse(c.Origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
		return nil, errors.New("web: the origin is https://host[:port]")
	}
	c.Origin = u.Scheme + "://" + u.Host
	h := &handler{c: c, ids: ids.New(c.Clock, rand.Reader), assets: map[string]asset{}, pages: map[string]bool{}}
	for name, typ := range map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "tokens.css": "text/css; charset=utf-8"} {
		f, err := c.Bundle.Open(name)
		if err != nil {
			return nil, errors.New("web: the bundle lacks a file of the page")
		}
		b, err := io.ReadAll(io.LimitReader(f, maxAsset+1))
		_ = f.Close()
		if err != nil || len(b) == 0 || len(b) > maxAsset {
			return nil, errors.New("web: a file of the bundle is empty or too large")
		}
		h.assets[name] = asset{body: b, typ: typ}
	}
	for _, p := range []string{"/", "/index.html", "/refused", "/dashboard", "/analytics", "/capabilities", "/approvals", "/handoffs", "/actions", "/health", "/definitions"} {
		h.pages[p] = true
	}
	h.cookie = cookieAttrs{sessionMaxAge: int(c.SessionAbsolute / time.Second), loginMaxAge: int(c.PendingLogin / time.Second)}
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("Content-Security-Policy", csp)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")
	hd.Set("Cross-Origin-Resource-Policy", "same-origin")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Strict-Transport-Security", "max-age=31536000")
	hd.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=(), serial=(), bluetooth=()")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/healthz":
		hd.Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	case r.Method == http.MethodGet && r.URL.Path == "/console/v1/login":
		h.login(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/console/v1/login/callback":
		h.callback(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/console/v1/session":
		h.session(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/console/v1/session/end":
		h.end(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/console/v1/handoffs":
		h.handoffs(w, r)
	case r.Method == http.MethodGet && h.c.Health != nil && r.URL.Path == "/console/v1/health":
		h.health(w, r)
	case r.Method == http.MethodGet && h.approvalsOn() && r.URL.Path == "/console/v1/approvals":
		h.approvals(w, r)
	case r.Method == http.MethodGet && h.approvalsOn() && packetPathRe.MatchString(r.URL.Path):
		h.packet(w, r, packetPathRe.FindStringSubmatch(r.URL.Path)[1])
	case r.Method == http.MethodGet && h.actionItemsOn() && r.URL.Path == "/console/v1/actions":
		h.actionItemList(w, r)
	case r.Method == http.MethodGet && h.holdListOn() && r.URL.Path == "/console/v1/holds":
		h.holdList(w, r)
	case r.Method == http.MethodGet && h.heldOn() && holdPathRe.MatchString(r.URL.Path):
		h.heldOne(w, r, holdPathRe.FindStringSubmatch(r.URL.Path)[1])
	case r.Method == http.MethodPost && h.heldOn() && holdStartRe.MatchString(r.URL.Path):
		h.heldStart(w, r, holdStartRe.FindStringSubmatch(r.URL.Path)[1])
	case r.Method == http.MethodGet && h.actionItemsOn() && actionPathRe.MatchString(r.URL.Path):
		h.actionItemOne(w, r, actionPathRe.FindStringSubmatch(r.URL.Path)[1])
	case r.Method == http.MethodGet && h.analyticsSide() && r.URL.Path == "/console/v1/dashboard":
		h.dashboard(w, r)
	case r.Method == http.MethodGet && h.analyticsSide() && r.URL.Path == "/console/v1/analytics":
		h.analytics(w, r)
	case r.Method == http.MethodGet && h.analyticsSide() && r.URL.Path == "/console/v1/analytics/export.csv":
		h.export(w, r)
	case r.Method == http.MethodGet && h.analyticsSide() && r.URL.Path == "/console/v1/definitions":
		h.definitions(w, r)
	case r.Method == http.MethodGet && h.writeSide() && r.URL.Path == "/console/v1/capabilities":
		h.capabilities(w, r)
	case r.Method == http.MethodGet && h.writeSide() && previewPath.MatchString(r.URL.Path):
		h.preview(w, r, previewPath.FindStringSubmatch(r.URL.Path)[1])
	case r.Method == http.MethodPost && h.writeSide() && r.URL.Path == "/console/v1/actions":
		h.startAction(w, r)
	case r.Method == http.MethodGet && h.writeSide() && r.URL.Path == "/console/v1/actions/callback":
		h.actionCallback(w, r)
	case r.Method == http.MethodPost && h.writeSide() && r.URL.Path == "/console/v1/actions/confirm":
		h.confirmAction(w, r)
	case r.Method == http.MethodGet && h.pages[r.URL.Path]:
		h.serve(w, "index.html")
	case r.Method == http.MethodGet && (r.URL.Path == "/app.js" || r.URL.Path == "/tokens.css"):
		h.serve(w, strings.TrimPrefix(r.URL.Path, "/"))
	default:
		h.problem(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "This is unavailable.", false)
	}
}

func (h *handler) serve(w http.ResponseWriter, name string) {
	a := h.assets[name]
	w.Header().Set("Content-Type", a.typ)
	_, _ = w.Write(a.body)
}

// problem writes the errors.v3 envelope. The message is fixed text; the correlation id is the only part that differs between two answers.
func (h *handler) problem(w http.ResponseWriter, status int, code contracts.ErrorsV3ErrorCode, msg string, retryable bool) {
	corr, err := h.ids.ID("corr")
	if err != nil {
		corr = "corr_00"
	}
	body, _ := json.Marshal(contracts.ErrorsV3ErrorEnvelope{Error: contracts.ErrorsV3ErrorBody{Code: code, Message: msg, Retryable: retryable, CorrelationId: contracts.CommonV1CorrelationId(corr)}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (h *handler) clearCookie(w http.ResponseWriter, name string, sameSite http.SameSite) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: sameSite})
}

func (h *handler) login(w http.ResponseWriter, _ *http.Request) {
	id, redirect, err := h.c.Login.Begin()
	if err != nil {
		h.c.Log.Warn("sign-in could not begin", "reason", "begin")
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "This is unavailable right now.", true)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: loginCookieName, Value: id, Path: "/", MaxAge: h.cookie.loginMaxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.Header().Set("Location", redirect)
	w.WriteHeader(http.StatusFound)
}

// refused is the one answer to a sign-in that is not accepted, whatever the cause.
func (h *handler) refused(w http.ResponseWriter, reason string) {
	h.c.Log.Info("sign-in refused", "reason", reason)
	h.clearCookie(w, loginCookieName, http.SameSiteLaxMode)
	w.Header().Set("Location", "/refused")
	w.WriteHeader(http.StatusSeeOther)
}

func (h *handler) callback(w http.ResponseWriter, r *http.Request) {
	lc, err := r.Cookie(loginCookieName)
	if err != nil {
		h.refused(w, "no_login_cookie")
		return
	}
	q := r.URL.Query()
	id, err := h.c.Login.Complete(r.Context(), lc.Value, q.Get("state"), q.Get("code"))
	if err != nil {
		h.refused(w, oidc.Reason(err))
		return
	}
	role, ok := h.c.Access.Resolve(id.Groups)
	if !ok {
		h.refused(w, "group")
		return
	}
	if old, err := r.Cookie(sessionCookieName); err == nil {
		h.c.Sessions.End(old.Value) // a new sign-in never keeps the session of the old one (session fixation)
	}
	token, _, err := h.c.Sessions.Create(session.Identity{Subject: id.Subject, Role: role, AuthTime: id.AuthTime, Permissions: h.c.Access.Permissions(id.Groups)})
	if err != nil {
		h.refused(w, "session")
		return
	}
	h.clearCookie(w, loginCookieName, http.SameSiteLaxMode)
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: token, Path: "/", MaxAge: h.cookie.sessionMaxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.Header().Set("Location", "/")
	w.WriteHeader(http.StatusSeeOther)
}

// current returns the session of the request's cookie. A cookie that does not name a live session is cleared.
func (h *handler) current(w http.ResponseWriter, r *http.Request) (session.Session, string, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err == nil {
		look := h.c.Sessions.Lookup
		if r.Header.Get(backgroundHeader) == "poll" {
			look = h.c.Sessions.Peek // an open page's poll is liveness, not use
		}
		if s, ok := look(c.Value); ok {
			return s, c.Value, true
		}
		h.clearCookie(w, sessionCookieName, http.SameSiteStrictMode)
	}
	h.problem(w, http.StatusUnauthorized, contracts.ErrorsV3ErrorCodeUNAUTHENTICATED, "Sign in to continue.", false)
	return session.Session{}, "", false
}

// validLabel admits a label with no run of five digits, however they are grouped or in which script (digitRun: the shared rule, AGENT-13).
func validLabel(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 80 || digitRun.MatchString(s) || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func stamp(t time.Time) contracts.CommonV2Timestamp {
	return contracts.CommonV2Timestamp(t.UTC().Format("2006-01-02T15:04:05Z"))
}

func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(w, r)
	if !ok {
		return
	}
	sh, err := h.c.Shell.Shell(r.Context())
	if err != nil || !validLabel(sh.TenantName) {
		h.c.Log.Warn("the shell could not be read", "reason", "shell")
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "This is unavailable right now.", true)
		return
	}
	var since *contracts.CommonV2Timestamp
	if sh.KillSwitchOn && sh.KillSince != nil {
		ts := stamp(*sh.KillSince)
		since = &ts
	}
	out := contracts.ConsoleSessionV1{
		HandoffsWaiting:  h.waiting(r.Context(), s.Role),
		SchemaVersion:    contracts.ConsoleSessionV1SchemaVersion10,
		Tenant:           contracts.ConsoleSessionV1Tenant{Name: contracts.ConsoleCommonV1Label(sh.TenantName), Synthetic: sh.Synthetic},
		SignedInAs:       "You",
		Role:             s.Role.Contract(),
		Screens:          s.Role.Screens(),
		Actions:          s.Role.ActionsFor(s.Permissions),
		AsOf:             stamp(h.c.Clock.Now()),
		KillSwitch:       contracts.ConsoleCommonV1KillSwitchView{On: sh.KillSwitchOn, Since: since, ScopedBrakes: sh.ScopedBrakes},
		Live:             contracts.ConsoleCommonV1LiveIntervals{HeartbeatIntervalSeconds: contracts.CommonV2PositiveInt(h.c.Heartbeat), RefreshIntervalSeconds: contracts.CommonV2PositiveInt(h.c.Refresh)},
		SessionExpiresAt: stamp(s.EndsAt),
	}
	if out.Actions == nil {
		out.Actions = []contracts.ConsoleCommonV1ActionKind{}
	}
	body, err := json.Marshal(out)
	if err != nil {
		h.problem(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "This is unavailable right now.", true)
		return
	}
	w.Header().Set(csrfHeader, s.CSRF)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// write checks everything a write needs beyond the session: the CSRF value, the console's own origin, a same-origin fetch and a JSON content type. The body is read up to a bound and returned.
func (h *handler) write(w http.ResponseWriter, r *http.Request, s session.Session) ([]byte, bool) {
	deny := func() ([]byte, bool) {
		h.problem(w, http.StatusForbidden, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "This is unavailable.", false)
		return nil, false
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(s.CSRF)) != 1 {
		return deny()
	}
	if o := r.Header.Get("Origin"); o == "" || o != h.c.Origin {
		return deny()
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return deny()
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return deny()
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWriteBody))
	if err != nil {
		h.problem(w, http.StatusRequestEntityTooLarge, contracts.ErrorsV3ErrorCodeINPUTINVALID, "This request is too large.", false)
		return nil, false
	}
	return body, true
}

func (h *handler) end(w http.ResponseWriter, r *http.Request) {
	s, token, ok := h.current(w, r)
	if !ok {
		return
	}
	if _, ok := h.write(w, r, s); !ok {
		return
	}
	h.c.Sessions.End(token)
	h.clearCookie(w, sessionCookieName, http.SameSiteStrictMode)
	w.WriteHeader(http.StatusNoContent)
}
