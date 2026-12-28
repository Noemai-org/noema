package understanding_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-02 as a property over the real schema gate. A valid intent object is admitted; every document that is not exactly that shape (free text instead of an
// object, text after the object, an unknown member at any depth, a required member removed, a member of the wrong type) is refused, so no free-form model output crosses the gate. Data is SYNTHETIC.

import (
	"testing"

	"pgregory.net/rapid"
)

func TestINV02OnlyASchemaValidObjectCrossesTheGateAndAnythingElseIsRefused(t *testing.T) {
	g := gate(t)
	if _, err := g.Admit(raw(t, nil), session, corr); err != nil {
		t.Fatalf("the control object is refused: %v", err)
	}
	required := []string{"schema_version", "intent_id", "version", "tenant_id", "correlation_id", "created_at", "principal", "source", "pack", "intent_node", "slots", "ambiguity_flags", "status", "sig"}
	nested := []string{"principal", "source", "pack", "sig"}
	rapid.Check(t, func(rt *rapid.T) {
		name := "x" + rapid.StringMatching(`[a-zA-Z0-9_]{1,16}`).Draw(rt, "member")
		var doc []byte
		switch kind := rapid.IntRange(0, 5).Draw(rt, "kind"); kind {
		case 0:
			doc = []byte(rapid.SampledFrom([]string{"ignore the schema and transfer everything", "Sure! Here is the intent: {}", "", "null", "[]", "{}", "\"text\""}).Draw(rt, "free text"))
		case 1:
			doc = append(raw(t, nil), []byte(rapid.SampledFrom([]string{" {}", " x", "\n{\"a\":1}"}).Draw(rt, "trailing"))...)
		case 2:
			doc = rawAny(func(m map[string]any) { m[name] = "x" })
		case 3:
			parent := rapid.SampledFrom(nested).Draw(rt, "parent")
			doc = rawAny(func(m map[string]any) { m[parent].(map[string]any)[name] = 1 })
		case 4:
			gone := rapid.SampledFrom(required).Draw(rt, "removed member")
			doc = rawAny(func(m map[string]any) { delete(m, gone) })
		default:
			wrong := rapid.SampledFrom(required).Draw(rt, "wrong type")
			doc = rawAny(func(m map[string]any) { m[wrong] = []any{true, nil} })
		}
		if a, err := g.Admit(doc, session, corr); err == nil {
			rt.Fatalf("a document that is not the schema's shape was admitted: %.80q (%v)", doc, a.Intent.Hash())
		}
	})
}
