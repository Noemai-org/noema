package main

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// policyModeCap is the Trust policy's cap on a capability's mode (TRU-21). Trust policy has no per-capability mode ceiling today (status/TRU-21.md, OPEN), so the composition passes GOVERNED, which adds
// no restriction: every action is still decided by the policy itself. A Founder decision that gives policy a ceiling replaces this line and nothing else.
const policyModeCap = modegate.PolicyModeCap

// modeGateOf builds the Trust side of the mode gate (TRU-21; REQ-TRU-017) from the loaded pack: the pack's registry caps a capability, and the descriptor of a governed write names the connector
// command whose qualification caps it. A pack that cannot give its registry is an error: nothing is composed without the gate (fail closed).
func modeGateOf(pack *trustpack.Pack, clk clock.Clock) (*modegate.TrustGate, error) {
	reg, err := pack.Registry()
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the mode gate needs the pack's registry: %w", err)
	}
	type binding struct{ connector, command string }
	bound := map[string]binding{}
	if descs, ok := pack.DescriptorsV3(); ok {
		for _, d := range descs {
			if d.GovernedWrite != nil && d.AdapterBinding != nil {
				bound[string(d.CapabilityId)] = binding{d.AdapterBinding.ConnectorRef, d.AdapterBinding.Command}
			}
		}
	}
	handoff, err := packdoc.HandoffOf(pack.PackBytes())
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the mode gate needs the pack's handoff: %w", err)
	}
	caps, err := modegate.NewPackCaps(pack.Ref(), reg, func(id string) (string, string, bool) {
		b, ok := bound[id]
		return b.connector, b.command, ok
	}, handoff, policyModeCap, clk)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the mode caps: %w", err)
	}
	gate, err := modegate.NewTrustGate(caps, clk)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the mode gate: %w", err)
	}
	return gate, nil
}
