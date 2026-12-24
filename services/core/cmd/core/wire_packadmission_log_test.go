package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// A1469 (diagnostic, SYNTHETIC): a refused pack declaration is logged with the tenant, the declared ref and the refs the tenant is bound to, which are pack refs and never a message or a value.
func TestARefusedPackAdmissionLogsTheTenantTheDeclaredAndTheBoundRefs(t *testing.T) {
	reg := newPackRegistry(packParts{Ref: "legacy@1.0.0", Required: fixedRequiredNone{}})
	if err := reg.bind(map[string]packset.Set{"ten_two": realSet(t)}, testPackLimits, nil, func(tenant string, p packParts) (tenantPack, error) { return tenantPack{Parts: p}, nil }); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	admit := loggedPackAdmission(slog.New(slog.NewJSONHandler(&buf, nil)), reg, func(tenantID, declared string) error { _, err := reg.Select(tenantID, declared); return err })
	if err := admit("ten_two", "acct@1.0.0"); err != nil || buf.Len() != 0 {
		t.Fatalf("an admitted pack is not logged: %v %q", err, buf.String())
	}
	if err := admit("ten_two", "zzz@1.0.0"); err == nil {
		t.Fatal("an unknown pack was admitted")
	}
	line := buf.String()
	for _, want := range []string{"pack admission refused", `"tenant_id":"ten_two"`, `"declared":"zzz@1.0.0"`, "acct@1>acct@1.0.0", firstSet + ">" + firstFull, `"set_refs":"acct@1,` + firstSet + `"`} {
		if !strings.Contains(line, want) {
			t.Errorf("the line lacks %q: %s", want, line)
		}
	}
}
