package anchor

// REQ-AUD-007, AGENT-16, REQ-OPS-003: the publisher's schedule and retry budget are pack data, never code. A838 and A843 adopt 1 hour, 5 attempts,
// 15 s per attempt, backoff 2 s to 60 s; the values take force when docs#270 merges. SYNTHETIC data.

import (
	"os"
	"strings"
	"testing"
	"time"
)

const shippedAnchorLimits = "../../../../packs/fintech/limits/anchor_limits.json"

// shippedPackID is the id of the pack the shipped limits belong to. The core carries no pack id (A1050, INV-14): the caller passes the id of the pack it loaded.
const shippedPackID = "fin"

func TestShippedAnchorLimitsAreTheAdoptedValues(t *testing.T) {
	b, err := os.ReadFile(shippedAnchorLimits)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(b, shippedPackID)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Interval: time.Hour, Attempts: 5, AttemptTimeout: 15 * time.Second, Backoff: 2 * time.Second, MaxBackoff: 60 * time.Second}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigRefusesAnythingButTheWholeDocument(t *testing.T) {
	good := `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC","anchor_publisher":{"interval_s":3600,"attempts":5,"attempt_timeout_s":15,"backoff_s":2,"max_backoff_s":60}}`
	if _, err := LoadConfig([]byte(good), shippedPackID); err != nil {
		t.Fatalf("the good document is refused: %v", err)
	}
	cases := map[string]string{
		"not json":               `{`,
		"unknown member":         strings.Replace(good, `"attempts":5`, `"attempts":5,"jitter":1`, 1),
		"unknown top member":     strings.Replace(good, `"label"`, `"extra":1,"label"`, 1),
		"missing interval":       strings.Replace(good, `"interval_s":3600,`, ``, 1),
		"missing attempts":       strings.Replace(good, `"attempts":5,`, ``, 1),
		"missing timeout":        strings.Replace(good, `"attempt_timeout_s":15,`, ``, 1),
		"missing backoff":        strings.Replace(good, `"backoff_s":2,`, ``, 1),
		"missing max backoff":    strings.Replace(good, `,"max_backoff_s":60`, ``, 1),
		"missing block":          `{"schema_version":"1.0","pack_id":"fin","label":"SYNTHETIC"}`,
		"zero interval":          strings.Replace(good, `"interval_s":3600`, `"interval_s":0`, 1),
		"negative interval":      strings.Replace(good, `"interval_s":3600`, `"interval_s":-1`, 1),
		"negative timeout":       strings.Replace(good, `"attempt_timeout_s":15`, `"attempt_timeout_s":-1`, 1),
		"zero attempts":          strings.Replace(good, `"attempts":5`, `"attempts":0`, 1),
		"max below first":        strings.Replace(good, `"max_backoff_s":60`, `"max_backoff_s":1`, 1),
		"wrong schema version":   strings.Replace(good, `"1.0"`, `"2.0"`, 1),
		"wrong pack":             strings.Replace(good, `"fin"`, `"other"`, 1),
		"not labelled synthetic": strings.Replace(good, `"SYNTHETIC"`, `"PRODUCTION"`, 1),
		"overflowing interval":   strings.Replace(good, `"interval_s":3600`, `"interval_s":9223372037`, 1),
		"trailing data":          good + `{}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			if c, err := LoadConfig([]byte(doc), shippedPackID); err == nil {
				t.Fatalf("accepted: %+v", c)
			}
		})
	}
}

// A1050, INV-14: the pack id the document must name is the caller's, never a literal of the core. A document of any other pack loads when the caller names that pack; no expected id at all is
// refused, so there is no default.
func TestLoadConfigComparesTheDocumentsPackWithTheCallersAndHasNoDefault(t *testing.T) {
	good := `{"schema_version":"1.0","pack_id":"zz1","label":"SYNTHETIC","anchor_publisher":{"interval_s":3600,"attempts":5,"attempt_timeout_s":15,"backoff_s":2,"max_backoff_s":60}}`
	if _, err := LoadConfig([]byte(good), "zz1"); err != nil {
		t.Fatalf("a document of the pack the caller loaded is refused: %v", err)
	}
	for name, want := range map[string]string{"another pack": "fin", "no pack id": "", "a prefix": "zz", "another case": "ZZ1"} {
		if c, err := LoadConfig([]byte(good), want); err == nil {
			t.Errorf("%s: accepted %+v for the expected pack %q", name, c, want)
		}
	}
	noID := strings.Replace(good, `"pack_id":"zz1",`, ``, 1)
	if c, err := LoadConfig([]byte(noID), ""); err == nil {
		t.Errorf("a document with no pack id was accepted for an empty expected id: %+v", c)
	}
}
