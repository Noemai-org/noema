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
