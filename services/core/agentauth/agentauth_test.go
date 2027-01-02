package agentauth_test

// PGE-02 conformance spike (REQ-PGE-003; design v3.4 sections 8.3B and 8.3C; tests E50, E51, E54): what a Noema authorization server must do for the connect flow, against the
// published Poppy 1.0 text. Pure: the clock, every lifetime and the signature check come in as values or ports, so no limit lives here (AGENT-16). SYNTHETIC values only.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

var t0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func ops() []agentauth.Operation {
	return []agentauth.Operation{
		{Scope: "orders:read", Hint: "See your orders", Changes: "none", PersonalData: true},
		{Scope: "orders:write", Hint: "Change an order", Changes: "reversible", PersonalData: true},
	}
}

func TestDiscoveryIsGeneratedFromTheApprovedOperationsAndNothingElse(t *testing.T) { // E50, E51
	raw, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", ops(), chans())
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if d["protocol_version"] != "1.0" {
		t.Fatalf("version %v", d["protocol_version"])
	}
	org := d["organization"].(map[string]any)
	if org["domain"] != "example.test" {
		t.Fatalf("domain %v", org["domain"])
	}
	auth := d["auth"].(map[string]any)
	if auth["issuer"] != "https://auth.example.test" {
		t.Fatalf("issuer %v", auth["issuer"])
	}
	scopes := auth["scopes"].(map[string]any)
	if len(scopes) != 2 || scopes["orders:read"] == nil {
		t.Fatalf("scopes %v", scopes)
	}
	s := string(raw)
	for _, banned := range []string{"poppy:browser-sign-in", "extensions", "browser_session_endpoint", "mediated", "operations"} {
		if strings.Contains(strings.ToLower(s), banned) {
			t.Fatalf("discovery names %q, which Noema refuses with no switch (design 8.3B)", banned)
		}
	}
}

func TestDiscoveryIsDeterministic(t *testing.T) {
	a, _ := agentauth.Discovery("https://auth.example.test", "example.test", "Example", ops(), chans())
	rev := []agentauth.Operation{ops()[1], ops()[0]}
	b, _ := agentauth.Discovery("https://auth.example.test", "example.test", "Example", rev, chans())
	if string(a) != string(b) {
		t.Fatal("the same operations in another order gave another file")
	}
}

func TestDiscoveryRefusesAnIssuerOrDomainThatIsNotHTTPSOrDoesNotMatch(t *testing.T) {
	for name, c := range map[string][2]string{
		"http issuer":            {"http://auth.example.test", "example.test"},
		"issuer with path+query": {"https://auth.example.test/x?y=1", "example.test"},
		"empty domain":           {"https://auth.example.test", ""},
		"domain with scheme":     {"https://auth.example.test", "https://example.test"},
	} {
		if _, err := agentauth.Discovery(c[0], c[1], "Example", ops(), chans()); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", []agentauth.Operation{{Scope: "poppy:browser-sign-in", Hint: "x", Changes: "none"}}, chans()); err == nil {
		t.Fatal("the browser sign-in scope was offered")
	}
	if _, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", nil, chans()); err == nil {
		t.Fatal("a file with no operation was generated")
	}
}

const metadata = `{"client_id":"https://agent.example/agent.json","client_name":"Example Agent","jwks_uri":"https://agent.example/jwks.json","redirect_uris":["https://agent.example/oauth/callback"],"token_endpoint_auth_method":"private_key_jwt"}`

func TestClientMetadataMustBeOnTheAgentsOwnDomain(t *testing.T) { // E50
	c, err := agentauth.CheckClientMetadata("https://agent.example/agent.json", []byte(metadata))
	if err != nil || c.Host != "agent.example" || len(c.RedirectURIs) != 1 {
		t.Fatalf("%v %+v", err, c)
	}
	bad := map[string]string{
		"client_id differs":  strings.Replace(metadata, `"client_id":"https://agent.example/agent.json"`, `"client_id":"https://other.example/agent.json"`, 1),
		"jwks elsewhere":     strings.Replace(metadata, "https://agent.example/jwks.json", "https://cdn.example/jwks.json", 1),
		"redirect elsewhere": strings.Replace(metadata, "https://agent.example/oauth/callback", "https://evil.example/cb", 1),
		"http redirect":      strings.Replace(metadata, "https://agent.example/oauth/callback", "http://agent.example/cb", 1),
		"loopback redirect":  strings.Replace(metadata, "https://agent.example/oauth/callback", "http://127.0.0.1:8080/cb", 1),
		"wrong auth method":  strings.Replace(metadata, "private_key_jwt", "none", 1),
		"no redirects":       strings.Replace(metadata, `["https://agent.example/oauth/callback"]`, `[]`, 1),
		"not json":           "{",
	}
	for name, doc := range bad {
		if _, err := agentauth.CheckClientMetadata("https://agent.example/agent.json", []byte(doc)); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	for _, id := range []string{"http://agent.example/agent.json", "https://127.0.0.1/agent.json", "https://10.0.0.5/agent.json", "https://localhost/agent.json", "https://agent.example/agent.json#x"} {
		if _, err := agentauth.CheckClientMetadata(id, []byte(strings.ReplaceAll(metadata, "https://agent.example/agent.json", id))); err == nil {
			t.Fatalf("client_id %q accepted", id)
		}
	}
}

func TestAValidMetadataDocumentProvesADomainNotTrust(t *testing.T) { // design 8.3B: the publisher, deployment, key and block list are separate checks
	c, _ := agentauth.CheckClientMetadata("https://agent.example/agent.json", []byte(metadata))
	if c.Trusted {
		t.Fatal("a valid document must not read as trusted")
	}
}

func challenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func cfg() agentauth.Config {
	return agentauth.Config{RequestLifetime: time.Minute, CodeLifetime: time.Minute, MaxHeld: 1000}
}

func client() agentauth.Client {
	c, _ := agentauth.CheckClientMetadata("https://agent.example/agent.json", []byte(metadata))
	return c
}

func push(t *testing.T, s *agentauth.Server, c agentauth.Client, r agentauth.PushedRequest) (string, error) {
	t.Helper()
	return s.Push(c, r, t0)
}

func goodRequest() agentauth.PushedRequest {
	return agentauth.PushedRequest{RedirectURI: "https://agent.example/oauth/callback", Scopes: []string{"orders:read"}, State: "st1", CodeChallenge: challenge("verifier-one-verifier-one-verifier-one-verifier-12"), CodeChallengeMethod: "S256", KeyThumbprint: "jkt-A"}
}

func TestPARIsRequiredAndCheckedBeforeAnyPage(t *testing.T) { // E50: a blocked agent never reaches the enterprise's login
	s := agentauth.NewServer(cfg(), agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	blocked := agentauth.NewServer(cfg(), agentauth.Vetting{Allow: func(agentauth.Client) error { return agentauth.ErrAgentNotApproved }})
	if _, err := push(t, blocked, client(), goodRequest()); !errors.Is(err, agentauth.ErrAgentNotApproved) {
		t.Fatalf("a blocked publisher was not refused at PAR: %v", err)
	}
	ru, err := push(t, s, client(), goodRequest())
	if err != nil || ru == "" {
		t.Fatalf("%v", err)
	}
	cases := map[string]func(*agentauth.PushedRequest){
		"no pkce":             func(r *agentauth.PushedRequest) { r.CodeChallenge = "" },
		"plain pkce":          func(r *agentauth.PushedRequest) { r.CodeChallengeMethod = "plain" },
		"redirect not listed": func(r *agentauth.PushedRequest) { r.RedirectURI = "https://agent.example/other" },
		"no scope":            func(r *agentauth.PushedRequest) { r.Scopes = nil },
		"no key binding":      func(r *agentauth.PushedRequest) { r.KeyThumbprint = "" }, // OD-P-412: a key-bound token is required
		"no state":            func(r *agentauth.PushedRequest) { r.State = "" },
	}
	for name, mod := range cases {
		r := goodRequest()
		mod(&r)
		if _, err := push(t, s, client(), r); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestAServerWithNoConfiguredLifetimeRefuses(t *testing.T) { // AGENT-16: no default in code
	s := agentauth.NewServer(agentauth.Config{}, agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	if _, err := s.Push(client(), goodRequest(), t0); !errors.Is(err, agentauth.ErrNotConfigured) {
		t.Fatalf("%v", err)
	}
}

func ready(t *testing.T) (*agentauth.Server, string) {
	t.Helper()
	s := agentauth.NewServer(cfg(), agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	ru, err := push(t, s, client(), goodRequest())
	if err != nil {
		t.Fatal(err)
	}
	return s, ru
}

func TestTheRequestURIOpensOnceForTheSameAgentAndExpires(t *testing.T) {
	s, ru := ready(t)
	if _, err := s.Open(ru, "https://other.example/agent.json", t0); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("another agent opened it: %v", err)
	}
	p, err := s.Open(ru, "https://agent.example/agent.json", t0)
	if err != nil || p.ClientID != "https://agent.example/agent.json" {
		t.Fatalf("%v %+v", err, p)
	}
	s2, ru2 := ready(t)
	if _, err := s2.Open(ru2, "https://agent.example/agent.json", t0.Add(2*time.Minute)); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("an expired request opened: %v", err)
	}
}

func TestACodeRedeemsOnceForTheRightAgentKeyAndVerifier(t *testing.T) { // E54
	s, ru := ready(t)
	p, _ := s.Open(ru, "https://agent.example/agent.json", t0)
	code, err := s.IssueCode(p, "work.person:P1", t0)
	if err != nil {
		t.Fatal(err)
	}
	good := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}
	wrongAgent := good
	wrongAgent.ClientID = "https://other.example/agent.json"
	if _, err := s.Redeem(code, wrongAgent, t0); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("wrong agent: %v", err)
	}
	// A wrong-agent attempt must not spend the code for the rightful agent? It must burn it: a code someone else presented is compromised.
	if _, err := s.Redeem(code, good, t0); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a code another agent presented stayed usable: %v", err)
	}
}

func TestTheRightRedemptionWorksOnceAndAReplayFails(t *testing.T) { // E54
	s, ru := ready(t)
	p, _ := s.Open(ru, "https://agent.example/agent.json", t0)
	code, _ := s.IssueCode(p, "work.person:P1", t0)
	good := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}
	g, err := s.Redeem(code, good, t0.Add(10*time.Second))
	if err != nil || g.Person != "work.person:P1" || g.KeyThumbprint != "jkt-A" || len(g.Scopes) != 1 {
		t.Fatalf("%v %+v", err, g)
	}
	if _, err := s.Redeem(code, good, t0.Add(11*time.Second)); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a replayed code worked: %v", err)
	}
}

func TestEveryOtherMismatchRefusesAndBurnsTheCode(t *testing.T) { // E54
	mods := map[string]func(*agentauth.Redemption){
		"wrong verifier": func(r *agentauth.Redemption) { r.Verifier = "another-verifier-another-verifier-another-1" },
		"wrong key":      func(r *agentauth.Redemption) { r.KeyThumbprint = "jkt-B" },
		"wrong redirect": func(r *agentauth.Redemption) { r.RedirectURI = "https://agent.example/other" },
		"no key":         func(r *agentauth.Redemption) { r.KeyThumbprint = "" },
	}
	for name, mod := range mods {
		s, ru := ready(t)
		p, _ := s.Open(ru, "https://agent.example/agent.json", t0)
		code, _ := s.IssueCode(p, "work.person:P1", t0)
		r := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}
		mod(&r)
		if _, err := s.Redeem(code, r, t0); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
		good := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}
		if _, err := s.Redeem(code, good, t0); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: the code stayed usable after a bad attempt: %v", name, err)
		}
	}
}

func TestAnExpiredCodeIsRefused(t *testing.T) {
	s, ru := ready(t)
	p, _ := s.Open(ru, "https://agent.example/agent.json", t0)
	code, _ := s.IssueCode(p, "work.person:P1", t0)
	good := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}
	if _, err := s.Redeem(code, good, t0.Add(2*time.Minute)); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("%v", err)
	}
}

func TestTwoAgentsTwoCodesNeverCross(t *testing.T) { // E57
	s := agentauth.NewServer(cfg(), agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	a := client()
	bdoc := strings.ReplaceAll(metadata, "agent.example", "beta.example")
	b, err := agentauth.CheckClientMetadata("https://beta.example/agent.json", []byte(bdoc))
	if err != nil {
		t.Fatal(err)
	}
	ra := goodRequest()
	rb := goodRequest()
	rb.RedirectURI = "https://beta.example/oauth/callback"
	rb.KeyThumbprint = "jkt-B"
	rua, _ := s.Push(a, ra, t0)
	rub, _ := s.Push(b, rb, t0)
	pa, _ := s.Open(rua, a.ID, t0)
	pb, _ := s.Open(rub, b.ID, t0)
	ca, _ := s.IssueCode(pa, "work.person:A", t0)
	cb, _ := s.IssueCode(pb, "work.person:B", t0)
	ga, err := s.Redeem(ca, agentauth.Redemption{ClientID: a.ID, RedirectURI: ra.RedirectURI, Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}, t0)
	if err != nil || ga.Person != "work.person:A" {
		t.Fatalf("%v %+v", err, ga)
	}
	if _, err := s.Redeem(cb, agentauth.Redemption{ClientID: a.ID, RedirectURI: ra.RedirectURI, Verifier: "verifier-one-verifier-one-verifier-one-verifier-12", KeyThumbprint: "jkt-A"}, t0); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("agent A redeemed agent B's code: %v", err)
	}
}

func TestTheSignedSessionHeaderAndTheKeyBoundTokenMustAgree(t *testing.T) { // E50
	tok := agentauth.TokenClaims{Agent: "https://agent.example/agent.json", KeyThumbprint: "jkt-A", Person: "work.person:P1"}
	ok := agentauth.SessionHeader{Agent: "https://agent.example/agent.json", KeyChain: []string{"jkt-A"}}
	if err := agentauth.Agree(tok, ok); err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]agentauth.SessionHeader{
		"other agent":      {Agent: "https://other.example/agent.json", KeyChain: []string{"jkt-A"}},
		"key not in chain": {Agent: tok.Agent, KeyChain: []string{"jkt-B"}},
		"empty chain":      {Agent: tok.Agent},
	} {
		if err := agentauth.Agree(tok, h); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := agentauth.Agree(agentauth.TokenClaims{Agent: tok.Agent}, ok); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a token with no key binding was accepted: %v", err)
	}
}

func TestAKeyRotationSignedByTheOldKeyIsKeptAnyOtherIsBroken(t *testing.T) { // E50, design 8.3C.4
	verified := func(oldKey, newKey string) bool { return oldKey == "jkt-A" && newKey == "jkt-B" }
	if got := agentauth.ClassifyKeyChange("jkt-A", "jkt-B", verified); got != agentauth.KeyRotated {
		t.Fatalf("%v", got)
	}
	if got := agentauth.ClassifyKeyChange("jkt-A", "jkt-C", verified); got != agentauth.KeyUnrecognised {
		t.Fatalf("%v", got)
	}
	if got := agentauth.ClassifyKeyChange("jkt-A", "jkt-A", verified); got != agentauth.KeyUnchanged {
		t.Fatalf("%v", got)
	}
}

func TestAVerifierOutsideTheLengthTheStandardAllowsIsRefused(t *testing.T) { // RFC 7636: 43 to 128 characters
	for _, v := range []string{"short", strings.Repeat("a", 129)} {
		s, ru := ready(t)
		p, _ := s.Open(ru, "https://agent.example/agent.json", t0)
		code, _ := s.IssueCode(p, "work.person:P1", t0)
		r := agentauth.Redemption{ClientID: "https://agent.example/agent.json", RedirectURI: "https://agent.example/oauth/callback", Verifier: v, KeyThumbprint: "jkt-A"}
		if _, err := s.Redeem(code, r, t0); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%d characters: %v", len(v), err)
		}
	}
}

func TestAnAddressOnAnIPLiteralOrAPrivateNameIsRefusedEvenWhenEveryAddressMatches(t *testing.T) { // Poppy 1.0 section 3: never connect to a loopback, private or link-local address
	for _, host := range []string{"127.0.0.1", "10.0.0.5", "169.254.1.1", "localhost", "[::1]", "printer.local"} {
		id := "https://" + host + "/agent.json"
		doc := strings.ReplaceAll(metadata, "agent.example", host)
		if _, err := agentauth.CheckClientMetadata(id, []byte(doc)); err == nil {
			t.Fatalf("%s accepted", host)
		}
	}
}

func chans() []agentauth.Channel { return []agentauth.Channel{agentauth.ChannelAPIs} }

// SR2 on noema#2136: pushed requests and codes are swept when they expire and bounded, so a flood cannot grow the server without limit; a full server refuses (fails closed).
func TestExpiredRequestsAndCodesAreSweptAndTheServerIsBounded(t *testing.T) {
	c := cfg()
	c.MaxHeld = 3
	s := agentauth.NewServer(c, agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	for i := 0; i < 3; i++ {
		if _, err := push(t, s, client(), goodRequest()); err != nil {
			t.Fatalf("push %d: %v", i, err)
		}
	}
	if _, err := push(t, s, client(), goodRequest()); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a full server took a fourth request: %v", err)
	}
	if r, _ := s.Held(); r != 3 {
		t.Fatalf("held %d", r)
	}
	later := t0.Add(2 * time.Minute)
	if _, err := s.Push(client(), goodRequest(), later); err != nil {
		t.Fatalf("expired requests were not swept: %v", err)
	}
	if r, _ := s.Held(); r != 1 {
		t.Fatalf("held %d after the sweep", r)
	}
}

func TestCodesAreBoundedAndSweptToo(t *testing.T) {
	c := cfg()
	c.MaxHeld = 2
	s := agentauth.NewServer(c, agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	var codes int
	for i := 0; i < 2; i++ {
		ru, err := push(t, s, client(), goodRequest())
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Open(ru, client().ID, t0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.IssueCode(p, "person-1", t0); err != nil {
			t.Fatal(err)
		}
		codes++
	}
	if _, codesHeld := s.Held(); codesHeld != codes {
		t.Fatalf("held %d codes", codesHeld)
	}
	ru, err := push(t, s, client(), goodRequest())
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Open(ru, client().ID, t0)
	if _, err := s.IssueCode(p, "person-1", t0); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a full code table took another code: %v", err)
	}
	if _, err := s.IssueCode(p, "person-1", t0.Add(90*time.Second)); err == nil {
		t.Fatal("an expired request issued a code")
	}
	ru2, err := s.Push(client(), goodRequest(), t0.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := s.Open(ru2, client().ID, t0.Add(3*time.Minute))
	if _, err := s.IssueCode(p2, "person-1", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("expired codes were not swept: %v", err)
	}
}

func TestAServerWithNoBoundRefuses(t *testing.T) { // AGENT-16: no default in code
	s := agentauth.NewServer(agentauth.Config{RequestLifetime: time.Minute, CodeLifetime: time.Minute}, agentauth.Vetting{Allow: func(agentauth.Client) error { return nil }})
	if _, err := s.Push(client(), goodRequest(), t0); !errors.Is(err, agentauth.ErrNotConfigured) {
		t.Fatalf("%v", err)
	}
}
