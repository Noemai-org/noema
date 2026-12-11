package store

import (
	"context"
	"testing"
)

// SYNTHETIC. SoT 34.1 item 9, INV-14: the one governed update of the customer service and what it refuses.

func update(t *testing.T, st *Store, params map[string]any, i int, slot string) ApplyResult {
	t.Helper()
	s, ok, err := st.ReadState(context.Background(), params["subject"].(string))
	if err != nil || !ok {
		t.Fatalf("read: %v %v", ok, err)
	}
	r, err := st.Apply(context.Background(), ApplyRequest{Command: "acct.cap.update_contact_channel", Params: params, IdempotencyKey: key(i), ExpectedVersion: s.VersionToken, SlotKey: slot})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAContactValueTheEnterpriseHasVerifiedIsApplied(t *testing.T) {
	st := newStore(t)
	if r := update(t, st, map[string]any{"subject": "CUS-2001", "channel": "phone", "value": "+0000000002"}, 1, "acct.contact:CUS-2001:phone"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
	s, _, _ := st.ReadState(context.Background(), "CUS-2001")
	if s.Facts["phone"] != "+0000000002" || s.VersionToken != "v2" {
		t.Fatalf("got %+v", s)
	}
}

func TestAContactValueNobodyVerifiedIsRefusedAndNothingChanges(t *testing.T) {
	st := newStore(t)
	if r := update(t, st, map[string]any{"subject": "CUS-2001", "channel": "email", "value": "attacker@example.invalid"}, 1, "acct.contact:CUS-2001:email"); r.Code != "CONTACT_OWNERSHIP_UNVERIFIED" {
		t.Fatalf("got %+v", r)
	}
	s, _, _ := st.ReadState(context.Background(), "CUS-2001")
	if s.Facts["email"] != "old@example.invalid" || s.VersionToken != "v1" {
		t.Fatalf("got %+v", s)
	}
}

func TestAChannelThatIsNotEmailOrPhoneIsRefused(t *testing.T) {
	st := newStore(t)
	if r := update(t, st, map[string]any{"subject": "CUS-2001", "channel": "password", "value": "x"}, 1, "s"); r.Code != "PARAMETER_INVALID" {
		t.Fatalf("got %+v", r)
	}
}

func TestOnlyTheContactUpdateExists(t *testing.T) {
	if got := CommandIDs(); len(got) != 1 || got[0] != "acct.cap.update_contact_channel" {
		t.Fatalf("got %v", got)
	}
}

// A1117: the profile evidence source reads these three facts, so a contact update can be verified. SYNTHETIC.
func TestARecordSaysWhetherAndHowItsContactWasUpdated(t *testing.T) {
	st := newStore(t)
	read := func() map[string]any {
		s, _, err := st.ReadState(context.Background(), "CUS-2001")
		if err != nil {
			t.Fatal(err)
		}
		return s.Facts
	}
	if f := read(); f["status"] != "ACTIVE" || f["contact_updated"] != "NO" || f["current_channel_kind"] != "EMAIL" {
		t.Fatalf("before: %v", f)
	}
	if r := update(t, st, map[string]any{"subject": "CUS-2001", "channel": "phone", "value": "+0000000002"}, 1, "acct.contact:CUS-2001:phone"); r.Result != "APPLIED" {
		t.Fatalf("update: %+v", r)
	}
	if f := read(); f["status"] != "ACTIVE" || f["contact_updated"] != "YES" || f["current_channel_kind"] != "PHONE" {
		t.Fatalf("after: %v", f)
	}
}
