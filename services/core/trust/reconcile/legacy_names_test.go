package reconcile_test

// PCK-07, neutrality register D1 (ruling A1067; AGENT-15; REQ-STM-002; INV-14). Four classification names are renamed in the closed set of twelve; the other eight and the terminal
// rules are unchanged. Pack rule sets, trust limits and Record events already stored keep the old four names as data, so the core reads each old name as an alias of its new name.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// The four renames of A1067: the new names typed here from the ruling, the old names from the generated enums.v1 constants (neither read from the code under test).
var a1067Renames = []struct {
	old string
	new reconcile.Classification
}{
	{string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED), "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED"},
	{string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), "FINALITY_PENDING"},
	{string(contracts.EnumsV1TransactionClassificationREVERSALPENDING), "COMPENSATION_PENDING"},
	{"REVERSED_CONFIRMED", "COMPENSATION_CONFIRMED"},
}

var unchangedEight = []reconcile.Classification{reconcile.SuccessConfirmed, reconcile.RejectedConfirmed, reconcile.PossibleDuplicate, reconcile.Partial,
	reconcile.ExecutionOutcomeUnknown, reconcile.ContradictoryState, reconcile.EventOrderUncertain, reconcile.InsufficientEvidence}

// REQ-RES-001, A1067: the constants carry the new names.
func TestA1067TheFourConstantsCarryTheNewNames(t *testing.T) {
	got := map[reconcile.Classification]string{
		reconcile.OriginAppliedCounterpartUnconfirmed: "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED",
		reconcile.FinalityPending:                     "FINALITY_PENDING",
		reconcile.CompensationPending:                 "COMPENSATION_PENDING",
		reconcile.CompensationConfirmed:               "COMPENSATION_CONFIRMED",
	}
	for c, want := range got {
		if string(c) != want {
			t.Errorf("constant is %q, want %q", c, want)
		}
	}
}

// REQ-RES-001, A1067: an old name is read as its new name, one test per alias.
func TestA1067EachOldNameIsReadAsItsNewName(t *testing.T) {
	for _, r := range a1067Renames {
		t.Run(r.old, func(t *testing.T) {
			got, ok := reconcile.ParseClassification(r.old)
			if !ok || got != r.new {
				t.Fatalf("ParseClassification(%q) = %q, %v; want %q, true", r.old, got, ok, r.new)
			}
			again, ok := reconcile.ParseClassification(string(r.new))
			if !ok || again != r.new {
				t.Fatalf("ParseClassification(%q) = %q, %v; the new name must parse as itself", r.new, again, ok)
			}
		})
	}
}

// REQ-RES-001, A1067: the other eight parse as themselves, and nothing outside the twelve parses (INV-14: the set is closed).
func TestA1067TheOtherEightAreUnchangedAndTheSetStaysClosed(t *testing.T) {
	for _, c := range unchangedEight {
		if got, ok := reconcile.ParseClassification(string(c)); !ok || got != c {
			t.Errorf("ParseClassification(%q) = %q, %v", c, got, ok)
		}
		if got := c.StoredName(); got != string(c) {
			t.Errorf("StoredName(%q) = %q; an unchanged name is stored as itself", c, got)
		}
	}
	for _, bad := range []string{"", "OUTCOME_UNKNOWN", "success_confirmed", "REVERSED", "SETTLED", " FINALITY_PENDING", string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED) + " ", "SUCCEEDED"} {
		if got, ok := reconcile.ParseClassification(bad); ok {
			t.Errorf("ParseClassification(%q) = %q, true; it is not one of the twelve", bad, got)
		}
	}
}

// A1067, AGENT-15: a classification stored under a merged contract (context-snapshot.v1 names enums.v1) keeps its old name; the new name is stored for the unchanged eight alone.
func TestA1067TheStoredNameIsTheOneTheMergedContractLists(t *testing.T) {
	for _, r := range a1067Renames {
		if got := r.new.StoredName(); got != r.old {
			t.Errorf("StoredName(%q) = %q, want the enums.v1 name %q", r.new, got, r.old)
		}
		back, ok := reconcile.ParseClassification(r.new.StoredName())
		if !ok || back != r.new {
			t.Errorf("a stored name must read back as itself: %q -> %q, %v", r.new.StoredName(), back, ok)
		}
	}
}

// REQ-STM-002, A1067: the terminal rules are unchanged: exactly the two confirmed ends and the confirmed compensation end the question.
func TestA1067TheTerminalRulesAreUnchanged(t *testing.T) {
	want := map[reconcile.Classification]bool{reconcile.SuccessConfirmed: true, reconcile.RejectedConfirmed: true, reconcile.CompensationConfirmed: true}
	all := append([]reconcile.Classification{reconcile.OriginAppliedCounterpartUnconfirmed, reconcile.FinalityPending, reconcile.CompensationPending, reconcile.CompensationConfirmed}, unchangedEight...)
	if len(all) != 12 {
		t.Fatalf("twelve classifications expected, have %d", len(all))
	}
	for _, c := range all {
		if got := c.IsTerminal(); got != want[c] {
			t.Errorf("IsTerminal(%q) = %v, want %v", c, got, want[c])
		}
	}
}

// A1067, AGENT-15: the alias table's old names are exactly the four that enums.v1 lists and enums.v3 no longer lists, and its new names are in enums.v3 (the tables are read from the contracts).
func TestA1067TheRenamesAreExactlyTheDifferenceBetweenEnumsV1AndEnumsV3(t *testing.T) {
	list := func(file string) []string {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", file))
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Defs map[string]struct {
				Enum []string `json:"enum"`
			} `json:"$defs"`
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		return s.Defs["TransactionClassification"].Enum
	}
	v1, v3 := list("enums.v1.json"), list("enums.v3.json")
	in := func(xs []string, x string) bool {
		for _, v := range xs {
			if v == x {
				return true
			}
		}
		return false
	}
	var dropped, added []string
	for _, v := range v1 {
		if !in(v3, v) {
			dropped = append(dropped, v)
		}
	}
	for _, v := range v3 {
		if !in(v1, v) {
			added = append(added, v)
		}
	}
	var wantOld, wantNew []string
	for _, r := range a1067Renames {
		wantOld, wantNew = append(wantOld, r.old), append(wantNew, string(r.new))
	}
	sort.Strings(dropped)
	sort.Strings(added)
	sort.Strings(wantOld)
	sort.Strings(wantNew)
	if strings.Join(dropped, ",") != strings.Join(wantOld, ",") || strings.Join(added, ",") != strings.Join(wantNew, ",") {
		t.Fatalf("enums.v1 minus enums.v3 = %v, enums.v3 minus enums.v1 = %v; want %v and %v", dropped, added, wantOld, wantNew)
	}
}

// ruleSetRenamed loads the shipped rule set with every classification name written as its new name (rules, fallback and certainty), the form a rule set takes once a pack moves to the new names.
func ruleSetRenamed(t *testing.T, mutate func(doc map[string]any)) ([]byte, error) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "fintech", "recon_rules", "rules.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	mutate(doc)
	return json.Marshal(doc)
}

func renameAll(doc map[string]any) {
	rename := func(s string) string {
		for _, r := range a1067Renames {
			if s == r.old {
				return string(r.new)
			}
		}
		return s
	}
	for _, r := range doc["rules"].([]any) {
		m := r.(map[string]any)
		m["classification"] = rename(m["classification"].(string))
	}
	cert := map[string]any{}
	for k, v := range doc["certainty"].(map[string]any) {
		cert[rename(k)] = v
	}
	doc["certainty"] = cert
}

// REQ-RES-001, A1067: a rule set written with the old names (the shipped pack) and one written with the new names are the same rule set: same classes produced, same certainty tiers.
func TestA1067ARuleSetWithTheNewNamesIsTheSameRuleSetAsTheShippedOne(t *testing.T) {
	oldRaw, err := ruleSetRenamed(t, func(map[string]any) {})
	if err != nil {
		t.Fatal(err)
	}
	newRaw, err := ruleSetRenamed(t, renameAll)
	if err != nil {
		t.Fatal(err)
	}
	oldRS, err := reconcile.ParseRuleSet(oldRaw)
	if err != nil {
		t.Fatalf("the shipped rule set (old names) must load: %v", err)
	}
	newRS, err := reconcile.ParseRuleSet(newRaw)
	if err != nil {
		t.Fatalf("a rule set written with the new names must load: %v", err)
	}
	if got, want := newRS.Produces(), oldRS.Produces(); strings.Join(classNames(got), ",") != strings.Join(classNames(want), ",") {
		t.Errorf("Produces differs: %v vs %v", got, want)
	}
	for _, r := range a1067Renames {
		if o, n := oldRS.Certainty(r.new), newRS.Certainty(r.new); o != n {
			t.Errorf("certainty of %s differs: %d (old names) vs %d (new names)", r.new, o, n)
		}
	}
	if oldRS.Certainty(reconcile.CompensationConfirmed) != 2 || oldRS.Certainty(reconcile.FinalityPending) != 1 {
		t.Errorf("the tiers of the shipped rule set moved: %d, %d", oldRS.Certainty(reconcile.CompensationConfirmed), oldRS.Certainty(reconcile.FinalityPending))
	}
}

func classNames(cs []reconcile.Classification) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = string(c)
	}
	return out
}

// REQ-RES-001, INV-21, A1067: a certainty table that names one class twice (once by the old name, once by the new) is refused, never half read.
func TestA1067ACertaintyTableNamingOneClassTwiceIsRefused(t *testing.T) {
	raw, err := ruleSetRenamed(t, func(doc map[string]any) {
		cert := doc["certainty"].(map[string]any)
		cert["COMPENSATION_CONFIRMED"] = cert["REVERSED_CONFIRMED"]
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reconcile.ParseRuleSet(raw); err == nil {
		t.Fatal("a certainty table with both REVERSED_CONFIRMED and COMPENSATION_CONFIRMED loaded")
	}
}

// REQ-RES-001, A1067: a rule that names something outside the twelve is still refused.
func TestA1067ARuleNamingAThirteenthClassIsRefused(t *testing.T) {
	raw, err := ruleSetRenamed(t, func(doc map[string]any) {
		doc["rules"].([]any)[0].(map[string]any)["classification"] = "SETTLED_CONFIRMED"
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reconcile.ParseRuleSet(raw); err == nil {
		t.Fatal("a rule naming SETTLED_CONFIRMED loaded")
	}
}
