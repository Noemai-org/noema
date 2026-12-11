package packdoc_test

// PCK-07 (A1049, AGENT-15; INV-14): a pack is read at the version it declares, and nothing the core's view cannot carry is silently dropped. The real pack is the shipped fintech one.

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func realPack(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// edited is the real pack with one change made to its decoded form.
func edited(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal(realPack(t), &d); err != nil {
		t.Fatal(err)
	}
	change(d)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func firstWithReads(d map[string]any) map[string]any {
	for _, c := range d["capabilities"].([]any) {
		if r, ok := c.(map[string]any)["revalidation_reads"].([]any); ok && len(r) > 0 {
			return c.(map[string]any)
		}
	}
	return nil
}

func TestTheRealPackIsVersion3AndGivesTheView(t *testing.T) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(realPack(t), &head); err != nil || !strings.HasPrefix(head.SchemaVersion, "3.") {
		t.Fatalf("schema_version %q, %v", head.SchemaVersion, err)
	}
	doc, err := packdoc.Decode(realPack(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Capabilities) == 0 || len(doc.IntentNodes) == 0 || len(doc.TrustProfiles) == 0 {
		t.Fatalf("the view lost members: %d capabilities, %d nodes, %d profiles", len(doc.Capabilities), len(doc.IntentNodes), len(doc.TrustProfiles))
	}
	var names int
	for _, c := range doc.Capabilities {
		if c.RevalidationReads != nil {
			names += len(*c.RevalidationReads)
		}
	}
	if names == 0 {
		t.Fatal("no revalidation read reached the view")
	}
}

func TestAMemberTheViewCannotCarryRefusesThePack(t *testing.T) {
	cases := map[string]func(map[string]any){
		"another comparison": func(d map[string]any) {
			firstWithReads(d)["revalidation_reads"].([]any)[0].(map[string]any)["comparison"] = "IN_SET"
		},
		"an unknown member":  func(d map[string]any) { d["surprise"] = true },
		"an unknown version": func(d map[string]any) { d["schema_version"] = "9.0" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := packdoc.Decode(edited(t, change)); !errors.Is(err, packdoc.ErrDecode) {
				t.Fatalf("got %v, want ErrDecode", err)
			}
		})
	}
	t.Run("data after the end", func(t *testing.T) {
		if _, err := packdoc.Decode(append(realPack(t), []byte(" {}")...)); !errors.Is(err, packdoc.ErrDecode) {
			t.Fatalf("got %v, want ErrDecode", err)
		}
	})
}
