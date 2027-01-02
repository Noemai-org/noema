package web_test

// UI-08 (R20 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-13, AGENT-16): the operator's list of open holds. One page at a time, the page size is the
// enterprise's setting and is handed to the reader as it is (no default), the cursor is passed through, and an ops person alone reads it. All values are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type fakeHoldList struct {
	mu      sync.Mutex
	pages   map[string]web.HoldsPage // by the cursor asked
	err     error
	cursors []string
	sizes   []int
}

func (f *fakeHoldList) OpenHolds(_ context.Context, cursor string, size int) (web.HoldsPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cursors, f.sizes = append(f.cursors, cursor), append(f.sizes, size)
	if f.err != nil {
		return web.HoldsPage{}, f.err
	}
	return f.pages[cursor], nil
}

func aHold(ref string) web.HoldRow {
	return web.HoldRow{Ref: "hld_" + ref, ActionRef: "inv_" + ref, State: "NOT_SENT", ActionText: "Move a bounded amount between two of the enterprise's own accounts",
		HoldReason: "The balance read is older than the freshness limit.", CreatedAt: t0, NotAfter: t0.Add(time.Hour)}
}

func holdListRig(t *testing.T, f *fakeHoldList, size int) *rig {
	t.Helper()
	r, _ := heldRig(t, newHeld(), 300, func(c *web.Config) { c.HoldList, c.HoldPageSize = f, size })
	return r
}

func TestTheOpenHoldsArePagedAndThePageSizeIsTheEnterprisesOwn(t *testing.T) {
	f := &fakeHoldList{pages: map[string]web.HoldsPage{"": {Rows: []web.HoldRow{aHold("a1"), aHold("a2")}, Next: "Y3Vyc29y"}, "Y3Vyc29y": {Rows: []web.HoldRow{aHold("a3")}}}}
	b := holdListRig(t, f, 2).browser()
	b.signIn("holder")
	res := b.get("/console/v1/holds")
	var first contracts.ConsoleHoldListV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &first) != nil || len(first.Holds) != 2 || first.NextCursor == nil || *first.NextCursor != "Y3Vyc29y" {
		t.Fatalf("first page: %d %s", res.StatusCode, res.Body)
	}
	res = b.get("/console/v1/holds?cursor=Y3Vyc29y")
	var last contracts.ConsoleHoldListV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &last) != nil || len(last.Holds) != 1 || last.NextCursor != nil {
		t.Fatalf("last page: %d %s", res.StatusCode, res.Body)
	}
	if len(f.sizes) != 2 || f.sizes[0] != 2 || f.sizes[1] != 2 || f.cursors[1] != "Y3Vyc29y" {
		t.Errorf("the reader was asked for sizes %v and cursors %v; want the configured 2 both times and the cursor as given", f.sizes, f.cursors)
	}
}

func TestTheListOfOpenHoldsIsForAnOpsPersonAndOnlyWhenTheSettingIsGiven(t *testing.T) {
	f := &fakeHoldList{pages: map[string]web.HoldsPage{"": {Rows: []web.HoldRow{aHold("a1")}}}}
	r := holdListRig(t, f, 5)
	for _, person := range []string{"approver", "auditor"} {
		b := r.browser()
		b.signIn(person)
		if res := b.get("/console/v1/holds"); res.StatusCode != 404 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	if len(f.sizes) != 0 {
		t.Errorf("the reader was asked %d times for a person who may not read", len(f.sizes))
	}
	off := holdListRig(t, &fakeHoldList{}, 0).browser() // no page size: no list (AGENT-16)
	off.signIn("holder")
	if res := off.get("/console/v1/holds"); res.StatusCode != 404 {
		t.Errorf("no page size given: %d, want the one 404", res.StatusCode)
	}
}

func TestABadCursorAnUnreadableListAndAHoldWithADigitRunAreRefusedAndShowNothing(t *testing.T) {
	f := &fakeHoldList{pages: map[string]web.HoldsPage{"": {Rows: []web.HoldRow{aHold("a1")}}}}
	b := holdListRig(t, f, 5).browser()
	b.signIn("holder")
	for _, c := range []string{"a%20b", strings.Repeat("a", 300), "x%2Fy"} {
		if res := b.get("/console/v1/holds?cursor=" + c); res.StatusCode != 400 {
			t.Errorf("cursor %q: %d, want 400", c, res.StatusCode)
		}
	}
	if len(f.sizes) != 0 {
		t.Errorf("the reader was asked for a cursor that is not one")
	}
	f.err = context.DeadlineExceeded
	if res := b.get("/console/v1/holds"); res.StatusCode == 200 {
		t.Errorf("an unreadable list answered 200: %s", res.Body)
	}
	f.err = nil
	bad := aHold("a2")
	bad.ActionText = "Card 4111 1111 1111 1111"
	f.pages[""] = web.HoldsPage{Rows: []web.HoldRow{bad}}
	if res := b.get("/console/v1/holds"); res.StatusCode == 200 || strings.Contains(res.Body, "4111") {
		t.Errorf("a hold with a digit run was shown: %d %s", res.StatusCode, res.Body)
	}
}
