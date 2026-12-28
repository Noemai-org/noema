package reconcilerport

// A1290 (REQ-AUD-001): the fact status STATE_RECONCILED records is read from the sealed items, never made up from the classification. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func TestTheFactStatusIsKnownOnlyWhenEverySealedItemIsAndOtherwiseTheFirstThatIsNot(t *testing.T) {
	k := func(s contracts.EnumsV1FactStatus, src string) layer.Item { return layer.Item{Status: s, Source: src} }
	for name, c := range map[string]struct {
		items  []layer.Item
		status string
		source string
	}{
		"no item":                     {nil, "UNKNOWN", ""},
		"all known, one source":       {[]layer.Item{k("KNOWN", "a"), k("KNOWN", "a")}, "KNOWN", "a"},
		"all known, two sources":      {[]layer.Item{k("KNOWN", "a"), k("KNOWN", "b")}, "KNOWN", ""},
		"the first that is not known": {[]layer.Item{k("KNOWN", "a"), k("STALE", "a"), k("UNAVAILABLE", "a")}, "STALE", "a"},
	} {
		if got := factStatusOf(c.items); got != c.status {
			t.Errorf("%s: status %s, want %s", name, got, c.status)
		}
		if got := sourceOf(c.items); got != c.source {
			t.Errorf("%s: source %q, want %q", name, got, c.source)
		}
	}
}
