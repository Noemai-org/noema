package read_test

// UI-08 (R20 of 2 Jan 2027, the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-16): the operator's list of open holds is paged with a cursor, and the page size is the
// caller's (a config field with no default). An open hold is one with no closing decision and that has not expired. SYNTHETIC data (AGENT-25).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/trust/held"
)

func TestTheListOfOpenHoldsIsPagedByACursorNewestFirstAndNeverRepeatsOrSkips(t *testing.T) {
	w := newWorld(t)
	for i, ref := range []string{"one", "two", "three", "four", "five"} {
		w.holdOf(tenantA, "hld_"+ref, "inv_"+ref, "dec_"+ref, held.NotSent)
		_ = i
		w.clk.Advance(time.Minute)
	}
	w.holdOf(tenantB, "hld_other", "inv_other", "dec_other", held.NotSent)
	var got []string
	cursor, pages := "", 0
	for {
		page, err := w.console[tenantA].OpenHolds(ctx(t), cursor, 2, w.clk.Now())
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, h := range page.Items {
			got = append(got, h.Ref)
		}
		if page.Next == "" {
			break
		}
		if pages > 5 {
			t.Fatal("the cursor never ends")
		}
		cursor = page.Next
	}
	want := []string{"hld_five", "hld_four", "hld_three", "hld_two", "hld_one"}
	if pages != 3 || len(got) != len(want) {
		t.Fatalf("pages %d, holds %v; want 3 pages and %v", pages, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("holds %v, want %v (newest first, none of another tenant's)", got, want)
		}
	}
}

func TestAnExpiredHoldIsNotOpenAndTheListRefusesNoPageSizeABadCursorAndNoClock(t *testing.T) {
	w := newWorld(t)
	w.holdOf(tenantA, "hld_one", "inv_one", "dec_one", held.NotSent) // expires a day after w.clk's now
	page, err := w.console[tenantA].OpenHolds(ctx(t), "", 10, w.clk.Now().Add(25*time.Hour))
	if err != nil || len(page.Items) != 0 || page.Next != "" {
		t.Errorf("after the expiry: %+v %v", page, err)
	}
	if _, err := w.console[tenantA].OpenHolds(ctx(t), "", 0, w.clk.Now()); !errors.Is(err, read.ErrBadPage) {
		t.Errorf("a page size of none: %v, want ErrBadPage (no default, AGENT-16)", err)
	}
	if _, err := w.console[tenantA].OpenHolds(ctx(t), "", -3, w.clk.Now()); !errors.Is(err, read.ErrBadPage) {
		t.Errorf("a negative page size: %v", err)
	}
	if _, err := w.console[tenantA].OpenHolds(ctx(t), "not a cursor", 10, w.clk.Now()); !errors.Is(err, read.ErrBadCursor) {
		t.Errorf("a bad cursor: %v, want ErrBadCursor", err)
	}
	if _, err := w.console[tenantA].OpenHolds(ctx(t), "", 10, time.Time{}); !errors.Is(err, read.ErrBadPage) {
		t.Errorf("no clock: %v", err)
	}
}

func TestACursorOfAnotherTenantNamesNothingOfAnotherTenant(t *testing.T) { // INV-12: a cursor is a position, never a key
	w := newWorld(t)
	w.holdOf(tenantB, "hld_bee", "inv_bee", "dec_bee", held.NotSent)
	w.clk.Advance(time.Minute)
	w.holdOf(tenantA, "hld_one", "inv_one", "dec_one", held.NotSent)
	b, err := w.console[tenantB].OpenHolds(ctx(t), "", 1, w.clk.Now())
	if err != nil || len(b.Items) != 1 {
		t.Fatalf("B: %+v %v", b, err)
	}
	a, err := w.console[tenantA].OpenHolds(ctx(t), b.Next, 5, w.clk.Now())
	if err == nil {
		for _, h := range a.Items {
			if h.Ref == "hld_bee" {
				t.Fatalf("A reads B's hold through B's cursor: %+v", a)
			}
		}
	}
}
