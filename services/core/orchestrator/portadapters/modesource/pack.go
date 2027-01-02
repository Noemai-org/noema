package modesource

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// LoadPackFacts loads the pack through its manifest (every file pinned by its SHA-256, as the core loads it) and reads the facts the caps need from it. The pack is only read: loading it activates nothing.
// The errors name no path and no content.
func LoadPackFacts(dir, manifest string, maxBytes int64) (Pack, error) {
	verified, err := packload.Load(dir, manifest, maxBytes)
	return factsOf(verified, err)
}

// PackSettings locate the packs a process reads its caps and its evidence rule from: the one pack, and the packs of the tenants' sets (A2116), in the core's own form (`<SetRoot>/<ref>/<manifest of the ref>`).
type PackSettings struct {
	Dir, Manifest string
	MaxBytes      int64
	SetRoot       string // both given, or neither
	SetManifests  string // `<ref>=<path under the ref's mount> ...`
}

// LoadPacks loads the one pack, and then every pack the set's setting names. A pack that cannot be loaded, or whose manifest names another pack than its ref (A1201), stops the load: none is skipped quietly.
// Which of them a tenant is bound to is the database's to say (Sources).
func LoadPacks(s PackSettings) ([]Pack, error) {
	one, err := LoadPackFacts(s.Dir, s.Manifest, s.MaxBytes)
	if err != nil {
		return nil, err
	}
	if (s.SetRoot == "") != (s.SetManifests == "") {
		return nil, errors.New("modesource: the pack set needs both its root and its manifests")
	}
	packs := []Pack{one}
	if s.SetRoot == "" {
		return packs, nil
	}
	manifests, err := packload.ParseManifests(s.SetManifests)
	if err != nil {
		return nil, fmt.Errorf("modesource: the pack set's manifests: %w", err)
	}
	for _, ref := range slices.Sorted(maps.Keys(manifests)) {
		vertical, _, _ := strings.Cut(ref, "@")
		p, err := factsOf(packload.LoadAs(filepath.Join(s.SetRoot, ref), manifests[ref], vertical+".manifest", s.MaxBytes))
		if err != nil {
			return nil, err
		}
		if p.ManifestSHA256() != one.ManifestSHA256() { // the one pack is usually one of the set
			packs = append(packs, p)
		}
	}
	return packs, nil
}

func factsOf(verified packload.Pack, err error) (Pack, error) {
	if err != nil {
		return nil, errors.New("modesource: the pack cannot be loaded")
	}
	p, err := trustpack.LoadVerifiedWithLimits(verified.Pack, verified.ActionGraphs, verified.Limits)
	if err != nil {
		return nil, errors.New("modesource: the pack cannot be built")
	}
	return FromTrustPack(p, verified.ManifestSHA256)
}

// trustPack is a Pack read from the Trust pack: the pack's own registry, the connector and command of each governed write (the descriptor's adapter binding, REQ-EXE-010) and the pack's reference.
type trustPack struct {
	reg   *registry.Registry
	bound map[string][2]string
	ref   string
	hands *packdoc.Handoff
	hash  string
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

// FromTrustPack builds the Pack from the loaded Trust pack and the SHA-256 of the manifest it was verified against, the way the grant path builds its own caps (cmd/core). A pack that cannot give its registry is an error: nothing is composed without it
// (fail closed).
func FromTrustPack(p *trustpack.Pack, manifestSHA256 string) (Pack, error) {
	reg, err := p.Registry()
	if err != nil {
		return nil, fmt.Errorf("modesource: the pack's registry: %w", err)
	}
	ref := p.Ref()
	if ref == "" {
		return nil, fmt.Errorf("modesource: the pack has no reference")
	}
	handoff, err := packdoc.HandoffOf(p.PackBytes())
	if err != nil {
		return nil, fmt.Errorf("modesource: the pack's handoff cannot be read: %w", err)
	}
	t := &trustPack{reg: reg, bound: map[string][2]string{}, ref: ref, hash: manifestSHA256, hands: handoff}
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

// ListerOf is the Lister of the packs a process holds (A2116: a tenant may have several): every capability each pack that lists them declares, once (the first pack's words win), in the order of
// the IDs. A pack that is not a Lister, and a nil one, adds none.
func ListerOf(packs []Pack) Lister {
	seen := map[string]bool{}
	var all []Capability
	for _, p := range packs {
		l, ok := p.(Lister)
		if !ok || p == nil {
			continue
		}
		for _, c := range l.Capabilities() {
			if !seen[c.ID] {
				seen[c.ID] = true
				all = append(all, c)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return packsLister(all)
}

type packsLister []Capability

func (l packsLister) Capabilities() []Capability { return append([]Capability(nil), l...) }

// Capabilities implements Lister: a copy, in the order of the capability IDs.
func (t *trustPack) Capabilities() []Capability { return append([]Capability(nil), t.caps...) }

func (t *trustPack) Registered(id string) bool   { return t.reg.Registered(id) }
func (t *trustPack) IsProhibited(id string) bool { return t.reg.IsProhibited(id) }
func (t *trustPack) Ref() string                 { return t.ref }
func (t *trustPack) Handoff() *packdoc.Handoff   { return t.hands }
func (t *trustPack) ManifestSHA256() string      { return t.hash }
func (t *trustPack) Governed(id string) (string, string, bool) {
	b, ok := t.bound[id]
	return b[0], b[1], ok
}
