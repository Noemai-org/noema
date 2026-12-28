package decide

import (
	"slices"
	"strconv"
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
// label word. A bare number that could be a place in the list names nothing alone: "2" may be the second or the 2 of a date. Anything else is no match, never a best guess: a word nobody knows may be a "not". The text is only compared; nothing in it is followed (AGENT-09).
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
			said, names = append(said, w), names || (!filler && !isPlace(w, len(offered)))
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

// isPlace says whether a word is a whole number that a list of n has a place for.
func isPlace(w string, n int) bool {
	i, err := strconv.Atoi(w)
	return err == nil && i >= 1 && i <= n
}

// IsAnswerWord says whether a pack's filler word is one word as MatchDescribed reads it, with no digit: a digit is always part of what names a candidate.
func IsAnswerWord(w string) bool {
	got := wordsOf(w)
	return len(got) == 1 && got[0] == w && !strings.ContainsFunc(w, unicode.IsDigit)
}

// wordsOf are the words of a text in lower case: runs of letters and digits, a letter's combining marks with it. A number is one word with the separators between its digits (10:20, 1.50), and its
// commas are left out (5,000 is 5000): split, the parts of an amount and of a time could make an amount nobody offered.
func wordsOf(s string) []string {
	text, kept := []rune(strings.ToLower(s)), strings.Builder{}
	for i, r := range text {
		inNumber := i > 0 && i+1 < len(text) && unicode.IsDigit(text[i-1]) && unicode.IsDigit(text[i+1])
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || (inNumber && strings.ContainsRune(".:/-", r)):
			kept.WriteRune(r)
		case !inNumber || r != ',':
			kept.WriteRune(' ')
		}
	}
	return strings.Fields(kept.String())
}
