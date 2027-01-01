package agentauth

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strings"
)

// Client is an agent as its own metadata document describes it. Trusted is always false here: a valid document proves control of a domain, not trust. The publisher,
// the deployment, the key's validity and revocation and the enterprise's allow or block list are separate checks (design v3.4 8.3B), made by the caller's Vetting port.
type Client struct {
	ID           string
	Name         string
	Host         string
	JWKSURI      string
	RedirectURIs []string
	Trusted      bool
}

// publicHost reports whether u names a public DNS host over HTTPS with no user info, fragment or IP literal: the protocol never connects to a loopback, private or
// link-local address for a URL the other party gave (Poppy 1.0 section 3).
func publicHost(u *url.URL) bool {
	h := u.Hostname()
	if u.Scheme != "https" || h == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if net.ParseIP(h) != nil || h == "localhost" || !strings.Contains(h, ".") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".internal") {
		return false
	}
	return true
}

// CheckClientMetadata checks the document fetched from clientID: client_id is the address it came from, the key set and every redirect address are HTTPS addresses on
// that same host (no loopback, so a key or a return to another domain never passes), and the agent authenticates with a signed assertion.
func CheckClientMetadata(clientID string, doc []byte) (Client, error) {
	id, err := url.Parse(clientID)
	if err != nil || !publicHost(id) {
		return Client{}, errors.New("agentauth: the agent's address is not a public HTTPS address")
	}
	var d struct {
		ClientID   string   `json:"client_id"`
		ClientName string   `json:"client_name"`
		JWKSURI    string   `json:"jwks_uri"`
		Redirects  []string `json:"redirect_uris"`
		AuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(doc, &d); err != nil {
		return Client{}, errors.New("agentauth: the metadata document is not JSON")
	}
	if d.ClientID != clientID || d.AuthMethod != "private_key_jwt" || len(d.Redirects) == 0 {
		return Client{}, errors.New("agentauth: the metadata document does not describe this agent")
	}
	sameHost := func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && publicHost(u) && u.Host == id.Host
	}
	if !sameHost(d.JWKSURI) {
		return Client{}, errors.New("agentauth: the key set is not on the agent's own domain")
	}
	for _, r := range d.Redirects {
		if !sameHost(r) {
			return Client{}, errors.New("agentauth: a redirect address is not on the agent's own domain")
		}
	}
	return Client{ID: clientID, Name: d.ClientName, Host: id.Host, JWKSURI: d.JWKSURI, RedirectURIs: append([]string(nil), d.Redirects...)}, nil
}
