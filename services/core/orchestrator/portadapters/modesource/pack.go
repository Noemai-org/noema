package modesource

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// LoadPackFacts loads the pack through its manifest (every file pinned by its SHA-256, as the core loads it) and reads the facts the caps need from it. The pack is only read: loading it activates nothing.
// The errors name no path and no content.
func LoadPackFacts(dir, manifest string, maxBytes int64) (Pack, error) {
	verified, err := packload.Load(dir, manifest, maxBytes)
	if err != nil {
		return nil, errors.New("modesource: the pack cannot be loaded")
	}
	p, err := trustpack.LoadVerifiedWithLimits(verified.Pack, verified.ActionGraphs, verified.Limits)
	if err != nil {
		return nil, errors.New("modesource: the pack cannot be built")
	}
	return FromTrustPack(p)
}

// trustPack is a Pack read from the Trust pack: the pack's own registry, the connector and command of each governed write (the descriptor's adapter binding, REQ-EXE-010) and the pack's reference.
type trustPack struct {
	reg   *registry.Registry
	bound map[string][2]string
	ref   string
	caps  []Capability
}

// Capability is one capability the pack declares, with the pack's own words for it (its business meaning). A prohibited capability is never listed.
type Capability struct {
	ID    string
	Label string
}

// Lister is the optional part of a Pack that lists the capabilities it declares (the capabilities screen, UI-08 slice 2). FromTrustPack's pack implements it.
type Lister interface {
	Capabilities() []Capability
}

// FromTrustPack builds the Pack from the loaded Trust pack, the way the grant path builds its own caps (cmd/core). A pack that cannot give its registry is an error: nothing is composed without it
// (fail closed).
func FromTrustPack(p *trustpack.Pack) (Pack, error) {
	reg, err := p.Registry()
	if err != nil {
		return nil, fmt.Errorf("modesource: the pack's registry: %w", err)
	}
	ref := p.Ref()
	if ref == "" {
		return nil, fmt.Errorf("modesource: the pack has no reference")
	}
	t := &trustPack{reg: reg, bound: map[string][2]string{}, ref: ref}
	if descs, ok := p.DescriptorsV3(); ok {
		for _, d := range descs {
			if d.GovernedWrite != nil && d.AdapterBinding != nil {
				t.bound[string(d.CapabilityId)] = [2]string{d.AdapterBinding.ConnectorRef, d.AdapterBinding.Command}
			}
			if !d.Prohibited && reg.Registered(string(d.CapabilityId)) {
				t.caps = append(t.caps, Capability{ID: string(d.CapabilityId), Label: d.BusinessMeaning})
			}
		}
		sort.Slice(t.caps, func(i, j int) bool { return t.caps[i].ID < t.caps[j].ID })
	}
	return t, nil
}

// Capabilities implements Lister: a copy, in the order of the capability IDs.
func (t *trustPack) Capabilities() []Capability { return append([]Capability(nil), t.caps...) }

func (t *trustPack) Registered(id string) bool   { return t.reg.Registered(id) }
func (t *trustPack) IsProhibited(id string) bool { return t.reg.IsProhibited(id) }
func (t *trustPack) Ref() string                 { return t.ref }
func (t *trustPack) Governed(id string) (string, string, bool) {
	b, ok := t.bound[id]
	return b[0], b[1], ok
}
