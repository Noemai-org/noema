package decide

import (
	"slices"
	"strings"
	"unicode"
)

// Described is a candidate a question offered, with every label the person could have read or could describe it by: the whole one and that of each askable attribute (AMB-03, REQ-AMB-005).
type Described struct {
	ID     string
	Labels []string
}

// MatchDescribed is the one candidate a person's own words name, by exact overlap with the labels and nothing else (REQ-AMB-005; INV-01, INV-02, INV-06): the question may ask by the time and the
// person may answer with the account. Every word must be in a label or in answerWords, the pack's filler words, at least one must be a label's and no filler, and exactly one candidate must hold every
// label word. Anything else is no match, never a best guess: a word nobody knows may be a "not". The text is only compared; nothing in it is followed (AGENT-09).
func MatchDescribed(text string, offered []Described, answerWords []string) (string, bool) {
	held := make([]map[string]bool, len(offered))
	for i, d := range offered {
		held[i] = map[string]bool{}
		for _, l := range d.Labels {
			for _, w := range wordsOf(l) {
				held[i][w] = true
			}
		}
	}
	names := false
	var said []string
	for _, w := range wordsOf(text) {
		inLabel, filler := slices.ContainsFunc(held, func(h map[string]bool) bool { return h[w] }), slices.Contains(answerWords, w)
		switch {
		case inLabel:
			said, names = append(said, w), names || !filler
		case !filler:
			return "", false
		}
	}
	if !names {
		return "", false
	}
	found := ""
	for i, d := range offered {
		if d.ID == "" || slices.ContainsFunc(said, func(w string) bool { return !held[i][w] }) {
			continue
		}
		if found != "" {
			return "", false
		}
		found = d.ID
	}
	return found, found != ""
}

// IsAnswerWord says whether a pack's filler word is one word as MatchDescribed reads it, with no digit: a digit is always part of what names a candidate.
func IsAnswerWord(w string) bool {
	got := wordsOf(w)
	return len(got) == 1 && got[0] == w && !strings.ContainsFunc(w, unicode.IsDigit)
}

// wordsOf are the words of a text in lower case: runs of letters and digits, a letter's combining marks with it.
func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
}
