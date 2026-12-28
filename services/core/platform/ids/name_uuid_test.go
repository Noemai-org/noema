package ids

import (
	"regexp"
	"testing"
)

func TestANameUUIDIsAVersion8UUIDOfItsBytesAlone(t *testing.T) { // TRU-14 (A1955): the key of a refused step
	form, seen := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`), map[string]bool{}
	for _, name := range []string{"", "a", "b", "ab", "synthetic step"} {
		id := NameUUID([]byte(name))
		if !form.MatchString(id) || seen[id] || id != NameUUID([]byte(name)) {
			t.Errorf("%q gives %q: want one version 8 UUID of its own, twice the same", name, id)
		}
		seen[id] = true
	}
}
