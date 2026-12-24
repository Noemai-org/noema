package portread_test

// EXE-18 (A1858, PERD 27.2; REQ-EXE-002; INV-03, INV-19; SYNTHETIC): the epoch increments only on a status the pack declares terminal. Any other status, one the core has never seen included,
// leaves the epoch where it is.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
)

func inStatus(id, status string, epoch int64) adapters.CaseRecord {
	c := csCase(id)
	c.Status, c.Epoch = status, epoch
	return c
}

func terminalEpoch(t *testing.T, declared []string, items ...adapters.CaseRecord) int {
	t.Helper()
	g := csNew()
	g.r = g.r.WithTerminalStatuses(declared)
	answers(g, csCasePage(true, items...), nil)
	e, err := epochRun(t, g, nil)
	if err != nil {
		t.Fatalf("declared %v: %v", declared, err)
	}
	return e
}

func TestTheEpochFollowsTheStatusesThePackDeclares(t *testing.T) { // A1858
	for name, tc := range map[string]struct {
		declared []string
		items    []adapters.CaseRecord
		want     int
	}{
		"a declared status":                        {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "Done", 1)}, 2},
		"the second of two declared statuses":      {[]string{"Done", "Declined"}, []adapters.CaseRecord{inStatus("c1", "Declined", 3)}, 4},
		"the highest of two finished records":      {[]string{"Done", "Declined"}, []adapters.CaseRecord{inStatus("c1", "Declined", 1), inStatus("c2", "Done", 2)}, 3},
		"a status the pack does not list":          {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "Archived", 5)}, 1},
		"today's word, when the pack lists others": {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "CLOSED", 5)}, 1},
		"another letter case":                      {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "DONE", 5)}, 1},
		"a longer word that contains it":           {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "Not Done", 5)}, 1},
		"an unlisted one beside a finished one":    {[]string{"Done"}, []adapters.CaseRecord{inStatus("c1", "Done", 1), inStatus("c2", "Archived", 7)}, 2},
	} {
		if got := terminalEpoch(t, tc.declared, tc.items...); got != tc.want {
			t.Errorf("%s: epoch %d, want %d", name, got, tc.want)
		}
	}
}

func TestADestinationWithNoStatusNeverMovesTheEpoch(t *testing.T) { // A1883: the pack declares no status at all, which is not the same as a pack with no handoff
	for _, declared := range [][]string{nil, {}} {
		if got := terminalEpoch(t, declared, inStatus("c1", "CLOSED", 4), inStatus("c2", "Done", 6)); got != 1 {
			t.Errorf("declared %#v: epoch %d, want 1", declared, got)
		}
	}
}

func TestDeclaringOneReadersStatusesLeavesAnotherPacksReaderAlone(t *testing.T) { // the composition shares one reader between the packs of a tenant
	g := csNew()
	declared := []string{"Done"}
	mine := g.r.WithTerminalStatuses(declared)
	declared[0] = "CLOSED"
	answers(g, csCasePage(true, inStatus("c1", "CLOSED", 1)), nil)
	if e, err := epochRun(t, g, nil); err != nil || e != 2 {
		t.Errorf("the shared reader changed: epoch %d %v, want 2", e, err)
	}
	g.r = mine
	if e, err := epochRun(t, g, nil); err != nil || e != 1 {
		t.Errorf("the pack's own reader follows a list changed after the fact: epoch %d %v, want 1", e, err)
	}
}

func TestDeclaringTodaysWordChangesNothing(t *testing.T) { // a pack that moves to `handoff` with today's status keeps every stored epoch, so every stored key
	for _, status := range []string{"OPEN", "ROUTED", "CLOSED", "closed", "Archived"} {
		for _, epoch := range []int64{1, 2, 41} {
			g := csNew()
			answers(g, csCasePage(true, inStatus("c1", status, epoch)), nil)
			before, err := epochRun(t, g, nil)
			if err != nil {
				t.Fatal(err)
			}
			if after := terminalEpoch(t, []string{"CLOSED"}, inStatus("c1", status, epoch)); after != before {
				t.Errorf("%s at %d: %d before the declaration, %d after", status, epoch, before, after)
			}
		}
	}
}
