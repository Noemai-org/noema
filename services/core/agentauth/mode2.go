package agentauth

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Mode 2 (design v3.4 8.3B): the enterprise runs its own Poppy authorization server. Noema issues nothing here. It checks the enterprise's discovery file and the access tokens that
// server issues, and it requires each token to be bound to the key the agent proves.

// Enterprise is what a checked discovery file of an enterprise's own server yields.
type Enterprise struct {
	Domain string
	Issuer string
}

// CheckEnterpriseDiscovery checks a discovery file fetched from host: version 1.0, organisation domain exactly the host that served it, and an HTTPS issuer with no query or fragment.
func CheckEnterpriseDiscovery(host string, raw []byte) (Enterprise, error) {
	var d struct {
		Version string `json:"protocol_version"`
		Org     struct {
			Domain string `json:"domain"`
		} `json:"organization"`
		Auth struct {
			Issuer string `json:"issuer"`
		} `json:"auth"`
	}
	if len(raw) > 256<<10 || json.Unmarshal(raw, &d) != nil {
		return Enterprise{}, ErrRefused
	}
	u, err := url.Parse(d.Auth.Issuer)
	if err != nil || d.Version != "1.0" || host == "" || d.Org.Domain != host || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.HasSuffix(d.Auth.Issuer, "/") {
		return Enterprise{}, errors.New("agentauth: the enterprise's discovery file is not acceptable")
	}
	return Enterprise{Domain: d.Org.Domain, Issuer: d.Auth.Issuer}, nil
}

// TokenOptions are what an enterprise access token is checked against. Skew is a configured value; zero refuses.
type TokenOptions struct {
	Issuer        string
	Resource      string
	ClientID      string
	KeyThumbprint string
	Skew          time.Duration
}

// EnterpriseToken is what a verified access token says. Subject is the enterprise sign-in's subject; it names no Noema record, and the connect flow resolves it to exactly one or refuses.
type EnterpriseToken struct {
	Subject string
	Scopes  []string
	Expires time.Time
	Record  string
}

// VerifyEnterpriseToken checks an access token from the enterprise's own server against its key set: signature, issuer, audience, the agent it was issued to, an expiry, a subject and a key
// binding equal to the thumbprint of the key the agent just proved.
func VerifyEnterpriseToken(tok string, set KeySet, o TokenOptions, now time.Time) (EnterpriseToken, error) {
	if o.Skew <= 0 {
		return EnterpriseToken{}, ErrNotConfigured
	}
	p, ok := verifyWith(tok, set, "ES256", "PS384")
	if !ok {
		return EnterpriseToken{}, ErrRefused
	}
	exp, okExp := num(p.claims, "exp")
	cnf, _ := p.claims["cnf"].(map[string]any)
	if str(p.claims, "iss") != o.Issuer || str(p.claims, "aud") != o.Resource || str(p.claims, "client_id") != o.ClientID || str(p.claims, "sub") == "" ||
		!okExp || !now.Before(exp.Add(o.Skew)) || o.KeyThumbprint == "" || str(cnf, "jkt") != o.KeyThumbprint {
		return EnterpriseToken{}, ErrRefused
	}
	scopes := strings.Fields(str(p.claims, "scope"))
	slices.Sort(scopes)
	return EnterpriseToken{Subject: str(p.claims, "sub"), Scopes: scopes, Expires: exp}, nil
}
