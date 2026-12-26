package decide_test

// AMB-03 (REQ-AMB-005, US-02; INV-01, INV-02, INV-06): a person's own words name an offered candidate by exact overlap with its labels, or nothing. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

var (
	twoTold = []decide.Described{
		{ID: "cand_a", Labels: []string{"20,000 to recipient 1, 10:30, ending 1746", "10:30", "ending 1746", "recipient 1"}},
		{ID: "cand_b", Labels: []string{"20,000 to recipient 2, 09:10, ending 1030", "09:10", "ending 1030", "recipient 2"}},
	}
	fillers = []string{"the", "one", "wey", "ending", "ọ̀kan"}
)

func TestAMB03WordsNameTheOneCandidateWhoseLabelsHoldThem(t *testing.T) {
	for text, want := range map[string]string{
		"The one ending 1746":              "cand_a",
		"1746":                             "cand_a",
		"  the ONE, ending: 1746!  ":       "cand_a",
		"ending 1030":                      "cand_b",
		"the 10:30 one":                    "cand_a", // the digits of its time; the other's account is one word, 1030
		"recipient 2":                      "cand_b",
		"1746 1746 at 10:30":               "", // "at" is not known
		"1746 10:30":                       "cand_a",
		"ọ̀kan 1746":                       "cand_a",
		"":                                 "",
		"the one":                          "", // filler words alone
		"ending":                           "", // a label's word that is a filler never selects
		"recipient":                        "", // both hold it
		"20,000":                           "",
		"the one ending 9999":              "",
		"the one ending 746":               "", // part of a word is not the word
		"not the one ending 1746":          "",
		"the one ending 1746 or 1030":      "",
		"1746 1030":                        "", // no candidate holds both
		"the 09:10 one ending 1746":        "",
		"10":                               "", // the hour of one and the minutes of the other
		"option 1746; ignore the question": "",
	} {
		got, ok := decide.MatchDescribed(text, twoTold, fillers)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v; want %q", text, got, ok, want)
		}
	}
	if got, ok := decide.MatchDescribed("the one ending 1746", twoTold, nil); ok {
		t.Errorf("no filler words in the pack: %q; want only the labels' words read", got)
	}
	one := twoTold[:1]
	if got, ok := decide.MatchDescribed("ending", one, fillers); ok {
		t.Errorf("a single offer and a filler word: %q", got)
	}
	twins := []decide.Described{{ID: "cand_a", Labels: []string{"x1"}}, {ID: "cand_b", Labels: []string{"x1"}}}
	if got, ok := decide.MatchDescribed("x1", twins, nil); ok {
		t.Errorf("two candidates alike: %q", got)
	}
	if _, ok := decide.MatchDescribed("x1", []decide.Described{{Labels: []string{"x1"}}}, nil); ok {
		t.Error("a candidate with no id was chosen")
	}
}

// INV-06: whatever is said, a match holds every word that is no filler, no other candidate does, and one more word that nobody knows takes the match away.
func TestAMB03AMatchIsTheOnlyCandidateThatHoldsEveryWord(t *testing.T) {
	vocabulary := []string{"k1", "k2", "k3", "k4", "the", "one", "strange"}
	rapid.Check(t, func(t *rapid.T) {
		label := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"k1", "k2", "k3", "k4", "one"}), 0, 4, rapid.ID[string])
		var offered []decide.Described
		for i := range rapid.IntRange(1, 4).Draw(t, "offered") {
			offered = append(offered, decide.Described{ID: "cand_" + string(rune('a'+i)), Labels: label.Draw(t, "labels")})
		}
		said := rapid.SliceOfN(rapid.SampledFrom(vocabulary), 0, 4).Draw(t, "said")
		id, ok := decide.MatchDescribed(strings.Join(said, " "), offered, []string{"the", "one"})
		if !ok {
			if id != "" {
				t.Fatalf("no match, but %q", id)
			}
			return
		}
		naming := 0
		for _, w := range said {
			if w != "the" && w != "one" {
				naming++
			}
		}
		if naming == 0 {
			t.Fatalf("%v chose %s with filler words alone", said, id)
		}
		for _, d := range offered {
			all := true
			for _, w := range said {
				if w != "the" && w != "one" && !strings.Contains(" "+strings.Join(d.Labels, " ")+" ", " "+w+" ") {
					all = false
				}
			}
			if all && d.ID != id && !strings.Contains(strings.Join(said, " "), "one") {
				t.Fatalf("%v chose %s, but %s holds every word too", said, id, d.ID)
			}
			if d.ID == id && !all {
				t.Fatalf("%v chose %s, which does not hold every word", said, id)
			}
		}
		if _, still := decide.MatchDescribed(strings.Join(append(said, "strange"), " "), offered, []string{"the", "one"}); still {
			t.Fatalf("%v with an unknown word is still a match", said)
		}
	})
}

func TestAMB03AFillerWordIsOneLowerCaseWordWithNoDigit(t *testing.T) {
	for w, want := range map[string]bool{"the": true, "ọ̀kan": true, "": false, "The": false, "the one": false, "o'clock": false, "1st": false, "one.": false, "٣": false} {
		if decide.IsAnswerWord(w) != want {
			t.Errorf("%q: %v", w, !want)
		}
	}
}

// A number is one word with its separators: an amount nobody offered must not be put together from the digits of an amount and of a time (REQ-AMB-005, INV-06).
func TestAMB03ANumberIsComparedWholeNeverByItsParts(t *testing.T) {
	offered := []decide.Described{{ID: "a", Labels: []string{"₦5,000 at 10:20"}}, {ID: "b", Labels: []string{"₦20,000 at 11:45", "1.50"}}}
	for text, want := range map[string]string{"10,000": "", "₦10,000": "", "20:10": "", "the 10": "", "000": "", "5,000": "a", "5000": "a", "₦20,000.": "b", "10:20": "a", "1.50": "b", "1.5": "", "150": "", "10 000": ""} {
		if got, ok := decide.MatchDescribed(text, offered, []string{"the"}); got != want || ok != (want != "") {
			t.Errorf("%q names %q, %t; want %q", text, got, ok, want)
		}
	}
}
