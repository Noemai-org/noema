package oidcidp

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// Claims are the claims of a verified token, each as the provider sent it. A Mapping reads them; it never sees the token.
type Claims map[string]json.RawMessage

// Subject is what a Mapping decides about a verified token: the tenant the person acts for and the one role the person has there.
type Subject struct {
	Tenant string
	Role   session.Role
}

// Mapping is the provider-specific part of the session: how the provider's claims name the tenant and the role (A1812: what is specific to an enterprise's provider is behind an interface). It returns an error
// for anything it cannot map, and exactly one role or none (a person in two roles is an error, never a choice). GroupMapping is the one generic implementation.
type Mapping interface {
	Resolve(c Claims) (Subject, error)
}

// GroupMapping reads the tenant from one claim and the role from a list of groups in another, through a map the enterprise writes (A2022: enterprise groups map to permissions, and a group that is not in the
// map gets nothing). It names no provider: the claim names are settings.
type GroupMapping struct {
	TenantClaim string                  // a claim that holds the tenant as one string
	GroupsClaim string                  // a claim that holds a list of groups, each a string
	Roles       map[string]session.Role // by group; every role is one of the four
}

// validate says whether the mapping can map anything.
func (m GroupMapping) validate() error {
	if m.TenantClaim == "" || m.GroupsClaim == "" || len(m.Roles) == 0 {
		return config("a group mapping names a tenant claim, a groups claim and at least one group")
	}
	for g, r := range m.Roles {
		if g == "" {
			return config("a group mapping holds an empty group name")
		}
		if _, ok := session.ParseRole(string(r)); !ok {
			return config("a group mapping holds a role that is not one of the four")
		}
	}
	return nil
}

// Resolve implements Mapping. The tenant is one non-empty string with no surrounding space. The groups claim must be a list of strings; the groups that are in the map give roles, the groups that are not give
// nothing (an enterprise person belongs to many groups), and the person must end with exactly one distinct role.
func (m GroupMapping) Resolve(c Claims) (Subject, error) {
	raw, ok := c[m.TenantClaim]
	var tenant string
	if !ok || json.Unmarshal(raw, &tenant) != nil || tenant == "" || tenant != strings.TrimSpace(tenant) {
		return Subject{}, invalid("tenant")
	}
	graw, ok := c[m.GroupsClaim]
	var groups []string
	if !ok || json.Unmarshal(graw, &groups) != nil {
		return Subject{}, invalid("groups")
	}
	var role session.Role
	for _, g := range groups {
		r, mapped := m.Roles[g]
		if !mapped {
			continue
		}
		if role != "" && role != r {
			return Subject{}, invalid("two roles")
		}
		role = r
	}
	if role == "" {
		return Subject{}, invalid("no role")
	}
	return Subject{Tenant: tenant, Role: role}, nil
}

// absent is true for nil and for an interface that holds a nil pointer (a part that was never built), which a plain comparison with nil does not see.
func absent(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return rv.IsNil()
	}
	return false
}
