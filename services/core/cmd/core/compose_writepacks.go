package main

// compose_writepacks.go is the set of packs the write path serves (GW1, A1397, A1161; REQ-EXE-006, REQ-EXE-011, REQ-VER-001; INV-03, INV-12, INV-14, INV-16). With tenant pack sets the write
// path no longer reads THE pack: it serves every distinct pack of every tenant's set, each as its own verified trustpack.Pack with the limits files its manifest pins, and a capability is
// written, planned and verified by the pack that declares it. Nothing is read from a directory again: the bytes are the set's verified members. A capability that two packs describe in
// different ways is refused, never merged.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

var (
	errWritePackLoad     = errors.New("cmd/core: a pack of a tenant's set cannot be read for the write path")
	errWritePackConflict = errors.New("cmd/core: two packs describe one capability in different ways")
)

// writePacksOfSets returns each distinct pack of the sets as a verified trustpack.Pack that keeps its limits files, in a stable order (by the pack file's hash). The same bytes bound to several
// tenants are one pack.
func writePacksOfSets(sets map[string]packset.Set) ([]*trustpack.Pack, error) {
	byHash := map[[sha256.Size]byte]*trustpack.Pack{}
	for _, set := range sets {
		for _, ref := range set.Refs() {
			member := func(name string) ([]byte, bool) { return set.Member(ref, name) }
			raw, ok := member("pack")
			if !ok {
				return nil, errWritePackLoad
			}
			h := sha256.Sum256(raw)
			if _, done := byHash[h]; done {
				continue
			}
			p, err := trustPackWithLimits(member, set.MemberNames(ref))
			if err != nil {
				return nil, err
			}
			byHash[h] = p
		}
	}
	hashes := make([][sha256.Size]byte, 0, len(byHash))
	for h := range byHash {
		hashes = append(hashes, h)
	}
	slices.SortFunc(hashes, func(a, b [sha256.Size]byte) int { return bytes.Compare(a[:], b[:]) })
	out := make([]*trustpack.Pack, 0, len(hashes))
	for _, h := range hashes {
		out = append(out, byHash[h])
	}
	return out, nil
}

// trustPackWithLimits is trustPackOf that also keeps the limits files the set holds for the pack, by the path the manifest pinned.
func trustPackWithLimits(member func(string) ([]byte, bool), names []string) (*trustpack.Pack, error) {
	raw, ok := member("pack")
	if !ok {
		return nil, errWritePackLoad
	}
	var head struct {
		Graphs []string `json:"action_graph_files"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, errWritePackLoad
	}
	graphs := make(map[string][]byte, len(head.Graphs))
	for _, path := range head.Graphs {
		b, ok := member("graph:" + path)
		if !ok {
			return nil, errWritePackLoad
		}
		graphs[path] = b
	}
	limits := map[string][]byte{}
	for _, name := range names {
		if path, isLimits := strings.CutPrefix(name, "limits:"); isLimits {
			limits[path], _ = member(name)
		}
	}
	p, err := trustpack.LoadVerifiedWithLimits(raw, graphs, limits)
	if err != nil {
		return nil, errWritePackLoad
	}
	if labels, ok := member("packet_labels"); ok {
		p = p.WithPacketLabels(labels)
	}
	return p, nil
}

// unionDescriptors is the capability descriptors at v3 of all the packs, each capability once. The same descriptor from two packs is one; two different ones for one capability id are
// errWritePackConflict, and the error names the two packs by their refs (A1734, A1779). "The same" is equal encoding/json bytes of the decoded descriptor. A pack with no descriptors at v3
// adds none.
func unionDescriptors(packs []*trustpack.Pack) ([]contracts.CapabilityDescriptorV3, error) {
	var lists []namedDescriptors
	for _, p := range packs {
		if ds, ok := p.DescriptorsV3(); ok {
			lists = append(lists, namedDescriptors{pack: p.Ref(), ds: ds})
		}
	}
	return unionOf(lists)
}

// namedDescriptors is one pack's descriptors at v3 and the pack's ref, which a refusal names.
type namedDescriptors struct {
	pack string
	ds   []contracts.CapabilityDescriptorV3
}

func unionOf(lists []namedDescriptors) ([]contracts.CapabilityDescriptorV3, error) {
	type first struct {
		enc  []byte
		pack string
	}
	var out []contracts.CapabilityDescriptorV3
	seen := map[string]first{}
	for _, l := range lists {
		for _, d := range l.ds {
			enc, err := json.Marshal(d)
			if err != nil {
				return nil, fmt.Errorf("%w", errWritePackLoad)
			}
			id := string(d.CapabilityId)
			if prev, ok := seen[id]; ok {
				if !bytes.Equal(prev.enc, enc) {
					return nil, fmt.Errorf("%w: packs %q and %q", errWritePackConflict, prev.pack, l.pack)
				}
				continue
			}
			seen[id] = first{enc: enc, pack: l.pack}
			out = append(out, d)
		}
	}
	return out, nil
}

// servedPacks is every pack the write path serves: the pack source's pack when it is configured, then the packs of the tenants' sets, each distinct pack (by its file's bytes) once. A pack source
// that is not configured adds none. With neither, none are served and the write path names its gaps as it did.
func servedPacks(env Env, src PackSource, sets map[string]packset.Set) ([]*trustpack.Pack, error) {
	var out []*trustpack.Pack
	have := map[[sha256.Size]byte]bool{}
	add := func(p *trustpack.Pack) {
		h := sha256.Sum256(p.PackBytes())
		if !have[h] {
			have[h] = true
			out = append(out, p)
		}
	}
	if src != nil {
		p, err := src(env)
		if err != nil && !errors.Is(err, errPackNotConfigured) {
			return nil, err
		}
		if err == nil && p != nil {
			add(p)
		}
	}
	more, err := writePacksOfSets(sets)
	if err != nil {
		return nil, err
	}
	for _, p := range more {
		add(p)
	}
	return out, nil
}

// writePathDispatcherOf (A1047, REQ-EXE-011) is the binding check of the write path over the union of the served packs' descriptors: a capability whose binding is in no served pack is refused before the adapter.
func writePathDispatcherOf(next controller.Dispatcher, packs []*trustpack.Pack) (controller.Dispatcher, error) {
	if absent(next) || len(packs) == 0 {
		return next, nil
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		return nil, err
	}
	anyV3 := false
	for _, p := range packs {
		if _, ok := p.DescriptorsV3(); ok {
			anyV3 = true
		}
	}
	if !anyV3 { // no served pack has descriptors at v3 (all pack.v1): the dispatcher is as it was
		return next, nil
	}
	var bound []binding.Descriptor
	for i := range ds {
		if ds[i].AdapterBinding == nil {
			continue
		}
		d, err := binding.FromDescriptor(&ds[i])
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the binding of a capability descriptor: %w", err)
		}
		bound = append(bound, d)
	}
	table, err := binding.New(bound)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the binding table: %w", err)
	}
	return bridge.BoundDispatcher{Table: table, Next: next}, nil
}

// stepParamPolicyFromPacks is the Controller's policy over several packs: each pack's own policy, joined. A capability that two packs bind is an error and no policy: the later pack never
// replaces the earlier one's disclosures (A798).
func stepParamPolicyFromPacks(packs [][]byte) (controller.StepParamPolicy, error) {
	joined := &stepParamPolicy{byCapability: map[string]map[string]controller.ParamHandling{}}
	claimed := map[string]bool{}
	for _, raw := range packs {
		one, err := stepParamPolicyFromPack(raw)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Bindings []packBinding `json:"outcome_bindings"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, errWritePackLoad
		}
		for _, b := range doc.Bindings {
			if claimed[b.CapabilityID] {
				return nil, errors.New("cmd/core: two packs bind one capability's outcome")
			}
			claimed[b.CapabilityID] = true
		}
		for capability, bound := range one.(*stepParamPolicy).byCapability {
			joined.byCapability[capability] = bound
		}
	}
	return joined, nil
}

// planRecomputer is what recomputes a grant's step: the plan source of the write path, one pack's or the routed one.
type planRecomputer interface {
	Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error)
}

// packPlans is one pack's plan source and the capabilities the pack declares.
type packPlans struct {
	caps []string
	src  planRecomputer
}

// routedPlans recomputes a grant's plan with the plan source of the pack that declares the grant's capability.
type routedPlans struct{ by map[string]planRecomputer }

var _ planRecomputer = routedPlans{}

// routePlans is the plan source over several packs. One pack is its own source. A capability two packs declare is an error: nothing is guessed (INV-14).
func routePlans(all []packPlans) (planRecomputer, error) {
	if len(all) == 1 {
		return all[0].src, nil
	}
	by := map[string]planRecomputer{}
	for _, p := range all {
		for _, c := range p.caps {
			if _, dup := by[c]; dup {
				return nil, errWritePackConflict
			}
			by[c] = p.src
		}
	}
	return routedPlans{by: by}, nil
}

// Plan implements planRecomputer.
func (r routedPlans) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	src, ok := r.by[g.CapabilityID]
	if !ok {
		return controller.PlanStep{}, refusePlan("no served pack declares the grant's capability")
	}
	return src.Plan(ctx, g)
}
