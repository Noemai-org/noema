package integrationdoc_test

// PCK-07 D7 (REQ-CAP-002, REQ-CAP-007; INV-05, INV-14; BD-08; A1073, A2384): an integration contract of major 3 names the consequence class of every capability the partner exposes. A capability with
// no class is prohibited, and one of class ORIGINATES_VALUE_TRANSFER has no callable path. The class table is the contract's, not the core's. All documents are SYNTHETIC fixtures of /contracts.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/integrationdoc"
)

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "valid", "integration-contract.v3", name))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func load(t *testing.T, doc map[string]any) (*integrationdoc.Document, error) {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return integrationdoc.Load(b)
}

func classes(doc map[string]any) []any { return doc["capability_classes"].([]any) }

// idsOf is the capability ids the document gives that class, in its order: the tests name no id of a pack (INV-14).
func idsOf(doc map[string]any, class string) []string {
	var out []string
	for _, c := range classes(doc) {
		if m := c.(map[string]any); m["consequence_class"] == class {
			out = append(out, m["capability_id"].(string))
		}
	}
	return out
}

// writeIDs is the capabilities the document's WRITE credential names.
func writeIDs(t *testing.T, doc map[string]any) []string {
	t.Helper()
	for _, c := range doc["credentials"].([]any) {
		if m := c.(map[string]any); m["kind"] == "WRITE" {
			var out []string
			for _, id := range m["allowed_capabilities"].([]any) {
				out = append(out, id.(string))
			}
			return out
		}
	}
	t.Fatal("the fixture has no WRITE credential")
	return nil
}

const governed = "synthetic_fintech_governed_writes.json"

func TestACapabilityWithNoClassIsRefusedNotCallable(t *testing.T) {
	doc := fixture(t, governed)
	d, err := load(t, doc)
	if err != nil {
		t.Fatal(err)
	}
	if d.Callable("zzz.cap.never_listed") {
		t.Error("a capability the contract does not list is callable")
	}
	if _, ok := d.ClassOf("zzz.cap.never_listed"); ok {
		t.Error("a capability the contract does not list has a class")
	}
	for _, id := range idsOf(doc, "NO_VALUE_TRANSFER") {
		if !d.Callable(id) {
			t.Errorf("%s has class NO_VALUE_TRANSFER and is not callable", id)
		}
	}
}

func TestACapabilityThatOriginatesAValueTransferHasNoCallablePath(t *testing.T) {
	doc := fixture(t, governed)
	d, err := load(t, doc)
	if err != nil {
		t.Fatal(err)
	}
	originating := idsOf(doc, "ORIGINATES_VALUE_TRANSFER")
	if len(originating) < 2 {
		t.Fatalf("the fixture has %d capabilities that originate a value transfer; want at least two", len(originating))
	}
	for _, id := range originating {
		c, ok := d.ClassOf(id)
		if !ok || c != integrationdoc.OriginatesValueTransfer {
			t.Errorf("%s: class %q, listed %v; want ORIGINATES_VALUE_TRANSFER", id, c, ok)
		}
		if d.Callable(id) {
			t.Errorf("%s originates a value transfer and has a callable path", id)
		}
	}
	transfers := idsOf(doc, "TRANSFERS_VALUE")
	if len(transfers) == 0 {
		t.Fatal("the fixture has no capability of class TRANSFERS_VALUE")
	}
	for _, id := range transfers {
		if c, _ := d.ClassOf(id); c != integrationdoc.TransfersValue || !d.Callable(id) {
			t.Errorf("%s: a bounded correction of class TRANSFERS_VALUE must stay callable, got %q", id, c)
		}
	}
}

func TestAWriteCapabilityWithNoClassIsRefusedAtLoad(t *testing.T) {
	doc := fixture(t, governed)
	gone := writeIDs(t, doc)[0]
	var kept []any
	for _, c := range classes(doc) {
		if c.(map[string]any)["capability_id"] != gone {
			kept = append(kept, c)
		}
	}
	doc["capability_classes"] = kept
	if _, err := load(t, doc); !errors.Is(err, integrationdoc.ErrWriteHasNoClass) {
		t.Errorf("load: %v; want ErrWriteHasNoClass", err)
	}
}

func TestAWriteCredentialMayNotNameACapabilityThatOriginatesAValueTransfer(t *testing.T) {
	doc := fixture(t, governed)
	originating := idsOf(doc, "ORIGINATES_VALUE_TRANSFER")[0]
	for _, c := range doc["credentials"].([]any) {
		if m := c.(map[string]any); m["kind"] == "WRITE" {
			m["allowed_capabilities"] = append(m["allowed_capabilities"].([]any), originating)
		}
	}
	if _, err := load(t, doc); !errors.Is(err, integrationdoc.ErrWriteOriginatesValueTransfer) {
		t.Errorf("load: %v; want ErrWriteOriginatesValueTransfer", err)
	}
}

func TestACapabilityListedTwiceIsRefused(t *testing.T) {
	doc := fixture(t, governed)
	list := classes(doc)
	other := map[string]any{"capability_id": list[0].(map[string]any)["capability_id"], "consequence_class": "ORIGINATES_VALUE_TRANSFER"}
	doc["capability_classes"] = append(list, other)
	if _, err := load(t, doc); !errors.Is(err, integrationdoc.ErrDuplicateClass) {
		t.Errorf("load: %v; want ErrDuplicateClass", err)
	}
}

func TestADocumentOfAnotherMajorOrWithNoClassTableIsRefused(t *testing.T) {
	v2 := fixture(t, "synthetic_fintech.json")
	v2["schema_version"] = "2.0"
	none := fixture(t, "synthetic_fintech.json")
	delete(none, "capability_classes")
	empty := fixture(t, "synthetic_fintech.json")
	empty["capability_classes"] = []any{}
	for name, doc := range map[string]map[string]any{"major 2": v2, "no table": none, "empty table": empty} {
		if _, err := load(t, doc); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	if _, err := integrationdoc.Load([]byte("not json")); err == nil {
		t.Error("not json: loaded")
	}
}

func TestEveryValidFixtureLoads(t *testing.T) {
	m, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "valid", "integration-contract.v3", "*.json"))
	if err != nil || len(m) < 4 {
		t.Fatalf("fixtures %v, %v", m, err)
	}
	for _, f := range m {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := integrationdoc.Load(b); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}
