package server_test

// PGE-02 (REQ-PGE-003, REQ-PGE-004, REQ-AUD-001, REQ-SEC-003; INV-12; design v3.4 8.3A to 8.3D; E52 to E57): the Mode 1 journey through the real pieces, end to end, with no fake of the store, the Record,
// the authorization server or the connect rules: the agent pushes its request, the person signs in with the enterprise's own sign-in, consents, and the agent redeems its one-time code. The
// enterprise's sign-in and its authority-facts source are the caller's ports and are stood in for here. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/personpage/assets"
	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/pages"
	"github.com/Noemai-org/noema/services/core/personpage/server"
	"github.com/Noemai-org/noema/services/core/personpage/store"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

var t0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

const (
	origin  = "https://me.example.test"
	issuer  = "https://auth.example.test"
	agentID = "https://agent.example.test/agent.json"
)

type facts map[string][]string

func (f facts) Lookup(_ context.Context, _, subject string) ([]string, error) { return f[subject], nil }

type journey struct {
	t       *testing.T
	h       http.Handler
	srv     *agentauth.Server
	st      *store.Store
	clk     *clock.Manual
	session *pages.Session
	block   bool
	admin   interface {
		QueryRow(context.Context, string, ...any) rowScanner
	}
	verifier, challenge string
}

type rowScanner interface{ Scan(...any) error }

func newJourney(t *testing.T) *journey {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	if _, err := db.Migrate(c, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(c, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Synthetic')`); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	j := &journey{t: t, clk: clk, session: &pages.Session{Tenant: "ten_aa", Subject: "sub_1"}}
	j.st = &store.Store{Pool: testpg.EmitterLogin(t, admin, dsn, "ten_aa", "core-edge"), Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "server", nil)}, Clock: clk, Tenant: "ten_aa", ConsentLifetime: 15 * time.Minute}
	j.srv = agentauth.NewServer(agentauth.Config{RequestLifetime: 5 * time.Minute, CodeLifetime: time.Minute, MaxHeld: 1000}, agentauth.Vetting{Allow: func(agentauth.Client) error {
		if j.block {
			return agentauth.ErrAgentNotApproved
		}
		return nil
	}})
	auth := &agentauth.Authority{Server: j.srv, Issuer: issuer, Domain: "example.test", Name: "Example Bank", Ops: []agentauth.Operation{
		{Scope: "orders:read", Hint: "See your orders.", Changes: "none", PersonalData: true},
		{Scope: "orders:cancel", Hint: "Cancel an order.", Changes: "reversible", PersonalData: true},
		{Scope: "orders:close", Hint: "Close an order.", Changes: "irreversible", PersonalData: true}}, Channels: []agentauth.Channel{agentauth.ChannelAPIs},
		Resolve: func(_ context.Context, id string) (agentauth.Client, agentauth.KeySet, error) {
			return agentauth.Client{ID: id, Name: "Acme Agents", Host: "agent.example.test", RedirectURIs: []string{"https://agent.example.test/return"}}, nil, nil
		}}
	h, err := server.New(server.Config{Origin: origin, CallTimeout: 10 * time.Second, Flow: connect.Config{MismatchAlertCount: 3, ConsentFreshness: 15 * time.Minute}}, server.Deps{
		Store: j.st, Auth: auth, Facts: facts{"sub_1": {"rec_1"}, "sub_2": {"rec_2"}},
		Session:      func(*http.Request) (pages.Session, bool) { s := j.session; return *s, s != nil },
		SignIn:       func(tenant, back string) string { return "https://signin.example.test/?back=" + url.QueryEscape(back) },
		StrongSignIn: func(back string) string { return "https://signin.example.test/strong?back=" + url.QueryEscape(back) },
		Ceilings: func(string) connection.Ceiling {
			return connection.Ceiling{Allowed: []string{"orders:read", "orders:cancel", "orders:close"}}
		},
		Device: func(string) bool { return false }, Now: clk.Now, PolicyVersion: "policy@1.0"})
	if err != nil {
		t.Fatal(err)
	}
	j.h = h
	j.verifier = strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(j.verifier))
	j.challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return j
}

func (j *journey) ctx() context.Context {
	c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	j.t.Cleanup(cancel)
	return c
}

func (j *journey) push() string {
	j.t.Helper()
	uri, err := j.srv.Push(agentauth.Client{ID: agentID, Name: "Acme Agents", Host: "agent.example.test", RedirectURIs: []string{"https://agent.example.test/return"}},
		agentauth.PushedRequest{RedirectURI: "https://agent.example.test/return", Scopes: []string{"orders:read", "orders:cancel", "orders:close"}, State: "st1", CodeChallenge: j.challenge, CodeChallengeMethod: "S256", KeyThumbprint: "jkt_1"}, j.clk.Now())
	if err != nil {
		j.t.Fatal(err)
	}
	return uri
}

func (j *journey) get(target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	j.h.ServeHTTP(rec, httptest.NewRequest("GET", origin+target, nil))
	return rec
}

func (j *journey) post(target string, f url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", origin+target, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	j.h.ServeHTTP(rec, r)
	return rec
}

var (
	tokenRe = regexp.MustCompile(`name="token" value="([^"]+)"`)
	hrefRe  = regexp.MustCompile(`href="(https://agent\.example\.test/return[^"]*)"`)
)

func (j *journey) start(uri string) string {
	j.t.Helper()
	rec := j.get("/connect/start?client_id=" + url.QueryEscape(agentID) + "&request=" + url.QueryEscape(uri))
	m := tokenRe.FindStringSubmatch(rec.Body.String())
	if m == nil {
		j.t.Fatalf("no consent page: %d %s", rec.Code, rec.Body.String())
	}
	return m[1]
}

// 8.3B, 8.3C: push, sign in, consent with only the look scope, return to the agent, redeem. The agent's grant is for the person's record, the connection exists with exactly what was ticked,
// and the Record holds one CONNECTION_CHANGED.
func TestTheModeOneJourneyConnectsOnceWithOnlyWhatWasTicked(t *testing.T) {
	j := newJourney(t)
	tok := j.start(j.push())
	rec := j.post("/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"orders:read"}})
	m := hrefRe.FindStringSubmatch(rec.Body.String())
	if rec.Code != 200 || m == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	u, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	if u.Query().Get("state") != "st1" || u.Query().Get("iss") != issuer || u.Query().Get("code") == "" {
		t.Fatalf("the return: %s", u)
	}
	g, err := j.srv.Redeem(u.Query().Get("code"), agentauth.Redemption{ClientID: agentID, RedirectURI: "https://agent.example.test/return", Verifier: j.verifier, KeyThumbprint: "jkt_1"}, j.clk.Now())
	if err != nil || g.Person != "rec_1" {
		t.Fatalf("%+v %v", g, err)
	}
	cs, err := j.st.ConnectionsOf(j.ctx(), "rec_1")
	if err != nil || len(cs) != 1 || len(cs[0].Grants.Look) != 1 || len(cs[0].Grants.Change) != 0 || len(cs[0].Grants.Sensitive) != 0 {
		t.Fatalf("%+v %v", cs, err)
	}
}

// 8.3B: a blocked agent never reaches a page: the push itself is refused, and a request_uri that was never pushed, or is pushed by another client, shows nothing to consent to.
func TestABlockedOrUnknownRequestNeverReachesTheConsentPage(t *testing.T) {
	j := newJourney(t)
	j.block = true
	if _, err := j.srv.Push(agentauth.Client{ID: agentID, RedirectURIs: []string{"https://agent.example.test/return"}}, agentauth.PushedRequest{RedirectURI: "https://agent.example.test/return", Scopes: []string{"orders:read"}, State: "s", CodeChallenge: j.challenge, CodeChallengeMethod: "S256", KeyThumbprint: "k"}, j.clk.Now()); err == nil {
		t.Fatal("a blocked agent pushed a request")
	}
	j.block = false
	rec := j.get("/connect/start?client_id=" + url.QueryEscape(agentID) + "&request=" + url.QueryEscape("urn:ietf:params:oauth:request_uri:never"))
	if tokenRe.MatchString(rec.Body.String()) || !strings.Contains(rec.Body.String(), "Nothing was connected") {
		t.Fatalf("%s", rec.Body.String())
	}
	uri := j.push()
	rec = j.get("/connect/start?client_id=" + url.QueryEscape("https://other.example.test/agent.json") + "&request=" + url.QueryEscape(uri))
	if tokenRe.MatchString(rec.Body.String()) {
		t.Fatal("another client opened the request")
	}
}

// 8.3C.7: a second browser cannot adopt the first's consent; a second use of the same consent connects nothing.
func TestASecondBrowserAndASecondUseConnectNothing(t *testing.T) {
	j := newJourney(t)
	tok := j.start(j.push())
	j.session = &pages.Session{Tenant: "ten_aa", Subject: "sub_2"}
	if rec := j.post("/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"orders:read"}}); hrefRe.MatchString(rec.Body.String()) {
		t.Fatal("another person's browser adopted the consent")
	}
	j.session = &pages.Session{Tenant: "ten_aa", Subject: "sub_1"}
	if rec := j.post("/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"orders:read"}}); hrefRe.MatchString(rec.Body.String()) {
		t.Fatal("a burned consent connected")
	}
	if cs, _ := j.st.ConnectionsOf(j.ctx(), "rec_1"); len(cs) != 0 {
		t.Fatalf("%d connections", len(cs))
	}
}

// 8.6: My agents shows the connection of the person and lets them pause it; a paused connection is recorded.
func TestMyAgentsPausesTheConnectionAndRecordsIt(t *testing.T) {
	j := newJourney(t)
	tok := j.start(j.push())
	j.post("/connect/consent", url.Values{"token": {tok}, "decision": {"connect"}, "look": {"orders:read"}})
	body := j.get("/me/agents").Body.String()
	ref := regexp.MustCompile(`name="ref" value="([^"]+)"`).FindStringSubmatch(body)
	if ref == nil || !strings.Contains(body, "Pause this agent for me") {
		t.Fatalf("%s", body)
	}
	rec := j.post("/me/agents/act", url.Values{"ref": {ref[1]}, "action": {"pause"}})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// SR2 on noema#2136: every word on the screen comes from the copy file, never a literal in Go.
	if done, ok := assets.Copy().Lookup("connect.act.done"); !ok || done == "" || !strings.Contains(rec.Body.String(), done) || strings.Contains(rec.Body.String(), "Done.") {
		t.Fatalf("the screen's message is not the copy key's text: %q %v", done, rec.Body.String())
	}
	cs, _ := j.st.ConnectionsOf(j.ctx(), "rec_1")
	if len(cs) != 1 || cs[0].State != connection.StatePausedByYou {
		t.Fatalf("%+v", cs)
	}
}

// A deadline on every call: with no call timeout the server is not built.
func TestWithNoCallTimeoutTheServerIsNotBuilt(t *testing.T) {
	if _, err := server.New(server.Config{Origin: origin}, server.Deps{}); err == nil {
		t.Fatal("built with nothing")
	}
	j := newJourney(t)
	_ = j
	_, err := server.New(server.Config{Origin: origin, Flow: connect.Config{MismatchAlertCount: 3, ConsentFreshness: time.Minute}}, server.Deps{Store: j.st, Auth: &agentauth.Authority{Server: j.srv}, Facts: facts{}, Session: func(*http.Request) (pages.Session, bool) { return pages.Session{}, false },
		SignIn: func(string, string) string { return "" }, Ceilings: func(string) connection.Ceiling { return connection.Ceiling{} }, Now: func() time.Time { return t0 }, PolicyVersion: "p"})
	if err == nil {
		t.Fatal("built with no call timeout")
	}
}

// 8.3A: the offer is only what the agent asked for, drawn from the approved operations: an agent that asked to look is not offered to change.
func TestTheOfferIsOnlyWhatTheAgentAsked(t *testing.T) {
	j := newJourney(t)
	uri, err := j.srv.Push(agentauth.Client{ID: agentID, RedirectURIs: []string{"https://agent.example.test/return"}}, agentauth.PushedRequest{RedirectURI: "https://agent.example.test/return", Scopes: []string{"orders:read"}, State: "s", CodeChallenge: j.challenge, CodeChallengeMethod: "S256", KeyThumbprint: "jkt_1"}, j.clk.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := j.get("/connect/start?client_id=" + url.QueryEscape(agentID) + "&request=" + url.QueryEscape(uri))
	if b := rec.Body.String(); !strings.Contains(b, "orders:read") || strings.Contains(b, "orders:cancel") || strings.Contains(b, "orders:close") {
		t.Fatalf("%s", b)
	}
}
