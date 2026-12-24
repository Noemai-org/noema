package understanding

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// checkSlots holds each slot to the node and to the slot contract (intent-slot.v1): a slot the node does not name is refused, a slot of another type than the
// node says is refused, and the contract's rules that a Go type cannot carry (RESOLVED if and only if there is a resolved_ref, a confidence of 0 to 10000 basis points, a non-negative
// integer amount in range, a currency or a pack unit, a window of two instants) are checked here. The shape (closed, no repeated member) was
// checked when the object was decoded.
func (g *Gate) checkSlots(o *contracts.IntentObjectV3, node Node, known bool, r *reasonSet) {
	unitOK := g.unitOK()
	names := make([]string, 0, len(o.Slots))
	for n := range o.Slots {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		if !lowerSnakeRe.MatchString(name) {
			r.add(ReasonSlotName)
			continue
		}
		raw := json.RawMessage(o.Slots[name])
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			r.add(ReasonSlotInvalid)
			continue
		}
		if known {
			want, ok := node.Slots[name]
			if !ok {
				r.add(ReasonUnknownSlot)
				continue
			}
			if want != head.Type {
				r.add(ReasonSlotType)
				continue
			}
		}
		if !slotValid(head.Type, raw, unitOK) {
			r.add(ReasonSlotInvalid)
		}
	}
}

func slotValid(typ string, raw json.RawMessage, unitOK func(string) bool) bool {
	switch typ {
	case "Resource":
		var s contracts.IntentSlotV2ResourceSlot
		if json.Unmarshal(raw, &s) != nil || s.Type != "Resource" || !statusOK(string(s.Status)) || !basisPointsPtr(s.Confidence) {
			return false
		}
		if s.CandidatesRef.Set && !s.CandidatesRef.Null && !candidateSetRe.MatchString(string(s.CandidatesRef.Value)) {
			return false
		}
		resolved := s.ResolvedRef != nil
		if resolved != (s.Status == "RESOLVED") { // RESOLVED only with a resolved_ref, and a resolved_ref only on a RESOLVED slot (INV-06)
			return false
		}
		return !resolved || resourceRefRe.MatchString(string(*s.ResolvedRef))
	case "Quantity":
		var s contracts.IntentSlotV2QuantitySlot
		if json.Unmarshal(raw, &s) != nil || s.Type != "Quantity" || !statusPtrOK(s.Status) || !basisPointsPtr(s.Confidence) {
			return false
		}
		unit := string(s.Unit)
		return int64(s.Value) >= 0 && int64(s.Value) <= maxSafeInt && unitOK(unit)
	case "Party":
		var s contracts.IntentSlotV2PartySlot
		return json.Unmarshal(raw, &s) == nil && s.Type == "Party" && s.SurfaceForm != "" && statusPtrOK(s.Status) && basisPointsPtr(s.Confidence)
	case "TimeRef":
		var s contracts.IntentSlotV2TimeRefSlot
		if json.Unmarshal(raw, &s) != nil || s.Type != "TimeRef" || s.SurfaceForm == "" || !statusPtrOK(s.Status) || !basisPointsPtr(s.Confidence) {
			return false
		}
		return windowOK(s)
	case "Reference":
		var s contracts.IntentSlotV2ReferenceSlot
		return json.Unmarshal(raw, &s) == nil && s.Type == "Reference" && s.Value != "" && statusPtrOK(s.Status) && basisPointsPtr(s.Confidence)
	}
	return false
}

// unitOK says whether a Quantity slot's unit is acceptable. A pack that declares `units[]` is the only source of what a unit is (N18, A905: currencies come from the pack only, so no list in
// the contract and no pattern fallback). A pack.v2 has no fallback at all (A946): it declares its units or it is refused when it is loaded, and a view that is not transitional and has no units
// accepts no unit. The transitional check of noema#1204 (a currency of the money contract or a pack unit ID) stays for a pack.v1 that declares none, until the fin pack moves to pack.v2
// (debt entry in status/UND-19-n18.md), and for a view that does not say (a test double).
func (g *Gate) unitOK() func(string) bool {
	if uv, ok := g.pack.(UnitView); ok {
		if units := uv.Units(); len(units) > 0 {
			declared := make(map[string]bool, len(units))
			for _, u := range units {
				declared[u.Code] = true
			}
			return func(unit string) bool { return declared[unit] }
		}
	}
	if tv, ok := g.pack.(interface{ TransitionalUnits() bool }); ok && !tv.TransitionalUnits() {
		return func(string) bool { return false }
	}
	return func(unit string) bool { return currencyUnit(unit) || packUnitRe.MatchString(unit) }
}

// currencyUnit reports whether unit is a currency of the money contract (money.v1 CurrencyCode, whose list the drift guard compares with contracts/currencies.json, the one versioned currency table).
// The gate asks the contract and names no currency (N18, INV-14, AGENT-04).
func currencyUnit(unit string) bool {
	var c contracts.MoneyV1CurrencyCode
	b, err := json.Marshal(unit)
	return err == nil && json.Unmarshal(b, &c) == nil
}

func statusOK(s string) bool {
	return s == "RESOLVED" || s == "UNRESOLVED" || s == "AMBIGUOUS" || s == "ABSENT"
}

func statusPtrOK(s *contracts.IntentSlotV2SlotStatus) bool { return s == nil || statusOK(string(*s)) }

// maxBasisPoints is 100 percent in basis points (ruling A173).
const maxBasisPoints = 10000

func basisPointsPtr(n *contracts.IntentSlotV2BasisPoints) bool {
	return n == nil || (*n >= 0 && *n <= maxBasisPoints)
}

func windowOK(s contracts.IntentSlotV2TimeRefSlot) bool {
	if s.Window == nil {
		return true
	}
	w := *s.Window
	if len(w) != 2 || !timestampRe.MatchString(string(w[0])) || !timestampRe.MatchString(string(w[1])) {
		return false
	}
	_, e1 := time.Parse(time.RFC3339Nano, string(w[0]))
	_, e2 := time.Parse(time.RFC3339Nano, string(w[1]))
	return e1 == nil && e2 == nil // the contract fixes two instants; it does not say they are ordered, so the gate does not invent that
}
