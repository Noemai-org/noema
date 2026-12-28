package corpus

// A2313 (OD-P-327; REQ-RES-004, REQ-RES-001; INV-19): a posted return that is not matched to its original is no confirmed return, and it stops every rule that would call the matter settled or on its way.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// unconfirmedDoc is testdata/unconfirmed.json (SYNTHETIC).
type unconfirmedDoc struct {
	After string         `json:"after"`
	Rule  map[string]any `json:"rule"`
	Cases []struct {
		Name     string `json:"name"`
		Evidence []struct {
			Entity string            `json:"entity"`
			Fields map[string]string `json:"fields"`
			Flags  map[string]bool   `json:"flags"`
			Times  map[string]int64  `json:"times"` // seconds after now
		} `json:"evidence"`
	} `json:"cases"`
}

func unconfirmed(t *testing.T) (d unconfirmedDoc) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "unconfirmed.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &d); err != nil || len(d.Cases) == 0 {
		t.Fatalf("the cases: %v", err)
	}
	return d
}

// withUnconfirmedRule is the shipped rule set, with the rule in a copy in memory when the pack does not carry it yet: the core and the pack change apart (A1053), so these tests run on the rule set both
// agree on. Once the pack carries the rule, its own is what is tested; packs/tests says that it must.
func withUnconfirmedRule(t *testing.T, raw []byte) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	add, rules := unconfirmed(t), doc["rules"].([]any)
	at := func(id any) int {
		return slices.IndexFunc(rules, func(r any) bool { return r.(map[string]any)["id"] == id })
	}
	if at(add.Rule["id"]) >= 0 {
		return raw
	}
	if at(add.After) < 0 {
		t.Fatalf("the rule set has no %s", add.After)
	}
	doc["rules"] = slices.Insert(rules, at(add.After)+1, any(add.Rule))
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestA2313APostedReturnNotMatchedToItsOriginalIsNeverSettled(t *testing.T) {
	rs, doc := loadRuleSet(t), unconfirmed(t)
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var ev []reconcile.Evidence
			for i, e := range c.Evidence {
				fields := map[string]predicate.Value{}
				for k, v := range e.Fields {
					fields[k] = predicate.Enum(v)
				}
				for k, v := range e.Flags {
					fields[k] = predicate.Bool(v)
				}
				for k, v := range e.Times {
					fields[k] = predicate.Time(now + v)
				}
				ev = append(ev, item("e"+strconv.Itoa(i), e.Entity, fields))
			}
			got := run(t, rs, ev...)
			if want := ruleID(rs, doc.Rule["id"].(string)); got.Classification != reconcile.InsufficientEvidence || got.RuleID != want {
				t.Fatalf("%s by %s; want INSUFFICIENT_EVIDENCE by %s", got.Classification, got.RuleID, want)
			}
		})
	}
}
