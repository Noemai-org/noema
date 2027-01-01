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

// Discovery generates the tenant's `/.well-known/poppy.json` from its approved operations and nothing else. It offers no extension and no browser sign-in scope: Mediated
// Sign-In, the Operations extension and Browser Control are refused with no switch (design v3.4 8.3B). The output is the same for the same operations in any order.
func Discovery(issuer, domain, name string, ops []Operation) ([]byte, error) {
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
	return json.Marshal(doc)
}
