package main

import (
	"fmt"
	"maps"
	"slices"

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
	return modeGateWith(pack, clk, nil)
}

// custodyWiring is the key-custody check of a gate (SEC-24; A2017, A2131): the source of its facts and the alert of a lapse. Nil composes a gate with none, and a gate with none treats a real tenant's
// GOVERNED capability as ASSISTED, never as GOVERNED.
type custodyWiring struct {
	Facts  modegate.CustodyFacts
	Alerts modegate.LapseAlerter
}

// modeGateWith is modeGateOf with the key custody the gate asks at grant issuance and when a handoff names the mode in force.
func modeGateWith(pack *trustpack.Pack, clk clock.Clock, custody *custodyWiring) (*modegate.TrustGate, error) {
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
	if custody != nil {
		if gate, err = gate.WithCustody(custody.Facts, custody.Alerts); err != nil {
			return nil, fmt.Errorf("cmd/core: the mode gate's key custody: %w", err)
		}
	}
	return gate, nil
}

// handoffGateOf is the mode a handoff names (EXE-18; A2121): the pack's own gate for one of its capabilities, and every pack of the tenant's set for a handoff about none.
func handoffGateOf(own *modegate.TrustGate, packs map[string][]*trustpack.Pack, clk clock.Clock, custody *custodyWiring) (*modegate.HandoffGate, error) {
	set := make(map[string][]*modegate.TrustGate, len(packs))
	var unread []string
	for tenant, of := range packs {
		for _, p := range of {
			if p == nil { // it gives no mode, so the tenant's handoff about nothing is refused, never answered by the others
				unread = append(unread, tenant)
				continue
			}
			g, err := modeGateWith(p, clk, custody)
			if err != nil {
				return nil, err
			}
			set[tenant] = append(set[tenant], g)
		}
	}
	gate, err := modegate.NewHandoffGate(own, set, unread...)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the mode of a handoff: %w", err)
	}
	return gate, nil
}

// trustPacks are the packs of each tenant's set, in the order of their refs. One of a version Trust cannot decode stays in the list as nil, so that no reader takes the others for the whole set.
func (r *packRouter) trustPacks() map[string][]*trustpack.Pack {
	out := make(map[string][]*trustpack.Pack, len(r.tenants))
	for tenant, tr := range r.tenants {
		for _, ref := range slices.Sorted(maps.Keys(tr.packs)) {
			out[tenant] = append(out[tenant], tr.packs[ref].Pack)
		}
	}
	return out
}
