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
			Issuer string                     `json:"issuer"`
			Scopes map[string]json.RawMessage `json:"scopes"`
			Hints  map[string]map[string]any  `json:"scope_hints"`
		} `json:"auth"`
		Agent    json.RawMessage `json:"agent"`
		APIs     json.RawMessage `json:"apis"`
		Web      json.RawMessage `json:"web"`
		Versions []string        `json:"supported_versions"`
	}
	if len(raw) > 256<<10 || json.Unmarshal(raw, &d) != nil {
		return Enterprise{}, ErrRefused
	}
	u, err := url.Parse(d.Auth.Issuer)
	if err != nil || d.Version != "1.0" || host == "" || d.Org.Domain != host || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.HasSuffix(d.Auth.Issuer, "/") {
		return Enterprise{}, errors.New("agentauth: the enterprise's discovery file is not acceptable")
	}
	if !hasBody(d.Agent) && !hasBody(d.APIs) && !hasBody(d.Web) {
		return Enterprise{}, errors.New("agentauth: the enterprise's discovery file offers no channel")
	}
	if slices.Contains(d.Versions, d.Version) {
		return Enterprise{}, errors.New("agentauth: the enterprise's discovery file lists its own version as another version")
	}
	for scope := range d.Auth.Scopes {
		h, ok := d.Auth.Hints[scope]
		if _, c := h["changes"]; !ok || !c {
			return Enterprise{}, errors.New("agentauth: a scope has no hint that says whether it changes anything")
		}
		if _, p := h["personal_data"]; !p {
			return Enterprise{}, errors.New("agentauth: a scope has no hint that says whether it touches personal data")
		}
	}
	return Enterprise{Domain: d.Org.Domain, Issuer: d.Auth.Issuer}, nil
}

func hasBody(r json.RawMessage) bool {
	t := strings.TrimSpace(string(r))
	return t != "" && t != "null" && t != "[]" && t != "{}" && t != "false"
}

// CheckEnterpriseMetadata checks the two documents Poppy 3.2 says must point at each other: the company's protected-resource metadata (RFC 9728, at its root) and its server's
// metadata (RFC 8414). The resource is exactly https://<domain>; the server is named by the first and is its own issuer; the second lists the resource; refresh tokens and revocation
// exist; and the server takes pushed authorization requests, because the agent is checked before a person sees a page (design v3.4 8.3B).
func CheckEnterpriseMetadata(e Enterprise, resourceMeta, serverMeta []byte) error {
	var r struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
	}
	var s struct {
		Issuer    string   `json:"issuer"`
		Resources []string `json:"protected_resources"`
		Grants    []string `json:"grant_types_supported"`
		Revoke    string   `json:"revocation_endpoint"`
		PAR       string   `json:"pushed_authorization_request_endpoint"`
	}
	if len(resourceMeta) > 256<<10 || len(serverMeta) > 256<<10 || json.Unmarshal(resourceMeta, &r) != nil || json.Unmarshal(serverMeta, &s) != nil {
		return ErrRefused
	}
	res := "https://" + e.Domain
	switch {
	case e.Domain == "" || r.Resource != res:
		return errors.New("agentauth: the resource is not exactly the company's domain")
	case !slices.Contains(r.Servers, e.Issuer):
		return errors.New("agentauth: the company does not name its server")
	case s.Issuer != e.Issuer:
		return errors.New("agentauth: the server's issuer differs from the discovery file's")
	case !slices.Contains(s.Resources, res):
		return errors.New("agentauth: the server does not list the company")
	case !slices.Contains(s.Grants, "refresh_token"):
		return errors.New("agentauth: the server has no refresh grant")
	case s.Revoke == "":
		return errors.New("agentauth: the server has no revocation endpoint")
	case s.PAR == "":
		return errors.New("agentauth: the server takes no pushed authorization requests")
	}
	return nil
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

// VerifyEnterpriseToken checks an access token from the enterprise's own server against its key set: signature, issuer, audience, the agent it was issued to, an expiry, an issue time not in the future, a token id, a scope, a subject and a key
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
	iat, okIat := num(p.claims, "iat")
	cnf, _ := p.claims["cnf"].(map[string]any)
	if str(p.claims, "iss") != o.Issuer || str(p.claims, "aud") != o.Resource || str(p.claims, "client_id") != o.ClientID || str(p.claims, "sub") == "" ||
		!okExp || !now.Before(exp.Add(o.Skew)) || !okIat || iat.After(now.Add(o.Skew)) || str(p.claims, "jti") == "" || strings.TrimSpace(str(p.claims, "scope")) == "" ||
		o.KeyThumbprint == "" || str(cnf, "jkt") != o.KeyThumbprint {
		return EnterpriseToken{}, ErrRefused
	}
	scopes := strings.Fields(str(p.claims, "scope"))
	slices.Sort(scopes)
	return EnterpriseToken{Subject: str(p.claims, "sub"), Scopes: scopes, Expires: exp}, nil
}

// TokenKeyID is the key id a token names in its header, or "" when it names none or is not a token. It is read before the signature is checked, only to decide which key set to look in.
func TokenKeyID(tok string) string {
	p, ok := parse(tok)
	if !ok {
		return ""
	}
	return str(p.header, "kid")
}
