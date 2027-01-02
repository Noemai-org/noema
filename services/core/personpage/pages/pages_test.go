package pages_test

// PGE-02 (REQ-PGE-003, REQ-PGE-004; design v3.4 sections 8.3A to 8.3D, 8.6; tests E52 to E57 at the route, and the route tests E5, E8, E10, E19, E26 and E27 of the person's pages). The pages of the
// connect flow and of My agents, under the person origin. Identity comes only from the authenticated session (INV-12); every page is never framed, never cached and carries no agent text as markup.
// The ports are the caller's; this file's fakes stand for the enterprise's sign-in and stores, and the connect flow is the real one. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
)

var t0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

const origin = "https://me.example.test"

type world struct {
	words         func(string) (string, bool)
	mu            sync.Mutex
	records       map[string][]string
	invites       map[string]*connect.Invitation
	conns         []connection.Connection
	events        []connect.Event
	ceiling       []string
	pending       map[string]connect.Consent
	n             int
	session       *pages.Session
	device        bool
	keyOwner      map[string]string
	publisher     string
	acts          []string
	clients       []string
	returned      []string
	operatorCalls int
}

func (w *world) Lookup(_ context.Context, _, subject string) ([]string, error) {
	return w.records[subject], nil
}
func (w *world) KeyOwner(_ context.Context, key string) (string, bool, error) {
	p, ok := w.keyOwner[key]
	return p, ok, nil
}
func (w *world) Invitation(_ context.Context, d string) (*connect.Invitation, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.invites[d], nil
}
func (w *world) CountMismatch(_ context.Context, d string) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.invites[d].Mismatches++
	return w.invites[d].Mismatches, nil
}
func (w *world) Commit(_ context.Context, ev connect.Event, c connection.Connection, d, key string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, ev)
	w.conns = append(w.conns, c)
	w.keyOwner[key] = c.Person
	if i := w.invites[d]; i != nil {
		i.State = connect.InvitationConsumed
	}
	return nil
}
func (w *world) Append(_ context.Context, ev connect.Event) error {
	w.events = append(w.events, ev)
	return nil
}

func (w *world) Put(_ context.Context, c connect.Consent) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.n++
	tok := "tok_" + strings.Repeat("a", 20) + string(rune('a'+w.n))
	w.pending[tok] = c
	return tok, nil
}
func (w *world) Take(_ context.Context, tok string) (connect.Consent, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	c, ok := w.pending[tok]
	delete(w.pending, tok)
	return c, ok, nil
}

func (w *world) Resolve(_ context.Context, _, request, client string) (connect.Agent, connection.Offer, string, error) {
	w.clients = append(w.clients, client)
	if request != "req_ok" {
		return connect.Agent{}, connection.Offer{}, "", errors.New("unknown request")
	}
	return connect.Agent{ID: "agt_1", Key: "key_1", Publisher: w.publisher, Deployment: "dep_1"},
		connection.Offer{Look: []string{"work.look.status"}, Change: []string{"work.change.update"}, Sensitive: []string{"work.sensitive.details"}}, "policy@1.0", nil
}
func (w *world) EnterpriseName(context.Context, string) string { return "Example Bank" }
func (w *world) Connections(_ context.Context, _, subject string) ([]pages.Card, error) {
	var out []pages.Card
	rs := w.records[subject]
	for _, c := range w.conns {
		if len(rs) == 1 && c.Person == rs[0] {
			out = append(out, pages.Card{Ref: c.Ref, Agent: "Helper", Publisher: "Acme", State: string(c.State), Look: c.Grants.Look, Change: c.Grants.Change})
		}
	}
	return out, nil
}
func (w *world) OperatorList(context.Context, string) ([]pages.Card, error) {
	w.operatorCalls++
	return []pages.Card{{Ref: "work.connection:op", Agent: "Helper", Publisher: "Acme", State: "active"}}, nil
}

func (w *world) Finish(_ context.Context, c connect.Consent, conn connection.Connection) (string, error) {
	w.returned = append(w.returned, c.RequestRef+"|"+conn.Ref)
	return "https://agent.example.test/return?code=c1&state=s1", nil
}

func (w *world) Change(_ context.Context, s pages.Session, ref, action string) (string, error) {
	w.acts = append(w.acts, s.Subject+" "+action+" "+ref)
	return "Done.", nil
}

func newWorld() *world {
	return &world{records: map[string][]string{"sub_a": {"rec_a"}, "sub_b": {"rec_b"}}, invites: map[string]*connect.Invitation{}, keyOwner: map[string]string{}, pending: map[string]connect.Consent{},
		ceiling: []string{"work.look.status", "work.change.update", "work.sensitive.details"}, session: &pages.Session{Tenant: "ten_1", Subject: "sub_a", Strong: false}, publisher: "Acme Agents"}
}

func (w *world) flowFor() *connect.Flow {
	return connect.New(connect.Config{MismatchAlertCount: 3, ConsentFreshness: 15 * time.Minute}, connect.Ports{Records: w, Keys: w, Invites: w, Store: w, Record: w,
		Vet:      func(connect.Agent) error { return nil },
		Ceilings: func(string) connection.Ceiling { return connection.Ceiling{Allowed: w.ceiling} },
		Device:   func(string) bool { return w.device }})
}

func (w *world) handler(t *testing.T) http.Handler {
	t.Helper()
	flow := w.flowFor()
	h, err := pages.Handler(pages.Config{Origin: origin}, pages.Ports{Flow: flow, Agents: w, Directory: w, Pending: w, Changes: w, Finish: w.Finish,
		Session: func(*http.Request) (pages.Session, bool) { s := w.session; return derefOr(s), s != nil },
		SignIn: func(tenant, back string) string {
			return "https://signin.example.test/?t=" + url.QueryEscape(tenant) + "&back=" + url.QueryEscape(back)
		},
		StrongSignIn: func(back string) string { return "https://signin.example.test/strong?back=" + url.QueryEscape(back) },
		Device:       func(string) bool { return w.device },
		Words:        w.words,
		Now:          func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func derefOr(s *pages.Session) pages.Session {
	if s == nil {
		return pages.Session{}
	}
	return *s
}

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", origin+target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
func post(h http.Handler, target string, form url.Values, originHeader string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", origin+target, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if originHeader != "" {
		r.Header.Set("Origin", originHeader)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

var tokenRe = regexp.MustCompile(`name="token" value="([^"]+)"`)

func consentPage(t *testing.T, w *world, h http.Handler) (string, string) {
	t.Helper()
	rec := get(h, "/connect/start?request=req_ok")
	if rec.Code != 200 {
		t.Fatalf("consent page: %d %s", rec.Code, rec.Body.String())
	}
	m := tokenRe.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatal("no token in the consent page")
	}
	return m[1], rec.Body.String()
}

// REQ-SEC-003: every page is never framed and never cached, and reaches no other origin.
func TestEveryPageIsNeverFramedNeverCachedAndLoadsNothingElse(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	for _, target := range []string{"/connect/start?request=req_ok", "/me/agents", "/connect/invitation/nope"} {
		rec := get(h, target)
		csp := rec.Header().Get("Content-Security-Policy")
		for _, want := range []string{"frame-ancestors 'none'", "default-src 'none'", "form-action 'self'", "base-uri 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: the policy %q lacks %q", target, csp, want)
			}
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: headers %v", target, rec.Header())
		}
	}
}

// INV-12, E52: identity comes only from the authenticated session. With none, the page sends the person to the enterprise's own sign-in; a record or person in the query is never read.
func TestWithNoSessionThePersonIsSentToTheEnterpriseSignIn(t *testing.T) {
	w := newWorld()
	w.session = nil
	rec := get(w.handler(t), "/connect/start?request=req_ok&person=sub_b&record=rec_b")
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "https://signin.example.test/") {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	if strings.Contains(rec.Header().Get("Location"), "sub_b") || strings.Contains(rec.Header().Get("Location"), "rec_b") {
		t.Fatal("a person or a record from the query reached the sign-in")
	}
}

// E52: zero or several matching records refuse; the person cannot choose and the agent cannot supply one.
func TestZeroOrSeveralRecordsRefuseAndNothingIsOffered(t *testing.T) {
	for name, recs := range map[string][]string{"none": nil, "several": {"rec_a", "rec_b"}} {
		w := newWorld()
		w.records["sub_a"] = recs
		rec := get(w.handler(t), "/connect/start?request=req_ok")
		body := rec.Body.String()
		if strings.Contains(body, `name="token"`) || !strings.Contains(body, "Nothing was connected") {
			t.Errorf("%s: %d %s", name, rec.Code, body)
		}
		if strings.Contains(body, "rec_") {
			t.Errorf("%s: the page names a record", name)
		}
	}
}

// 8.3A consent screen: all three groups off, nothing preselected, two equal buttons, no countdown, no code, no key or hash text, agent text is data, the word of the product and the sandbox
// never appear (the Brand part is the enterprise's).
func TestTheConsentScreenSwitchesNothingOnAndShowsNoHiddenText(t *testing.T) {
	w := newWorld()
	w.publisher = `<script>alert(1)</script> Acme`
	_, body := consentPage(t, w, w.handler(t))
	for _, bad := range []string{"checked", "autofocus", "selected", "<script>", "countdown", "seconds", "expires in", "key_1", "sha256", "Noema", "synthetic", "ticket", "complaint", "queue", "cust" + "omer"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(bad)) {
			t.Errorf("the consent screen contains %q", bad)
		}
	}
	if regexp.MustCompile(`[0-9]{5}`).MatchString(body) {
		t.Error("a run of five digits on a screen")
	}
	for _, want := range []string{"Decurrent", "Connect this agent", "Decline", `name="look"`, `name="change"`, `name="sensitive"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the consent screen lacks %q", want)
		}
	}
	if strings.Contains(body, "delegat") {
		t.Error("a delegation control exists")
	}
}

// E52, 8.3C.3: a yes connects exactly once, with only what the person ticked; the person's own grants are a subset of the offer.
func TestAYesConnectsOnceWithOnlyWhatWasTicked(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "connected") || len(w.conns) != 1 {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), w.conns)
	}
	if !slices.Equal(w.conns[0].Grants.Look, []string{"work.look.status"}) || len(w.conns[0].Grants.Change) != 0 || len(w.conns[0].Grants.Sensitive) != 0 {
		t.Fatalf("grants %+v", w.conns[0].Grants)
	}
	again := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	if len(w.conns) != 1 || strings.Contains(again.Body.String(), "You are connected") {
		t.Fatalf("a second use of the same consent connected again: %d", len(w.conns))
	}
}

// 8.3A: "Decline" connects nothing and says so; a choice outside the offer is never granted.
func TestDeclineAndAChoiceOutsideTheOfferConnectNothing(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"decline"}}, origin)
	if len(w.conns) != 0 || !strings.Contains(rec.Body.String(), "Nothing was connected") {
		t.Fatalf("%d %s", len(w.conns), rec.Body.String())
	}
	tok, _ = consentPage(t, w, h)
	rec = post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.everything"}}, origin)
	if len(w.conns) != 0 || !strings.Contains(rec.Body.String(), "Nothing was connected") {
		t.Fatalf("a choice outside the offer connected: %d", len(w.conns))
	}
}

// 8.3A: Sensitive always asks with a stronger sign-in; with an ordinary one nothing is connected and the person is sent to the stronger sign-in.
func TestASensitiveChoiceNeedsTheStrongerSignIn(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "sensitive": {"work.sensitive.details"}}, origin)
	if len(w.conns) != 0 || !strings.Contains(rec.Body.String(), "stronger sign-in") {
		t.Fatalf("%d %s", len(w.conns), rec.Body.String())
	}
	w.session.Strong = true
	tok, _ = consentPage(t, w, h)
	post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "sensitive": {"work.sensitive.details"}}, origin)
	if len(w.conns) != 1 || !slices.Equal(w.conns[0].Grants.Sensitive, []string{"work.sensitive.details"}) {
		t.Fatalf("a strong sign-in did not connect: %d", len(w.conns))
	}
}

// E55, 8.3C.2: a ceiling narrowed between the page and the yes voids the consent: nothing connected, asked again, a reference and no code on the page.
func TestACeilingNarrowedBeforeTheYesConnectsNothing(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	w.ceiling = []string{"work.look.status"}
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	body := rec.Body.String()
	if len(w.conns) != 0 || !strings.Contains(body, "Nothing was connected") || !strings.Contains(body, "Reference") {
		t.Fatalf("%d %s", len(w.conns), body)
	}
	for _, bad := range []string{"consent_voided", "sha256", "err", "Error"} {
		if strings.Contains(body, bad) {
			t.Errorf("the failure page shows %q", bad)
		}
	}
}

// E54, E57: a second browser, another person, a foreign origin or an unknown token cannot use the consent of the first.
func TestAnotherPersonOrOriginOrTokenCannotUseAConsent(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	if rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, "https://evil.example.test"); rec.Code != http.StatusForbidden || len(w.conns) != 0 {
		t.Fatalf("foreign origin: %d", rec.Code)
	}
	tok, _ = consentPage(t, w, h)
	w.session = &pages.Session{Tenant: "ten_1", Subject: "sub_b"}
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	if len(w.conns) != 0 || !strings.Contains(rec.Body.String(), "Nothing was connected") {
		t.Fatalf("another person used the consent: %d", len(w.conns))
	}
	w.session = &pages.Session{Tenant: "ten_1", Subject: "sub_a"}
	if rec := post(h, "/connect/consent", url.Values{"token": {"tok_unknown"}, "decision": {"connect"}}, origin); len(w.conns) != 0 || rec.Code == 200 && strings.Contains(rec.Body.String(), "You are connected") {
		t.Fatal("an unknown token connected")
	}
}

// E53, 8.3C.6: a GET, and a mail scanner's prefetch, never consume an invitation; an unknown, used or expired one gives the same page.
func TestAnInvitationIsNeverConsumedByAGet(t *testing.T) {
	w := newWorld()
	d := connect.Digest("handle-one")
	w.invites[d] = &connect.Invitation{Ref: "inv_1", Tenant: "ten_1", Kind: connect.InvitationOpen, State: connect.InvitationIssued, ExpiresAt: t0.Add(time.Hour)}
	h := w.handler(t)
	for i := 0; i < 3; i++ {
		rec := get(h, "/connect/invitation/handle-one")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Example Bank") {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	if w.invites[d].State != connect.InvitationIssued || len(w.events) != 0 {
		t.Fatal("a GET changed the invitation or wrote an event")
	}
	w.invites[d].State = connect.InvitationConsumed
	a := get(h, "/connect/invitation/handle-one")
	b := get(h, "/connect/invitation/never-issued")
	if a.Body.String() != b.Body.String() || a.Code != b.Code {
		t.Fatal("a used invitation and an unknown one look different")
	}
}

// E56, 8.3A: Device Sign-In does not exist unless the tenant's switch is on.
func TestDeviceSignInIsAbsentUnlessTheTenantSwitchIsOn(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	if rec := get(h, "/connect/device"); rec.Code != http.StatusNotFound {
		t.Fatalf("off: %d", rec.Code)
	}
	w.device = true
	rec := get(h, "/connect/device")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Decurrent") {
		t.Fatalf("on: %d", rec.Code)
	}
}

// 8.6, E8, E26: My agents lists only this person's own connections with the controls; the operator list is shown to an operator session only, and is never the person's.
func TestMyAgentsListsOnlyThisPersonsAndTheOperatorListOnlyToAnOperator(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	rec := get(h, "/me/agents")
	body := rec.Body.String()
	for _, want := range []string{"Pause this agent for me", "Always ask me", "Acme", "Decurrent"} {
		if !strings.Contains(body, want) {
			t.Errorf("My agents lacks %q", want)
		}
	}
	if strings.Contains(body, "work.connection:op") || strings.Contains(body, "Your organisation's agents") {
		t.Error("the operator list is shown to an ordinary person")
	}
	w.session = &pages.Session{Tenant: "ten_1", Subject: "sub_b"}
	if strings.Contains(get(h, "/me/agents").Body.String(), "Helper") {
		t.Error("another person sees this person's agent")
	}
	w.session = &pages.Session{Tenant: "ten_1", Subject: "sub_a", Operator: true}
	if !strings.Contains(html.UnescapeString(get(h, "/me/agents").Body.String()), "Your organisation's agents") {
		t.Error("an operator session has no operator list")
	}
}

// The handler refuses to start with no origin or an origin that is not https: there is no default. The name on every page is the person copy file's, never a setting.
func TestTheHandlerHasNoDefaultOrigin(t *testing.T) {
	for _, cfg := range []pages.Config{{}, {Origin: "http://me.example.test"}, {Origin: origin + "/"}} {
		if _, err := pages.Handler(cfg, pages.Ports{Now: func() time.Time { return t0 }}); err == nil {
			t.Errorf("%+v started", cfg)
		}
	}
}

// 8.6, E8, E10: a control acts only for the signed-in person, from the same origin, and only the named actions exist.
func TestAControlActsOnlyForTheSignedInPersonFromTheSameOrigin(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	if rec := post(h, "/me/agents/act", url.Values{"ref": {"work.connection:x"}, "action": {"pause"}}, "https://evil.example.test"); rec.Code != http.StatusForbidden || len(w.acts) != 0 {
		t.Fatalf("foreign origin: %d %v", rec.Code, w.acts)
	}
	if rec := post(h, "/me/agents/act", url.Values{"ref": {"work.connection:x"}, "action": {"delete_everything"}}, origin); len(w.acts) != 0 || rec.Code == 200 && strings.Contains(rec.Body.String(), "Done.") {
		t.Fatalf("an unknown action ran: %v", w.acts)
	}
	rec := post(h, "/me/agents/act", url.Values{"ref": {"work.connection:x"}, "action": {"pause"}}, origin)
	if rec.Code != 200 || len(w.acts) != 1 || w.acts[0] != "sub_a pause work.connection:x" {
		t.Fatalf("%d %v", rec.Code, w.acts)
	}
	w.session = nil
	if rec := post(h, "/me/agents/act", url.Values{"ref": {"work.connection:x"}, "action": {"pause"}}, origin); rec.Code == 200 || len(w.acts) != 1 {
		t.Fatalf("no session: %d %v", rec.Code, w.acts)
	}
}

// 8.3D: the operator's list is not even read for a session that is not an operator's.
func TestTheOperatorListIsNotReadForAnOrdinarySession(t *testing.T) {
	w := newWorld()
	get(w.handler(t), "/me/agents")
	if w.operatorCalls != 0 {
		t.Fatalf("the operator list was read %d times for an ordinary person", w.operatorCalls)
	}
}

// E53, 8.3A: the three entry points end on the same consent, and each is recorded as what it was: agent first, the link of an invitation, the portal.
func TestEachEntryPointIsKeptAsWhatItWas(t *testing.T) {
	w := newWorld()
	d := connect.Digest("handle-open")
	w.invites[d] = &connect.Invitation{Ref: "inv_1", Tenant: "ten_1", Kind: connect.InvitationOpen, State: connect.InvitationIssued, ExpiresAt: t0.Add(time.Hour)}
	h := w.handler(t)
	for target, want := range map[string]connect.Entry{"/connect/start?request=req_ok": connect.EntryAgentFirst, "/connect/portal?request=req_ok": connect.EntryPortal,
		"/connect/start?request=req_ok&invitation=handle-open": connect.EntryOpenLink} {
		rec := get(h, target)
		m := tokenRe.FindStringSubmatch(rec.Body.String())
		if m == nil {
			t.Fatalf("%s: no consent: %s", target, rec.Body.String())
		}
		if got := w.pending[m[1]].Entry; got != want {
			t.Errorf("%s: entry %q, want %q", target, got, want)
		}
	}
}

// 8.3B: the browser's request names the agent's client and the request it pushed; the page hands both on, and the consent keeps the request so the return can be made.
func TestTheRequestAndClientReachTheResolverAndTheConsent(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	rec := get(h, "/connect/start?request=req_ok&client_id=https%3A%2F%2Fagent.example.test%2Fagent.json")
	m := tokenRe.FindStringSubmatch(rec.Body.String())
	if m == nil || len(w.clients) == 0 || w.clients[len(w.clients)-1] != "https://agent.example.test/agent.json" {
		t.Fatalf("clients %v", w.clients)
	}
	if got := w.pending[m[1]].RequestRef; got != "req_ok" {
		t.Fatalf("the consent kept request %q", got)
	}
}

// 8.3B, 8.3C.8: after the yes the person is sent back to the agent's own return address, once, and the page itself shows no code, key or hash.
func TestAfterTheYesThePersonIsSentBackToTheAgent(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	rec := post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}}, origin)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Return to the agent") || len(w.returned) != 1 {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), w.returned)
	}
	body := rec.Body.String()
	visible := regexp.MustCompile(`href="[^"]*"`).ReplaceAllString(body, "")
	for _, bad := range []string{"code=", "state=", "https://agent.example.test"} {
		if strings.Contains(visible, bad) {
			t.Errorf("the page shows %q", bad)
		}
	}
	if !strings.Contains(body, `href="https://agent.example.test/return?code=c1&amp;state=s1"`) {
		t.Errorf("no link back to the agent: %s", body)
	}
	if !strings.HasPrefix(w.returned[0], "req_ok|") {
		t.Errorf("finish got %q", w.returned[0])
	}
}

// Time only through the clock interface: the handler does not build without a clock.
func TestTheHandlerNeedsAClock(t *testing.T) {
	if _, err := pages.Handler(pages.Config{Origin: "https://me.example.test"}, pages.Ports{}); err == nil {
		t.Fatal("built with no clock")
	}
}

// SR finding on noema#2127 (11A, 11B, E49): every page is in the shared frame with the Brand part, the shared tokens and parts stylesheets, and no style of its own.
func TestEveryPageIsInTheSharedFrameWithTheBrandPart(t *testing.T) {
	w := newWorld()
	h := w.handler(t)
	for _, path := range []string{"/connect/start?request=req_ok", "/connect/start?request=none", "/me/agents"} {
		rec := get(h, path)
		b := rec.Body.String()
		for _, must := range []string{`class="ds-frame"`, `class="ds-header"`, `class="ds-brand"`, `/logo/decurrent-logo.svg`, `href="/assets/tokens.css"`, `href="/assets/parts.css"`, `<main class="ds-main">`, "· Decurrent</title>"} {
			if !strings.Contains(b, must) {
				t.Errorf("%s: no %q", path, must)
			}
		}
		if strings.Contains(b, "<style") || strings.Contains(b, "style=") || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "img-src 'self'") {
			t.Errorf("%s: a style of its own, or no image source for the logo", path)
		}
	}
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// SR finding on noema#2127: the person reads plain words, never a scope id. The words come from the copy file (keys "scope.<id>"), or from a port the deployment supplies; an id with no words is
// shown as the generic sentence of the copy file, never as the id. The id stays only in the form's value attribute.
func TestAnOfferedScopeIsShownAsPlainWordsNeverAsItsId(t *testing.T) {
	ids := []string{"work.look.status", "work.change.update", "work.sensitive.details"}
	for name, words := range map[string]func(string) (string, bool){
		"no words at all": nil,
		"words supplied": func(id string) (string, bool) {
			return map[string]string{"work.look.status": "See where your request stands", "work.change.update": "Update your request"}[id], id != "work.sensitive.details"
		},
	} {
		w := newWorld()
		w.words = words
		h := w.handler(t)
		_, body := consentPage(t, w, h)
		visible := tagRe.ReplaceAllString(body, " ")
		for _, id := range ids {
			if strings.Contains(visible, id) {
				t.Errorf("%s: the consent page shows the id %q", name, id)
			}
			if !strings.Contains(body, `value="`+id+`"`) {
				t.Errorf("%s: the form lost the value of %q", name, id)
			}
		}
		if name == "words supplied" && (!strings.Contains(visible, "See where your request stands") || !strings.Contains(visible, "Something your organisation has approved")) {
			t.Errorf("the words, or the generic sentence for an id with none, are missing: %s", visible)
		}
		if name == "no words at all" && !strings.Contains(visible, "Something your organisation has approved") {
			t.Errorf("no generic sentence: %s", visible)
		}
	}
	w := newWorld()
	h := w.handler(t)
	tok, _ := consentPage(t, w, h)
	post(h, "/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"work.look.status"}, "change": {"work.change.update"}}, origin)
	if v := tagRe.ReplaceAllString(get(h, "/me/agents").Body.String(), " "); strings.Contains(v, "work.look") || strings.Contains(v, "work.change") || !strings.Contains(v, "Something your organisation has approved") {
		t.Errorf("My agents shows an id, or no words: %s", v)
	}
}
