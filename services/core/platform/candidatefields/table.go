// Package candidatefields is what a candidate is made of, as the pack declares it (PCK-07; A1108; REQ-CTX-006, REQ-CTX-007; INV-14, AGENT-04, A676). A pack's `candidate_features` row names a
// field and, in `source_role`, which value of the core's source port fills it. The core finds every field by that role and holds no field's name.
//
// May import: the standard library, internal/contracts and platform/sourceread.
//
// Must never: name a pack's field, guess a role a pack did not give, or let a party's name be a field of an answer.
package candidatefields

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// ErrTable is returned for a pack whose candidate fields cannot be filled safely. Its text carries nothing of the pack.
var ErrTable = errors.New("candidatefields: the pack's candidate fields are not usable")

const (
	// maxMinor is the maximum of money.v2 MinorAmount (the bound candidates-response.v3 holds); maxShare is the bound on a share's parts in candidates-response.v3.
	maxMinor  = 9007199254740991
	maxShare  = 1_000_000_000
	kindAlias = "alias"
)

var (
	suffixShape  = regexp.MustCompile(`\A[0-9]{4}\z`)
	ordinalShape = regexp.MustCompile(`\A([1-9]|1[0-9]|20)\z`)
	// unitShape is the form of a unit code in pack.v3 `units[].code`: three upper-case letters or a pack unit id.
	unitShape = regexp.MustCompile(`\A([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)\z`)
)

// Field is one row of the pack's table.
type Field struct {
	Key       string                `json:"key"`
	ValueType string                `json:"value_type"`
	Filter    string                `json:"filter"`
	Values    []string              `json:"values"`
	Role      sourceread.SourceRole `json:"source_role"`
}

// Table is a pack's candidate fields and the features whose score the core computes itself. The zero value accepts nothing.
type Table struct {
	fields []Field
	// units are the codes of the pack's `units[]`: the only units a quantity or a unit field may hold (A905). The core holds no unit of its own.
	units []string
	// matched are the ids of the features that compare a party's name: the core computes them, because the name does not leave it.
	matched []string
}

// roleType is the value type a field of each role must have. A role that is not here is not one the port defines.
var roleType = map[sourceread.SourceRole]string{
	sourceread.RoleQuantityMinor: "INTEGER", sourceread.RoleUnit: "STRING", sourceread.RoleOccurredAt: "STRING", sourceread.RoleDirection: "STRING",
	sourceread.RolePartyName: "STRING", sourceread.RolePartyKnown: "BOOLEAN", sourceread.RolePartyOrdinal: "STRING", sourceread.RoleContainerSuffix: "STRING",
	sourceread.RolePartySuffix: "STRING",
}

// Filled reports that a source read always puts a field of this role among a candidate's attributes. The time is the candidate's own member; a party's name never leaves the read (A676);
// and whether a party is known comes from a source a deployment may not have, so that field may be absent, and then scores nothing.
func Filled(r sourceread.SourceRole) bool {
	switch r {
	case sourceread.RoleQuantityMinor, sourceread.RoleUnit, sourceread.RoleDirection, sourceread.RolePartyOrdinal, sourceread.RoleContainerSuffix:
		return true
	}
	return false
}

// Optional reports that a field of this role may be absent from a candidate because the source did not say (AMB-03). Absent is not a value: whoever shows such a field has wording for a set without it.
func Optional(r sourceread.SourceRole) bool {
	return r == sourceread.RolePartyKnown || r == sourceread.RolePartySuffix
}

// Parse reads the table from the pack's own bytes. A pack with no table, with a role the port does not define or one given twice, with no field of the time role (a search without a window
// is not made, REQ-AMB-002), or with a name feature on a field that is not the party's name, is ErrTable.
func Parse(pack []byte) (Table, error) {
	var doc struct {
		Fields []Field `json:"candidate_features"`
		Units  []struct {
			Code string `json:"code"`
		} `json:"units"`
		Understanding struct {
			Ranking struct {
				Features []struct {
					ID    string `json:"id"`
					Kind  string `json:"kind"`
					Field string `json:"field"`
				} `json:"features"`
			} `json:"ranking"`
		} `json:"understanding"`
	}
	if json.Unmarshal(pack, &doc) != nil {
		return Table{}, ErrTable
	}
	keys, roles := map[string]bool{}, map[sourceread.SourceRole]bool{}
	for _, f := range doc.Fields {
		if f.Key == "" || keys[f.Key] {
			return Table{}, ErrTable
		}
		keys[f.Key] = true
		if f.Role == "" {
			continue
		}
		if want, known := roleType[f.Role]; !known || roles[f.Role] || f.ValueType != want || (f.Role == sourceread.RoleDirection && len(f.Values) == 0) {
			return Table{}, ErrTable
		}
		roles[f.Role] = true
	}
	if !roles[sourceread.RoleOccurredAt] {
		return Table{}, ErrTable
	}
	units := make([]string, 0, len(doc.Units))
	for _, u := range doc.Units {
		if !unitShape.MatchString(u.Code) || slices.Contains(units, u.Code) {
			return Table{}, ErrTable
		}
		units = append(units, u.Code)
	}
	// A quantity or a unit with no unit declared cannot be checked, so the pack that has one without the other is not usable.
	if (roles[sourceread.RoleQuantityMinor] || roles[sourceread.RoleUnit]) && len(units) == 0 {
		return Table{}, ErrTable
	}
	t := Table{fields: doc.Fields, units: units}
	for _, f := range doc.Understanding.Ranking.Features {
		if f.Kind != kindAlias {
			continue
		}
		if row, ok := t.Field(f.Field); !ok || row.Role != sourceread.RolePartyName || f.ID == "" {
			return Table{}, ErrTable
		}
		t.matched = append(t.matched, f.ID)
	}
	return t, nil
}

// Fields are the rows, in the pack's order.
func (t Table) Fields() []Field { return slices.Clone(t.fields) }

// Units are the codes of the units the pack declares.
func (t Table) Units() []string { return slices.Clone(t.units) }

// HasUnit is true when the code is one of the pack's units.
func (t Table) HasUnit(code string) bool { return slices.Contains(t.units, code) }

// Matched are the ids of the features the core scores from a party's name.
func (t Table) Matched() []string { return slices.Clone(t.matched) }

// Field is the row of a key.
func (t Table) Field(key string) (Field, bool) {
	for _, f := range t.fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Key is the key of the field the pack gives a role to.
func (t Table) Key(r sourceread.SourceRole) (string, bool) {
	for _, f := range t.fields {
		if r != "" && f.Role == r {
			return f.Key, true
		}
	}
	return "", false
}

// Attribute is a candidate's attribute of a key.
func Attribute(c contracts.CandidatesResponseV3Candidate, key string) (contracts.CandidatesResponseV3Attribute, bool) {
	for _, a := range c.Attributes {
		if string(a.Key) == key {
			return a, true
		}
	}
	return contracts.CandidatesResponseV3Attribute{}, false
}

// Text is the string value of a candidate's attribute.
func Text(c contracts.CandidatesResponseV3Candidate, key string) (string, bool) {
	a, ok := Attribute(c, key)
	var s string
	if !ok || a.ValueType != contracts.CandidatesResponseV3AttributeValueTypeSTRING || json.Unmarshal(a.Value, &s) != nil {
		return "", false
	}
	return s, true
}

// Number is the whole-number value of a candidate's attribute and the unit it is in ("" when it has none).
func Number(c contracts.CandidatesResponseV3Candidate, key string) (int64, string, bool) {
	a, ok := Attribute(c, key)
	if !ok || a.ValueType != contracts.CandidatesResponseV3AttributeValueTypeINTEGER {
		return 0, "", false
	}
	n, err := strconv.ParseInt(string(a.Value), 10, 64)
	if err != nil {
		return 0, "", false
	}
	unit := ""
	if a.Unit != nil {
		unit = string(*a.Unit)
	}
	return n, unit, true
}

// Check holds a candidate's attributes and scores to the table: every field the read fills is there once, with its type and a value of its role's shape; an optional field may be there
// once; nothing else is there; and every name feature has its share, an exact one in [0, 1]. The id, the reference and the time are the caller's to check.
func (t Table) Check(c contracts.CandidatesResponseV3Candidate) bool {
	if len(t.fields) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, a := range c.Attributes {
		key := string(a.Key)
		f, ok := t.Field(key)
		if !ok || !(Filled(f.Role) || Optional(f.Role)) || seen[key] || string(a.ValueType) != f.ValueType || !t.valueOK(c, f) {
			return false
		}
		seen[key] = true
	}
	for _, f := range t.fields {
		if Filled(f.Role) && !seen[f.Key] {
			return false
		}
	}
	return t.scoresOK(c)
}

func (t Table) valueOK(c contracts.CandidatesResponseV3Candidate, f Field) bool {
	if f.Role == sourceread.RolePartyKnown {
		a, ok := Attribute(c, f.Key)
		return ok && (string(a.Value) == "true" || string(a.Value) == "false")
	}
	if f.Role == sourceread.RoleQuantityMinor {
		n, unit, ok := Number(c, f.Key)
		return ok && n >= 0 && n <= maxMinor && t.HasUnit(unit)
	}
	s, ok := Text(c, f.Key)
	if !ok || (len(f.Values) > 0 && !slices.Contains(f.Values, s)) {
		return false
	}
	switch f.Role {
	case sourceread.RoleUnit:
		return t.HasUnit(s)
	case sourceread.RoleContainerSuffix, sourceread.RolePartySuffix:
		return suffixShape.MatchString(s)
	case sourceread.RolePartyOrdinal:
		return ordinalShape.MatchString(s)
	}
	return true
}

func (t Table) scoresOK(c contracts.CandidatesResponseV3Candidate) bool {
	var scores map[string]contracts.CandidatesResponseV3Share
	if c.FeatureScores != nil {
		scores = *c.FeatureScores
	}
	if len(scores) != len(t.matched) {
		return false
	}
	for _, id := range t.matched {
		s, ok := scores[id]
		if !ok || s.Denominator < 1 || s.Denominator > maxShare || s.Numerator < 0 || s.Numerator > s.Denominator {
			return false
		}
	}
	return true
}
