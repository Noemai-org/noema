package intake

import (
	"fmt"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// AMB-04 (REQ-AMB-007, INV-06; EC-A11): an intent that carries the low speech-confidence flag stops at T7 with a question or a handoff, never ALLOW or CONFIRM, for any slots and any candidates, a
// unique match that Trust itself ranks first included. All data is SYNTHETIC.
func TestPropertyAnIntentWithLowKeySlotSpeechNeverPassesT7(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		f := &f7r{f7: newFake(), rank: resolvedRanked(candidaterank.AutoResolved, "cand_a")}
		f.cands.Ranked = nil
		for i, score := range rapid.SliceOfN(rapid.Int64Range(0, 1000), 0, 6).Draw(rt, "scores") {
			f.cands.Ranked = append(f.cands.Ranked, cand(fmt.Sprintf("cand_%d", i), score, fmt.Sprintf("Transfer %d", i), fmt.Sprintf("0%d:00", i)))
		}
		v := resolvedView()
		for _, s := range rapid.SliceOfDistinct(rapid.StringMatching(`[a-z]{1,8}`), rapid.ID[string]).Draw(rt, "slots") {
			v.RequiredSlots[s] = decide.SlotResolved
		}
		v.MaterialFlags = []string{"KEY_SLOT_LOW_ASR_CONFIDENCE"}
		e := newEval(t, v, f.f7, nil)
		e.svc.Ports.Candidates = f
		e.intent.TargetRef = "cand_a"
		d, _ := runStep(t, e, decide.T7TargetResolution)
		if d.Outcome() != decide.Clarify && d.Outcome() != decide.Escalate {
			rt.Fatalf("outcome %s, want CLARIFY or ESCALATE", d.Outcome())
		}
	})
}
