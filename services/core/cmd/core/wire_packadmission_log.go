package main

import (
	"log/slog"
	"sort"
	"strings"
)

// boundRefs is the full refs of the packs the tenant's set holds, sorted, or none for a tenant with no set. They are pack refs (`<id>@<x.y.z>`), never a message or a value.
func (r *packRegistry) boundRefs(tenantID string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.tenants[tenantID]))
	for ref := range r.tenants[tenantID] {
		out = append(out, ref)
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
			l.Warn("pack admission refused", "tenant_id", tenantID, "declared", declared, "bound", strings.Join(reg.boundRefs(tenantID), ","))
		}
		return err
	}
}
