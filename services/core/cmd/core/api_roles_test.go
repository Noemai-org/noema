package main

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// REQ-API-001, REQ-AUD-003, INV-12 (A1123): the role each route admits. A conversation is started by an end user (its wire value is the pack's end-user role) and by nobody else; a reconstruction is read by audit and
// by nobody else. A token whose one role is not on the route's list gets the edge's 404, so a bench token issued with the wrong role fails every start the same way.
func TestEachRouteAdmitsExactlyItsRole(t *testing.T) {
	clk := clock.NewManual(apiEpoch)
	routes := apiRoutes(Components{Gateway: &inputgateway.Gateway{}, Records: &failingDBs{}, AccessLog: discardLog()}, ids.New(clk, nil))
	want := map[string]session.Role{inputgateway.Route: session.RoleEndUser, reconstruct.Route: session.RoleAudit}
	seen := map[string]bool{}
	for _, r := range routes {
		role, ok := want[r.Pattern]
		if !ok {
			continue
		}
		seen[r.Pattern] = true
		if len(r.Roles) != 1 || r.Roles[0] != role {
			t.Errorf("%s admits %v; want exactly %s", r.Pattern, r.Roles, role)
		}
	}
	for pattern := range want {
		if !seen[pattern] {
			t.Errorf("%s is not in the route table", pattern)
		}
	}
	if string(session.RoleEndUser) != packEndUserRole {
		t.Errorf("the end user's wire role is %q; the pack's role file gives the case-opening capability to %q", session.RoleEndUser, packEndUserRole)
	}
}
