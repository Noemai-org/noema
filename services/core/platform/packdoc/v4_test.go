package packdoc_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// PGE-02, R43 (AGENT-15): pack.v4 is pack.v3 plus a required `channels`. Every read of a pack.v4 document gives what the same pack.v3 gives, and `Channels` gives the channels. SYNTHETIC.
func asV4(t *testing.T, channels any, minor string) []byte {
	t.Helper()
	return edited(t, func(d map[string]any) {
		d["schema_version"] = minor
		if channels != nil {
			d["channels"] = channels
		}
	})
}

func TestAPackV4ReadsAsItsPackV3Does(t *testing.T) {
	v3 := edited(t, func(d map[string]any) { d["schema_version"] = "3.0"; delete(d, "handoff") })
	v4 := asV4(t, []string{"agent"}, "4.0")
	var d map[string]any
	_ = json.Unmarshal(v4, &d)
	delete(d, "handoff")
	v4, _ = json.Marshal(d)
	want, err := packdoc.Decode(v3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := packdoc.Decode(v4)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("a pack.v4 did not read as its pack.v3: %v", err)
	}
	if _, _, err := packdoc.DecodeGoverned(v4); err != nil {
		t.Fatal(err)
	}
	if _, err := packdoc.AdapterBindings(v4); err != nil {
		t.Fatal(err)
	}
	if _, err := packdoc.Archetypes(v4); err != nil {
		t.Fatal(err)
	}
	if _, err := packdoc.HandoffOf(v4); err != nil {
		t.Fatal(err)
	}
}

func TestChannelsAreTheOnesThePackNamesAndNoDefault(t *testing.T) {
	got, err := packdoc.Channels(asV4(t, []string{"agent", "web"}, "4.0"))
	if err != nil || !reflect.DeepEqual(got, []string{"agent", "web"}) {
		t.Fatalf("%v %v", got, err)
	}
	for name, raw := range map[string][]byte{
		"none":           asV4(t, nil, "4.0"),
		"empty":          asV4(t, []string{}, "4.0"),
		"twice":          asV4(t, []string{"agent", "agent"}, "4.0"),
		"unknown":        asV4(t, []string{"voice"}, "4.0"),
		"a string":       asV4(t, "agent", "4.0"),
		"a pack.v3":      edited(t, func(d map[string]any) { d["schema_version"] = "3.0"; delete(d, "handoff") }),
		"a minor unread": asV4(t, []string{"agent"}, "4.9"),
	} {
		if got, err := packdoc.Channels(raw); err == nil || len(got) != 0 {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}

func TestEveryReadOfAPackV4RefusesNoChannelsAndAnUnreadMinor(t *testing.T) {
	for name, raw := range map[string][]byte{"no channels": asV4(t, nil, "4.0"), "empty": asV4(t, []string{}, "4.0"), "unknown channel": asV4(t, []string{"voice"}, "4.0"), "minor 4.9": asV4(t, []string{"agent"}, "4.9")} {
		for read, call := range map[string]func() error{
			"Decode":         func() error { _, err := packdoc.Decode(raw); return err },
			"DecodeGoverned": func() error { _, _, err := packdoc.DecodeGoverned(raw); return err },
			"HandoffOf":      func() error { _, err := packdoc.HandoffOf(raw); return err },
			"Archetypes":     func() error { _, err := packdoc.Archetypes(raw); return err },
		} {
			if err := call(); !errors.Is(err, packdoc.ErrDecode) {
				t.Errorf("%s, %s: %v", name, read, err)
			}
		}
	}
}

// A pack.v3 carrying `channels` is not a pack.v3: the member belongs to version 4.
func TestAPackV3WithChannelsIsRefused(t *testing.T) {
	raw := edited(t, func(d map[string]any) {
		d["schema_version"] = "3.0"
		delete(d, "handoff")
		d["channels"] = []string{"agent"}
	})
	if _, err := packdoc.Decode(raw); !errors.Is(err, packdoc.ErrDecode) {
		t.Fatalf("%v", err)
	}
}
