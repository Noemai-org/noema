package understanding

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrPack is returned by NewPackView for pack data that cannot give a sound view. The error names the rule, never the content of the pack.
var ErrPack = errors.New(prefix + "the pack data is not usable")

// The slot types the gate knows (intent-slot.v1).
var packSlotType = map[string]bool{"Resource": true, "Quantity": true, "Party": true, "TimeRef": true, "Reference": true}

// heldResolution is the contract's word (intent-node.v2, `slots[].resolution`) for a slot whose subject Trust resolves from what the session's principal holds (A1396).
const heldResolution = "principal_held"

var resourceKindRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)

type packFile struct {
	SchemaVersion string `json:"schema_version"`
	PackID        string `json:"pack_id"`
	PackVersion   string `json:"pack_version"`
	IntentNodes   []struct {
		NodeID      string          `json:"node_id"`
		Pack        string          `json:"pack"`
		PackVersion string          `json:"pack_version"`
		Outcomes    []string        `json:"outcome_definitions"`
		SubjectSlot json.RawMessage `json:"subject_slot"`
		Slots       []struct {
			Name         string `json:"name"`
			Type         string `json:"type"`
			ResourceKind string `json:"resource_kind"`
			Resolution   string `json:"resolution"`
		} `json:"slots"`
	} `json:"intent_nodes"`
	OutcomeDefinitions []struct {
		OutcomeID string `json:"outcome_id"`
	} `json:"outcome_definitions"`
	Units json.RawMessage `json:"units"`
}

type packView struct {
	id, version string
	nodes       map[string]Node
	units       []Unit
	// transitional is true only for a pack.v1 (or a pack that names no schema version) that declares no units: the one case that keeps the check of noema#1204 (A946).
	transitional bool
}

// TransitionalUnits reports whether the view keeps the transitional unit check of noema#1204: true only for a pack.v1 that declares no units. A pack.v2 never does (A946).
func (v *packView) TransitionalUnits() bool { return v.transitional }

var schemaVersionRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,5})$`)

// isV2 reads the pack's own schema_version: a major of 2 or more is a pack.v2 (or later), whose units come from `units[]` and from nowhere else (A946). An absent version is
// a synthetic pack of the pre-v2 shape. A version off its shape is refused by NewPackView before this is asked.
func isV2(schemaVersion string) bool {
	if schemaVersion == "" {
		return false
	}
	major, _, _ := strings.Cut(schemaVersion, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= 2
}

// A Unit is one entry of a pack's `units[]` (pack.v2, N18, rulings A905 and A922): the code (an ISO-4217 code or a pack unit ID of the form <pack namespace>.unit.<name>), how many
// decimal places a major unit has, and the patterns its amounts are written in. The core holds none of them in code (INV-14, AGENT-04).
type Unit struct {
	Code            string
	MinorExponent   int
	DisplayPatterns []string
}

// UnitView is implemented by a PackView that carries the pack's units. It is separate from PackView so that a view built from a pack that declares none, and every test double, stay valid.
type UnitView interface {
	Units() []Unit
}

var unitCodeRe = regexp.MustCompile(`^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$`)

const (
	maxMinorExponent  = 9 // A922: exponents run from 0 to 9
	maxUnitPatterns   = 8 // A922: pattern bounds as pack.v2 writes them: 1 to 8 unique single-line strings of 1 to 40 characters
	maxPatternRunes   = 40
	minUnitPatternLen = 1
)

type packUnitFile struct {
	Code            string          `json:"code"`
	MinorExponent   json.Number     `json:"minor_exponent"`
	DisplayPatterns json.RawMessage `json:"display_patterns"`
}

// readUnits reads and checks `units[]` as pack.v2 does: a non-empty list of closed objects, each code once, the exponent a whole number from 0 to 9, the patterns 1 to 8 unique single lines.
func readUnits(raw json.RawMessage) ([]Unit, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var files []packUnitFile
	if err := dec.Decode(&files); err != nil || len(files) == 0 {
		return nil, packErr("the units are not a non-empty list of units")
	}
	seen := map[string]bool{}
	out := make([]Unit, 0, len(files))
	for _, f := range files {
		if !unitCodeRe.MatchString(f.Code) {
			return nil, packErr("a unit code is off its shape")
		}
		if seen[f.Code] {
			return nil, packErr("a unit code is repeated")
		}
		seen[f.Code] = true
		exp, err := strconv.ParseInt(string(f.MinorExponent), 10, 64)
		if err != nil || exp < 0 || exp > maxMinorExponent {
			return nil, packErr("a unit's minor exponent is missing, fractional or outside 0 to 9")
		}
		var patterns []string
		if json.Unmarshal(f.DisplayPatterns, &patterns) != nil || len(patterns) < 1 || len(patterns) > maxUnitPatterns {
			return nil, packErr("a unit has no display patterns, too many, or not a list of strings")
		}
		distinct := map[string]bool{}
		for _, p := range patterns {
			if n := utf8.RuneCountInString(p); n < minUnitPatternLen || n > maxPatternRunes || strings.ContainsAny(p, "\r\n") || distinct[p] {
				return nil, packErr("a unit display pattern is empty, too long, spans lines or repeats")
			}
			distinct[p] = true
		}
		out = append(out, Unit{Code: f.Code, MinorExponent: int(exp), DisplayPatterns: patterns})
	}
	return out, nil
}

func packErr(why string) error { return fmt.Errorf("%w: %s", ErrPack, why) }

// NewPackView reads the gate's view of a pack from the pack's data (ruling A166, item 4: the intent nodes come from the mounted pack, never from the core's code). It reads
// the pack id and version, each intent node's slots by name and type, and the outcome definitions each node names, and refuses data that cannot be trusted as the gate's
// source of truth: a repeated node, slot or outcome, a node that belongs to another pack or version, a slot of a type the gate does not know, and an outcome the pack does
// not define. It keeps nothing of the caller's bytes, and Node hands out a copy.
func NewPackView(raw []byte) (PackView, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var f packFile
	if err := dec.Decode(&f); err != nil {
		return nil, packErr("the pack is not a JSON object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, packErr("the pack has data after the object")
	}
	if !verticalRe.MatchString(f.PackID) {
		return nil, packErr("the pack id is off its shape")
	}
	if !semverRe.MatchString(f.PackVersion) {
		return nil, packErr("the pack version is off its shape")
	}
	if len(f.IntentNodes) == 0 {
		return nil, packErr("the pack has no intent nodes")
	}
	defined := map[string]bool{}
	for _, o := range f.OutcomeDefinitions {
		if o.OutcomeID == "" || defined[o.OutcomeID] {
			return nil, packErr("an outcome definition has no id or repeats one")
		}
		defined[o.OutcomeID] = true
	}
	if f.SchemaVersion != "" && !schemaVersionRe.MatchString(f.SchemaVersion) {
		return nil, packErr("the pack's schema version is off its shape")
	}
	units, err := readUnits(f.Units)
	if err != nil {
		return nil, err
	}
	v := &packView{id: f.PackID, version: f.PackVersion, nodes: map[string]Node{}, units: units}
	v.transitional = len(units) == 0 && !isV2(f.SchemaVersion)
	hasQuantity := false
	for _, n := range f.IntentNodes {
		if !packIDRe.MatchString(n.NodeID) {
			return nil, packErr("an intent node id is missing or off its shape")
		}
		if _, dup := v.nodes[n.NodeID]; dup {
			return nil, packErr("an intent node is repeated")
		}
		if n.Pack != f.PackID || n.PackVersion != f.PackVersion {
			return nil, packErr("an intent node belongs to another pack or version")
		}
		node := Node{Slots: map[string]string{}, Outcomes: map[string]bool{}}
		for _, s := range n.Slots {
			if !lowerSnakeRe.MatchString(s.Name) {
				return nil, packErr("a slot name is off its shape")
			}
			if _, dup := node.Slots[s.Name]; dup {
				return nil, packErr("a slot is repeated in a node")
			}
			if !packSlotType[s.Type] {
				return nil, packErr("a slot has a type the gate does not know")
			}
			node.Slots[s.Name] = s.Type
			if s.Type == "Quantity" {
				hasQuantity = true
			}
			if s.Resolution == heldResolution { // A1396: Trust resolves this slot from what the principal holds; the kind is the pack's
				if s.Type != "Resource" || !resourceKindRe.MatchString(s.ResourceKind) {
					return nil, packErr("a held slot is not a Resource slot of a kind")
				}
				if node.Held == nil {
					node.Held = map[string]string{}
				}
				node.Held[s.Name] = s.ResourceKind
			}
		}
		if len(n.SubjectSlot) > 0 { // present: null, a number or an unknown or non-Resource slot are all refused (the contract's member is a slot name, never null)
			var name string
			if json.Unmarshal(n.SubjectSlot, &name) != nil || node.Slots[name] != "Resource" { // an empty or malformed name is not a slot of the node either
				return nil, packErr("a node's subject slot is not a Resource slot of the node")
			}
			node.SubjectSlot = name
		}
		for _, o := range n.Outcomes {
			if !defined[o] {
				return nil, packErr("a node names an outcome the pack does not define")
			}
			if node.Outcomes[o] {
				return nil, packErr("an outcome is repeated in a node")
			}
			node.Outcomes[o] = true
		}
		v.nodes[n.NodeID] = node
	}
	if hasQuantity && len(units) == 0 && isV2(f.SchemaVersion) {
		return nil, packErr("a pack.v2 has a Quantity slot and declares no units")
	}
	return v, nil
}

func (v *packView) Ref() (string, string) { return v.id, v.version }

// Units hands out a copy of the pack's units, none when the pack declares none.
func (v *packView) Units() []Unit {
	out := make([]Unit, len(v.units))
	for i, u := range v.units {
		out[i] = Unit{Code: u.Code, MinorExponent: u.MinorExponent, DisplayPatterns: append([]string(nil), u.DisplayPatterns...)}
	}
	return out
}

func (v *packView) Node(id string) (Node, bool) {
	n, ok := v.nodes[id]
	if !ok {
		return Node{}, false
	}
	out := Node{Slots: make(map[string]string, len(n.Slots)), Outcomes: make(map[string]bool, len(n.Outcomes)), SubjectSlot: n.SubjectSlot}
	if len(n.Held) > 0 {
		out.Held = make(map[string]string, len(n.Held))
		for k, kind := range n.Held {
			out.Held[k] = kind
		}
	}
	for k, t := range n.Slots {
		out.Slots[k] = t
	}
	for k := range n.Outcomes {
		out.Outcomes[k] = true
	}
	return out, true
}
