package chain_test

// A1072, A1067, INV-14: the core names an end user `end_user`; a v1 to v4 Record event still stores the end user under its v1..v4 name (record-event.v3 PrincipalKind and its principal pattern), and the Record
// must keep reading and writing it unchanged. StoredKind and KindOfStored are the one place that maps the two. A record-event v5 follow-up (its own signing label, SR condition 3) retires
// the mapping. SYNTHETIC data.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var stored = string(contracts.RecordEventV3PrincipalKindCustomer)

func TestTheEndUserKindMapsToTheStoredKindOfEveryV1ToV4Event(t *testing.T) {
	if got := chain.StoredKind(chain.KindEndUser); got != stored {
		t.Fatalf("StoredKind(%q) = %q, want the stored v1..v4 kind", chain.KindEndUser, got)
	}
	if got := chain.KindOfStored(stored); got != chain.KindEndUser {
		t.Fatalf("KindOfStored(stored) = %q, want %q", got, chain.KindEndUser)
	}
	for _, k := range []string{"operator", "approver", "auditor", "regulator", "admin", "", strings.ToUpper(stored), "end_user_x"} {
		if chain.StoredKind(k) != k && k != "" {
			t.Errorf("StoredKind(%q) = %q, want the kind unchanged", k, chain.StoredKind(k))
		}
		if chain.KindOfStored(k) != k {
			t.Errorf("KindOfStored(%q) = %q, want the kind unchanged", k, chain.KindOfStored(k))
		}
	}
	if chain.StoredKind("") != "" {
		t.Errorf("StoredKind(\"\") = %q, want empty", chain.StoredKind(""))
	}
}

// The stored kind of the end user is one the Record accepts as a person's actor today (record-event.v3), so an actor built from it is never refused for its kind.
func TestTheStoredKindOfTheEndUserIsAKindTheRecordAccepts(t *testing.T) {
	stored := chain.StoredKind(chain.KindEndUser)
	found := false
	for _, k := range chain.PrincipalKinds() {
		found = found || k == stored
	}
	if !found {
		t.Fatalf("the stored kind %q is not in chain.PrincipalKinds() = %v", stored, chain.PrincipalKinds())
	}
	if chain.KindOfStored(stored) != chain.KindEndUser {
		t.Fatalf("the stored kind %q does not read back as %q", stored, chain.KindEndUser)
	}
}
