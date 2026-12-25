package pgread_test

import (
	"testing"
	"time"
)

// REQ-AMB-006, REQ-RES-005, US-11: a question asked when a long wait ended is measured from the time it was asked. SYNTHETIC.
func TestOUT04AQuestionAskedAfterALongWaitIsNotOverBeforeItIsAsked(t *testing.T) {
	w := newWorld(t)
	w.investigate(t, tenantA, invA, corrA, "AWAITING_CLARIFICATION")
	w.event(t, w.orchA, tenantA, corrA, "INPUT_RECEIVED", 0)
	asked := 72 * time.Hour
	w.eventWith(t, "INVESTIGATION_STATE_CHANGED", invA, map[string]any{"from": "WAITING", "to": "EVALUATING"}, asked-time.Hour) // its evaluation met a fault and ran again an hour later
	w.eventWith(t, "CLARIFICATION_REQUESTED", "clr_AA11", map[string]any{"mode": "SLOT"}, asked)
	due, err := w.reader.NextLapse(cx(t), tenantA, invA)
	if err != nil {
		t.Fatal(err)
	}
	if !due.DueAt.After(epoch.Add(asked)) {
		t.Errorf("the question asked at %s is %s at %s, before it was asked", epoch.Add(asked), due.Action, due.DueAt)
	}
	if _, err := w.admin.Exec(cx(t), `UPDATE investigation SET state = 'DORMANT', state_version = state_version + 1 WHERE investigation_id = $1`, invA); err != nil {
		t.Fatal(err)
	}
	due, err = w.reader.NextLapse(cx(t), tenantA, invA)
	if err != nil {
		t.Fatal(err)
	}
	if !due.DueAt.After(epoch.Add(asked)) {
		t.Errorf("then the dormant question is %s at %s: it ends for good at the instant it was asked", due.Action, due.DueAt)
	}
}
