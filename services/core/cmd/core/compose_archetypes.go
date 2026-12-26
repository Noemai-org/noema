package main

// The composition finds an action by what it does (A1949; EXE-05; INV-14, AGENT-04): the pack's archetype_bindings say which of its capabilities opens, routes, adds evidence to or logs a reference
// on a target, and the entity such a write leaves behind is the one its bound outcome reads. No setting and no constant names a capability, so adding a pack needs no change here.

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

type archetype = contracts.PackV3ArchetypeBindingsItemArchetype

// The neutral kinds of action of pack.v3. The contract's CREATE_WORK_ITEM and ROUTE_WORK_ITEM are the two parts of a handoff's delivery.
const (
	opensTarget    = contracts.PackV3ArchetypeBindingsItemArchetypeCREATEWORKITEM
	routesTarget   = contracts.PackV3ArchetypeBindingsItemArchetypeROUTEWORKITEM
	addsEvidence   = contracts.PackV3ArchetypeBindingsItemArchetypeAPPENDEVIDENCE
	logsReference  = contracts.PackV3ArchetypeBindingsItemArchetypeLOGREFERENCE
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

// targetReaders is the reader of each archetype whose write leaves a record on the target system.
type targetReaders []struct {
	kind   archetype
	reader outcomeverifier.TargetReader
}

func targetReadersOf(targets outcomeverifier.TargetReader, records caseread.Lists) targetReaders {
	return targetReaders{{opensTarget, targets}, {addsEvidence, caseread.AttachmentReader{Records: records}}, {logsReference, caseread.ReferenceReader{Records: records}}}
}

// archetypeReaders is the reader of each evidence entity the pack's verifier serves: for each archetype the pack binds, the one entity its capability's bound outcome reads, beside the entities of the
// governed capabilities. A bound capability with no outcome, an outcome that reads no known entity or several, and an entity two of them name are ErrTargetEntity: a reader is never picked as "the
// first" and never replaced (A1125, A1316, INV-14). An archetype the pack does not bind adds no reader, and a verification that would need one is refused by the verifier.
func (o *packOutcomes) archetypeReaders(byKind targetReaders, governed map[string]outcomeverifier.TargetReader) (map[string]outcomeverifier.TargetReader, error) {
	out := make(map[string]outcomeverifier.TargetReader, len(byKind)+len(governed))
	for entity, reader := range governed {
		out[entity] = reader
	}
	for _, k := range byKind {
		capability, bound := o.archetypes[k.kind]
		if !bound {
			continue
		}
		entity, err := o.targetEntityOf(capability)
		if err != nil {
			return nil, err
		}
		if _, taken := out[entity]; taken {
			return nil, ErrTargetEntity
		}
		out[entity] = k.reader
	}
	return out, nil
}

// bindsArchetype reports whether a served pack binds the archetype.
func (s *servedOutcomes) bindsArchetype(kind archetype) bool {
	for _, o := range s.packs {
		if _, bound := o.archetypes[kind]; bound {
			return true
		}
	}
	return false
}
