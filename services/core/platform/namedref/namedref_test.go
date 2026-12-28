package namedref_test

// AMB-01 (REQ-AMB-001, REQ-TRU-003, US-07; INV-02, INV-14, AGENT-09): the reference a person writes, found by the pack's own format. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/platform/namedref"
)

var slot = namedref.Slot{Name: "subject", Kind: "syn.thing", Format: namedref.Format{Prefix: "AB", MinDigits: 3, MaxDigits: 5}}

func TestAMB01AReferenceIsAWholeWordInThePacksForm(t *testing.T) {
	for text, want := range map[string]string{
		"where is AB123?":           "AB123",
		"where is ab123":            "AB123",
		"(AB12345), please":         "AB12345",
		"AB123 ... yes, Ab123.":     "AB123",
		"#AB123":                    "AB123",
		"it is \"AB123\"":           "AB123",
		"AB123/AB999":               "",
		"AB123 and AB1234":          "",
		"AB12":                      "",
		"AB123456":                  "",
		"AB 123":                    "",
		"XAB123":                    "",
		"AB123X":                    "",
		"AB123-4":                   "",
		"AB123_x":                   "",
		"AB12.3":                    "",
		"AB1२3":                     "",
		"АB123":                     "", // the first letter is Cyrillic
		"AB":                        "",
		"123":                       "",
		"":                          "",
		"syn.thing:AB123":           "AB123",
		"A" + "\u0301" + "B123":     "",
		"AB123" + "\u0301":          "",
		strings.Repeat("AB ", 5000): "",
	} {
		got, ok := slot.In(text)
		if ok != (want != "") || ok && got != "syn.thing:"+want || !ok && got != "" {
			t.Errorf("%.40q: %q, %v; want %q", text, got, ok, want)
		}
	}
	if _, ok := (namedref.Slot{Name: "subject", Kind: "syn.thing"}).In("AB123 123"); ok {
		t.Error("a slot with no format found a reference")
	}
}

// What the core wrote is read back as the same reference, and nothing else is.
func TestAMB01OnlyTheCoresOwnWordsAreABareReference(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		id := fmt.Sprintf("AB%0*d", rapid.IntRange(3, 5).Draw(t, "digits"), rapid.IntRange(0, 999).Draw(t, "n"))
		ref, ok := slot.In("about " + strings.ToLower(id) + ", please")
		if back, bare := slot.Of(slot.ID(ref)); !ok || !bare || back != ref || slot.ID(ref) != id {
			t.Fatalf("%s: %q, %v; back %q, %v", id, ref, ok, back, bare)
		}
	})
	for _, words := range []string{"ab123", " AB123", "AB123 ", "the AB123", "AB12", "", "syn.thing:AB123"} {
		if ref, ok := slot.Of(words); ok || ref != "" {
			t.Errorf("%q is read as %q", words, ref)
		}
	}
	for value, want := range map[string]string{
		`{"type":"Resource","surface_form":"AB123"}`:     `{"type":"Resource"}`,
		`{"type":"Resource","surface_form":"the AB123"}`: `{"type":"Resource","surface_form":"the AB123"}`,
		`{"type":"Resource"}`:                            `{"type":"Resource"}`,
		`{"surface_form":7}`:                             `{"surface_form":7}`,
		`null`:                                           `null`,
		`[]`:                                             `[]`,
		`{"surface_form":"AB123","resolved_ref":"syn:x1"}`: `{"resolved_ref":"syn:x1"}`,
	} {
		if got := string(slot.Unnamed(json.RawMessage(value))); got != want {
			t.Errorf("%s: %s; want %s", value, got, want)
		}
	}
}

func pack(format string, nodes ...string) []byte {
	return []byte(`{"resource_kinds":{"syn.thing":` + format + `},"trust_profiles":[{"profile_id":"own","authority":{"principal_must_own":["subject"]}},{"profile_id":"free","authority":{}}],"intent_nodes":[` + strings.Join(nodes, ",") + `]}`)
}

func node(id, profile, slots string) string {
	return `{"node_id":"` + id + `","trust_profile":` + profile + `,"slots":[` + slots + `]}`
}

const (
	good     = `{"reference_format":{"prefix":"AB","min_digits":3,"max_digits":5}}`
	searched = `{"name":"subject","type":"Resource","resource_kind":"syn.thing","resolution":"candidate_search"}`
)

// Only a slot that is searched for, that the principal must own and whose kind has a format can be named.
func TestAMB01WhichSlotsAPersonCanNameIsThePacksToSay(t *testing.T) {
	got, err := namedref.Parse(pack(good, node("n.yes", `"own"`, searched), node("n.unowned", `"free"`, searched), node("n.no_profile", `null`, searched),
		node("n.held", `"own"`, strings.Replace(searched, "candidate_search", "principal_held", 1)), node("n.other_kind", `"own"`, strings.Replace(searched, "syn.thing", "syn.other", 1)),
		node("n.not_the_owned", `"own"`, strings.Replace(searched, `"subject"`, `"another"`, 1)), node("n.no_slot", `"own"`, "")))
	if err != nil || len(got) != 1 || got["n.yes"] != slot {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := namedref.Parse(pack(`{"time_bounded":true}`, node("n.yes", `"own"`, searched))); err != nil || len(got) != 0 {
		t.Errorf("no format: %+v, %v", got, err)
	}
}

func TestAMB01AFormatThatIsNotSoundRefusesThePack(t *testing.T) {
	for name, raw := range map[string][]byte{
		"not a pack":            []byte(`[]`),
		"fewest above most":     pack(`{"reference_format":{"prefix":"AB","min_digits":6,"max_digits":5}}`),
		"no digits":             pack(`{"reference_format":{"prefix":"AB","min_digits":0,"max_digits":5}}`),
		"more than a reference": pack(`{"reference_format":{"prefix":"AB","min_digits":1,"max_digits":33}}`),
		"no prefix":             pack(`{"reference_format":{"min_digits":1,"max_digits":5}}`),
		"a prefix with a digit": pack(`{"reference_format":{"prefix":"AB1","min_digits":1,"max_digits":5}}`),
		"a prefix of digits":    pack(`{"reference_format":{"prefix":"1","min_digits":1,"max_digits":5}}`),
		"a prefix with a space": pack(`{"reference_format":{"prefix":"A B","min_digits":1,"max_digits":5}}`),
		"two slots could be meant": func() []byte {
			raw := pack(good, node("n.two", `"own"`, searched+","+strings.Replace(searched, `"subject"`, `"second"`, 1)))
			return []byte(strings.Replace(string(raw), `["subject"]`, `["subject","second"]`, 1))
		}(),
	} {
		if got, err := namedref.Parse(raw); !errors.Is(err, namedref.ErrPack) || got != nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
