package reconstruct_test

import (
	"bytes"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// A2159, A193 (OD-P-314; REQ-AUD-003 "Masked", REQ-SEC-003): the ranker's own payload with a reference of five digits is appended through the guard on PostgreSQL, and the reader serves the reference with
// its last four digits only, with and without the payloads of the audit principal. SYNTHETIC data.
func TestAResolvedReferenceIsServedWithItsLastFourDigitsOnly(t *testing.T) {
	const ref = "test.transaction:TX88213"
	w := newWorld(t)
	p := candidaterank.Resolution{State: candidaterank.AutoResolved, Ranked: []candidaterank.Scored{{ID: ref, ScoreBP: 9100}}, TopBP: 9100, MarginBP: 9100, AboveFloor: 1, ResolvedID: ref, ResolvedRef: ref}.AuditPayload()
	events := us01()
	events[4].payload = map[string]any{"state": p.State, "resolved_target": p.ResolvedTarget, "resolved_candidate_id": p.ResolvedCandidateID, "candidates": []any{map[string]any{"candidate_id": p.Candidates[0].CandidateID, "score_bp": 9100}},
		"candidate_count": 1, "top_bp": 9100, "second_bp": 0, "margin_bp": 9100}
	w.append(t, tenant, "corr_us01", events...)
	for _, payloads := range []bool{false, true} {
		res, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, "corr_us01", reconstruct.Options{Payloads: payloads})
		if err != nil {
			t.Fatal(err)
		}
		if got := parse(t, res.Body).section("RESOLUTION")[0].Facts["resolved_target"]; got != "test.transaction:TX*8213" {
			t.Errorf("payloads %v: resolved_target %q, want it masked to its last four digits", payloads, got)
		}
		if bytes.Contains(res.Body, []byte("88213")) {
			t.Errorf("payloads %v: the body holds the reference whole", payloads)
		}
	}
}
