package list_test

// EXE-18 (REQ-TRU-010, REQ-TRU-017, REQ-UI-003; A1855, A1891, A2049; SR's finding on noema#1699): a handoff whose decision names no mode in which a matter is handed off is still in the list, never waiting, and
// is not said to wait. Only SHADOW is said to be "would have handed off". All data is SYNTHETIC.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
)

func TestOnlyALiveModeWaitsAndNoItemVanishes(t *testing.T) {
	const notOpenable = list.Status("NOT_OPENABLE")
	w := newWorld(t)
	v := w.chosen(tenantA, "Operator console", 0)
	waits := 0
	for suffix, c := range map[string]struct {
		more   map[string]any
		shown  string
		status list.Status
	}{
		"nomode": {nil, "", notOpenable}, "null1": {map[string]any{"mode": nil}, "", notOpenable}, "empty": {map[string]any{"mode": ""}, "", notOpenable},
		"word1": {map[string]any{"mode": "LIVE"}, "", notOpenable}, "obj1": {map[string]any{"mode": map[string]any{"mode": "GOVERNED"}}, "", notOpenable},
		"off1": {map[string]any{"mode": "OFF"}, "OFF", notOpenable}, "read1": {map[string]any{"mode": "READ"}, "READ", notOpenable},
		"shade1": {map[string]any{"mode": "SHADOW"}, "SHADOW", list.NotSentShadow},
		"assi1":  {map[string]any{"mode": "ASSISTED"}, "ASSISTED", list.WaitingToOpen}, "gove1": {map[string]any{"mode": "GOVERNED"}, "GOVERNED", list.WaitingToOpen},
	} {
		for _, version := range []int64{unset, v} {
			ref := w.escalated(tenantA, suffix+string(rune('a'+version)), version, "", c.more)
			status, live := c.status, c.status == list.WaitingToOpen
			if live && version == unset {
				status = list.NotConfigured
			}
			if live {
				waits++
			}
			for _, unopened := range []bool{false, true} {
				found := false
				for _, r := range w.list(tenantA, unopened, 0, 100).Rows {
					if r.Ref != ref {
						continue
					}
					found = true
					if r.Waiting != live || r.Status != status || r.Mode != c.shown || !live && !r.ChangedAt.Equal(time.Time{}) {
						t.Errorf("%s (unopened %v): %+v; want status %s, mode %q, waiting %v", ref, unopened, r, status, c.shown, live)
					}
				}
				if !found {
					t.Errorf("%s is not in the list (unopened %v)", ref, unopened)
				}
			}
		}
	}
	if n := w.waiting(tenantA); n != waits {
		t.Errorf("%d waiting, want %d", n, waits)
	}
}
