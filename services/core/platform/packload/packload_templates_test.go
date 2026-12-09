package packload_test

// A1046 (the A947 packet_labels precedent; INV-14, INV-16, AGENT-15): the explanation templates and each locale's forbidden-claim list are pack data, hash-pinned in the manifest as kind
// `explanation_templates`. The kind is additive: a manifest that lists none loads with none, and each listed file is verified and returned by the path the manifest pins. The core names no
// folder or file. Everything here is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const (
	kindTemplates = "explanation_templates"
	tplRel        = "demo/templates/xx-YY.json"
	tplBody       = `{"demo.outcome/CLASS":"A synthetic text."}`
	forbRel       = "demo/templates/xx-YY.forbidden.json"
	forbBody      = `["synthetic forbidden"]`
)

func withTemplates(t *testing.T, v int) *world {
	t.Helper()
	w := versioned(t, v)
	w.write(tplRel, tplBody)
	w.write(forbRel, forbBody)
	w.list = append(w.list, entry{kindTemplates, tplRel, sum(tplBody)}, entry{kindTemplates, forbRel, sum(forbBody)})
	w.seal()
	return w
}

func TestAManifestThatListsTheTemplatesLoadsTheirVerifiedBytesByPath(t *testing.T) {
	p, err := withTemplates(t, 5).load()
	if err != nil || string(p.ExplanationTemplates[tplRel]) != tplBody || string(p.ExplanationTemplates[forbRel]) != forbBody || len(p.ExplanationTemplates) != 2 {
		t.Fatalf("%v, templates %v; want the two pinned files by path", err, p.ExplanationTemplates)
	}
}

func TestAManifestThatListsNoTemplatesLoadsWithNone(t *testing.T) {
	p, err := versioned(t, 5).load()
	if err != nil || len(p.ExplanationTemplates) != 0 || len(p.Pack) == 0 {
		t.Fatalf("%v, templates %v; want the pack loaded with no template data", err, p.ExplanationTemplates)
	}
}

func TestATemplateFileThatDoesNotMatchItsPinIsRefusedAndNothingIsReturned(t *testing.T) {
	w := withTemplates(t, 5)
	w.write(tplRel, `{"demo.outcome/CLASS":"Another text."}`) // the pin is not resealed
	p, err := w.load()
	if !errors.Is(err, packload.ErrHash) || len(p.Pack) != 0 || len(p.ExplanationTemplates) != 0 {
		t.Fatalf("%v; want ErrHash and an empty pack", err)
	}
}

func TestAnUnlistedFileOfTheTemplatesFolderIsRefused(t *testing.T) {
	w := withTemplates(t, 5)
	w.write("demo/templates/zz-ZZ.json", tplBody)
	if p, err := w.load(); !errors.Is(err, packload.ErrUnlisted) || len(p.ExplanationTemplates) != 0 {
		t.Fatalf("%v; want ErrUnlisted", err)
	}
}
