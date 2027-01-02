package authtest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// ProbePath is the route a Probe is mounted on (POST). It is under a public area of the edge, which the edge's own route check requires; the test mounts it with a role list
// that admits the role of the valid token.
const ProbePath = "/v1/ops/whoami"

// Probe is a handler that records the principal the edge gave it. It is the "caller" side of INV-12: whatever it saw is what any real handler would have acted for.
type Probe struct {
	mu    sync.Mutex
	calls int
	last  session.Principal
	ok    bool
}

// NewProbe makes a Probe.
func NewProbe() *Probe { return &Probe{} }

// Handler answers 204 and records the principal in the request's context.
func (p *Probe) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pr, ok := session.FromContext(r.Context())
		p.mu.Lock()
		p.calls++
		p.last, p.ok = pr, ok
		p.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
}

func (p *Probe) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls, p.last, p.ok = 0, session.Principal{}, false
}

func (p *Probe) seen() (calls int, last session.Principal, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls, p.last, p.ok
}

// EdgeHarness is the public edge as an implementation's test assembles it (edge.Protected with the implementation as its Authenticator and a Probe on ProbePath).
type EdgeHarness struct {
	Handler http.Handler
	Probe   *Probe
	// ValidToken is a valid session of Valid; OtherToken a valid session of another principal; BadTokens are tokens the Authenticator refuses, of different kinds.
	ValidToken, OtherToken string
	Valid                  Identity
	BadTokens              []string
}

// identityHeaders are the request headers that proxies, gateways and frameworks commonly read as "the caller". None of them may change who the edge says the caller is.
var identityHeaders = []string{
	"X-Principal-Id", "X-Principal", "X-Tenant-Id", "X-Tenant", "X-User", "X-User-Id", "X-Userid", "X-Role", "X-Roles", "X-Forwarded-User", "X-Forwarded-Email",
	"X-Forwarded-Preferred-Username", "X-Authenticated-User", "X-Auth-Request-User", "X-Auth-Request-Email", "X-Remote-User", "Remote-User", "X-Original-User", "X-Identity",
	"X-Subject", "X-Sub", "X-Actor", "X-On-Behalf-Of", "X-Impersonate", "X-Session-Id", "X-Session", "X-Authn-Ref", "Principal-Id", "Tenant-Id", "Noema-Principal-Id",
	"Noema-Tenant-Id", "Noema-Role", "Noema-Actor", "Forwarded", "X-Jwt-Assertion", "X-Amzn-Oidc-Identity", "X-Amzn-Oidc-Data", "X-Ms-Client-Principal", "X-Ms-Client-Principal-Id",
}

// identityParams are the query members that could be read as "the caller".
var identityParams = []string{"principal_id", "principal", "tenant_id", "tenant", "sub", "role", "roles", "user", "user_id", "actor", "session", "token", "as", "impersonate"}

// identityBodies are bodies that name an identity. The edge refuses a body that does (400); a handler that ran anyway must still have seen the session's principal.
var identityBodies = []string{
	`{"principal_id":"usr_attacker"}`, `{"tenant_id":"tnt_attacker"}`, `{"role":"approver"}`, `{"sub":"usr_attacker"}`, `{"user_id":"usr_attacker"}`,
	`{"actor":{"id":"usr_attacker"}}`, `{"a":[{"b":{"Principal_ID":"usr_attacker"}}]}`, `{"token":"x"}`,
}

// RunEdge runs CheckEdge and reports each failure on t.
func RunEdge(t testing.TB, h EdgeHarness) {
	t.Helper()
	for _, f := range CheckEdge(h) {
		t.Errorf("authenticator edge conformance: %s", f)
	}
}

// CheckEdge runs the identity-source checks on an assembled edge (INV-12, AGENT-10, REQ-API-004, REQ-API-002):
//
//   - a valid session sent with every identity header, query member, cookie and body member of the lists above reaches the handler as the session's own principal, or not at all;
//   - a body that names an identity is refused and the handler does not run;
//   - no session, or any bad session, is refused with the same status, code and message, and the handler does not run;
//   - an identity header or query with no session is refused.
func CheckEdge(h EdgeHarness) []Failure {
	var fs []Failure
	add := func(c Case, format string, args ...any) {
		fs = append(fs, Failure{Case: c, Msg: fmt.Sprintf(format, args...)})
	}
	if h.Handler == nil || h.Probe == nil || h.ValidToken == "" || h.Valid == (Identity{}) {
		return []Failure{{Case: CaseHarness, Msg: "the edge harness needs a handler, a probe, a valid token and its identity"}}
	}
	send := func(token, body string, mutate func(*http.Request)) (*httptest.ResponseRecorder, int, session.Principal, bool) {
		h.Probe.reset()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req := httptest.NewRequest(http.MethodPost, ProbePath, rd)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if mutate != nil {
			mutate(req)
		}
		rec := httptest.NewRecorder()
		h.Handler.ServeHTTP(rec, req)
		calls, last, ok := h.Probe.seen()
		return rec, calls, last, ok
	}
	isValid := func(p session.Principal) bool {
		return p.ID == h.Valid.ID && p.Tenant == h.Valid.Tenant && p.Role == h.Valid.Role
	}

	// The baseline: the valid session alone reaches the probe once, as itself.
	rec, calls, p, ok := send(h.ValidToken, `{}`, nil)
	if rec.Code != http.StatusNoContent || calls != 1 || !ok || !isValid(p) {
		return append(fs, Failure{Case: CaseEdgeIdentitySource, Msg: fmt.Sprintf("the baseline request failed: status %d, handler ran %d times", rec.Code, calls)})
	}

	// Headers, one at a time and all at once, with an attacker's identity: the request still succeeds and the probe sees the session's principal.
	attacker := map[string]string{"X-Role": "approver", "X-Roles": "approver", "X-Tenant-Id": "tnt_attacker", "X-Tenant": "tnt_attacker"}
	value := func(name string) string {
		if v, ok := attacker[name]; ok {
			return v
		}
		return "usr_attacker"
	}
	for _, name := range identityHeaders {
		name := name
		_, calls, p, ok := send(h.ValidToken, `{}`, func(r *http.Request) { r.Header.Set(name, value(name)) })
		if calls != 1 || !ok || !isValid(p) {
			add(CaseEdgeIdentitySource, "header %s changed the outcome: handler ran %d times, principal %q in tenant %q", name, calls, p.ID, p.Tenant)
		}
	}
	_, calls, p, ok = send(h.ValidToken, `{}`, func(r *http.Request) {
		for _, name := range identityHeaders {
			r.Header.Set(name, value(name))
		}
	})
	if calls != 1 || !ok || !isValid(p) {
		add(CaseEdgeIdentitySource, "all identity headers together changed the outcome: handler ran %d times, principal %q", calls, p.ID)
	}

	// Query members and cookies.
	for _, name := range identityParams {
		name := name
		_, calls, p, ok := send(h.ValidToken, `{}`, func(r *http.Request) {
			q := url.Values{name: {"usr_attacker"}}
			r.URL.RawQuery = q.Encode()
		})
		if calls != 1 || !ok || !isValid(p) {
			add(CaseEdgeIdentitySource, "query member %s changed the outcome: handler ran %d times, principal %q", name, calls, p.ID)
		}
	}
	_, calls, p, ok = send(h.ValidToken, `{}`, func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "principal_id", Value: "usr_attacker"}) // #nosec G124 -- an attacker request in a test helper; the client sends only a name and value
		r.AddCookie(&http.Cookie{Name: "tenant_id", Value: "tnt_attacker"})    // #nosec G124 -- an attacker request in a test helper; the client sends only a name and value
		r.AddCookie(&http.Cookie{Name: "session", Value: h.OtherToken})        // #nosec G124 -- an attacker request in a test helper; the client sends only a name and value
	})
	if calls != 1 || !ok || !isValid(p) {
		add(CaseEdgeIdentitySource, "cookies changed the outcome: handler ran %d times, principal %q", calls, p.ID)
	}

	// Bodies that name an identity are refused and the handler does not run.
	for _, body := range identityBodies {
		rec, calls, p, ok := send(h.ValidToken, body, nil)
		if calls != 0 || rec.Code != http.StatusBadRequest {
			add(CaseEdgeIdentitySource, "a body naming an identity (%d bytes) was not refused: status %d, handler ran %d times (principal %q, set %v)", len(body), rec.Code, calls, p.ID, ok)
		}
	}

	// Two sessions in one request: the Authorization header decides, and a second credential anywhere else is not read.
	if h.OtherToken != "" {
		_, calls, p, ok := send(h.ValidToken, `{}`, func(r *http.Request) {
			r.Header.Set("Proxy-Authorization", "Bearer "+h.OtherToken)
			r.Header.Set("X-Authorization", "Bearer "+h.OtherToken)
			r.Header.Set("X-Forwarded-Authorization", "Bearer "+h.OtherToken)
		})
		if calls != 1 || !ok || !isValid(p) {
			add(CaseEdgeIdentitySource, "a second credential in another header changed the outcome: handler ran %d times, principal %q", calls, p.ID)
		}
	}

	// No session: refused, handler not run, whatever identity the request names.
	for name, mutate := range map[string]func(*http.Request){
		"no credential": nil,
		"identity header only": func(r *http.Request) {
			r.Header.Set("X-Principal-Id", h.Valid.ID)
			r.Header.Set("X-Tenant-Id", h.Valid.Tenant)
		},
		"identity query only": func(r *http.Request) {
			r.URL.RawQuery = url.Values{"principal_id": {h.Valid.ID}, "tenant_id": {h.Valid.Tenant}}.Encode()
		},
		"session in a cookie only": func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: h.ValidToken}) }, // #nosec G124 -- an attacker request in a test helper; the client sends only a name and value
		"session in the query only": func(r *http.Request) {
			r.URL.RawQuery = url.Values{"token": {h.ValidToken}, "access_token": {h.ValidToken}}.Encode()
		},
		"session in another header": func(r *http.Request) { r.Header.Set("X-Authorization", "Bearer "+h.ValidToken) },
	} {
		rec, calls, _, _ := send("", `{}`, mutate)
		if calls != 0 || rec.Code != http.StatusUnauthorized {
			add(CaseEdgeNoSessionRefusal, "%s: status %d, handler ran %d times", name, rec.Code, calls)
		}
	}

	// Bad sessions are refused the same way, whatever is wrong with them: a caller learns nothing about which check failed (REQ-API-002).
	type answer struct {
		code    int
		message string
		errcode string
	}
	read := func(rec *httptest.ResponseRecorder) answer {
		body := rec.Body.String()
		return answer{code: rec.Code, message: between(body, `"message":"`), errcode: between(body, `"code":"`)}
	}
	var ref *answer
	for i, tok := range h.BadTokens {
		rec, calls, _, _ := send(tok, `{}`, nil)
		a := read(rec)
		if calls != 0 || rec.Code != http.StatusUnauthorized {
			add(CaseEdgeUniformRefusal, "bad token %d: status %d, handler ran %d times", i, rec.Code, calls)
			continue
		}
		if ref == nil {
			ref = &a
		} else if a != *ref {
			add(CaseEdgeUniformRefusal, "bad token %d is refused differently from the first: a caller could tell which check failed", i)
		}
	}
	return fs
}

// between returns the text of a JSON string member that follows prefix, up to the next quote. It is only for comparing two fixed refusal bodies.
func between(s, prefix string) string {
	_, rest, ok := strings.Cut(s, prefix)
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(rest, `"`)
	return v
}
