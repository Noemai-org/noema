package verify_test

// REC-07 / REQ-AUD-007 (Founder ruling of 28 Dec 2026; INV-11, INV-21): a finding that a verified correction voids is never deleted or hidden. The verification report keeps it, marked as voided, so a
// reader of the report sees both the wrong anchor and the correction that voided it; the Record keeps the correction's own event. A voided finding is not a halt and not a finding; it is a counted marker.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

func TestAVoidedFindingStaysOnTheReportWithAVoidMarker(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 4)
	k1, v1 := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.wrongAnchor(t, store, "ten_aa", 3, "b") // a second wrong anchor, never corrected
	w.correction(t, store, "ten_aa", k1, v1, nil)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	a := rep.Results[0].Anchor
	if a.Findings != 1 || a.Voided != 1 || a.Anchors != 2 {
		t.Fatalf("anchor report %+v: want 1 finding left, 1 voided finding marked, and both wrong anchors still counted as read", a)
	}
	if rep.Results[0].Finding == nil || rep.Results[0].Finding.Seq != 3 {
		t.Fatalf("result %+v: only the uncorrected anchor may halt", rep.Results[0])
	}
}

func TestAFullyVoidedTenantReportsTheVoidAndIsNoLongerHalting(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	rep, err := w.v.Run(ctx(t))
	if err != nil || !rep.Clean() {
		t.Fatalf("%+v, %v", rep, err)
	}
	if a := rep.Results[0].Anchor; a.Voided != 1 || a.Findings != 0 || a.Outcome != verify.AnchorOK {
		t.Fatalf("anchor report %+v: a voided finding is marked, not erased, and is not a finding", a)
	}
}

func TestNothingIsMarkedVoidedWhenNothingWasVoided(t *testing.T) {
	cases := map[string]func(t *testing.T, w *world, store *memStore, key, version string){
		"no correction at all": func(t *testing.T, w *world, store *memStore, key, version string) {},
		"a correction the Record does not hold": func(t *testing.T, w *world, store *memStore, key, version string) {
			w.v.Corrections = &recordEvidence{holds: false}
			w.correction(t, store, "ten_aa", key, version, nil)
		},
		"a correction that names no stored anchor": func(t *testing.T, w *world, store *memStore, key, version string) {
			w.correction(t, store, "ten_aa", key, "not-"+version, nil)
		},
		"a correction whose signature is not the Record key's": func(t *testing.T, w *world, store *memStore, key, version string) {
			w.correction(t, store, "ten_aa", key, version, func(c *anchor.Correction) { c.Reason = "A different reason, signed for another document." })
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withCorrections(store)
			w.appendN(t, "ten_aa", 3)
			key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
			setup(t, w, store, key, version)
			rep, err := w.v.Run(ctx(t))
			if err != nil {
				t.Fatal(err)
			}
			if a := rep.Results[0].Anchor; a.Voided != 0 || a.Findings < 1 {
				t.Fatalf("anchor report %+v: nothing voided, so nothing may be marked voided and the finding stays", a)
			}
		})
	}
}
