package agentauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Operation is one approved operation of the enterprise's pack, offered as one scope with a plain hint.
type Operation struct {
	Scope        string
	Hint         string
	Changes      string // none, reversible or irreversible
	PersonalData bool
}

// Channel is a way the company offers itself to a personal agent (Poppy 3.1): `agent` for its own agent, `apis` for OpenAPI or MCP, `web` for signed-in use of the site. The pack says
// which; there is no default, and a file that offers none is refused.
type Channel string

// The channels of Poppy 3.1 that Noema can offer.
const (
	ChannelAgent Channel = "agent"
	ChannelAPIs  Channel = "apis"
	ChannelWeb   Channel = "web"
)

// Discovery generates the tenant's `/.well-known/poppy.json` from its approved operations and nothing else. It offers no extension and no browser sign-in scope: Mediated
// Sign-In, the Operations extension and Browser Control are refused with no switch (design v3.4 8.3B). The output is the same for the same operations in any order.
func Discovery(issuer, domain, name string, ops []Operation, channels []Channel) ([]byte, error) {
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("agentauth: the issuer must be an HTTPS address with no query or fragment")
	}
	if domain == "" || strings.ContainsAny(domain, "/:?#@ ") || strings.TrimSpace(name) == "" {
		return nil, errors.New("agentauth: the domain must be a bare host and the name must not be empty")
	}
	if len(ops) == 0 {
		return nil, errors.New("agentauth: there is no approved operation to offer")
	}
	if len(channels) == 0 {
		return nil, errors.New("agentauth: the pack names no channel; it must say which of agent, apis or web it offers")
	}
	for _, c := range channels {
		if !slices.Contains([]Channel{ChannelAgent, ChannelAPIs, ChannelWeb}, c) {
			return nil, fmt.Errorf("agentauth: %q is not a channel", c)
		}
	}
	sorted := slices.Clone(ops)
	slices.SortFunc(sorted, func(a, b Operation) int { return strings.Compare(a.Scope, b.Scope) })
	scopes := map[string]string{}
	hints := map[string]map[string]any{}
	for i, o := range sorted {
		if o.Scope == "" || strings.HasPrefix(o.Scope, "poppy:") || strings.TrimSpace(o.Hint) == "" {
			return nil, fmt.Errorf("agentauth: operation %d has no usable scope or hint", i)
		}
		if !slices.Contains([]string{"none", "reversible", "irreversible"}, o.Changes) {
			return nil, fmt.Errorf("agentauth: operation %q has an unknown change hint", o.Scope)
		}
		if _, dup := scopes[o.Scope]; dup {
			return nil, fmt.Errorf("agentauth: scope %q is offered twice", o.Scope)
		}
		scopes[o.Scope] = o.Hint
		hints[o.Scope] = map[string]any{"changes": o.Changes, "personal_data": o.PersonalData}
	}
	doc := map[string]any{
		"protocol_version": "1.0",
		"organization":     map[string]any{"name": name, "domain": domain},
		"auth":             map[string]any{"issuer": issuer, "scopes": scopes, "scope_hints": hints},
	}
	for _, c := range slices.Compact(slices.Sorted(slices.Values(channels))) {
		doc[string(c)] = channelBody(c, issuer, domain)
	}
	return json.Marshal(doc)
}

// channelBody is what Noema publishes for a channel: the address of what the pack's connector serves on the company's own domain. It carries no credential and no extension.
func channelBody(c Channel, issuer, domain string) any {
	base := "https://" + domain
	switch c {
	case ChannelAPIs:
		return []map[string]string{{"type": "openapi", "url": base + "/openapi.json", "description": "Approved scopes"}}
	case ChannelAgent:
		return map[string]string{"url": base + "/agent"}
	default:
		return map[string]string{"url": base + "/web"}
	}
}
