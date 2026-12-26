package main

// und07_composed_test.go is UND-07 (REQ-INT-005; INV-18; US-22) at the process's own composition: buildComponentsWith gives the evidence gate the very ports it gives Trust, so a request Trust will
// refuse at T5 is answered before anything of the enterprise is read. Everything is SYNTHETIC (AGENT-25).
//
// REAL: every setting of the bench stack (fullEnv), the shipped pack through its pinned manifest, the production Trust wiring, the evidence adapter over the stand-in's client, and the composition.
// DOUBLE: the stored intent, since no database runs here. No address here answers, so a read of the enterprise ends in an error.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// The process Trust is plugged into answers a request the pack does not cover with no snapshot, and it asks the enterprise for one the pack covers. The second is the control: it ends in an error,
// which shows that the first was not merely a process with no reads.
func TestUND07TheComposedProcessGivesTheGateTheVeryPortsTrustRefusesWith(t *testing.T) {
	uncovered, _ := und07Nodes(t)
	for name, c := range map[string]struct {
		node string
		read bool
	}{"a request the pack does not cover": {uncovered, false}, "a request it covers": {us18Pack.IntentNode, true}} {
		clk := clock.NewManual(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
		d := productionDeps()
		d.StandingStart = noStandingStart
		wire := d.WireTrust
		d.WireTrust = func(in trustWiringIn) (trustWired, error) {
			w, err := wire(in)
			w.Decisions.Intents = &us18Trust{intent: intake.AdmittedIntent{TenantID: fullTenant, IntentID: und07Intent, Version: 1, IntentNode: c.node, PrincipalID: us18User, CorrelationID: und07Corr}}
			return w, err
		}
		comps, _, closer, err := buildComponentsWith(t.Context(), mcEnvOf(fullEnv(t)), clk, ids.New(clk, nil), discardLog(), d)
		if err != nil {
			t.Fatalf("%s: the process must start: %v", name, err)
		}
		t.Cleanup(closer)
		if len(comps.TrustUnbuilt) != 0 || comps.Ports.Trust == nil || comps.Ports.Evidence == nil {
			t.Fatalf("%s: Trust lacks %v and Evidence lacks %v; both must be built, or this shows nothing", name, comps.TrustUnbuilt, comps.EvidenceUnbuilt)
		}
		session := orchestrator.Session{TenantID: fullTenant, PrincipalID: us18User, Role: us18Session.Role}
		ref, err := comps.Ports.Evidence.Read(deadline(t), session, und07Intent+"@1")
		if (err != nil) != c.read || ref != (orchestrator.EvidenceRef{}) {
			t.Errorf("%s: %+v, %v; want no snapshot, and the enterprise asked: %v", name, ref, err, c.read)
		}
	}
}
