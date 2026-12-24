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

// A1680 (SR finding 3), A1072: a v1 to v4 event stores the end user under the stored name and a v6 event under end_user. A reader of either reads the kind through
// KindOfStored and gets KindEndUser for both; the two rows verify, each under its own version. This pins the reader's rule: it never compares a stored kind with a
// literal name. SYNTHETIC rows.
func TestAReaderReadsTheEndUserOfV4AndOfV6AsTheSameKind(t *testing.T) {
	for _, c := range []struct{ version, actor string }{
		{"4.0", chain.StoredKind(chain.KindEndUser) + ":usr_SYN01"},
		{"3.0", chain.StoredKind(chain.KindEndUser) + ":usr_SYN01"},
		{"6.0", chain.KindEndUser + ":usr_SYN01"},
	} {
		if n, err := chain.VerifyRows("ten_ver", []chain.Row{v6Row(t, "GRANT_SPENT", c.actor, "", c.version, c.version)}); err != nil || n != 1 {
			t.Fatalf("%s %s: verified %d, err %v; want OK", c.version, c.actor, n, err)
		}
		kind, _, ok := strings.Cut(c.actor, ":")
		if !ok || chain.KindOfStored(kind) != chain.KindEndUser {
			t.Errorf("%s: KindOfStored(%q) = %q, want %q", c.version, kind, chain.KindOfStored(kind), chain.KindEndUser)
		}
	}
	if chain.StoredKind(chain.KindEndUser) == chain.KindEndUser {
		t.Fatal("the v1 to v4 stored name equals end_user: the pin above would be vacuous")
	}
}
