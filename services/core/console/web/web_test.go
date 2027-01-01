package web_test

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004; INV-12, INV-16, AGENT-13; A1905, A2021, A2022, A2028): the console's HTTP side. The cookie, the CSRF rules, the headers, the one
// answer for a wrong tenant, a wrong group and a missing item, the shell the page reads, and what the logs must not hold. SYNTHETIC throughout.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func cookieNamed(res *resp, name string) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

const sessionCookie = "__Host-noema_console"
const loginCookie = "__Host-noema_login"

func TestSigningInSetsOneStrictCookieAndSendsThePersonHome(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	res := b.signIn("ops-person")
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("callback answered %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	c := cookieNamed(res, sessionCookie)
	if c == nil {
		t.Fatal("no session cookie")
	}
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.MaxAge != int(absolute.Seconds()) {
		t.Errorf("cookie attributes: %+v", c)
	}
	if len(c.Value) != 43 {
		t.Errorf("cookie value length %d", len(c.Value))
	}
	// the login cookie is spent
	if lc := cookieNamed(res, loginCookie); lc == nil || lc.MaxAge >= 0 {
		t.Errorf("the login cookie is not cleared: %+v", lc)
	}
	for _, h := range []string{"Authorization", "X-Noema-CSRF"} {
		if res.Header.Get(h) != "" {
			t.Errorf("callback sets %s", h)
		}
	}
	if r.sessions.Len() != 1 {
		t.Errorf("%d sessions", r.sessions.Len())
	}
}

func TestTheLoginCookieIsShortLivedAndStrictlyScoped(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	res := b.get("/console/v1/login")
	c := cookieNamed(res, loginCookie)
	if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 120 {
		t.Fatalf("login cookie: %+v", c)
	}
	loc := res.Header.Get("Location")
	if !strings.HasPrefix(loc, r.idp.AuthorizeURL()+"?") {
		t.Fatalf("redirected to %s", loc)
	}
	if strings.Contains(loc, c.Value) {
		t.Error("the login cookie's value is in the redirect")
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the login redirect may be cached")
	}
}

func TestTheSessionAnswerIsTheContractAndHoldsNoSecret(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	res := b.signIn("ops-person")
	token := cookieNamed(res, sessionCookie).Value
	got := b.sessionJSON()
	if got.StatusCode != 200 {
		t.Fatalf("status %d: %s", got.StatusCode, got.Body)
	}
	var s contracts.ConsoleSessionV1
	if err := json.Unmarshal([]byte(got.Body), &s); err != nil {
		t.Fatalf("not console-session.v1: %v\n%s", err, got.Body)
	}
	if s.Tenant.Name != "Synthetic bench tenant" || !s.Tenant.Synthetic || s.Role != contracts.ConsoleCommonV1RoleOps || string(s.SignedInAs) != "You" {
		t.Errorf("shell: %+v", s)
	}
	if !sameStrings(screensOf(s), []string{"dashboard", "analytics", "capabilities", "handoffs", "actions", "health"}) {
		t.Errorf("screens %v", screensOf(s))
	}
	if len(s.Actions) != 4 {
		t.Errorf("actions %v", s.Actions)
	}
	if s.KillSwitch.On || s.KillSwitch.Since != nil || s.KillSwitch.ScopedBrakes != 0 {
		t.Errorf("kill switch %+v", s.KillSwitch)
	}
	if int(s.Live.HeartbeatIntervalSeconds) != 15 || int(s.Live.RefreshIntervalSeconds) != 10 {
		t.Errorf("live %+v", s.Live)
	}
	if string(s.AsOf) != "2026-12-24T09:00:00Z" || string(s.SessionExpiresAt) != "2026-12-24T10:00:00Z" {
		t.Errorf("times as_of=%s expires=%s", s.AsOf, s.SessionExpiresAt)
	}
	csrf := got.Header.Get("X-Noema-CSRF")
	if len(csrf) != 43 {
		t.Errorf("csrf header %q", csrf)
	}
	for _, secret := range []string{token, csrf, "usr_opsone", "noema-ops"} {
		if strings.Contains(got.Body, secret) {
			t.Errorf("the body carries %q", secret)
		}
	}
	if got.Header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(got.Header.Get("Content-Type"), "application/json") {
		t.Errorf("headers %v", got.Header)
	}
}

func screensOf(s contracts.ConsoleSessionV1) []string {
	var out []string
	for _, x := range s.Screens {
		out = append(out, string(x))
	}
	return out
}

func sameStrings(a, b []string) bool {
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, ",") == strings.Join(b, ",")
}

func TestEachRoleSeesItsOwnScreens(t *testing.T) {
	want := map[string][]string{
		"ops-person":      {"dashboard", "analytics", "capabilities", "handoffs", "actions", "health"},
		"approver-person": {"approvals", "actions"},
		"audit-person":    {"dashboard", "analytics", "capabilities", "approvals", "handoffs", "actions", "health"},
	}
	for person, screens := range want {
		r := newRig(t)
		b := r.browser()
		b.signIn(person)
		var s contracts.ConsoleSessionV1
		if err := json.Unmarshal([]byte(b.sessionJSON().Body), &s); err != nil {
			t.Fatal(err)
		}
		if !sameStrings(screensOf(s), screens) {
			t.Errorf("%s: %v", person, screensOf(s))
		}
		if person == "audit-person" && len(s.Actions) != 0 {
			t.Errorf("the auditor has actions %v", s.Actions)
		}
	}
}

// A2022 and the brief: a group that is not mapped gets nothing; so do a missing group claim, two roles, another tenant. All of them, and every other cause, are ONE answer.
func TestEveryRefusedSignInGivesTheSameAnswerAndNoSession(t *testing.T) {
	r := newRig(t)
	var answers []string
	for _, person := range []string{"wrong-group", "no-groups", "two-roles", "wrong-tenant"} {
		b := r.browser()
		res := b.signIn(person)
		answers = append(answers, fmt.Sprintf("%d %s %q cookie=%v", res.StatusCode, res.Header.Get("Location"), res.Body, cookieNamed(res, sessionCookie) != nil))
		if cookieNamed(res, sessionCookie) != nil {
			t.Errorf("%s: a session cookie was set", person)
		}
		if got := b.sessionJSON(); got.StatusCode != 401 {
			t.Errorf("%s: /session answered %d after a refused sign-in", person, got.StatusCode)
		}
	}
	for _, a := range answers[1:] {
		if a != answers[0] {
			t.Errorf("answers differ:\n%s\n%s", answers[0], a)
		}
	}
	if !strings.HasPrefix(answers[0], "303 /refused") {
		t.Errorf("a refused sign-in goes to /refused: %s", answers[0])
	}
	if r.sessions.Len() != 0 {
		t.Errorf("%d sessions after only refusals", r.sessions.Len())
	}
}

func TestACallbackWithoutOrWithAnotherBrowsersLoginCookieIsRefused(t *testing.T) {
	r := newRig(t)
	victim := r.browser()
	// the attacker signs in up to the redirect and keeps the callback address, which holds their code and their state
	attacker := r.browser()
	start := attacker.get("/console/v1/login")
	page := attacker.get(start.Header.Get("Location"))
	href := strings.ReplaceAll(pickRe.FindStringSubmatch(page.Body)[1], "&amp;", "&")
	callback := attacker.get(r.idp.Server.URL + href + "&person=ops-person").Header.Get("Location")
	// the victim's browser has no login cookie
	res := victim.get(callback)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/refused" || cookieNamed(res, sessionCookie) != nil {
		t.Errorf("a callback with no login cookie: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	// the victim has begun their own sign-in, so holds a login cookie, but the code and state belong to another sign-in (login CSRF)
	victim.get("/console/v1/login")
	res = victim.get(callback)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/refused" || cookieNamed(res, sessionCookie) != nil {
		t.Errorf("a callback of another browser's sign-in: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if r.sessions.Len() != 0 {
		t.Errorf("%d sessions", r.sessions.Len())
	}
}

func TestAReplayedCallbackIsRefused(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	start := b.get("/console/v1/login")
	page := b.get(start.Header.Get("Location"))
	href := strings.ReplaceAll(pickRe.FindStringSubmatch(page.Body)[1], "&amp;", "&")
	pick := b.get(r.idp.Server.URL + href + "&person=ops-person")
	callback := pick.Header.Get("Location")
	first := b.get(callback)
	if first.Header.Get("Location") != "/" {
		t.Fatalf("first callback: %s", first.Header.Get("Location"))
	}
	for i := 0; i < 3; i++ {
		again := b.get(callback)
		if again.Header.Get("Location") != "/refused" || cookieNamed(again, sessionCookie) != nil {
			t.Errorf("replay %d: %d %s", i, again.StatusCode, again.Header.Get("Location"))
		}
	}
	if r.sessions.Len() != 1 {
		t.Errorf("%d sessions", r.sessions.Len())
	}
}

func TestASecondSignInEndsTheSessionTheBrowserHeld(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	first := cookieNamed(b.signIn("ops-person"), sessionCookie).Value
	second := cookieNamed(b.signIn("audit-person"), sessionCookie).Value
	if first == second {
		t.Fatal("the session value was reused (session fixation)")
	}
	if _, ok := r.sessions.Lookup(first); ok {
		t.Error("the earlier session is still alive")
	}
	if _, ok := r.sessions.Lookup(second); !ok {
		t.Error("the new session is not alive")
	}
}

func TestNoSessionAnExpiredAndAForgedCookieAreOneAnswer(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	none := b.sessionJSON()
	if none.StatusCode != 401 {
		t.Fatalf("no session: %d", none.StatusCode)
	}
	forged := r.browser().do("GET", "/console/v1/session", map[string]string{"Cookie": sessionCookie + "=" + strings.Repeat("A", 43)}, "")
	b.signIn("ops-person")
	if b.sessionJSON().StatusCode != 200 {
		t.Fatal("not signed in")
	}
	r.clk.Add(idle + time.Second)
	idleEnd := b.sessionJSON()
	b.signIn("ops-person")
	for i := 0; i < 7; i++ { // keep it busy for 63 minutes: idle never ends it, the absolute length does
		r.clk.Add(9 * time.Minute)
		b.sessionJSON()
	}
	absoluteEnd := b.sessionJSON()
	for name, res := range map[string]*resp{"forged": forged, "idle": idleEnd, "absolute": absoluteEnd} {
		if res.StatusCode != 401 || norm(res.Body) != norm(none.Body) {
			t.Errorf("%s: %d %q differs from the answer with no session %q", name, res.StatusCode, res.Body, none.Body)
		}
	}
}

func TestAnExpiredSessionCookieIsClearedAndTheSessionIsGone(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	r.clk.Add(idle + time.Second)
	res := b.sessionJSON()
	c := cookieNamed(res, sessionCookie)
	if c == nil || c.MaxAge >= 0 {
		t.Errorf("an expired session's cookie is not cleared: %+v", c)
	}
	if r.sessions.Len() != 0 {
		t.Errorf("%d sessions kept", r.sessions.Len())
	}
}

// design note 7.3: a role a route does not list, a foreign item and a missing item are one 404. Anything not in the table is 404 too, with the same body.
func TestEveryUnknownRouteAndMethodIsOneNotFound(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("approver-person")
	ref := b.get("/console/v1/nothing-here")
	if ref.StatusCode != 404 || !strings.Contains(ref.Body, "NOT_FOUND_OR_NOT_AUTHORIZED") {
		t.Fatalf("reference 404: %d %s", ref.StatusCode, ref.Body)
	}
	for _, c := range []struct{ m, p string }{
		{"POST", "/console/v1/session"}, {"PUT", "/console/v1/session"}, {"DELETE", "/console/v1/session"}, {"GET", "/console/v1/session/end"}, {"POST", "/console/v1/login"},
		{"GET", "/console/v1/handoffs"}, {"GET", "/console/v1/capabilities"}, {"POST", "/console/v1/actions"}, {"GET", "/console/v1/events"}, {"GET", "/console/v1/dashboard"},
		{"GET", "/console/v1/actions/case_x"}, {"GET", "/console/"}, {"GET", "/console"}, {"GET", "/console/v2/session"}, {"GET", "/console/v1/session/"}, {"GET", "/console/v1/SESSION"},
		{"GET", "/.env"}, {"GET", "/../etc/passwd"}, {"GET", "/%2e%2e/%2e%2e/etc/passwd"}, {"GET", "//console/v1/session"}, {"GET", "/app.js/"}, {"GET", "/app.js%00"}, {"GET", "/index.html/x"},
		{"GET", "/static/../app.js"}, {"PATCH", "/"}, {"OPTIONS", "/console/v1/session"}, {"TRACE", "/"},
	} {
		res := b.do(c.m, c.p, nil, "")
		if res.StatusCode != 404 || norm(res.Body) != norm(ref.Body) {
			t.Errorf("%s %s: %d %q (want the one 404)", c.m, c.p, res.StatusCode, res.Body)
		}
	}
}

func TestOnlyTheBundleAndTheScreenPathsAreServedWithoutASession(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	for _, p := range []string{"/", "/index.html", "/app.js", "/tokens.css", "/refused", "/dashboard", "/analytics", "/capabilities", "/approvals", "/handoffs", "/actions", "/health"} {
		res := b.get(p)
		if res.StatusCode != 200 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
	if res := b.get("/healthz"); res.StatusCode != 200 || !strings.Contains(res.Body, `"status":"ok"`) {
		t.Errorf("healthz: %d %s", res.StatusCode, res.Body)
	}
	if res := b.get("/app.js"); !strings.Contains(res.Header.Get("Content-Type"), "javascript") || res.Body != "export {}" {
		t.Errorf("app.js: %s %q", res.Header.Get("Content-Type"), res.Body)
	}
	if res := b.get("/tokens.css"); !strings.Contains(res.Header.Get("Content-Type"), "text/css") {
		t.Errorf("tokens.css: %s", res.Header.Get("Content-Type"))
	}
	if res := b.get("/dashboard"); !strings.Contains(res.Body, "<title>Decurrent console</title>") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Errorf("/dashboard is not the page: %q", res.Body)
	}
}

const wantCSP = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func TestEveryAnswerCarriesTheStrictHeadersAndNoCORS(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	signed := b.signIn("ops-person")
	for name, res := range map[string]*resp{
		"page": b.get("/"), "asset": b.get("/app.js"), "session": b.sessionJSON(), "404": b.get("/nope"), "login redirect": r.browser().get("/console/v1/login"),
		"callback": signed, "401": r.browser().sessionJSON(), "healthz": b.get("/healthz"),
		"foreign origin": b.do("GET", "/console/v1/session", map[string]string{"Origin": "https://evil.example.invalid"}, ""),
		"options":        b.do("OPTIONS", "/console/v1/session", map[string]string{"Origin": "https://evil.example.invalid", "Access-Control-Request-Method": "POST"}, ""),
	} {
		h := res.Header
		if h.Get("Content-Security-Policy") != wantCSP {
			t.Errorf("%s: CSP %q", name, h.Get("Content-Security-Policy"))
		}
		for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin", "X-Frame-Options": "DENY"} {
			if h.Get(k) != v {
				t.Errorf("%s: %s = %q", name, k, h.Get(k))
			}
		}
		if h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q", name, h.Get("Cache-Control"))
		}
		if !strings.Contains(h.Get("Strict-Transport-Security"), "max-age=") {
			t.Errorf("%s: no HSTS", name)
		}
		if !strings.Contains(h.Get("Permissions-Policy"), "camera=()") {
			t.Errorf("%s: Permissions-Policy %q", name, h.Get("Permissions-Policy"))
		}
		for k := range h {
			if strings.HasPrefix(strings.ToLower(k), "access-control-") {
				t.Errorf("%s: CORS header %s", name, k)
			}
		}
		if h.Get("Server") != "" || h.Get("X-Powered-By") != "" {
			t.Errorf("%s: a server banner %q", name, h.Get("Server"))
		}
	}
}

func TestAWriteNeedsTheSessionCSRFOriginAndFetchSite(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	csrf := b.sessionJSON().Header.Get("X-Noema-CSRF")
	good := map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, c := range good {
			m[a] = c
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for name, hdr := range map[string]map[string]string{
		"no csrf header":         with("X-Noema-CSRF", ""),
		"wrong csrf":             with("X-Noema-CSRF", strings.Repeat("A", 43)),
		"csrf of a prefix":       with("X-Noema-CSRF", csrf[:20]),
		"no origin":              with("Origin", ""),
		"another origin":         with("Origin", "https://evil.example.invalid"),
		"origin null":            with("Origin", "null"),
		"cross-site fetch":       with("Sec-Fetch-Site", "cross-site"),
		"same-site fetch":        with("Sec-Fetch-Site", "same-site"),
		"form content type":      with("Content-Type", "application/x-www-form-urlencoded"),
		"text content type":      with("Content-Type", "text/plain"),
		"no content type":        with("Content-Type", ""),
		"csrf of another person": with("X-Noema-CSRF", r.otherCSRF(t)),
	} {
		res := b.do("POST", "/console/v1/session/end", hdr, "{}")
		if res.StatusCode != 403 {
			t.Errorf("%s: %d, want 403", name, res.StatusCode)
		}
		if b.sessionJSON().StatusCode != 200 {
			t.Fatalf("%s: the refused write ended the session", name)
		}
	}
	// the CSRF header does not stand in for the cookie
	noCookie := r.browser().do("POST", "/console/v1/session/end", good, "{}")
	if noCookie.StatusCode != 401 {
		t.Errorf("no cookie: %d", noCookie.StatusCode)
	}
	// the right write ends it and clears the cookie
	ok := b.do("POST", "/console/v1/session/end", good, "{}")
	if ok.StatusCode != 204 {
		t.Fatalf("session end: %d %s", ok.StatusCode, ok.Body)
	}
	if c := cookieNamed(ok, sessionCookie); c == nil || c.MaxAge >= 0 {
		t.Errorf("the cookie is not cleared: %+v", c)
	}
	if r.sessions.Len() != 1 { // the one of the other person, made to get a CSRF value that is not this person's
		t.Errorf("%d sessions held, want only the other person's", r.sessions.Len())
	}
	if b.sessionJSON().StatusCode != 401 {
		t.Error("the old cookie still signs in")
	}
}

func (r *rig) otherCSRF(t *testing.T) string {
	o := r.browser()
	o.signIn("audit-person")
	return o.sessionJSON().Header.Get("X-Noema-CSRF")
}

func TestAWriteBodyIsBounded(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	csrf := b.sessionJSON().Header.Get("X-Noema-CSRF")
	res := b.do("POST", "/console/v1/session/end", map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}, strings.Repeat("a", 70000))
	if res.StatusCode != 413 && res.StatusCode != 400 {
		t.Errorf("an oversize body answered %d", res.StatusCode)
	}
}

func TestTheShellFollowsTheStoredSwitchAndFailsClosed(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	since := time.Date(2026, 12, 24, 8, 30, 0, 0, time.UTC)
	r.shell.set(read.Shell{TenantName: "Synthetic bench tenant", Synthetic: true, KillSwitchOn: true, KillSince: &since, ScopedBrakes: 2}, nil)
	var s contracts.ConsoleSessionV1
	if err := json.Unmarshal([]byte(b.sessionJSON().Body), &s); err != nil {
		t.Fatal(err)
	}
	if !s.KillSwitch.On || s.KillSwitch.Since == nil || string(*s.KillSwitch.Since) != "2026-12-24T08:30:00Z" || s.KillSwitch.ScopedBrakes != 2 {
		t.Errorf("kill switch %+v", s.KillSwitch)
	}
	// a real tenant: not synthetic
	r.shell.set(read.Shell{TenantName: "Synthetic bench tenant", Synthetic: false}, nil)
	_ = json.Unmarshal([]byte(b.sessionJSON().Body), &s)
	if s.Tenant.Synthetic {
		t.Error("a non-synthetic tenant shows the SYNTHETIC badge")
	}
	// the source fails: one unavailable answer, no detail, and no stale value
	r.shell.set(read.Shell{}, fmt.Errorf("pq: password authentication failed for user console_read__ten_bench1 host=db.internal"))
	res := b.sessionJSON()
	if res.StatusCode != 503 || strings.Contains(res.Body, "pq:") || strings.Contains(res.Body, "console_read") || strings.Contains(res.Body, "Synthetic bench tenant") {
		t.Errorf("a failing source: %d %s", res.StatusCode, res.Body)
	}
	if strings.Contains(r.logs.String(), "password authentication") {
		t.Errorf("the log holds the driver's text: %s", r.logs.String())
	}
}

// The contract's Label and the page's rules: a name with a run of five digits, an empty or an overlong name is never shown.
func TestATenantNameThatBreaksTheContractIsNotShown(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("ops-person")
	for _, name := range []string{"", "Account 12345 tenant", strings.Repeat("n", 81), "Bench\x00tenant", "<script>x</script>" + strings.Repeat("n", 70)} {
		r.shell.set(read.Shell{TenantName: name, Synthetic: true}, nil)
		res := b.sessionJSON()
		if name == "<script>x</script>"+strings.Repeat("n", 70) {
			// printable and within 80 characters? 18+70 = 88: too long
			if res.StatusCode != 503 {
				t.Errorf("%q: %d", name, res.StatusCode)
			}
			continue
		}
		if res.StatusCode != 503 {
			t.Errorf("%q: %d %s", name, res.StatusCode, res.Body)
		}
	}
}

func TestLogsHoldNoSecretAndNoPersonalIdentifier(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	signed := b.signIn("ops-person")
	token := cookieNamed(signed, sessionCookie).Value
	csrf := b.sessionJSON().Header.Get("X-Noema-CSRF")
	start := r.browser().get("/console/v1/login")
	loc := start.Header.Get("Location")
	for _, bad := range []string{"wrong-group", "wrong-tenant"} {
		r.browser().signIn(bad)
	}
	logs := r.logs.String()
	if logs == "" {
		t.Fatal("nothing is logged: a refused sign-in must leave a reason")
	}
	for _, secret := range []string{token, csrf, "usr_opsone", "usr_nogrp1", "usr_wrongt", "synthetic-client-secret", "synthetic-access-token", "id_token", "code_verifier", "noema-ops", loginCookie + "=", sessionCookie + "="} {
		if strings.Contains(logs, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
	u := loc[strings.Index(loc, "?")+1:]
	for _, part := range strings.Split(u, "&") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 && (kv[0] == "state" || kv[0] == "nonce" || kv[0] == "code_challenge") && strings.Contains(logs, kv[1]) {
			t.Errorf("the log holds the %s of a sign-in", kv[0])
		}
	}
	if !strings.Contains(logs, "reason=") {
		t.Error("a refusal is logged without a reason word")
	}
}

func TestManyBrowsersSignInAtOnce(t *testing.T) {
	r := newRig(t)
	people := []string{"ops-person", "approver-person", "audit-person", "wrong-group"}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b := r.browser()
			res := b.signIn(people[i%4])
			if cookieNamed(res, sessionCookie) != nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if ok != 18 {
		t.Errorf("%d signed in, want 18 (6 refused)", ok)
	}
	if n := r.sessions.Len(); n != 6 { // three people, each held to two sessions (the per-person bound of the rig)
		t.Errorf("%d sessions held, want 6", n)
	}
}

func TestTheServerRefusesToStartWithoutWhatItNeeds(t *testing.T) {
	r := newRig(t)
	_ = r
	if _, err := webNewEmpty(); err == nil {
		t.Fatal("web.New accepted an empty configuration")
	}
}

var corrRe = regexp.MustCompile(`"correlation_id":"corr_[0-9A-Za-z]+"`)

// norm hides the correlation id, the one part of an error body that differs between two answers by design (errors.v3 requires it).
func norm(body string) string { return corrRe.ReplaceAllString(body, `"correlation_id":"corr_X"`) }

// A page left open polls /session with the background header; that poll is not use, so an unattended console ends at the idle length like any other session. A request without the header is use.
func TestABackgroundPollDoesNotKeepASessionAlive(t *testing.T) {
	r := newRig(t)
	poll := map[string]string{"X-Noema-Background": "poll"}
	b := r.browser()
	b.signIn("ops-person")
	r.clk.Add(9 * time.Minute)
	if res := b.do("GET", "/console/v1/session", poll, ""); res.StatusCode != 200 {
		t.Fatalf("a poll inside the idle length: %d", res.StatusCode)
	}
	r.clk.Add(2 * time.Minute)
	if res := b.do("GET", "/console/v1/session", poll, ""); res.StatusCode != 401 {
		t.Fatalf("a poll kept the session alive: %d", res.StatusCode)
	}
	// without the header the same request is use and slides the end
	c := r.browser()
	c.signIn("ops-person")
	r.clk.Add(9 * time.Minute)
	if res := c.sessionJSON(); res.StatusCode != 200 {
		t.Fatal("no session")
	}
	r.clk.Add(9 * time.Minute)
	if res := c.sessionJSON(); res.StatusCode != 200 {
		t.Fatalf("a request that is use did not slide the idle end: %d", res.StatusCode)
	}
}
