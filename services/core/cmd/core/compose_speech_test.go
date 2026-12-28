package main

import "testing"

// REQ-AMB-007, AGENT-16: the core holds no speech threshold of its own. A pack that pins no limits file gives none, whatever the number the adopted packs state, and the Interpreter then treats no speech as
// heard well.
func TestAMB04APackWithNoLimitsGivesNoThreshold(t *testing.T) {
	for name, limits := range map[string]map[string][]byte{"no file": nil, "an empty set": {}} {
		if bp, err := speechThresholdOf([]byte(`{}`), limits); bp != 0 || err != nil {
			t.Errorf("%s: %d, %v; want no threshold", name, bp, err)
		}
	}
}
