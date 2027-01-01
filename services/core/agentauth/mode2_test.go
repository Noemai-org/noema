package agentauth_test

// PGE-02, Mode 2 (design v3.4 8.3B): an enterprise that runs its own Poppy authorization server. Noema does not issue the token; it validates the enterprise's discovery file and its
// access tokens, and binds the token to the agent's key. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/agentauth"
)

const resource = "https://api.example.test"

func TestTheEnterprisesDiscoveryMustNameItsOwnHostAndOurResource(t *testing.T) { // E50, Poppy 3.2
	doc := `{"protocol_version":"1.0","organization":{"name":"Example","domain":"example.test"},"auth":{"issuer":"https://auth.example.test"},"apis":[{"type":"openapi"}]}`
	got, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(doc))
	if err != nil || got.Issuer != "https://auth.example.test" {
		t.Fatalf("%v %+v", err, got)
	}
	for name, d := range map[string]string{
		"domain is another host": strings.Replace(doc, `"domain":"example.test"`, `"domain":"other.test"`, 1),
		"issuer is http":         strings.Replace(doc, `https://auth.example.test`, `http://auth.example.test`, 1),
		"issuer has a query":     strings.Replace(doc, `https://auth.example.test`, `https://auth.example.test/?x=1`, 1),
		"no issuer":              `{"protocol_version":"1.0","organization":{"name":"Example","domain":"example.test"},"auth":{}}`,
		"wrong version":          strings.Replace(doc, `"1.0"`, `"9.0"`, 1),
		"not json":               `{`,
	} {
		if _, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(d)); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func accessToken(t *testing.T, mod func(map[string]any)) (string, agentauth.KeySet, string) {
	t.Helper()
	ent, bound := newEC(t), newEC(t)
	set, _ := agentauth.ParseJWKS(jwksOf("e1", &ent.PublicKey))
	jkt, _ := agentauth.Thumbprint(mustJSON(ecJWK(&bound.PublicKey)))
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	c := map[string]any{"iss": issuer, "aud": resource, "sub": "subject-1", "client_id": agentID, "scope": "orders:read", "iat": now.Unix(), "exp": now.Add(time.Minute * 10).Unix(), "jti": "t1", "cnf": map[string]any{"jkt": jkt}}
	if mod != nil {
		mod(c)
	}
	return signES256(t, ent, map[string]any{"alg": "ES256", "kid": "e1", "typ": "at+jwt"}, c), set, jkt
}

func TestAnEnterpriseTokenIsAcceptedOnlyForTheBoundKeyAndTheRightAgent(t *testing.T) { // E50, E54
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	tok, set, jkt := accessToken(t, nil)
	o := agentauth.TokenOptions{Issuer: issuer, Resource: resource, ClientID: agentID, KeyThumbprint: jkt, Skew: 30 * time.Second}
	got, err := agentauth.VerifyEnterpriseToken(tok, set, o, now)
	if err != nil || got.Subject != "subject-1" || len(got.Scopes) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	bad := map[string]func(map[string]any){
		"another issuer":   func(c map[string]any) { c["iss"] = "https://evil.example" },
		"another resource": func(c map[string]any) { c["aud"] = "https://other.example" },
		"another agent":    func(c map[string]any) { c["client_id"] = "https://evil.example/agent.json" },
		"expired":          func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() },
		"no subject":       func(c map[string]any) { delete(c, "sub") },
		"no key binding":   func(c map[string]any) { delete(c, "cnf") },
		"bound elsewhere":  func(c map[string]any) { c["cnf"] = map[string]any{"jkt": "someone-else"} },
		"no expiry":        func(c map[string]any) { delete(c, "exp") },
	}
	for name, mod := range bad {
		tk, s, j := accessToken(t, mod)
		oo := o
		oo.KeyThumbprint = j
		if _, err := agentauth.VerifyEnterpriseToken(tk, s, oo, now); !errors.Is(err, agentauth.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	oo := o
	oo.KeyThumbprint = "a-different-dpop-key"
	if _, err := agentauth.VerifyEnterpriseToken(tok, set, oo, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a token used with another key: %v", err)
	}
	other, _, _ := accessToken(t, nil)
	if _, err := agentauth.VerifyEnterpriseToken(other, set, o, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("a token signed by another server's key: %v", err)
	}
}

func TestTheEnterpriseSubjectIsNotARecordUntilTheFlowResolvesIt(t *testing.T) { // E52
	tok, set, jkt := accessToken(t, nil)
	got, _ := agentauth.VerifyEnterpriseToken(tok, set, agentauth.TokenOptions{Issuer: issuer, Resource: resource, ClientID: agentID, KeyThumbprint: jkt, Skew: time.Second}, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	if got.Record != "" {
		t.Fatal("the validated token named a record")
	}
}

func TestATokenWithNoBindingIsRefusedEvenWhenNoKeyWasProved(t *testing.T) { // an unbound bearer token is never accepted
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	tok, set, _ := accessToken(t, func(c map[string]any) { delete(c, "cnf") })
	o := agentauth.TokenOptions{Issuer: issuer, Resource: resource, ClientID: agentID, KeyThumbprint: "", Skew: time.Second}
	if _, err := agentauth.VerifyEnterpriseToken(tok, set, o, now); !errors.Is(err, agentauth.ErrRefused) {
		t.Fatalf("%v", err)
	}
}

// Poppy 3.1: a company lists the channels it offers (`agent`, `apis`, `web`) and the file must offer at least one. Noema's own file says which, from the pack, with no default. E50.
func TestDiscoveryMustOfferAtLeastOneChannelAndTheEnterprisesMustToo(t *testing.T) {
	ops := []agentauth.Operation{{Scope: "orders:read", Hint: "See your orders.", Changes: "none", PersonalData: true}}
	if _, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", ops, nil); err == nil {
		t.Fatal("a discovery file with no channel was generated")
	}
	if _, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", ops, []agentauth.Channel{"browser"}); err == nil {
		t.Fatal("an unknown channel was generated")
	}
	raw, err := agentauth.Discovery("https://auth.example.test", "example.test", "Example", ops, []agentauth.Channel{agentauth.ChannelAPIs, agentauth.ChannelAPIs})
	if err != nil || strings.Count(string(raw), `"apis"`) != 1 {
		t.Fatalf("%v %s", err, raw)
	}
	base := `{"protocol_version":"1.0","organization":{"name":"Example","domain":"example.test"},"auth":{"issuer":"https://auth.example.test","scopes":{"a:r":"x"},"scope_hints":{"a:r":{"changes":"none","personal_data":true}}}`
	if _, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(base+`}`)); err == nil {
		t.Fatal("an enterprise file with no channel was accepted")
	}
	if _, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(base+`,"apis":[{"type":"openapi","url":"https://example.test/o.json"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(base+`,"agent":{"protocol":"a2a"}}`)); err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]string{
		"hint without changes":        strings.Replace(base, `"changes":"none",`, ``, 1) + `,"apis":[{}]}`,
		"hint without personal_data":  strings.Replace(base, `,"personal_data":true`, ``, 1) + `,"apis":[{}]}`,
		"scope without a hint":        strings.Replace(base, `,"scope_hints":{"a:r":{"changes":"none","personal_data":true}}`, ``, 1) + `,"apis":[{}]}`,
		"supported_versions lists us": base + `,"apis":[{}],"supported_versions":["1.0"]}`,
	} {
		if _, err := agentauth.CheckEnterpriseDiscovery("example.test", []byte(d)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// Poppy 3.2: the company's protected-resource metadata and its server's metadata must point at each other; Noema trusts neither alone.
func TestTheTwoMetadataDocumentsMustPointAtEachOther(t *testing.T) {
	ent := agentauth.Enterprise{Domain: "example.test", Issuer: "https://auth.example.test"}
	prm := `{"resource":"https://example.test","authorization_servers":["https://auth.example.test"]}`
	asm := `{"issuer":"https://auth.example.test","protected_resources":["https://example.test"],"grant_types_supported":["authorization_code","refresh_token"],"revocation_endpoint":"https://auth.example.test/revoke","pushed_authorization_request_endpoint":"https://auth.example.test/par"}`
	if err := agentauth.CheckEnterpriseMetadata(ent, []byte(prm), []byte(asm)); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{
		"resource is not the domain": {strings.Replace(prm, `"https://example.test"`, `"https://example.test/api"`, 1), asm},
		"server not named":           {strings.Replace(prm, `https://auth.example.test`, `https://evil.example`, 1), asm},
		"issuer differs":             {prm, strings.Replace(asm, `"issuer":"https://auth.example.test"`, `"issuer":"https://evil.example"`, 1)},
		"resource not listed":        {prm, strings.Replace(asm, `"protected_resources":["https://example.test"]`, `"protected_resources":[]`, 1)},
		"no refresh grant":           {prm, strings.Replace(asm, `,"refresh_token"`, ``, 1)},
		"no revocation endpoint":     {prm, strings.Replace(asm, `"revocation_endpoint":"https://auth.example.test/revoke",`, ``, 1)},
		"no pushed requests":         {prm, strings.Replace(asm, `,"pushed_authorization_request_endpoint":"https://auth.example.test/par"`, ``, 1)},
		"not json":                   {`{`, asm},
	} {
		if agentauth.CheckEnterpriseMetadata(ent, []byte(c[0]), []byte(c[1])) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
