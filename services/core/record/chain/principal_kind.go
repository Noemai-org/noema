package chain

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// KindEndUser is the principal kind the core names for the person an enterprise's end-user-facing service acts for (ruling A1072; INV-14). It is the only name the core's own code uses.
const KindEndUser = "end_user"

// storedEndUserKind is what a record-event v1 to v4 event stores for that kind: record-event.v3 and v4 list it in PrincipalKind and in the principal pattern, the writer is still on v3, and the
// value is hashed into the event, so it can be neither changed nor stored under another name (A1067: stored values stay readable). This constant is the one place the stored name is spelled.
// record-event.v6 (BEN-39 P1d) stores KindEndUser and is signed under its own label (A1680); every stored v1..v4 event keeps the stored name, so StoredKind and KindOfStored stay for
// every reader of a v1..v4 actor and for every writer of a v3 or v4 event. A1072.
var storedEndUserKind = string(contracts.RecordEventV3PrincipalKindCustomer)

// StoredKind is the kind to write into a v1..v4 Record actor for the principal kind kind of the core's current vocabulary: KindEndUser is stored as the v1..v4 name, every other kind is
// unchanged. Every writer of an actor, and every reader that compares one with a principal's, goes through it (or KindOfStored); none spells the stored name itself.
func StoredKind(kind string) string {
	if kind == KindEndUser {
		return storedEndUserKind
	}
	return kind
}

// KindOfStored is the inverse of StoredKind for a kind read from a stored Record actor: the v1..v4 name reads as KindEndUser, every other kind is unchanged.
func KindOfStored(stored string) string {
	if stored == storedEndUserKind {
		return KindEndUser
	}
	return stored
}
