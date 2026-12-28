package main

// The composition finds an action by what it does (A1949; EXE-05; INV-14, AGENT-04): the pack's archetype_bindings say which of its capabilities opens, routes, adds evidence to or logs a reference
// on a target, and the entity such a write leaves behind is the one its bound outcome reads. No setting and no constant names a capability, so adding a pack needs no change here.

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type archetype = contracts.PackV3ArchetypeBindingsItemArchetype

// The neutral kinds of action of pack.v3. The contract's CREATE_WORK_ITEM and ROUTE_WORK_ITEM are the two parts of a handoff's delivery.
const (
	opensTarget    = contracts.PackV3ArchetypeBindingsItemArchetypeCREATEWORKITEM
	routesTarget   = contracts.PackV3ArchetypeBindingsItemArchetypeROUTEWORKITEM
	addsEvidence   = contracts.PackV3ArchetypeBindingsItemArchetypeAPPENDEVIDENCE
	archetypesText = "cmd/core: the pack's archetype bindings"
)

// ErrArchetype is the typed refusal of a pack that binds one archetype to two capabilities, or one capability to two archetypes: neither is ever picked as "the first".
var ErrArchetype = errors.New(archetypesText + " bind one archetype or one capability twice")

// packArchetypes is, for each archetype a pack binds, the one capability of it.
type packArchetypes map[archetype]string

// archetypesOf reads the pack's archetype_bindings from its own bytes (the pack.v1 view has no such member). A pack that binds none gives an empty map: it has no such action.
func archetypesOf(raw []byte) (packArchetypes, error) {
	var doc struct {
		Bindings []contracts.PackV3ArchetypeBindingsItem `json:"archetype_bindings"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New(archetypesText + " cannot be read")
	}
	out, taken := packArchetypes{}, map[string]bool{}
	for _, b := range doc.Bindings {
		capability := string(b.CapabilityId)
		if _, twice := out[b.Archetype]; twice || capability == "" || taken[capability] {
			return nil, ErrArchetype
		}
		out[b.Archetype], taken[capability] = capability, true
	}
	return out, nil
}
