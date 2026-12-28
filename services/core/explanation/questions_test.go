package explanation_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/Noemai-org/noema/services/core/explanation"
)

// summaryKeys are the fallback summaries of a locale, keyed <outcome_id>/<classification>. A key with no slash is a question (A757) and a key with two is one part of an answer, `<outcome_id>/<classification>/<part>`
// (A1957): neither is a summary. The summary tests run over the first, the question tests below over the second, the part tests over the third.
func summaryKeys(tpl explanation.Templates) []string {
	var keys []string
	for _, k := range tpl.Keys("en-NG") {
		if strings.Count(k, "/") == 1 {
			keys = append(keys, k)
		}
	}
	return keys
}

func partKeys(tpl explanation.Templates) []string {
	var keys []string
	for _, k := range tpl.Keys("en-NG") {
		if strings.Count(k, "/") > 1 {
			keys = append(keys, k)
		}
	}
	return keys
}

func questionKeys(tpl explanation.Templates) []string {
	var keys []string
	for _, k := range tpl.Keys("en-NG") {
		if !strings.Contains(k, "/") {
			keys = append(keys, k)
		}
	}
	return keys
}

// packQuestionKeys reads the question keys the real pack declares: the ones its slots name, and every one it names, its questions about candidates included. SYNTHETIC test input is not needed: the pack is data.
func packQuestionKeys(t *testing.T) (slots, all []string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packTemplates, "..", "..", "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		IntentNodes []struct {
			Slots []struct {
				QuestionKey string `json:"question_key"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	for _, n := range pack.IntentNodes {
		for _, s := range n.Slots {
			if s.QuestionKey != "" {
				slots = append(slots, s.QuestionKey)
			}
		}
	}
	for _, m := range regexp.MustCompile(`"(?:question_key|options_key)":\s*"([^"]+)"`).FindAllSubmatch(raw, -1) {
		all = append(all, string(m[1]))
	}
	sort.Strings(slots)
	return slices.Compact(slots), all // A1393: nodes that carry an identical question share its key, so a key is listed once
}

// A757 (interim; AMB-04; A563, A582): the en-NG file holds a text for each SLOT question the pack's slots name, and no question the pack does not name. A question is plain language: one question, no digit,
// no placeholder, nothing the forbidden-claim list blocks. The loader (which accepts any non-empty text under a key) loads it.
func TestEveryQuestionTheSlotsNameHasAPlainEnglishTextAndNoOtherKeyHasNoSlash(t *testing.T) {
	tpl := load(t)
	want, named := packQuestionKeys(t)
	if len(want) == 0 {
		t.Fatal("the pack names no slot question")
	}
	got := questionKeys(tpl)
	for _, key := range want {
		if !slices.Contains(got, key) {
			t.Errorf("the pack's slot question %s has no text", key)
		}
	}
	for _, key := range got {
		if !slices.Contains(named, key) {
			t.Errorf("the text %s answers no question the pack names", key)
		}
	}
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
	for _, key := range got {
		text := texts[key]
		if strings.Count(text, "?") != 1 || !strings.HasSuffix(strings.TrimSpace(text), "?") {
			t.Errorf("%s: a question is one sentence ending with one question mark: %q", key, text)
		}
		if strings.ContainsAny(text, "{}") || strings.IndexFunc(text, unicode.IsDigit) >= 0 {
			t.Errorf("%s: a question holds no placeholder and no digit: %q", key, text)
		}
		for _, p := range patterns {
			if regexp.MustCompile(p).MatchString(text) {
				t.Errorf("%s: the forbidden-claim pattern %s blocks the question %q", key, p, text)
			}
		}
	}
}
