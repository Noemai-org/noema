package main

// compose_writepacks.go is the set of packs the write path serves (GW1, A1397, A1161; REQ-EXE-006, REQ-EXE-011, REQ-VER-001; INV-03, INV-12, INV-14, INV-16). With tenant pack sets the write
// path no longer reads THE pack: it serves every distinct pack of every tenant's set, each as its own verified trustpack.Pack with the limits files its manifest pins, and a capability is
// written, planned and verified by the pack that declares it. Nothing is read from a directory again: the bytes are the set's verified members. A capability that two packs describe in
// different ways is refused, never merged.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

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
// errWritePackConflict. A pack with no descriptors at v3 adds none.
func unionDescriptors(packs []*trustpack.Pack) ([]contracts.CapabilityDescriptorV3, error) {
	var lists [][]contracts.CapabilityDescriptorV3
	for _, p := range packs {
		if ds, ok := p.DescriptorsV3(); ok {
			lists = append(lists, ds)
		}
	}
	return unionOf(lists)
}

func unionOf(lists [][]contracts.CapabilityDescriptorV3) ([]contracts.CapabilityDescriptorV3, error) {
	var out []contracts.CapabilityDescriptorV3
	seen := map[string][]byte{}
	for _, ds := range lists {
		for _, d := range ds {
			enc, err := json.Marshal(d)
			if err != nil {
				return nil, fmt.Errorf("%w", errWritePackLoad)
			}
			id := string(d.CapabilityId)
			if prev, ok := seen[id]; ok {
				if !bytes.Equal(prev, enc) {
					return nil, errWritePackConflict
				}
				continue
			}
			seen[id] = enc
			out = append(out, d)
		}
	}
	return out, nil
}
