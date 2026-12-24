package main

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

// compose_listentities.go builds the list entities the Policies adapter reads (STM-01; A545, interim, relayed, not yet committed: "ListEntities needs no new decision; EL builds it from C2's
// mapping descriptors"; REQ-STM-001, REQ-TRU-006, REQ-CTX-001; INV-14, INV-16, INV-19). A list entity is an entity the evidence mapping lists as one (the mapping says so, by answering
// ListRows for it); its source is the one its evidence descriptor gives; and the scope prefix of the snapshot item that holds it is the resource kind the evidence read gives that item,
// `<pack id>.<entity>`, then a colon (portread: ResourceScope is ResourceKind + ":" + the reference). The pack and the mapping name every id; this file names none.

// listEntitiesFromDescriptors derives the list entities of the verified pack from its descriptors and the evidence mapping the Understanding half built (the Reconciler's own, never a
// second mapping). A pack whose descriptors cannot be read, or that repeats an entity, is an error with fixed text and no pack content; a pack with no list entity gives an empty map.
func listEntitiesFromDescriptors(pack []byte, m intakesources.ListMapper) (map[string]intakesources.ListSpec, error) {
	if isNilValue(m) {
		return nil, inputsFail("the evidence mapping is needed to find the list entities", nil)
	}
	var f struct {
		PackID      string `json:"pack_id"`
		Descriptors []struct {
			Entity string `json:"entity"`
			Source string `json:"source"`
		} `json:"evidence_descriptors"`
	}
	if err := json.Unmarshal(pack, &f); err != nil || f.PackID == "" || len(f.Descriptors) == 0 {
		return nil, inputsFail("the pack's evidence descriptors cannot be read", err)
	}
	out := map[string]intakesources.ListSpec{}
	seen := map[string]bool{}
	for _, d := range f.Descriptors {
		if d.Entity == "" || d.Source == "" || seen[d.Entity] {
			return nil, inputsFail("an evidence descriptor has no entity or source, or repeats an entity", nil)
		}
		seen[d.Entity] = true
		// The probe has no payload, so a real list answers ErrIncomplete (the payload's marker is not true) and one the mapping does not list answers ErrNoSuchList. Any other error
		// (ErrListShape, a failure) says nothing about whether the entity is a list: the mapping cannot be read, and the derivation fails with fixed text (INV-16, INV-19, AGENT-13).
		_, err := m.ListRows(d.Source, d.Entity, nil)
		switch {
		case errors.Is(err, mapping.ErrNoSuchList):
			continue // the mapping reads no list under this entity and source
		case err != nil && !errors.Is(err, mapping.ErrIncomplete):
			return nil, inputsFail("the evidence mapping cannot be read for an evidence descriptor", nil)
		}
		out[d.Entity] = intakesources.ListSpec{Source: d.Source, ScopePrefix: f.PackID + "." + d.Entity + ":"}
	}
	return out, nil
}

// scalarEntitiesFromPack derives the entities whose one sealed row a rule reads a field of (A1391, A1392): an evidence entity of the pack that the evidence mapping does not list, and that a
// predicate variable of the pack names as `<entity>.<field>`. Its source is the one its evidence descriptor gives, and its scope prefix the same convention as a list's. A pack that
// declares no such variable is served none, so a pack whose rules read none builds exactly as before. The pack names every entity and variable; this file names none.
func scalarEntitiesFromPack(pack []byte, lists map[string]intakesources.ListSpec) (map[string]intakesources.ListSpec, error) {
	var f struct {
		PackID      string `json:"pack_id"`
		Descriptors []struct {
			Entity string `json:"entity"`
			Source string `json:"source"`
		} `json:"evidence_descriptors"`
		Variables map[string]json.RawMessage `json:"predicate_variables"`
	}
	if err := json.Unmarshal(pack, &f); err != nil || f.PackID == "" {
		return nil, inputsFail("the pack's evidence descriptors cannot be read", err)
	}
	out := map[string]intakesources.ListSpec{}
	for _, d := range f.Descriptors {
		if d.Entity == "" || d.Source == "" {
			return nil, inputsFail("an evidence descriptor has no entity or source", nil)
		}
		if _, isList := lists[d.Entity]; isList {
			continue
		}
		for name := range f.Variables {
			if strings.HasPrefix(name, d.Entity+".") && !strings.Contains(strings.TrimPrefix(name, d.Entity+"."), ".") {
				out[d.Entity] = intakesources.ListSpec{Source: d.Source, ScopePrefix: f.PackID + "." + d.Entity + ":"}
				break
			}
		}
	}
	return out, nil
}
