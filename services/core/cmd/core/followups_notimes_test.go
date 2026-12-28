package main

import (
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// REQ-INP-004, REQ-AMB-006: a tenant whose packs state no clarification times asks no question, so none of its questions can lapse: a plain follow-up is taken. A question that still waits there has no
// time to be judged by, and is refused as before. SYNTHETIC.
func TestINP01AFollowUpOfATenantWithNoClarificationTimes(t *testing.T) {
	for _, c := range []struct {
		state orchestrator.State
		taken bool
	}{{"WAITING", true}, {"AWAITING_CLARIFICATION", false}} {
		t.Run(string(c.state), func(t *testing.T) {
			w := newFupWorld(t)
			w.move("RECEIVED", "INTERPRETING", 0)
			w.move("INTERPRETING", "EVALUATING", 1)
			w.move("EVALUATING", c.state, 2)
			delete(w.lapses.tenants, clzTenant) // what buildLapses leaves for such a tenant
			rec := w.write(clzTenant, clzUser, "0b4e5c1e-1111-4111-8111-0123456789ab", "it was yesterday")
			if got := rec.Code == http.StatusAccepted; got != c.taken {
				t.Errorf("%d %s; taken %v, want %v", rec.Code, rec.Body.String(), got, c.taken)
			}
			w.idle()
		})
	}
}
