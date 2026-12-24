package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// labelPack is the pack of the test composition with some members replaced; a nil value removes the member. SYNTHETIC values.
func labelPack(t *testing.T, members map[string]any) []byte {
	t.Helper()
	doc := map[string]json.RawMessage{}
	if err := json.Unmarshal(tiVerified(t).Pack, &doc); err != nil {
		t.Fatal(err)
	}
	for name, v := range members {
		if v == nil {
			delete(doc, name)
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		doc[name] = raw
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A1972, REQ-AMB-004, INV-14: a label's time is written in the zone the pack states. A pack that states no zone, or more than one locale format, is refused: nothing says which one applies, and a first one
// is never taken.
func TestAMB02TheLabelsFormatIsThePacksAndNeverAGuess(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	const zone = "Etc/GMT-1"
	l, err := labelLocalOf(labelPack(t, map[string]any{"tenant_zone": zone}), clk)
	if err != nil || l.Zone.String() != zone || !l.Now().Equal(clk.Now()) {
		t.Fatalf("got zone %v, %v; want %s and the given clock", l.Zone, err, zone)
	}
	var stated struct {
		Formats []map[string]any `json:"locale_formats"`
	}
	if err := json.Unmarshal(labelPack(t, nil), &stated); err != nil || len(stated.Formats) != 1 {
		t.Fatalf("the test pack states %d locale formats, %v; this test needs one", len(stated.Formats), err)
	}
	for name, members := range map[string]map[string]any{
		"no zone":            {"tenant_zone": nil},
		"an unknown zone":    {"tenant_zone": "Nowhere/None"},
		"no locale format":   {"locale_formats": nil},
		"two locale formats": {"locale_formats": append(stated.Formats, stated.Formats[0])},
		"no units":           {"units": nil},
	} {
		if _, err := labelLocalOf(labelPack(t, members), clk); !errors.Is(err, errLabelFormat) {
			t.Errorf("%s: %v, want errLabelFormat", name, err)
		}
	}
	if _, err := labelLocalOf(labelPack(t, nil), nil); !errors.Is(err, errLabelFormat) {
		t.Errorf("no clock: %v, want errLabelFormat", err)
	}
}
