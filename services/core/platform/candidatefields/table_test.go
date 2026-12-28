package candidatefields_test

// PCK-07 (A1108; REQ-CTX-006, REQ-CTX-007; INV-14, AGENT-04, A676): what a candidate is made of is the pack's table, and the core fills it by each field's source role, never by its name.
// All data is SYNTHETIC; the field keys here are deliberately unlike any pack's.

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const pack = `{"units":[{"code":"@UNIT","minor_exponent":2,"display_patterns":["{major}.{minor} @UNIT"]}],"candidate_features":[
 {"key":"f_size","value_type":"INTEGER","filter":"RANGE","source_role":"QUANTITY_MINOR"},
 {"key":"f_unit","value_type":"STRING","filter":"EQUALS","values":["@UNIT"],"source_role":"UNIT"},
 {"key":"f_when","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},
 {"key":"f_who","value_type":"STRING","filter":"TEXT","source_role":"PARTY_NAME"},
 {"key":"f_tail","value_type":"STRING","source_role":"CONTAINER_SUFFIX"},
 {"key":"f_nth","value_type":"STRING","source_role":"PARTY_ORDINAL"}],
 "understanding":{"ranking":{"features":[{"id":"near","kind":"alias","field":"f_who"}]}}}`

// currency is a synthetic code of the pack's own `units[]`: the table takes the unit set from the pack, so the code is written in the test's pack and in no schema.
func currency(t *testing.T) string {
	t.Helper()
	return "UAA"
}

func table(t *testing.T) candidatefields.Table {
	t.Helper()
	tb, err := candidatefields.Parse([]byte(strings.ReplaceAll(pack, "@UNIT", currency(t))))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return tb
}

func good(t *testing.T) contracts.CandidatesResponseV3Candidate {
	t.Helper()
	var c contracts.CandidatesResponseV3Candidate
	raw := `{"candidate_id":"cand_01","resource_ref":"tst.item:A1","occurred_at":"2026-11-01T09:00:00Z","attributes":[
	 {"key":"f_size","value_type":"INTEGER","value":500,"unit":"@UNIT"},{"key":"f_unit","value_type":"STRING","value":"@UNIT"},
	 {"key":"f_tail","value_type":"STRING","value":"1234"},{"key":"f_nth","value_type":"STRING","value":"2"}],
	 "feature_scores":{"near":{"numerator":1,"denominator":2}}}`
	if err := json.Unmarshal([]byte(strings.ReplaceAll(raw, "@UNIT", currency(t))), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAFieldIsFoundByItsRole(t *testing.T) {
	tb := table(t)
	for role, want := range map[sourceread.SourceRole]string{sourceread.RoleQuantityMinor: "f_size", sourceread.RoleOccurredAt: "f_when", sourceread.RolePartyName: "f_who"} {
		if got, ok := tb.Key(role); !ok || got != want {
			t.Errorf("Key(%s) = %q %v, want %q", role, got, ok, want)
		}
	}
	if _, ok := tb.Key(sourceread.RolePartyKnown); ok {
		t.Error("a role the pack gives no field was found")
	}
}

func TestATableThatCannotBeFilledSafelyIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"no table":                   `{}`,
		"no time field":              `{"candidate_features":[{"key":"a","value_type":"STRING","source_role":"UNIT"}]}`,
		"an unknown role":            `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"a","value_type":"STRING","source_role":"BALANCE"}]}`,
		"a role twice":               `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"x","value_type":"STRING","source_role":"OCCURRED_AT"}]}`,
		"a key twice":                `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"w","value_type":"STRING"}]}`,
		"a quantity not whole":       `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"q","value_type":"STRING","source_role":"QUANTITY_MINOR"}]}`,
		"a direction with no values": `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"d","value_type":"STRING","source_role":"DIRECTION"}]}`,
		"a quantity and no units":    `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"q","value_type":"INTEGER","source_role":"QUANTITY_MINOR"}]}`,
		"a unit field and no units":  `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},{"key":"u","value_type":"STRING","source_role":"UNIT"}]}`,
		"a unit twice":               `{"units":[{"code":"UAA"},{"code":"UAA"}],"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"}]}`,
		"a unit that is no code":     `{"units":[{"code":"uaa"}],"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"}]}`,
		"a name matched on a field that is no party name": `{"candidate_features":[{"key":"w","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"}],"understanding":{"ranking":{"features":[{"id":"n","kind":"alias","field":"w"}]}}}`,
	} {
		if _, err := candidatefields.Parse([]byte(doc)); !errors.Is(err, candidatefields.ErrTable) {
			t.Errorf("%s: err = %v, want ErrTable", name, err)
		}
	}
}

func TestACandidateIsHeldToTheTable(t *testing.T) {
	tb := table(t)
	if !tb.Check(good(t)) {
		t.Fatal("a candidate that fits the table was refused")
	}
	set := func(c *contracts.CandidatesResponseV3Candidate, i int, v string) {
		c.Attributes[i].Value = contracts.CandidatesResponseV3AttributeValue(v)
	}
	for name, edit := range map[string]func(*contracts.CandidatesResponseV3Candidate){
		"a field missing":              func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes = c.Attributes[1:] },
		"a field twice":                func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes = append(c.Attributes, c.Attributes[0]) },
		"a field the pack has not":     func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes[3].Key = "f_other" },
		"the party's name (A676)":      func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes[3].Key = "f_who" },
		"a negative quantity":          func(c *contracts.CandidatesResponseV3Candidate) { set(c, 0, "-1") },
		"a quantity past the contract": func(c *contracts.CandidatesResponseV3Candidate) { set(c, 0, "9007199254740992") },
		"a quantity with no unit":      func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes[0].Unit = nil },
		"a unit the pack has not":      func(c *contracts.CandidatesResponseV3Candidate) { set(c, 1, `"ZZZ"`) },
		"a quantity in a unit the pack has not": func(c *contracts.CandidatesResponseV3Candidate) {
			other := contracts.CandidatesResponseV3AttributeUnit("ZZZ")
			c.Attributes[0].Unit = &other
		},
		"a suffix that is no suffix":    func(c *contracts.CandidatesResponseV3Candidate) { set(c, 2, `"0123456789"`) },
		"an ordinal that is a name":     func(c *contracts.CandidatesResponseV3Candidate) { set(c, 3, `"A. Synthetic"`) },
		"the wrong value type":          func(c *contracts.CandidatesResponseV3Candidate) { c.Attributes[3].ValueType = "BOOLEAN" },
		"no score for the matched name": func(c *contracts.CandidatesResponseV3Candidate) { c.FeatureScores = nil },
		"a score above one": func(c *contracts.CandidatesResponseV3Candidate) {
			(*c.FeatureScores)["near"] = contracts.CandidatesResponseV3Share{Numerator: 3, Denominator: 2}
		},
		"a score with no denominator": func(c *contracts.CandidatesResponseV3Candidate) {
			(*c.FeatureScores)["near"] = contracts.CandidatesResponseV3Share{}
		},
		"a score for an unknown feature": func(c *contracts.CandidatesResponseV3Candidate) {
			(*c.FeatureScores)["other"] = contracts.CandidatesResponseV3Share{Denominator: 1}
		},
	} {
		c := good(t)
		edit(&c)
		if tb.Check(c) {
			t.Errorf("%s: accepted", name)
		}
	}
	if (candidatefields.Table{}).Check(good(t)) {
		t.Error("the zero table accepted a candidate")
	}
}

func TestThePacksUnitsAreTheTablesAndNothingElseIsAUnit(t *testing.T) {
	tb := table(t)
	if got := tb.Units(); len(got) != 1 || got[0] != currency(t) {
		t.Fatalf("Units() = %v, want the pack's one unit", got)
	}
	for code, want := range map[string]bool{currency(t): true, "ZZZ": false, "": false, "uaa": false, currency(t) + "\n": false} {
		if tb.HasUnit(code) != want {
			t.Errorf("HasUnit(%q) = %v, want %v", code, !want, want)
		}
	}
	if (candidatefields.Table{}).HasUnit(currency(t)) {
		t.Error("the zero table has a unit")
	}
}

func TestATableReadsNoGeneratedMoneyType(t *testing.T) {
	raw, err := os.ReadFile("table.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"MoneyV1", "money.v1"} {
		if strings.Contains(string(raw), word) {
			t.Errorf("table.go names %q: the units are the pack's", word)
		}
	}
}

// AMB-03 (AGENT-13): the other party's last four digits are allowed on a candidate and never required, because a source may not state them. Their shape is held as the container suffix's is.
func TestAMB03TheOtherPartysSuffixMayBeAbsentAndIsHeldToItsShape(t *testing.T) {
	bound := strings.Replace(strings.ReplaceAll(pack, "@UNIT", currency(t)), `"candidate_features":[`, `"candidate_features":[{"key":"xz","value_type":"STRING","source_role":"PARTY_CONTAINER_SUFFIX"},`, 1)
	tb, err := candidatefields.Parse([]byte(bound))
	if err != nil {
		t.Fatalf("a pack that binds the role: %v", err)
	}
	if _, err := candidatefields.Parse([]byte(strings.Replace(bound, `"key":"xz","value_type":"STRING"`, `"key":"xz","value_type":"INTEGER"`, 1))); err == nil {
		t.Error("the role on a number was taken")
	}
	c := good(t)
	if !tb.Check(c) {
		t.Error("a candidate without the value was refused")
	}
	for raw, ok := range map[string]bool{`"3334"`: true, `"334"`: false, `"33340"`: false, `""`: false, `"33a4"`: false} {
		with := c
		with.Attributes = append(append([]contracts.CandidatesResponseV3Attribute{}, c.Attributes...), contracts.CandidatesResponseV3Attribute{Key: "xz", ValueType: "STRING", Value: contracts.CandidatesResponseV3AttributeValue(raw)})
		if tb.Check(with) != ok {
			t.Errorf("%s: want %v", raw, ok)
		}
		if ok && table(t).Check(with) {
			t.Error("the value was taken under a pack that does not bind it")
		}
	}
}
