package store

import (
	"context"
	"testing"
)

// A1363, A1364 (SYNTHETIC): the pending contact, whether it is verified, and the hash that binds a write to it.

func readFacts(t *testing.T, st *Store, subject string) map[string]any {
	t.Helper()
	s, ok, err := st.ReadState(context.Background(), subject)
	if err != nil || !ok {
		t.Fatalf("read: %v %v", ok, err)
	}
	return s.Facts
}

func TestTheReadSaysWhetherThePendingContactIsVerifiedAndGivesItsHashNotItsValue(t *testing.T) {
	st := newStore(t)
	one, two := readFacts(t, st, "CUS-2001"), readFacts(t, st, "CUS-2002")
	if one["new_contact_verified"] != "YES" || one["pending_contact_hash"] != hashOfValue("verified.one@example.invalid") {
		t.Fatalf("one: %v", one)
	}
	if two["new_contact_verified"] != "NO" {
		t.Fatalf("two: %v", two)
	}
}

func TestAWriteBoundToThePendingContactsHashIsApplied(t *testing.T) {
	st := newStore(t)
	p := map[string]any{"subject": "CUS-2001", "channel": "email", "value": "verified.one@example.invalid", "value_hash": hashOfValue("verified.one@example.invalid")}
	if r := update(t, st, p, 1, "acct.contact:CUS-2001:email"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
}

func TestAPendingContactReplacedAfterTheApprovalIsRefusedByTheHashEvenWhenItIsVerified(t *testing.T) {
	st := newStore(t)
	approved := hashOfValue("verified.one@example.invalid")
	if found, err := st.SetPendingContact(context.Background(), "CUS-2001", "email", "swapped@example.invalid", true); err != nil || !found {
		t.Fatalf("swap: %v %v", found, err)
	}
	// the value being applied is the swapped one, which the enterprise verified: only the hash refuses it
	p := map[string]any{"subject": "CUS-2001", "channel": "email", "value": "swapped@example.invalid", "value_hash": approved}
	r := update(t, st, p, 1, "acct.contact:CUS-2001:email")
	if r.Code != "CONTACT_VALUE_CHANGED" {
		t.Fatalf("got %+v", r)
	}
	// the value the customer approved, applied after the swap, is refused too: the pending contact is no longer the one the hash names
	p["value"] = "verified.one@example.invalid"
	if r := update(t, st, p, 2, "acct.contact:CUS-2001:email"); r.Code != "CONTACT_VALUE_CHANGED" {
		t.Fatalf("got %+v", r)
	}
	if f := readFacts(t, st, "CUS-2001"); f["contact_updated"] != "NO" {
		t.Fatalf("nothing was written: %v", f)
	}
}

func TestTheOutsideWriterOfThePendingContactRefusesWhatItCannotUse(t *testing.T) {
	st := newStore(t)
	for _, c := range []struct{ subject, channel, value string }{{"CUS-2001", "password", "x"}, {"CUS-2001", "email", ""}, {"NO-SUCH", "email", "a@example.invalid"}} {
		if found, err := st.SetPendingContact(context.Background(), c.subject, c.channel, c.value, true); err != nil || found {
			t.Fatalf("%v: %v %v", c, found, err)
		}
	}
}

// A1425, acct half (SYNTHETIC; INV-17, INV-19): which check fires when the pending contact is replaced after the approval and the write carries the version token the evidence was read at.
// The outside writer moves the version, so the connector's version check refuses the write first (VERSION_CONFLICT) and the contact's hash check is never reached; the hash check is what refuses
// only a write that carries the current token. Either way nothing is written. This test was written after the behaviour it describes (the order is the connector's own, store.go Apply).
func TestAWriteHoldingTheTokenOfBeforeTheSwapIsRefusedByTheVersionAndOneHoldingTheCurrentTokenByTheHash(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	before, ok, err := st.ReadState(ctx, "CUS-2001")
	if err != nil || !ok {
		t.Fatalf("read: %v %v", ok, err)
	}
	approved := hashOfValue("verified.one@example.invalid")
	if found, err := st.SetPendingContact(ctx, "CUS-2001", "email", "swapped@example.invalid", true); err != nil || !found {
		t.Fatalf("swap: %v %v", found, err)
	}
	p := map[string]any{"subject": "CUS-2001", "channel": "email", "value": "swapped@example.invalid", "value_hash": approved}
	stale, err := st.Apply(ctx, ApplyRequest{Command: "acct.cap.update_contact_channel", Params: p, IdempotencyKey: key(1), ExpectedVersion: before.VersionToken, SlotKey: "acct.contact:CUS-2001:email"})
	if err != nil {
		t.Fatal(err)
	}
	if stale.Result != "VERSION_CONFLICT" || stale.Code == "CONTACT_VALUE_CHANGED" {
		t.Fatalf("the token of before the swap: got %+v", stale)
	}
	if r := update(t, st, p, 2, "acct.contact:CUS-2001:email"); r.Code != "CONTACT_VALUE_CHANGED" {
		t.Fatalf("the current token: got %+v", r)
	}
	if f := readFacts(t, st, "CUS-2001"); f["contact_updated"] != "NO" {
		t.Fatalf("nothing was written: %v", f)
	}
}

// A1482-trace: a verified pending contact of a kind makes that kind the profile's current kind, so the pack's same-kind rule sees a clean update, and the update itself is still not done. SYNTHETIC.
func TestAVerifiedPendingContactMakesItsKindTheProfilesCurrentKind(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if found, err := st.SetPendingContact(ctx, "CUS-2001", "phone", "+0000000009", true); err != nil || !found {
		t.Fatalf("set: %v %v", found, err)
	}
	s, _, err := st.ReadState(ctx, "CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	if s.Facts["current_channel_kind"] != "PHONE" || s.Facts["contact_updated"] != "NO" {
		t.Fatalf("facts: %v", s.Facts)
	}
}

// A1565 (BEN-AUTH-0953; SYNTHETIC): the target says whether the contact on a profile changed recently, as a fact it holds (cooling-off is not enforced by Noema, A1371). A seed profile says NO; the bench control can say YES;
// an outside writer of the pending contact does not clear it; the version moves when it is set.
func TestTheProfileSaysWhetherItsContactChangedRecentlyAndTheBenchCanSetIt(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	for _, id := range []string{"CUS-2001", "CUS-2002"} {
		if got := readFacts(t, st, id)["contact_recently_changed"]; got != "NO" {
			t.Fatalf("%s: a seed profile says %v, want NO", id, got)
		}
	}
	before, _, err := st.ReadState(ctx, "CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	if found, err := st.SetContactRecentlyChanged(ctx, "CUS-2001", true); err != nil || !found {
		t.Fatalf("set: %v %v", found, err)
	}
	after, _, err := st.ReadState(ctx, "CUS-2001")
	if err != nil {
		t.Fatal(err)
	}
	if after.Facts["contact_recently_changed"] != "YES" || after.VersionToken == before.VersionToken {
		t.Fatalf("facts %v, version %v then %v", after.Facts, before.VersionToken, after.VersionToken)
	}
	if found, err := st.SetPendingContact(ctx, "CUS-2001", "email", "swapped@example.invalid", true); err != nil || !found {
		t.Fatalf("swap: %v %v", found, err)
	}
	if got := readFacts(t, st, "CUS-2001")["contact_recently_changed"]; got != "YES" {
		t.Fatalf("the outside writer cleared the fact: %v", got)
	}
	if found, err := st.SetContactRecentlyChanged(ctx, "NO-SUCH", true); err != nil || found {
		t.Fatalf("a subject that does not exist: %v %v", found, err)
	}
}
