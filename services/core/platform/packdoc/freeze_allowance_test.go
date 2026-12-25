package packdoc_test

// EXE-18 (A2119; REQ-RES-002; INV-20): what a pack may allow on a frozen target is a step of its own handoff and nothing else.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func TestOnlyAStepOfThePacksOwnHandoffIsAllowedOnAFrozenTarget(t *testing.T) {
	h := &packdoc.Handoff{Steps: []packdoc.HandoffStep{{CapabilityID: deliverCap}, {CapabilityID: evidenceCap}}}
	for name, c := range map[string]struct {
		handoff *packdoc.Handoff
		allowed []string
		ok      bool
	}{
		"nothing allowed": {h, nil, true}, "nothing allowed and no handoff": {nil, nil, true}, "both steps": {h, []string{deliverCap, evidenceCap}, true},
		"another capability": {h, []string{correctCap}, false}, "a step and another": {h, []string{deliverCap, holdCap}, false}, "a pack with no handoff": {nil, []string{deliverCap}, false},
	} {
		if err := packdoc.CheckFreezeAllowance(c.handoff, c.allowed); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
