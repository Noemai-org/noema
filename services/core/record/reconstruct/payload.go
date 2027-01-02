package reconstruct

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004, REQ-SEC-003; INV-12, INV-14, AGENT-13): the payload of a Record event, served under its contract and built member by member from the
// allow-list of payload_allow.go. Nothing is returned by passing the stored JSON through: a stored member is served only if the contract lists it and its value has the shape the contract
// gives it, and a value that does not is dropped, never masked and never kept in part. SYNTHETIC data only (AGENT-25).

import (
	"encoding/json"
	"reflect"
	"regexp"
	"sort"
	"unicode/utf8"
)

// shape is the contract's definition of one member, restated: the JSON type, the patterns (a value of a union matches one), the enum, the bounds of an integer, the item shape of a list,
// and the members of a nested document.
type shape struct {
	kind     string // "string", "integer", "boolean", "array" or "object"
	pats     []string
	maxLen   int // the contract's maxLength of a string member, 0 for none
	minLen   int // the contract's minLength of a string member, 0 for none
	text     textRule
	enum     []string
	lo, hi   int64
	hasHi    bool
	nullable bool
	items    *shape
	unique   bool
	minItems int  // the contract's minItems of a list, 0 for none
	maxItems int  // the contract's maxItems of a list, 0 for none
	empty    bool // the contract's maxItems of a list is 0: only the empty list fits
	members  map[string]shape
	required []string
	res      []*regexp.Regexp // the compiled pats, filled once when the table is built
}

// conditional is the contract's one conditional rule (an if, a then and an else): when the member named by when holds value, the members are required, and when it does not they are refused
// (PostRemedyWatchClosedPayload, A1133: with the result LATE_SUCCESS an incident and the verifier's evidence hash, and with none they are never served). With unless it is the other way round:
// the members are refused when the value holds and required when it does not, and the integer member named by zero is 0 when it holds (SlaEvaluatedPayload, A1862: a clock not started has no times).
type conditional struct {
	when, value string
	members     []string
	unless      bool
	zero        string
}

// payloadForm is one definition an event type is served from. A type with several forms (a verification read, a refusal, an explanation) names, in `when`, the member whose presence
// selects the form; the form with no `when` is last and is the one served otherwise.
type payloadForm struct {
	def      string
	when     string
	members  map[string]shape
	required []string
	cond     *conditional
}

// payloadOutcome is what the view serves for one event: the payload (nil when none is served), how many stored members were dropped, and whether a payload that is defined but cannot be
// served under its contract (a required member is missing or does not fit) was left out whole. The counts carry no value (AGENT-13).
type payloadOutcome struct {
	payload map[string]any
	dropped int
	omitted bool
}

// payloadAllow is payloadTable with its patterns compiled. The patterns are the contract's own, written for RE2 (a pattern that is not is a defect found by the first test run).
var payloadAllow = compileTable(payloadTable)

func compileTable(t map[string][]payloadForm) map[string][]payloadForm {
	out := make(map[string][]payloadForm, len(t))
	for et, forms := range t {
		for _, f := range forms {
			members := make(map[string]shape, len(f.members))
			for name, sh := range f.members {
				members[name] = compileShape(sh)
			}
			f.members = members
			out[et] = append(out[et], f)
		}
	}
	return out
}

func compileShape(sh shape) shape {
	for _, p := range sh.pats {
		sh.res = append(sh.res, regexp.MustCompile(p))
	}
	if sh.items != nil {
		it := compileShape(*sh.items)
		sh.items = &it
	}
	if sh.members != nil {
		m := make(map[string]shape, len(sh.members))
		for name, mem := range sh.members {
			m[name] = compileShape(mem)
		}
		sh.members = m
	}
	return sh
}

// servePayload serves the stored payload of one event of the type. The second result is false when the contract defines no payload for the type: nothing is served, whatever is stored.
func servePayload(eventType string, stored map[string]any) (payloadOutcome, bool) {
	return servePayloadAt("", eventType, stored)
}

// servePayloadAt is servePayload for an event written under the schema version (major 7 has its own refusal form, payload_allow_v7.go).
func servePayloadAt(schemaVersion, eventType string, stored map[string]any) (payloadOutcome, bool) {
	forms, ok := formsFor(eventType, schemaVersion)
	if !ok {
		return payloadOutcome{}, false
	}
	if stored == nil {
		return payloadOutcome{omitted: true}, true
	}
	form := forms[len(forms)-1]
	for _, f := range forms {
		if _, present := stored[f.when]; f.when != "" && present {
			form = f
			break
		}
	}
	return form.serve(stored), true
}

func (f payloadForm) serve(stored map[string]any) payloadOutcome {
	var out payloadOutcome
	served, dropped, lost := serveMembers(stored, f.members, f.required, f.cond)
	out.dropped = dropped
	if lost {
		out.omitted = true
		return out
	}
	out.payload = served
	return out
}

// serveMembers builds the members of a payload or of a nested document from the stored ones: only the members the contract lists, each only if its value fits. It returns the members
// served, the number of stored members dropped (listed, present and not served) and whether a required member is missing or dropped. The members of the conditional rule are required when the
// stored member it names holds its value and refused otherwise, or the other way round (unless).
func serveMembers(stored map[string]any, members map[string]shape, required []string, cond *conditional) (map[string]any, int, bool) {
	out := make(map[string]any, len(members))
	dropped := 0
	refused := map[string]bool{}
	if cond != nil {
		v, ok := stored[cond.when].(string)
		holds := ok && v == cond.value
		if holds != cond.unless {
			required = append(append([]string(nil), required...), cond.members...)
		} else {
			for _, m := range cond.members {
				refused[m] = true
			}
		}
	}
	names := make([]string, 0, len(members))
	for name := range members {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v, present := stored[name]
		if !present {
			continue
		}
		if refused[name] {
			dropped++
			continue
		}
		served, ok := members[name].serve(v)
		if !ok {
			dropped++
			continue
		}
		out[name] = served
	}
	lost := cond != nil && cond.zero != "" && stored[cond.when] == cond.value && out[cond.zero] != int64(0)
	for _, name := range required {
		if _, ok := out[name]; !ok {
			lost = true
		}
	}
	return out, dropped, lost
}

// serve returns the value in the form it is served in (an integer as an int64, a nested document rebuilt from its listed members) and whether it fits the shape.
func (sh shape) serve(v any) (any, bool) {
	if v == nil {
		return nil, sh.nullable
	}
	switch sh.kind {
	case "string":
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		return s, sh.stringFits(s)
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return nil, false
		}
		i, err := n.Int64()
		if err != nil || i < sh.lo || (sh.hasHi && i > sh.hi) {
			return nil, false
		}
		return i, true
	case "boolean":
		b, ok := v.(bool)
		return b, ok
	case "array":
		return sh.serveList(v)
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		served, _, lost := serveMembers(m, sh.members, sh.required, nil)
		return served, !lost
	}
	return nil, false
}

// stringFits: the value is one of the enum, or matches one of the patterns and holds no run of digits that is not a typed value (the guard of A184, applied to the value alone, so no path
// of the stored payload can exempt it). An enum value is a fixed word of the contract and needs no guard.
func (sh shape) stringFits(s string) bool {
	for _, e := range sh.enum {
		if s == e {
			return true
		}
	}
	if n := utf8.RuneCountInString(s); n < sh.minLen || (sh.maxLen > 0 && n > sh.maxLen) { // the contract's lengths count characters
		return false
	}
	if sh.text != textNone {
		return sh.textFits(s)
	}
	return sh.matches(s) && guardPasses(s)
}

func guardPasses(s string) bool { return guardAdmits(map[string]any{"v": s}) }

func (sh shape) serveList(v any) (any, bool) {
	list, ok := v.([]any)
	if !ok || sh.items == nil || len(list) < sh.minItems || (sh.empty && len(list) > 0) || (sh.maxItems > 0 && len(list) > sh.maxItems) {
		return nil, false
	}
	out := make([]any, 0, len(list))
	for _, item := range list {
		served, ok := sh.items.serve(item)
		if !ok {
			return nil, false
		}
		if sh.unique {
			for _, seen := range out {
				if reflect.DeepEqual(seen, served) {
					return nil, false
				}
			}
		}
		out = append(out, served)
	}
	return out, true
}
