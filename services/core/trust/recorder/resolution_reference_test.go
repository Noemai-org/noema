package recorder_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func resolutionOver(id string) candidaterank.Resolution {
	return candidaterank.Resolution{State: candidaterank.AutoResolved, Ranked: []candidaterank.Scored{{ID: id, ScoreBP: 9100}}, TopBP: 9100, MarginBP: 9100, AboveFloor: 1, ResolvedID: id, ResolvedRef: id}
}

// A2159 (OD-P-314; REQ-AMB-002, REQ-AUD-003, INV-25): the decision about a payment whose reference has five digits is recorded with the resolution that names it. It was lost: the guard refused the
// event, and the event is in the decision's transaction. SYNTHETIC data.
func TestADecisionOnAResolvedReferenceOfFiveDigitsIsRecorded(t *testing.T) {
	const ref = "fin.transaction:TX88213"
	w := newWorld(t)
	b := evaluated(t)
	r := request(t, decision(t, decide.Escalate, b), b)
	r.Resolution = &recorder.ResolutionRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Resolution: resolutionOver(ref)}
	if _, err := w.write(t, r, true); err != nil {
		t.Fatalf("the decision is lost: %v", err)
	}
	got := w.eventsOf(t, "CANDIDATES_RESOLVED")
	if len(got) != 1 || len(w.eventsOf(t, "DECISION_MADE")) != 1 {
		t.Fatalf("events %v, want one resolution and one decision", w.events(t))
	}
	var p struct {
		Target     string `json:"resolved_target"`
		ID         string `json:"resolved_candidate_id"`
		Candidates []struct {
			ID string `json:"candidate_id"`
		} `json:"candidates"`
	}
	raw, _ := json.Marshal(payloadOf(t, got[0]))
	if err := json.Unmarshal(raw, &p); err != nil || p.Target != ref || p.ID != ref || len(p.Candidates) != 1 || p.Candidates[0].ID != ref {
		t.Errorf("payload %s (%v), want the reference at its three places", raw, err)
	}

	// The guard is as strict as before for anything that is not one token: the decision is refused with its event, and nothing remains.
	w2 := newWorld(t)
	b2 := evaluated(t)
	r2 := request(t, decision(t, decide.Escalate, b2), b2)
	r2.Resolution = &recorder.ResolutionRequest{TenantID: r2.TenantID, CorrelationID: r2.CorrelationID, Resolution: resolutionOver("4111 1111 1111 1111")}
	if _, err := w2.write(t, r2, true); !errors.Is(err, payloadguard.ErrDigitRun) {
		t.Errorf("a number with spaces: err %v, want ErrDigitRun", err)
	}
	w2.nothingWritten(t, "a refused resolution")
}
