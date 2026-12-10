package ports

import (
	"errors"
	"fmt"
	"sort"
)

// Archetype is one of the four neutral kinds of action the core can run (A1071, D5). The pack binds its capability ids to an archetype and the qualified connector implements the operation;
// the core never names a pack capability id.
type Archetype string

// The four archetypes of A1071.
const (
	CreateWorkItem Archetype = "CREATE_WORK_ITEM"
	RouteWorkItem  Archetype = "ROUTE_WORK_ITEM"
	AppendEvidence Archetype = "APPEND_EVIDENCE"
	LogReference   Archetype = "LOG_REFERENCE"
)

// Archetypes returns the four archetypes in a fixed order.
func Archetypes() []Archetype {
	return []Archetype{CreateWorkItem, RouteWorkItem, AppendEvidence, LogReference}
}

// Valid reports whether a is one of the four.
func (a Archetype) Valid() bool {
	for _, k := range Archetypes() {
		if a == k {
			return true
		}
	}
	return false
}

// ConsequenceClass is what a capability does to value (A1073, D7; BD-08). Only a class `integration-contract.v3` carries counts: a capability with no class is prohibited, and a capability
// that would start a new transfer of value is prohibited whatever else it says.
type ConsequenceClass string

// The classes. TransfersValue is a bounded correction of the enterprise's own effect; OriginatesValueTransfer is every capability that would start a new transfer and stays prohibited;
// NoValueTransfer is a capability that moves no value at all (a work item, an evidence append, a reference).
const (
	TransfersValue          ConsequenceClass = "TRANSFERS_VALUE"
	OriginatesValueTransfer ConsequenceClass = "ORIGINATES_VALUE_TRANSFER"
	NoValueTransfer         ConsequenceClass = "NO_VALUE_TRANSFER"
)

// Callable reports whether a capability of this class may have a path to an adapter at all (BD-08, INV-05, REQ-CAP-002). The empty class and ORIGINATES_VALUE_TRANSFER may not.
func (c ConsequenceClass) Callable() bool { return c == TransfersValue || c == NoValueTransfer }

// Binding is what a pack says of one capability id: its archetype and its consequence class.
type Binding struct {
	Archetype Archetype
	Class     ConsequenceClass
}

// ErrBindingRefused marks a set of bindings the core will not hold. The text is fixed and names no id.
var ErrBindingRefused = errors.New("ports: this binding set is refused")

// Bindings is the pack's binding of capability ids to archetypes. The zero value binds nothing, so nothing built over it is callable. It is immutable once built.
type Bindings struct {
	byCap  map[string]Binding
	byArch map[Archetype]string
}

// NewBindings refuses an empty id, an unknown archetype, two ids on one archetype (the core would not know which one to run), and a binding whose class is missing, unknown or not callable
// (A1073: a capability with no class is prohibited, and ORIGINATES_VALUE_TRANSFER has no callable path).
func NewBindings(m map[string]Binding) (Bindings, error) {
	b := Bindings{byCap: make(map[string]Binding, len(m)), byArch: make(map[Archetype]string, len(m))}
	for id, v := range m {
		switch {
		case id == "", !v.Archetype.Valid(), !v.Class.Callable():
			return Bindings{}, fmt.Errorf("%w: an id, an archetype or a class is not allowed", ErrBindingRefused)
		}
		if _, dup := b.byArch[v.Archetype]; dup {
			return Bindings{}, fmt.Errorf("%w: two ids on one archetype", ErrBindingRefused)
		}
		b.byCap[id] = v
		b.byArch[v.Archetype] = id
	}
	return b, nil
}

// ArchetypeOf is the archetype a capability id is bound to.
func (b Bindings) ArchetypeOf(capabilityID string) (Archetype, bool) {
	v, ok := b.byCap[capabilityID]
	return v.Archetype, ok
}

// ClassOf is the consequence class a capability id is bound with.
func (b Bindings) ClassOf(capabilityID string) (ConsequenceClass, bool) {
	v, ok := b.byCap[capabilityID]
	return v.Class, ok
}

// CapabilityOf is the capability id bound to an archetype. The composition uses it to ask Trust for a capability by what it does, never by its id.
func (b Bindings) CapabilityOf(a Archetype) (string, bool) {
	id, ok := b.byArch[a]
	return id, ok
}

// Capabilities lists the bound ids, sorted.
func (b Bindings) Capabilities() []string {
	ids := make([]string, 0, len(b.byCap))
	for id := range b.byCap {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ClassEntry is one `capability_classes` entry of integration-contract.v3: a capability id and its consequence class.
type ClassEntry struct {
	CapabilityID string
	Class        ConsequenceClass
}

// ClassTable reads the `capability_classes` of an integration contract into a table. It refuses an empty id, an id listed twice (the schema cannot express uniqueness by member), and a class
// that is not one of the three (A1073). An id the table does not hold has the empty class, which is not callable: a capability with no class is prohibited.
func ClassTable(entries []ClassEntry) (map[string]ConsequenceClass, error) {
	t := make(map[string]ConsequenceClass, len(entries))
	for _, e := range entries {
		switch e.Class {
		case TransfersValue, OriginatesValueTransfer, NoValueTransfer:
		default:
			return nil, fmt.Errorf("%w: a class is not one of the three", ErrBindingRefused)
		}
		if e.CapabilityID == "" {
			return nil, fmt.Errorf("%w: an empty capability id", ErrBindingRefused)
		}
		if _, dup := t[e.CapabilityID]; dup {
			return nil, fmt.Errorf("%w: a capability listed twice", ErrBindingRefused)
		}
		t[e.CapabilityID] = e.Class
	}
	return t, nil
}
