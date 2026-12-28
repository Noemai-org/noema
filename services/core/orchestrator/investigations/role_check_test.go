package investigations

// A1072, A1050, INV-12: the roles a new investigation row may carry are the roles of the edge's session package, so the store names no role of its own. The stored value of the end user's
// role stays what migration 0036's CHECK (principal_role_form) lists until a new migration moves it (A1072 follow-up, with the pack's roles); this test fails the day the edge's role values and
// that CHECK part, so a row is never refused by the database for a role the store accepted. SYNTHETIC data.

import (
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

func TestTheStoreAcceptsExactlyTheEdgesRolesAndTheMigrationsCheckListsThem(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/0036_investigation_session.sql")
	if err != nil {
		t.Fatal(err)
	}
	var check string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "investigation_principal_role_form") {
			check = line
		}
	}
	if check == "" {
		t.Fatal("migration 0036 has no investigation_principal_role_form check")
	}
	want := []session.Role{session.RoleEndUser, session.RoleOps, session.RoleApprover, session.RoleAudit}
	if len(roles) != len(want) {
		t.Fatalf("the store accepts %d roles, want the edge's %d", len(roles), len(want))
	}
	for _, r := range want {
		if !roles[string(r)] {
			t.Errorf("the store does not accept the edge's role %q", r)
		}
		if !strings.Contains(check, "'"+string(r)+"'") {
			t.Errorf("migration 0036's check does not list the edge's role %q", r)
		}
	}
}
