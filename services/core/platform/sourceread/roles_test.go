package sourceread_test

// EVD-07, PCK-07 B3 (A1108; INV-14): every role a pack's `candidate_features` may name is a role a search may return a value for. pack.v3 holds the closed list and the port holds the same one.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func TestEveryRoleOfTheClosedListIsKnown(t *testing.T) {
	for _, r := range []sourceread.SourceRole{sourceread.RoleQuantityMinor, sourceread.RoleUnit, sourceread.RoleOccurredAt, sourceread.RoleDirection, sourceread.RolePartyName,
		sourceread.RolePartyKnown, sourceread.RolePartyOrdinal, sourceread.RoleContainerSuffix, sourceread.RolePartySuffix} {
		if !r.Known() {
			t.Errorf("%s is a role of the closed list and is not Known", r)
		}
	}
	if sourceread.SourceRole("NOT_A_ROLE").Known() {
		t.Error("a role outside the list is Known")
	}
}
