package packdoc

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The archetypes of the steps that carry a matter to a person in the enterprise's own work system (EXE-16; A1893; REQ-EXE-011; INV-14). The core asks a pack for the capability of a step and
// names none itself.
const (
	CreateWorkItem = contracts.PackV3ArchetypeBindingsItemArchetypeCREATEWORKITEM
	RouteWorkItem  = contracts.PackV3ArchetypeBindingsItemArchetypeROUTEWORKITEM
	AppendEvidence = appendEvidence
)

var (
	// ErrArchetypeUnbound means the pack binds no capability to the archetype, so the pack has no such step.
	ErrArchetypeUnbound = errors.New("packdoc: the pack binds no capability to the archetype")
	// ErrArchetypeTwice means one capability or one archetype is bound twice, so nobody can tell which binding is the pack's word.
	ErrArchetypeTwice = errors.New("packdoc: the pack binds a capability or an archetype twice")
)

// Archetypes is the archetype of each capability the pack binds to one: none for a pack that has no bindings, or is of a version that cannot have them.
func Archetypes(raw []byte) (map[string]Archetype, error) {
	major, err := majorOf(raw)
	switch {
	case err != nil:
		return nil, err
	case major == "1" || major == "2":
		return nil, nil
	}
	pack, err := strictV3(raw) // refuses every other major
	if err != nil || pack.ArchetypeBindings == nil {
		return nil, err
	}
	if boundOnce(*pack.ArchetypeBindings) != nil {
		return nil, ErrArchetypeTwice
	}
	out := make(map[string]Archetype, len(*pack.ArchetypeBindings))
	for id, kind := range boundArchetypes(pack) {
		out[string(id)] = kind
	}
	return out, nil
}

// CapabilityOf is the one capability the pack binds to the archetype. A pack that binds none is ErrArchetypeUnbound: nothing is guessed from a capability's name.
func CapabilityOf(raw []byte, kind Archetype) (string, error) {
	kinds, err := Archetypes(raw)
	if err != nil {
		return "", err
	}
	for id, k := range kinds {
		if k == kind {
			return id, nil
		}
	}
	return "", ErrArchetypeUnbound
}
