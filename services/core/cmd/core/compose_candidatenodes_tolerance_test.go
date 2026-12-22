package main

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/ceilings"
)

// Codex P2 on noema#1467 (compose_candidatenodes.go:110): a pack whose ranking has no temporal feature, or no tolerance feature, is valid (pack.v3 makes each optional) and builds. The
// tolerance is then 0, nothing widened. A feature that is declared but has no tolerance is still refused, and an absent one is not a default (AGENT-16).
func TestARankingWithoutATemporalOrToleranceFeatureStillBuildsANode(t *testing.T) {
	const temporal = `  {"id":"when","kind":"temporal","field":"occurred_at","weight":"0.25","tolerance_seconds":7200},
`
	const tolerance = `  {"id":"size","kind":"tolerance","field":"size_minor","weight":"0.5","tolerance_ratio":"0.01","unit_field":"measure"},
`
	for name, c := range map[string]struct {
		cut         string
		sec, amount int
	}{
		"no temporal feature":  {temporal, 0, 100},
		"no tolerance feature": {tolerance, 7200, 0},
	} {
		pack := strings.Replace(nodePack, c.cut, "", 1)
		if pack == nodePack {
			t.Fatalf("%s: the edit did not apply", name)
		}
		nodes, err := candidateNodes([]byte(pack), ceilings.MaxLabelDigitRun)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n := nodes["zed.item.investigate"]; n.TimeToleranceSeconds != c.sec || n.AmountToleranceBP != c.amount {
			t.Errorf("%s: tolerances %d s, %d bp; want %d s, %d bp", name, n.TimeToleranceSeconds, n.AmountToleranceBP, c.sec, c.amount)
		}
	}
	for name, edit := range map[string][2]string{
		"a temporal feature without seconds":  {`"tolerance_seconds":7200`, `"tolerance_seconds":null`},
		"a tolerance feature without a ratio": {`"tolerance_ratio":"0.01",`, ``},
	} {
		pack := strings.Replace(nodePack, edit[0], edit[1], 1)
		if pack == nodePack {
			t.Fatalf("%s: the edit did not apply", name)
		}
		if _, err := candidateNodes([]byte(pack), ceilings.MaxLabelDigitRun); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}
