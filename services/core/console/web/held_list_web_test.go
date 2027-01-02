package web_test

// UI-08 (R20 and R31 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-13, AGENT-16): the operator's list of open holds, the only operator list route. One page
// at a time. The page size, the largest page a request may ask for, the life of a cursor and the key that seals it are the enterprise's settings, all required and none with a default. A page over the largest is
// refused with a 400, never clamped. A cursor is sealed: it is bound to the tenant, the person and the page size it was made for, it expires, and a cursor that is altered, another person's, for another page size or
// expired is refused in words, never answered with the first page. All values are SYNTHETIC test values (AGENT-25), never a recommendation.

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
	pages   map[string]web.HoldsPage // by the reader's own cursor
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

func (f *fakeHoldList) asked() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.sizes) }

func aHold(ref string) web.HoldRow {
	return web.HoldRow{Ref: "hld_" + ref, ActionRef: "inv_" + ref, State: "NOT_SENT", ActionText: "Move a bounded amount between two of the enterprise's own accounts",
		HoldReason: "The balance read is older than the freshness limit.", CreatedAt: t0, NotAfter: t0.Add(time.Hour)}
}

const (
	testPageSize = 2
	testPageMax  = 4
	testCursorTL = 60 * time.Second
)

var testCursorKey = []byte(strings.Repeat("k", 32)) // SYNTHETIC

func holdListRig(t *testing.T, f *fakeHoldList) *rig {
	t.Helper()
	r, _ := heldRig(t, newHeld(), 300, func(c *web.Config) {
		c.HoldList, c.HoldPageSize, c.HoldPageMax, c.HoldCursorKey, c.HoldCursorTTL = f, testPageSize, testPageMax, testCursorKey, testCursorTL
	})
	return r
}

func twoPages() *fakeHoldList {
	return &fakeHoldList{pages: map[string]web.HoldsPage{"": {Rows: []web.HoldRow{aHold("a1"), aHold("a2")}, Next: "Y3Vyc29y"}, "Y3Vyc29y": {Rows: []web.HoldRow{aHold("a3")}}}}
}

func readList(t *testing.T, res *resp) contracts.ConsoleHoldListV1 {
	t.Helper()
	var v contracts.ConsoleHoldListV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &v) != nil {
		t.Fatalf("the list answered %d %s", res.StatusCode, res.Body)
	}
	return v
}

func TestTheOpenHoldsArePagedByASealedCursorAndTheSizeIsTheEnterprisesOwn(t *testing.T) {
	f := twoPages()
	b := holdListRig(t, f).browser()
	b.signIn("holder")
	first := readList(t, b.get("/console/v1/holds"))
	if len(first.Holds) != 2 || first.NextCursor == nil || *first.NextCursor == "Y3Vyc29y" || strings.Contains(*first.NextCursor, "Y3Vyc29y") {
		t.Fatalf("first page %+v: the cursor must be sealed, not the reader's own", first)
	}
	last := readList(t, b.get("/console/v1/holds?cursor="+*first.NextCursor))
	if len(last.Holds) != 1 || last.NextCursor != nil {
		t.Fatalf("last page %+v", last)
	}
	if len(f.sizes) != 2 || f.sizes[0] != testPageSize || f.sizes[1] != testPageSize || f.cursors[1] != "Y3Vyc29y" {
		t.Errorf("the reader was asked for sizes %v and cursors %v; want the configured size both times and its own cursor inside the sealed one", f.sizes, f.cursors)
	}
}

func TestARequestMayAskForASmallerOrAnEqualPageUpToTheLargestAndNeverMore(t *testing.T) {
	f := twoPages()
	b := holdListRig(t, f).browser()
	b.signIn("holder")
	readList(t, b.get("/console/v1/holds?limit=1"))
	readList(t, b.get("/console/v1/holds?limit=4"))
	if f.sizes[0] != 1 || f.sizes[1] != testPageMax {
		t.Fatalf("the reader was asked for %v; want 1 and %d as asked", f.sizes, testPageMax)
	}
	before := f.asked()
	for _, bad := range []string{"5", "0", "-1", "abc", "1.5", "04", "99999999999", ""} {
		res := b.get("/console/v1/holds?limit=" + bad)
		if bad == "" {
			continue
		}
		if res.StatusCode != 400 {
			t.Errorf("limit=%q: %d, want 400 and never a clamped page", bad, res.StatusCode)
		}
	}
	if f.asked() != before {
		t.Errorf("the reader was asked %d times for a limit that is not allowed", f.asked()-before)
	}
}

func TestACursorThatIsAlteredAnotherPersonsForAnotherSizeOrExpiredIsRefusedInWordsAndNeverStartsOver(t *testing.T) {
	f := twoPages()
	r := holdListRig(t, f)
	b := r.browser()
	b.signIn("holder")
	cur := *readList(t, b.get("/console/v1/holds")).NextCursor
	asked := f.asked()
	refused := func(name, query string, br *browser) {
		t.Helper()
		res := br.get("/console/v1/holds?" + query)
		if res.StatusCode != 400 || strings.Contains(res.Body, "hld_") {
			t.Errorf("%s: %d %s; want a 400 in words and no hold", name, res.StatusCode, res.Body)
		}
	}
	tampered := []byte(cur)
	tampered[len(tampered)/2] ^= 0x01
	refused("altered", "cursor="+string(tampered), b)
	refused("truncated", "cursor="+cur[:len(cur)-4], b)
	refused("another page size", "limit=3&cursor="+cur, b)
	other := r.browser()
	other.signIn("decider") // another ops person
	refused("another person's", "cursor="+cur, other)
	if f.asked() != asked {
		t.Errorf("the reader was asked %d times for a cursor that was refused", f.asked()-asked)
	}
	r.clk.Add(testCursorTL + time.Second)
	res := b.get("/console/v1/holds?cursor=" + cur)
	if res.StatusCode != 400 || !strings.Contains(res.Body, "expired") {
		t.Errorf("expired: %d %s; want a 400 that says the link has expired", res.StatusCode, res.Body)
	}
	if f.asked() != asked {
		t.Errorf("an expired cursor reached the reader")
	}
}

func TestTheListOfOpenHoldsIsForAnOpsPersonAndOnlyWhenEverySettingIsGiven(t *testing.T) {
	f := twoPages()
	r := holdListRig(t, f)
	for _, person := range []string{"approver", "auditor"} {
		b := r.browser()
		b.signIn(person)
		if res := b.get("/console/v1/holds"); res.StatusCode != 404 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	if f.asked() != 0 {
		t.Errorf("the reader was asked %d times for a person who may not read", f.asked())
	}
	off, _ := heldRig(t, newHeld(), 300) // no list given: the one 404
	b := off.browser()
	b.signIn("holder")
	if res := b.get("/console/v1/holds"); res.StatusCode != 404 {
		t.Errorf("no list given: %d, want the one 404", res.StatusCode)
	}
}

// AGENT-16: a list with a missing page size, largest page, key or cursor life does not start, and a key too short to seal does not start either.
func TestTheListDoesNotStartWithAnySettingMissing(t *testing.T) {
	f := twoPages()
	for name, mutate := range map[string]func(c *web.Config){
		"no page size":       func(c *web.Config) { c.HoldPageSize = 0 },
		"no largest page":    func(c *web.Config) { c.HoldPageMax = 0 },
		"largest below size": func(c *web.Config) { c.HoldPageMax = c.HoldPageSize - 1 },
		"no key":             func(c *web.Config) { c.HoldCursorKey = nil },
		"a key too short":    func(c *web.Config) { c.HoldCursorKey = []byte("short") },
		"no cursor life":     func(c *web.Config) { c.HoldCursorTTL = 0 },
		"no list but a size": func(c *web.Config) { c.HoldList = nil },
	} {
		var err error
		newRigWith(t, rigOpts{actions: true, ops: newOps(), reads: newReads(), newErr: &err, mutate: func(c *web.Config) {
			heldRigConfig(t, c, newHeld())
			c.HoldList, c.HoldPageSize, c.HoldPageMax, c.HoldCursorKey, c.HoldCursorTTL = f, testPageSize, testPageMax, testCursorKey, testCursorTL
			mutate(c)
		}})
		if err == nil {
			t.Errorf("%s: the console started", name)
		}
	}
}

func TestABadPlainCursorAnUnreadableListAndAHoldWithADigitRunAreRefusedAndShowNothing(t *testing.T) {
	f := twoPages()
	b := holdListRig(t, f).browser()
	b.signIn("holder")
	for _, c := range []string{"a%20b", strings.Repeat("a", 600), "x%2Fy"} {
		if res := b.get("/console/v1/holds?cursor=" + c); res.StatusCode != 400 {
			t.Errorf("cursor %q: %d, want 400", c, res.StatusCode)
		}
	}
	f.err = context.DeadlineExceeded
	if res := b.get("/console/v1/holds"); res.StatusCode == 200 {
		t.Errorf("an unreadable list answered 200: %s", res.Body)
	}
	f.err = nil
	bad := aHold("a9")
	bad.ActionText = "Card 4111 1111 1111 1111"
	f.pages[""] = web.HoldsPage{Rows: []web.HoldRow{bad}}
	if res := b.get("/console/v1/holds"); res.StatusCode == 200 || strings.Contains(res.Body, "4111") {
		t.Errorf("a hold with a digit run was shown: %d %s", res.StatusCode, res.Body)
	}
}
