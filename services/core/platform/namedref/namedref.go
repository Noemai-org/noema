// Package namedref finds a resource the person named by its written reference (AMB-01; REQ-AMB-001, REQ-TRU-003, US-07, EC-A13; INV-02, INV-14; AGENT-09): "Where is TX2077?". The pack says how a
// reference of a resource kind is written (`resource_kinds.<kind>.reference_format`: a prefix and a number of digits) and this package finds it in the text, never a model. It is pure: no clock, no
// I/O. It says what was written, not whether it exists or whose it is.
//
// May import: the standard library.
//
// Must never: name a vertical, a kind or a prefix, or say more than that a text holds a reference.
package namedref

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// ErrPack is returned for pack data that cannot say soundly how a reference is written. It names no content of the pack.
var ErrPack = errors.New("namedref: the pack's reference formats are not usable")

const (
	// candidateSearch is the contract's word (intent-node.v2, `slots[].resolution`) for a slot whose resource is searched for.
	candidateSearch = "candidate_search"
	resourceType    = "Resource"
	// maxDigits keeps prefix and digits inside the id part of a resource reference (common.v1 ResourceRef, 64 characters).
	maxDigits = 32
)

// prefixRe is a prefix that no amount, date or time can be read as: it starts with a letter and does not end in a digit, so the digits after it are told apart.
var prefixRe = regexp.MustCompile(`\A[A-Za-z](?:[A-Za-z0-9_-]{0,14}[A-Za-z_-])?\z`)

// Format is how the references of one resource kind are written: the prefix and then the digits.
type Format struct {
	Prefix    string `json:"prefix"`
	MinDigits int    `json:"min_digits"`
	MaxDigits int    `json:"max_digits"`
}

func (f Format) usable() bool {
	return prefixRe.MatchString(f.Prefix) && f.MinDigits >= 1 && f.MinDigits <= f.MaxDigits && f.MaxDigits <= maxDigits
}

// Slot is the slot of an intent node that a named reference is about: the searched resource the principal must own.
type Slot struct {
	Name, Kind string
	Format     Format
}

type packFile struct {
	Kinds map[string]struct {
		Format *Format `json:"reference_format"`
	} `json:"resource_kinds"`
	Nodes []struct {
		ID      string  `json:"node_id"`
		Profile *string `json:"trust_profile"`
		Slots   []struct {
			Name       string `json:"name"`
			Type       string `json:"type"`
			Kind       string `json:"resource_kind"`
			Resolution string `json:"resolution"`
		} `json:"slots"`
	} `json:"intent_nodes"`
	Profiles []struct {
		ID        string `json:"profile_id"`
		Authority struct {
			MustOwn []string `json:"principal_must_own"`
		} `json:"authority"`
	} `json:"trust_profiles"`
}

// Parse gives, for each intent node that can be asked about by a reference, its slot: the one slot the node searches candidates for, which its trust profile says the principal must own, of a kind
// whose format the pack declares. A pack that declares no format gives none, and nothing changes for it. A node where ownership is not asked for is left out: a name alone never opens a resource.
func Parse(pack []byte) (map[string]Slot, error) {
	var f packFile
	if json.Unmarshal(pack, &f) != nil {
		return nil, ErrPack
	}
	for _, k := range f.Kinds {
		if k.Format != nil && !k.Format.usable() {
			return nil, ErrPack
		}
	}
	owned := map[string]map[string]bool{}
	for _, p := range f.Profiles {
		owned[p.ID] = map[string]bool{}
		for _, s := range p.Authority.MustOwn {
			owned[p.ID][s] = true
		}
	}
	out := map[string]Slot{}
	for _, n := range f.Nodes {
		var found []Slot
		for _, s := range n.Slots {
			if s.Type != resourceType || s.Resolution != candidateSearch {
				continue
			}
			if k := f.Kinds[s.Kind]; k.Format != nil && n.Profile != nil && owned[*n.Profile][s.Name] {
				found = append(found, Slot{Name: s.Name, Kind: s.Kind, Format: *k.Format})
			}
		}
		if len(found) > 1 {
			return nil, ErrPack // the node could not say which of the two a reference names
		}
		if len(found) == 1 {
			out[n.ID] = found[0]
		}
	}
	return out, nil
}

// In gives the one resource the text names, as `<kind>:<id>`. ok is false when the text names none or more than one: which of them is meant is a question, not a choice for this code.
func (s Slot) In(text string) (ref string, ok bool) {
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '_' && r != '-' && r != '.'
	}) {
		id, is := s.Format.read(strings.Trim(word, "_-."))
		if !is {
			continue
		}
		if next := s.Kind + ":" + id; ref == "" || ref == next {
			ref = next
		} else {
			return "", false
		}
	}
	return ref, ref != ""
}

// Of gives the resource whose reference is the whole of a slot's words, as the core writes them. Any other words name none.
func (s Slot) Of(surface string) (ref string, ok bool) {
	id, is := s.Format.read(surface)
	if !is || id != surface {
		return "", false
	}
	return s.Kind + ":" + id, true
}

// Unnamed is a slot value that came from a model, without its words when they are a bare reference: only the core writes those, after it found them in what the person wrote. Any other value is
// returned as it came.
func (s Slot) Unnamed(value json.RawMessage) json.RawMessage {
	var slot map[string]json.RawMessage
	var words string
	if json.Unmarshal(value, &slot) != nil || json.Unmarshal(slot["surface_form"], &words) != nil {
		return value
	}
	if _, bare := s.Of(words); !bare {
		return value
	}
	delete(slot, "surface_form")
	out, err := json.Marshal(slot)
	if err != nil { // a map of raw members read a line above always marshals
		return nil
	}
	return out
}

// ID is the id part of a reference of the slot's kind.
func (s Slot) ID(ref string) string { return strings.TrimPrefix(ref, s.Kind+":") }

// read reads one word as a reference and gives its id, with the prefix as the pack writes it: a person may type it in lower case.
func (f Format) read(word string) (id string, ok bool) {
	n := len(f.Prefix)
	if !f.usable() || len(word) <= n || !strings.EqualFold(word[:n], f.Prefix) {
		return "", false
	}
	digits := word[n:]
	if len(digits) < f.MinDigits || len(digits) > f.MaxDigits || strings.Trim(digits, "0123456789") != "" {
		return "", false
	}
	return f.Prefix + digits, true
}
