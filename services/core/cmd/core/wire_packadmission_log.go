package main

import (
	"log/slog"
	"sort"
	"strings"
)

// boundRefs is the set ref and the full ref (`<set ref>><full ref>`) of each pack the tenant's set holds, sorted, or none for a tenant with no set. They are pack refs (`<id>@<x.y.z>`), never a message or a value.
func (r *packRegistry) boundRefs(tenantID string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.tenants[tenantID]))
	for ref, tp := range r.tenants[tenantID] {
		out = append(out, tp.Parts.SetRef+">"+ref)
	}
	sort.Strings(out)
	return out
}

// loggedPackAdmission is the gateway's pack admission with one diagnostic line on a refusal (A1469): the tenant, the declared ref and the refs the tenant is bound to. The refusal itself is unchanged.
func loggedPackAdmission(l *slog.Logger, reg *packRegistry, inner func(tenantID, declared string) error) func(tenantID, declared string) error {
	if inner == nil || l == nil || reg == nil {
		return inner
	}
	return func(tenantID, declared string) error {
		err := inner(tenantID, declared)
		if err != nil {
			l.Warn("pack admission refused", "tenant_id", tenantID, "declared", declared, "bound", strings.Join(reg.boundRefs(tenantID), ","), "set_refs", strings.Join(reg.setRefsOf(tenantID), ","))
		}
		return err
	}
}

// setRefsOf is the set refs the tenant's set was given (`<vertical>@<major>`), or none for a tenant with no set.
func (r *packRegistry) setRefsOf(tenantID string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.setRefs[tenantID]...)
}
