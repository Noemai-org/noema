package explanation_test

// EXP-04, ruling A155 (the Founder's approval of the slot syntax in the pack; the slot inventory is noema#586; REQ-EXP-001, REQ-EXP-002, INV-13, AGENT-17; PERD 13 and 31.2):
// the REAL pack's en-NG templates hold the `{fact:<kind>}` slots of their outcome's group, fill only from the one KNOWN fact of each kind, and are blocked, never guessed, when a fact
// is missing or is not KNOWN. SYNTHETIC facts.
//
// Written before the pack edit: these fail while the templates are still slot-free.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const exception = "fin.outcome.exception."

// groupKinds is the slot inventory of noema#586 as approved: the fact kinds each outcome's templates hold, in the order the sentence holds them. Kinds the inventory marked [REC]
// (case.team, case.clock) are not in the pack yet, and there is no recipient kind (A711, A676).
var groupKinds = map[string][]string{
	exception + "status_explained":  {"payment.amount", "account", "payment.time"},
	exception + "case_opened":       {"case.ref"},
	exception + "case_routed":       {"case.ref"},
	exception + "complaint_logged":  {"case.ref"},
	exception + "evidence_recorded": {"case.ref"},
}

// A1649: an outcome the pack explains by the Outcome verdict (read from the pack's own keys, never named here) states the amount and the account, the first two kinds of the status sentence, each from a KNOWN fact.
func verdictKinds() []string { return groupKinds[exception+"status_explained"][:2] }

// toldWithTheFacts are the refusals Trust gives after it read the evidence (A1650, A2252): their text is a claim, so it holds every slot of its outcome (A1641).
var toldWithTheFacts = map[string]bool{"ALREADY_CORRECTED": true, "OPEN_CASE_EXISTS": true}

// slotKinds is the slots of a template. The classification keys of a verdict-explained outcome stay for the pack's coverage and are never chosen (A1649); they hold no slot.
func slotKinds(byVerdict map[string]bool, outcome, class string) ([]string, bool) {
	if byVerdict[outcome] {
		if class == "ACHIEVED" || class == "NOT_ACHIEVED" {
			return verdictKinds(), true
		}
		return nil, true
	}
	kinds, ok := groupKinds[outcome]
	if reason, refused := strings.CutPrefix(class, "REJECT_"); refused && !toldWithTheFacts[reason] && !statesTheMatter(reason) {
		return nil, true // a refusal made before any evidence carries no fact (A1974)
	}
	return kinds, ok
}

// statesTheMatter says that a refusal's key ends in the state the evidence shows (A1967): its text says what the matter is now, so it holds every slot of its outcome, like the state's own text (A1641).
func statesTheMatter(reason string) bool {
	for i := range reason {
		var state contracts.EnumsV1TransactionClassification
		if reason[i] == '_' && state.UnmarshalJSON([]byte(`"`+reason[i+1:]+`"`)) == nil {
			return true
		}
	}
	return false
}

// partSlots is the slots a part may name: those of its outcome, also where an outcome explained by its verdict has a text for a state.
func partSlots(byVerdict map[string]bool, outcome, class string) []string {
	if byVerdict[outcome] {
		return verdictKinds()
	}
	kinds, _ := slotKinds(byVerdict, outcome, class)
	return kinds
}

var slotOf = regexp.MustCompile(`\{fact:([a-z_.]+)\}`)

// classesOf are the settled and unsettled states every outcome of the pack has a text for, read from the pack: the count below fails when a state is lost for one outcome or for all.
// EVENT_ORDER_UNCERTAIN may have a text (A1974) and is not counted; the refusals are the pack's own (A1650).
func classesOf(tpl explanation.Templates) []string {
	outcomes := map[string]int{}
	for _, key := range summaryKeys(tpl) {
		outcome, class, _ := strings.Cut(key, "/")
		if _, known := groupKinds[outcome]; (known || tpl.ExplainedByVerdict()[outcome]) && class != "EVENT_ORDER_UNCERTAIN" {
			outcomes[class]++
		}
	}
	var out []string
	for class, n := range outcomes {
		if n == len(groupKinds)+len(tpl.ExplainedByVerdict()) {
			out = append(out, class)
		}
	}
	return out
}

// needed is every summary the pack must hold: each outcome by each class, and the two verdicts of an outcome explained by its verdict (A1649).
func needed(tpl explanation.Templates) []string {
	classes := classesOf(tpl)
	var out []string
	add := func(outcome string, of ...string) {
		for _, c := range of {
			out = append(out, outcome+"/"+c)
		}
	}
	for outcome := range groupKinds {
		add(outcome, classes...)
	}
	for outcome := range tpl.ExplainedByVerdict() {
		add(outcome, classes...)
		add(outcome, "ACHIEVED", "NOT_ACHIEVED")
	}
	return out
}

var factIDOf = map[string]string{"payment.amount": "f1", "account": "f2", "payment.time": "f3", "case.ref": "f4"}

func TestEveryRealTemplateHoldsTheSlotsOfItsOutcomeAndFillsFromKnownFacts(t *testing.T) {
	tpl := load(t)
	keys := summaryKeys(tpl)
	need := needed(tpl)
	if len(need) != 70 { // 8 outcomes by 8 classifications, and the 3 governed-write outcomes by the 2 verdicts the pack explains them by (A1649)
		t.Fatalf("%d summaries are needed, want 70", len(need))
	}
	for _, key := range need {
		if !slices.Contains(keys, key) {
			t.Errorf("%s: the pack has no text for it", key)
		}
	}
	for _, key := range keys { // nothing else than the state nobody can order and a refusal the pack words
		if _, class, _ := strings.Cut(key, "/"); !slices.Contains(need, key) && class != "EVENT_ORDER_UNCERTAIN" && !strings.HasPrefix(class, "REJECT_") {
			t.Errorf("%s: a text for a class the inventory does not know", key)
		}
	}
	for _, key := range keys {
		outcome, class, _ := strings.Cut(key, "/")
		kinds, ok := slotKinds(tpl.ExplainedByVerdict(), outcome, class)
		if !ok {
			t.Fatalf("%s: an outcome the inventory does not cover", key)
		}
		f := facts(outcome, class)
		r, err := explanation.Fallback(tpl, f)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		var want []string
		for _, k := range kinds {
			want = append(want, factIDOf[k])
		}
		if strings.Join(r.FactIDs, ",") != strings.Join(want, ",") {
			t.Errorf("%s: the template used facts %v, want %v (the slots of its outcome, in order)", key, r.FactIDs, want)
		}
		if strings.ContainsAny(r.Text, "{}") {
			t.Errorf("%s: a brace is left in the text: %q", key, r.Text)
		}
		if problems := explanation.Validate(tpl, r, f, nil); len(problems) != 0 {
			t.Errorf("%s: the filled text fails the validator: %v", key, problems)
		}
	}
}

// A slot with no KNOWN fact of its kind blocks the render: a missing fact, an INFERRED one and two of one kind are each ErrSlot (A155), for every real template.
func TestAMissingOrNotKnownOrAmbiguousFactBlocksEveryRealTemplateThatNeedsIt(t *testing.T) {
	tpl := load(t)
	for _, key := range summaryKeys(tpl) {
		outcome, class, _ := strings.Cut(key, "/")
		kinds, _ := slotKinds(tpl.ExplainedByVerdict(), outcome, class)
		for _, kind := range kinds {
			without := facts(outcome, class)
			var kept []contracts.ExplanationFactsV3FactsItem
			for _, f := range without.Facts {
				if f.Kind != kind {
					kept = append(kept, f)
				}
			}
			without.Facts = kept
			if _, err := explanation.Fallback(tpl, without); !errors.Is(err, explanation.ErrSlot) {
				t.Errorf("%s: with no %s fact the render must be ErrSlot, got %v", key, kind, err)
			}
			inferred := facts(outcome, class)
			for i := range inferred.Facts {
				if inferred.Facts[i].Kind == kind {
					inferred.Facts[i].FactStatus = contracts.ExplanationFactsV3FactsItemFactStatusINFERRED
					rule := "rule_x"
					inferred.Facts[i].RuleId = &rule
				}
			}
			if _, err := explanation.Fallback(tpl, inferred); !errors.Is(err, explanation.ErrSlot) {
				t.Errorf("%s: with an INFERRED %s fact the render must be ErrSlot, got %v", key, kind, err)
			}
			twice := facts(outcome, class)
			for _, f := range twice.Facts {
				if f.Kind == kind {
					f.FactId += "b"
					twice.Facts = append(twice.Facts, f)
					break
				}
			}
			if _, err := explanation.Fallback(tpl, twice); !errors.Is(err, explanation.ErrSlot) {
				t.Errorf("%s: with two %s facts the render must be ErrSlot, got %v", key, kind, err)
			}
		}
	}
}

// A1957, A1641: a part of an answer is the pack's own sentence. It belongs to a summary the pack has, names no fact but its outcome's own (an advice names one, so it is never a claim without a fact), holds
// no digit, and is not blocked by the pack's own forbidden list.
func TestEveryPartOfAnAnswerIsASentenceOfItsSummary(t *testing.T) {
	tpl := load(t)
	raw, err := os.ReadFile(filepath.Join(packTemplates, "en-NG.json"))
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]string
	if err := json.Unmarshal(raw, &texts); err != nil {
		t.Fatal(err)
	}
	patterns, err := explanation.LoadForbidden(packTemplates, "en-NG")
	if err != nil {
		t.Fatal(err)
	}
	summaries := summaryKeys(tpl)
	for _, key := range partKeys(tpl) {
		at := strings.LastIndex(key, "/")
		if !slices.Contains(summaries, key[:at]) {
			t.Errorf("%s: a part of no summary", key)
		}
		outcome, class, _ := strings.Cut(key[:at], "/")
		allowed := partSlots(tpl.ExplainedByVerdict(), outcome, class)
		for _, m := range slotOf.FindAllStringSubmatch(texts[key], -1) {
			if !slices.Contains(allowed, m[1]) {
				t.Errorf("%s: it names %s, which its outcome does not hold", key, m[1])
			}
		}
		if text := slotOf.ReplaceAllString(texts[key], ""); strings.TrimSpace(text) == "" || strings.ContainsAny(text, "{}0123456789") {
			t.Errorf("%s: %q is not a sentence of the pack", key, texts[key])
		}
		for _, p := range patterns {
			if regexp.MustCompile(p).MatchString(texts[key]) {
				t.Errorf("%s: the forbidden-claim pattern %s blocks it", key, p)
			}
		}
	}
}
