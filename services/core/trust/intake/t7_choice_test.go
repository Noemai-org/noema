package intake

import (
	"context"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A1969 (over A1297; REQ-AMB-005, US-02; INV-02, INV-06, INV-12, INV-16): the reference a person chose when they were asked settles the slot when it is still among their own current candidates and
// at or above the pack's floor. The margin does not apply to it. A reference no person chose is held to the ranking as before. All data is SYNTHETIC.

type f7choice struct {
	chose bool
	err   error
	asked []any
}

func (f *f7choice) Chose(_ context.Context, tenantID, principalID, correlationID, intentID string, version int, slot string) (bool, error) {
	f.asked = []any{tenantID, principalID, correlationID, intentID, version, slot}
	return f.chose, f.err
}

func chosen(state candidaterank.State) *f7r {
	f := &f7r{f7: newFake(), rank: resolvedRanked(state, "")}
	f.rank.Refs = map[string]string{"cand_a": "ref_a", "cand_b": "ref_b"}
	return f
}

func TestAMB03AReferenceThePersonChoseSettlesTheSlotWithoutTheMargin(t *testing.T) {
	for _, state := range []candidaterank.State{candidaterank.Ambiguous, candidaterank.AutoResolved} {
		for _, ref := range []string{"ref_a", "ref_b"} {
			f, c := chosen(state), &f7choice{chose: true}
			e := newResolvedEval(t, f)
			e.svc.Choices, e.intent.TargetRef = c, ref
			d, trace := runStep(t, e, decide.T7TargetResolution)
			continued(t, string(state)+" "+ref, d, trace, decide.T7TargetResolution)
			if e.resolution == nil || e.resolution.Resolution.State != state {
				t.Errorf("the ranking is not kept as it is for the Record: %+v", e.resolution)
			}
			s := e.req.Session
			if want := fmt.Sprint([]any{s.TenantID, s.PrincipalID, e.intent.CorrelationID, e.intent.IntentID, e.intent.Version, "counterparty"}); fmt.Sprint(c.asked) != want {
				t.Errorf("asked %v; want the session's own choice of this version's slot, %s", c.asked, want)
			}
		}
	}
}

func TestAMB03AChoiceThatIsNotCurrentTheirsAndAboveTheFloorSettlesNothing(t *testing.T) {
	for name, mut := range map[string]func(*evaluation, *f7r, *f7choice){
		"nobody chose it":           func(_ *evaluation, _ *f7r, c *f7choice) { c.chose = false },
		"no Record to ask":          func(e *evaluation, _ *f7r, _ *f7choice) { e.svc.Choices = nil },
		"no longer a candidate":     func(e *evaluation, _ *f7r, _ *f7choice) { e.intent.TargetRef = "ref_gone" },
		"below the floor":           func(_ *evaluation, f *f7r, _ *f7choice) { f.rank.Ranked[1].Score = 699 },
		"no references in the read": func(_ *evaluation, f *f7r, _ *f7choice) { f.rank.Refs = nil },
		"the version names no ref":  func(e *evaluation, f *f7r, _ *f7choice) { e.intent.TargetRef, f.rank.Refs["cand_b"] = "", "" },
	} {
		f, c := chosen(candidaterank.Ambiguous), &f7choice{chose: true}
		f.rank.Ranked = append(f.rank.Ranked, cand("cand_c", 750, "Transfer C", "10:00"))
		e := newResolvedEval(t, f)
		e.svc.Choices, e.intent.TargetRef = c, "ref_b"
		mut(e, f, c)
		d, trace := runStep(t, e, decide.T7TargetResolution)
		if d.Outcome() != decide.Clarify || len(trace) != int(decide.T7TargetResolution) {
			t.Errorf("%s: %s %v; want the person asked again", name, d.Outcome(), trace)
		}
	}
}

func TestAMB03AChoiceTheRecordCannotSayFailsClosed(t *testing.T) { // INV-16
	f := chosen(candidaterank.Ambiguous)
	e := newResolvedEval(t, f)
	e.svc.Choices, e.intent.TargetRef = &f7choice{chose: true, err: errFake}, "ref_a"
	d, trace := runStep(t, e, decide.T7TargetResolution)
	failed(t, "no answer", d, trace, decide.T7TargetResolution, decide.StepFailed)
}
