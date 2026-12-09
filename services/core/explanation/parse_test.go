package explanation_test

// A1046 (relayed; REQ-RES-003, SEC-03; INV-14, AGENT-16): the templates and the forbidden-claim lists are read from the bytes the manifest pinned, with the refusals of the directory readers.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

func TestParseTemplatesReadsBytesAndVersionsThemByTheirHash(t *testing.T) {
	good := []byte(`{"o/c":"Your payment is pending."}`)
	got, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": good})
	if err != nil || len(got.Keys("xx-YY")) != 1 || len(got.Locales()) != 1 {
		t.Fatalf("got %v, %v keys, %v locales; want one template", err, got.Keys("xx-YY"), got.Locales())
	}
	for name, raw := range map[string]string{"not an object": `[1]`, "empty text": `{"o/c":" "}`, "not json": `{`} {
		if _, err := explanation.ParseTemplates(map[string][]byte{"xx-YY": []byte(raw)}); err == nil {
			t.Errorf("%s: parsed; want an error", name)
		}
	}
}

func TestParseForbiddenRefusesWhatLoadForbiddenRefuses(t *testing.T) {
	if p, err := explanation.ParseForbidden("xx-YY", []byte(`["a+","b"]`)); err != nil || len(p) != 2 {
		t.Fatalf("a good list: %v, %v", p, err)
	}
	for name, raw := range map[string]string{"empty list": `[]`, "blank": `[" "]`, "repeat": `["a","a"]`, "bad pattern": `["("]`, "not strings": `[1]`} {
		if _, err := explanation.ParseForbidden("xx-YY", []byte(raw)); err == nil || !strings.Contains(err.Error(), "xx-YY") {
			t.Errorf("%s: %v; want an error naming the locale", name, err)
		}
	}
}
