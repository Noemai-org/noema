package intake

// TRU-23 (REQ-TRU-017 (d), REQ-TRU-009, REQ-TRU-004; SoT §39 "approval is not permission to dispatch"; INV-17, INV-25; SYNTHETIC): the evaluation that follows an approval runs every gate again,
// including T3 (the kill switch) before T13 (the confirmation). An approved request never skips it: with writes disabled after the approval there is no confirmation read, no plan, no
// Decision Record and no grant. The same evaluation with writes enabled does end in an ALLOW with its grant, so the harness is not what stops it.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type switchWrites struct{ enabled bool }

func (switchWrites) NeedsWrite(context.Context, AdmittedIntent) (bool, error) { return true, nil }
func (s switchWrites) Enabled(context.Context, string) (bool, error)          { return s.enabled, nil }

func approvedThroughT3(t *testing.T, f *f13, enabled bool) Result {
	t.Helper()
	ev := newEval13(t, f)
	ev.svc.Ports.Writes = switchWrites{enabled: enabled}
	steps := ev.lateSteps()
	steps[decide.T3WritesEnabled-1] = ev.t3
	return ev.run(tctx(t), steps)
}

func TestAnApprovedRequestStillMeetsTheKillSwitchBeforeAnyGrant(t *testing.T) {
	f := newFake13()
	f.conf = Confirmation{Status: ConfirmationGiven, EventID: "cfe_synth0001", PlanHash: tPlanHash, RequestID: "cfr_synth0001"}
	on := approvedThroughT3(t, f, true)
	if on.Decision.Outcome() != decide.Allow || len(on.GrantIDs) != 1 {
		t.Fatalf("writes enabled: %s with %d grants, want ALLOW and one grant", on.Decision.Outcome(), len(on.GrantIDs))
	}

	f = newFake13()
	f.conf = Confirmation{Status: ConfirmationGiven, EventID: "cfe_synth0001", PlanHash: tPlanHash, RequestID: "cfr_synth0001"}
	off := approvedThroughT3(t, f, false)
	wantUnknown(t, "an approval after the kill switch was set", off, "WRITES_DISABLED", decide.T3WritesEnabled, decide.StepTerminal)
	if f.called("Confirmations.Status") != 0 || f.called("Planner.Plan") != 0 || f.called("Recorder.Record") != 0 {
		t.Fatalf("the evaluation went past the kill switch: %v", f.calls)
	}
}
