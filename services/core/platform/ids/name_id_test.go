package ids

import (
	"regexp"
	"testing"
)

func TestANameIDIsMadeOfItsBytesAlone(t *testing.T) { // TRU-14 (A2156): the event of a refusal, the same for the same request
	form, seen := regexp.MustCompile(`\Arecev_[0-9A-HJKMNP-TV-Z]{26}\z`), map[string]bool{}
	for _, name := range []string{"", "a", "b", "ab"} {
		id, err := NameID("recev", []byte(name))
		again, _ := NameID("recev", []byte(name))
		if err != nil || !form.MatchString(id) || seen[id] || id != again {
			t.Errorf("%q: %q then %q (%v)", name, id, again, err)
		}
		seen[id] = true
	}
	if id, err := NameID("Bad Prefix", nil); err == nil || id != "" {
		t.Errorf("a bad prefix gave %q", id)
	}
}
