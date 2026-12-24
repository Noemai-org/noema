package handoff_test

// EXE-18 (REQ-TRU-010, REQ-VER-004; INV-04; A2037, A2048): the ESCALATE decisions of one matter for one reason are one handoff, so a verified step of any of them verifies it, once. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/handoff"
)

func TestAVerifiedStepOfALaterDecisionVerifiesTheOneHandoff(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	said := func(reason string) map[string]any {
		return map[string]any{"mode": "GOVERNED", "reason_codes": []string{reason}}
	}
	first := w.escalatedAs(tenantA, "once1", v, said("zz.reason.a"))
	later := w.escalatedAs(tenantA, "once2", v, said("zz.reason.a"))
	other := w.escalatedAs(tenantA, "once3", v, said("zz.reason.b"))
	w.delivered(tenantA, later, delivers, "ACHIEVED")
	w.delivered(tenantA, first, delivers, "ACHIEVED")
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{StepVerified: 1}) {
		t.Errorf("%+v, want one handoff verified by its step", rep)
	}
	got := w.verified()
	if len(got) != 1 || got[first].basis != "STEP_VERIFIED" {
		t.Errorf("verified %v, want %s alone (%s has another reason)", got, first, other)
	}
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) {
		t.Errorf("a second sweep verified again: %+v", rep)
	}
}
