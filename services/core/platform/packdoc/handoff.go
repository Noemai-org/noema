package packdoc

import (
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A pack's handoff (EXE-18; A1853, A1857, A1858, A1883, A1884, A1890; REQ-TRU-010, REQ-EXE-010). The core holds a pack to these rules itself, at every read of a pack.v3 document, so a pack
// that labels another write a handoff never loads; tools/packcheck refuses the same packs in CI. The declaration is never a reason to dispatch: Execution takes the tier exemption from the
// signed qualification record alone (A1890).

// Archetype is the neutral kind of action a pack binds a capability to.
type Archetype = contracts.PackV3ArchetypeBindingsItemArchetype

const (
	deliverHandoff = contracts.PackV3ArchetypeBindingsItemArchetypeDELIVERHANDOFF
	appendEvidence = contracts.PackV3ArchetypeBindingsItemArchetypeAPPENDEVIDENCE
	logReference   = contracts.PackV3ArchetypeBindingsItemArchetypeLOGREFERENCE
	createsRecord  = "CREATES_RECORD"
	// noHandoffMinor is the one contract version of pack.v3 that has neither the archetype nor the `handoff` object.
	noHandoffMinor = "3.0"
)

// HandoffStep is one step of a pack's handoff, with the archetype the pack binds its capability to.
type HandoffStep struct {
	CapabilityID string
	Archetype    Archetype
}

// Handoff is the handoff a pack declares. TerminalStatuses is empty exactly when the destination has no status.
type Handoff struct {
	Steps                []HandoffStep
	Console, Connector   bool
	DestinationHasStatus bool
	TerminalStatuses     []string
}

// HandoffOf returns the handoff the pack declares, or nil when it declares none. A pack the loader refuses is an error here too.
func HandoffOf(raw []byte) (*Handoff, error) {
	major, err := majorOf(raw)
	switch {
	case err != nil:
		return nil, err
	case major == "1" || major == "2": // neither version can declare one
		return nil, nil
	case major != "3":
		return nil, errVersion
	}
	pack, err := strictV3(raw)
	if err != nil || pack.Handoff == nil {
		return nil, err
	}
	kinds := boundArchetypes(pack)
	h := &Handoff{DestinationHasStatus: pack.Handoff.DestinationHasStatus,
		Console:   slices.Contains(pack.Handoff.Destinations, contracts.PackV3HandoffDestinationsItemCONSOLE),
		Connector: slices.Contains(pack.Handoff.Destinations, contracts.PackV3HandoffDestinationsItemCONNECTOR)}
	for _, s := range pack.Handoff.Steps {
		h.Steps = append(h.Steps, HandoffStep{CapabilityID: string(s.CapabilityId), Archetype: kinds[s.CapabilityId]})
	}
	if pack.Handoff.TerminalStatuses != nil {
		h.TerminalStatuses = slices.Clone(*pack.Handoff.TerminalStatuses)
	}
	return h, nil
}

// CheckFreezeAllowance refuses a list of capabilities allowed on a frozen target that names anything but a step of the pack's own handoff (INV-20; A2119). A step is bound to DELIVER_HANDOFF, APPEND_EVIDENCE or
// LOG_REFERENCE or the pack does not load, so the binding is not checked twice. A pack with no handoff allows nothing.
func CheckFreezeAllowance(h *Handoff, allowed []string) error {
	for _, id := range allowed {
		if h == nil || !slices.ContainsFunc(h.Steps, func(s HandoffStep) bool { return s.CapabilityID == id }) {
			return refusal{"freeze: " + id + " is allowed on a frozen target and is not a step of the pack's handoff"}
		}
	}
	return nil
}

func boundArchetypes(pack contracts.PackV3) map[contracts.CommonV1PackId]Archetype {
	out := map[contracts.CommonV1PackId]Archetype{}
	if pack.ArchetypeBindings != nil {
		for _, b := range *pack.ArchetypeBindings {
			out[b.CapabilityId] = b.Archetype
		}
	}
	return out
}

// checkHandoff refuses a pack whose bindings or handoff break the rules. A pack with no DELIVER_HANDOFF binding and no handoff is not touched.
func checkHandoff(pack contracts.PackV3) error {
	kinds := boundArchetypes(pack)
	if pack.Handoff == nil && !bindsDelivery(pack) {
		return nil
	}
	if pack.SchemaVersion == noHandoffMinor {
		return refusal{"handoff: DELIVER_HANDOFF and the handoff object belong to minor 3.1"}
	}
	if pack.ArchetypeBindings != nil {
		if err := boundOnce(*pack.ArchetypeBindings); err != nil {
			return err
		}
	}
	caps := map[contracts.CommonV1PackId]contracts.CapabilityDescriptorV3{}
	for _, c := range pack.Capabilities {
		if _, twice := caps[c.CapabilityId]; twice {
			return refusal{"handoff: " + string(c.CapabilityId) + " is declared twice"}
		}
		caps[c.CapabilityId] = c
	}
	for id, k := range kinds {
		if k == deliverHandoff {
			if err := checkHandoffCapability(id, k, caps); err != nil {
				return err
			}
		}
	}
	if pack.Handoff == nil {
		return nil
	}
	return checkHandoffObject(*pack.Handoff, kinds, caps)
}

// bindsDelivery reads the bindings as the pack lists them: in boundArchetypes a second binding of the same capability hides the first.
func bindsDelivery(pack contracts.PackV3) bool {
	return pack.ArchetypeBindings != nil && slices.ContainsFunc(*pack.ArchetypeBindings, func(b contracts.PackV3ArchetypeBindingsItem) bool { return b.Archetype == deliverHandoff })
}

// boundOnce: with one capability or one archetype bound twice, the core would not know which binding is the pack's word.
func boundOnce(bindings []contracts.PackV3ArchetypeBindingsItem) error {
	caps, kinds := map[contracts.CommonV1PackId]bool{}, map[Archetype]bool{}
	for _, b := range bindings {
		if caps[b.CapabilityId] || kinds[b.Archetype] {
			return refusal{"handoff: a capability or an archetype is bound twice"}
		}
		caps[b.CapabilityId], kinds[b.Archetype] = true, true
	}
	return nil
}

// checkHandoffCapability holds a handoff capability to what a handoff is: no governed write, not prohibited, no financial or access consequence (A1884, A1890), and for the delivery itself a
// new record and nothing else (A1890). A member the pack leaves out is a refusal, never a NONE.
func checkHandoffCapability(id contracts.CommonV1PackId, kind Archetype, caps map[contracts.CommonV1PackId]contracts.CapabilityDescriptorV3) error {
	c, ok := caps[id]
	p := c.ConsequenceProfile
	switch {
	case !ok:
		return refusal{"handoff: " + string(id) + " is not declared"}
	case c.Prohibited:
		return refusal{"handoff: " + string(id) + " is prohibited"}
	case c.GovernedWrite != nil:
		return refusal{"handoff: " + string(id) + " is a governed write"}
	case p == nil || p.Financial != contracts.EnumsV1ConsequenceLevelNONE || p.Access != contracts.EnumsV1ConsequenceLevelNONE:
		return refusal{"handoff: " + string(id) + " has a financial or access consequence other than NONE"}
	case kind == deliverHandoff && (c.SideEffectClass == nil || *c.SideEffectClass != createsRecord):
		return refusal{"handoff: " + string(id) + " delivers and its side_effect_class is not CREATES_RECORD"}
	}
	return nil
}

func checkHandoffObject(h contracts.PackV3Handoff, kinds map[contracts.CommonV1PackId]Archetype, caps map[contracts.CommonV1PackId]contracts.CapabilityDescriptorV3) error {
	deliveries := 0
	seen := map[contracts.CommonV1PackId]bool{}
	for _, s := range h.Steps {
		id, kind := s.CapabilityId, kinds[s.CapabilityId]
		if seen[id] {
			return refusal{"handoff: the step " + string(id) + " is named twice"}
		}
		seen[id] = true
		if _, ok := caps[id]; ok && kind != deliverHandoff && kind != appendEvidence && kind != logReference {
			return refusal{"handoff: the step " + string(id) + " is not bound to DELIVER_HANDOFF, APPEND_EVIDENCE or LOG_REFERENCE"}
		}
		if err := checkHandoffCapability(id, kind, caps); err != nil {
			return err
		}
		if kind == deliverHandoff {
			deliveries++
		}
	}
	if len(h.Destinations) == 0 || len(h.Destinations) > 2 || len(h.Destinations) == 2 && h.Destinations[0] == h.Destinations[1] {
		return refusal{"handoff: destinations is empty or names one twice"}
	}
	connector := slices.Contains(h.Destinations, contracts.PackV3HandoffDestinationsItemCONNECTOR)
	switch {
	case connector && deliveries != 1:
		return refusal{"handoff: a CONNECTOR destination needs exactly one DELIVER_HANDOFF step"}
	case !connector && deliveries != 0:
		return refusal{"handoff: a DELIVER_HANDOFF step sends and CONNECTOR is not a destination"}
	}
	return checkTerminalStatuses(h)
}

func checkTerminalStatuses(h contracts.PackV3Handoff) error {
	if !h.DestinationHasStatus {
		if h.TerminalStatuses != nil {
			return refusal{"handoff: terminal_statuses is given for a destination with no status"}
		}
		return nil
	}
	if h.TerminalStatuses == nil || len(*h.TerminalStatuses) == 0 {
		return refusal{"handoff: terminal_statuses is required for a destination that has a status"}
	}
	seen := map[string]bool{"": true}
	for _, s := range *h.TerminalStatuses {
		if seen[s] {
			return refusal{"handoff: terminal_statuses has an empty or a repeated status"}
		}
		seen[s] = true
	}
	return nil
}
