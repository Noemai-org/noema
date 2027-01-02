package verify_test

// REC-07 / REQ-AUD-007, REQ-AUD-005 (Founder ruling of 28 Dec 2026; INV-11, INV-21): a run that voided a finding stores how many it voided, so the status can say a wrong anchor was found and corrected.
// A run that voided nothing stores none. Every value is SYNTHETIC.

import (
	"testing"
)

func (w *world) storedVoided(t *testing.T, tenant string) []int {
	t.Helper()
	rs, err := w.admin.Query(ctx(t), `SELECT anchor_voided FROM record_verification_result WHERE tenant_id = $1 ORDER BY id`, tenant)
	if err != nil {
		t.Fatalf("read the stored voided counts: %v", err)
	}
	defer rs.Close()
	var out []int
	for rs.Next() {
		var n int
		if err := rs.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestTheVoidedCountOfARunIsStoredWithItsResult(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 4)
	k1, v1 := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.wrongAnchor(t, store, "ten_aa", 3, "b") // never corrected: still a finding, not voided
	w.correction(t, store, "ten_aa", k1, v1, nil)
	if _, err := w.v.Run(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if got := w.storedVoided(t, "ten_aa"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("stored voided counts %v, want [1]: the run voided one finding and left one", got)
	}
}

func TestARunThatVoidedNothingStoresNone(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	w.wrongAnchor(t, store, "ten_aa", 2, "a")
	if _, err := w.v.Run(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if got := w.storedVoided(t, "ten_aa"); len(got) != 1 || got[0] != 0 {
		t.Fatalf("stored voided counts %v, want [0]: nothing was voided", got)
	}
}
