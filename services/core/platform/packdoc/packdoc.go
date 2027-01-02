// Package packdoc reads a pack file at the major version it declares and gives the core's readers one view of it (PCK-07; A1049, AGENT-15; INV-14).
//
// A pack of major version 3 declares its candidate resolution as data (candidate fields, feature kinds, weights, the party matcher). It is decoded strictly through the generated pack.v3
// type first, so nothing unknown passes, and then reduced to the pack.v1 view the readers of capabilities, nodes, trust profiles, policy and graphs use. The view has NO candidate
// resolution and no `understanding`: whoever ranks candidates reads those from the pack's own bytes. Nothing is dropped that changes what the core may do: a descriptor member the view
// cannot carry (a governed write, a revalidation comparison other than equality with the grant) refuses the whole pack.
package packdoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrDecode is returned for a pack that does not decode through the contract of its version, or that the view cannot carry. The cause is wrapped.
var ErrDecode = errors.New("packdoc: the pack does not decode")

// ErrGovernedWrite is the one ErrDecode a caller may tell apart: a pack.v3 pack that decodes, but declares a capability with a governed write, which this view cannot carry. It is
// still an ErrDecode; the caller decides only whether to stop or to leave the pack to a reader that can carry it.
var ErrGovernedWrite = errors.New("packdoc: the pack declares a governed write, which this view cannot carry")

// equalsGrant is the one revalidation comparison the view can carry: it is what a bare name in version 1 means (A869).
const equalsGrant = "EQUALS_GRANT"

type refusal struct{ cause string }

func (r refusal) Error() string        { return ErrDecode.Error() + ": " + r.cause }
func (r refusal) Is(target error) bool { return target == ErrDecode }

type governedRefusal struct{}

func (governedRefusal) Error() string { return ErrGovernedWrite.Error() }
func (governedRefusal) Is(target error) bool {
	return target == ErrDecode || target == ErrGovernedWrite
}

func strict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(v); err != nil {
		return refusal{err.Error()}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return refusal{"data after the end of the value"}
	}
	return nil
}

// errVersion is the refusal of a pack at a major version the core does not read.
var errVersion = refusal{"the pack's schema_version is not one the core reads"}

func majorOf(raw []byte) (string, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := strict(raw, &head); err != nil {
		return "", err
	}
	major, _, _ := strings.Cut(head.SchemaVersion, ".")
	if major == "4" { // pack.v4 is read as the pack.v3 it extends (v4.go)
		return "3", nil
	}
	return major, nil
}

// strictV3 decodes a pack through the generated pack.v3 type and holds its handoff to the load rules (handoff.go).
func strictV3(raw []byte) (contracts.PackV3, error) {
	raw, err := asV3(raw)
	if err != nil {
		return contracts.PackV3{}, err
	}
	var pack contracts.PackV3
	if err := strict(raw, &pack); err != nil {
		return contracts.PackV3{}, err
	}
	if err := checkMinor(pack.SchemaVersion); err != nil {
		return contracts.PackV3{}, err
	}
	if err := checkHandoff(pack); err != nil {
		return contracts.PackV3{}, err
	}
	return pack, nil
}

// Decode reads a pack of major version 1 or 3 into the view. Any other version is refused.
func Decode(raw []byte) (contracts.PackV1, error) {
	major, err := majorOf(raw)
	if err != nil {
		return contracts.PackV1{}, err
	}
	switch major {
	case "1":
		var doc contracts.PackV1
		if err := strict(raw, &doc); err != nil {
			return contracts.PackV1{}, err
		}
		return doc, nil
	case "3":
		return decodeV3(raw)
	}
	return contracts.PackV1{}, errVersion
}

type object = map[string]json.RawMessage

// DecodeGoverned is Decode for a caller that has opted in to governed writes (GW1, A1320; REQ-CAP-006, REQ-TRU-014; INV-31, INV-32, INV-34). It gives the same view with each `governed_write` member
// taken out of its capability, and the ids of the capabilities that declared one. The ids are the whole of what the view says about a governed write: whoever uses the view must treat a capability
// of that list as a governed write (an effect slot, finality, a connector tier) and never as a plain one, so the declaration is read again from the pack's own bytes (trustpack.DescriptorsV3).
// Decode keeps refusing such a pack, so a caller that has not opted in fails closed.
func DecodeGoverned(raw []byte) (contracts.PackV1, []string, error) {
	major, err := majorOf(raw)
	if err != nil {
		return contracts.PackV1{}, nil, err
	}
	if major != "3" {
		doc, err := Decode(raw)
		return doc, nil, err
	}
	pack, err := strictV3(raw)
	if err != nil {
		return contracts.PackV1{}, nil, err
	}
	var ids []string
	for _, c := range pack.Capabilities {
		if c.GovernedWrite != nil {
			ids = append(ids, string(c.CapabilityId))
		}
	}
	doc, err := viewV3(raw, true)
	return doc, ids, err
}

// AdapterBindings returns the adapter binding of each capability of a pack of major version 3 that declares one, by capability id (A1230, A869). A pack of another version has none. The pack is
// held to the contract first, so a binding the contract does not allow is a refusal, never a binding.
func AdapterBindings(raw []byte) (map[string]contracts.CapabilityDescriptorV3AdapterBinding, error) {
	major, err := majorOf(raw)
	if err != nil {
		return nil, err
	}
	if major != "3" {
		return map[string]contracts.CapabilityDescriptorV3AdapterBinding{}, nil
	}
	pack, err := strictV3(raw)
	if err != nil {
		return nil, err
	}
	out := map[string]contracts.CapabilityDescriptorV3AdapterBinding{}
	for _, c := range pack.Capabilities {
		if c.AdapterBinding != nil {
			out[string(c.CapabilityId)] = *c.AdapterBinding
		}
	}
	return out, nil
}

func decodeV3(raw []byte) (contracts.PackV1, error) {
	if _, err := strictV3(raw); err != nil {
		return contracts.PackV1{}, err
	}
	return viewV3(raw, false)
}

// viewV3 is the view of a pack that strictV3 has accepted: both callers ask that first, and once.
func viewV3(raw []byte, governed bool) (contracts.PackV1, error) {
	var top object
	if err := strict(raw, &top); err != nil {
		return contracts.PackV1{}, err
	}
	// `archetype_bindings`, `handoff` (HandoffOf), `resource_kinds` (read by cmd/core's candidate nodes) and an outcome binding's `subject_variable` (A1087) are read from the pack's own bytes by whoever uses them; the view has neither.
	for _, name := range []string{"understanding", "candidate_features", "units", "locale_formats", "archetype_bindings", "handoff", "resource_kinds", "channels"} {
		delete(top, name)
	}
	if _, ok := top["outcome_bindings"]; ok {
		if err := each(top, "outcome_bindings", viewOutcomeBinding); err != nil {
			return contracts.PackV1{}, err
		}
	}
	top["schema_version"] = json.RawMessage(`"1.0"`)
	view := viewCapability
	if governed {
		view = viewCapabilityGoverned
	}
	if err := each(top, "capabilities", view); err != nil {
		return contracts.PackV1{}, err
	}
	if err := each(top, "intent_nodes", viewNode); err != nil {
		return contracts.PackV1{}, err
	}
	if err := viewPolicy(top); err != nil {
		return contracts.PackV1{}, err
	}
	reduced, err := json.Marshal(top)
	if err != nil {
		return contracts.PackV1{}, refusal{err.Error()}
	}
	var doc contracts.PackV1
	if err := strict(reduced, &doc); err != nil {
		return contracts.PackV1{}, err
	}
	return doc, nil
}

// each rewrites every element of the array member name.
func each(top object, name string, rewrite func(object) error) error {
	var items []object
	if err := json.Unmarshal(top[name], &items); err != nil {
		return refusal{name + " is not a list of objects"}
	}
	for _, it := range items {
		if err := rewrite(it); err != nil {
			return err
		}
	}
	out, err := json.Marshal(items)
	if err != nil {
		return refusal{err.Error()}
	}
	top[name] = out
	return nil
}

func viewOutcomeBinding(b object) error {
	delete(b, "subject_variable")
	return nil
}

// viewPolicy takes control_refs out of each policy rule (PCK-06, REQ-AUD-003): it is a tag that points to a control, never a claim, and nothing the core may do depends on it. A tag outside
// the contract refuses the pack.
func viewPolicy(top object) error {
	var p object
	if err := json.Unmarshal(top["policy"], &p); err != nil || p == nil {
		return refusal{"policy is not an object"}
	}
	if err := each(p, "rules", func(r object) error {
		if err := CheckControlRefs(r["control_refs"]); err != nil {
			return refusal{err.Error()}
		}
		delete(r, "control_refs")
		return nil
	}); err != nil {
		return err
	}
	out, err := json.Marshal(p)
	if err != nil {
		return refusal{err.Error()}
	}
	top["policy"] = out
	return nil
}

func viewCapability(c object) error {
	if _, governed := c["governed_write"]; governed {
		return governedRefusal{}
	}
	return viewCapabilityMembers(c, false)
}

// viewCapabilityGoverned is viewCapability for a caller that opted in (DecodeGoverned): the governed_write member is left out of the view, and the caller has the capability's id.
// A governed capability's revalidation read of another comparison than equality with the grant is carried by name, so the view revalidates it as an equality: a stricter test that can only refuse
// more (AGENT-20), and the comparison itself stays in the declaration the governed path reads (trustpack.DescriptorsV3).
func viewCapabilityGoverned(c object) error {
	delete(c, "governed_write")
	return viewCapabilityMembers(c, true)
}

func viewCapabilityMembers(c object, anyComparison bool) error {
	// A1230, A869: a capability's `adapter_binding` was already held to capability-descriptor.v3 by the pack.v3 check in decodeV3. The view (capability-descriptor.v2) has no such member;
	// the binding is read from the pack's own bytes by AdapterBindings, the way `archetype_bindings` is.
	delete(c, "adapter_binding")
	reads, ok := c["revalidation_reads"]
	if !ok {
		return nil
	}
	var entries []struct {
		Name       string `json:"name"`
		Comparison string `json:"comparison"`
	}
	if err := json.Unmarshal(reads, &entries); err != nil {
		return refusal{"revalidation_reads is not a list of reads"}
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Comparison != equalsGrant && !anyComparison {
			return refusal{"a revalidation read compares in a way this view cannot carry"}
		}
		names = append(names, e.Name)
	}
	out, err := json.Marshal(names)
	if err != nil {
		return refusal{err.Error()}
	}
	c["revalidation_reads"] = out
	return nil
}

func viewNode(n object) error {
	if err := viewSlots(n); err != nil {
		return err
	}
	d, ok := n["disambiguation"]
	if !ok {
		return nil
	}
	var dis object
	if err := json.Unmarshal(d, &dis); err != nil {
		return refusal{"a node's disambiguation is not an object"}
	}
	if pm, ok := dis["party_matcher"]; ok {
		var matcher struct {
			MatcherRef json.RawMessage `json:"matcher_ref"`
		}
		if err := json.Unmarshal(pm, &matcher); err != nil {
			return refusal{"a node's party matcher is not an object"}
		}
		delete(dis, "party_matcher")
		dis["matcher_ref"] = matcher.MatcherRef
	}
	delete(dis, answerWords)
	delete(dis, fallbackTemplate)
	out, err := json.Marshal(dis)
	if err != nil {
		return refusal{err.Error()}
	}
	n["disambiguation"] = out
	return nil
}

// answerWords is a member the view does not know (AMB-03); whoever matches a person's words reads them from the pack's own bytes.
const answerWords = "answer_words"

// fallbackTemplate is another (AMB-03); whoever labels candidates reads it from the pack's own bytes.
const fallbackTemplate = "display_template_fallback"

// heldResolution is the slot resolution that reads what the principal holds (A1396). The pack.v1 view knows only candidate search, so the view carries no resolution for such a slot;
// whoever resolves it reads the word from the pack's own bytes.
const heldResolution = "principal_held"

func viewSlots(n object) error {
	raw, ok := n["slots"]
	if !ok {
		return nil
	}
	var slots []object
	if err := json.Unmarshal(raw, &slots); err != nil {
		return refusal{"a node's slots are not a list of objects"}
	}
	for _, s := range slots {
		var res string
		if r, ok := s["resolution"]; ok && json.Unmarshal(r, &res) == nil && res == heldResolution {
			delete(s, "resolution")
		}
	}
	out, err := json.Marshal(slots)
	if err != nil {
		return refusal{err.Error()}
	}
	n["slots"] = out
	return nil
}
