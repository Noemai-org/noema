package packload_test

// A1046 (relayed from the Founder, not yet committed; INV-14, INV-21, AGENT-16): the explanation templates and the forbidden-claim lists are pack data, hash-pinned in the manifest as kind
// `explanation_templates`. The kind is additive (a manifest that lists none serves none), every listed file comes back as Pack.ExplanationTemplates by its pinned path with its verified bytes,
// a changed file is refused, and once one is listed a second file of the folder that is not listed is refused. The core names no folder and no file.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const (
	kindTemplates = "explanation_templates"
	tplRel        = "demo/templates/xx-YY.json"
	tplBody       = `{"a/b":"text"}`
	tplForbidRel  = "demo/templates/xx-YY.forbidden.json"
	tplForbidBody = `["x"]`
)

func withTemplates(t *testing.T) *world {
	w := newWorld(t)
	w.write(tplRel, tplBody)
	w.write(tplForbidRel, tplForbidBody)
	w.list = append(w.list, entry{kindTemplates, tplRel, sum(tplBody)}, entry{kindTemplates, tplForbidRel, sum(tplForbidBody)})
	w.seal()
	return w
}

func TestAManifestThatListsNoTemplatesServesNone(t *testing.T) {
	p, err := newWorld(t).load()
	if err != nil || len(p.ExplanationTemplates) != 0 {
		t.Fatalf("no templates listed: %v, %d files; want the pack loaded with none", err, len(p.ExplanationTemplates))
	}
}

func TestListedTemplatesComeBackAsTheirVerifiedBytesByPinnedPath(t *testing.T) {
	p, err := withTemplates(t).load()
	if err != nil || string(p.ExplanationTemplates[tplRel]) != tplBody || string(p.ExplanationTemplates[tplForbidRel]) != tplForbidBody || len(p.ExplanationTemplates) != 2 {
		t.Fatalf("got %v, %v; want the two pinned files", err, p.ExplanationTemplates)
	}
}

func TestAChangedTemplateIsRefusedAndNothingIsServed(t *testing.T) {
	w := withTemplates(t)
	w.write(tplRel, `{"a/b":"changed"}`) // the pin is left as it was
	p, err := w.load()
	if err == nil || len(p.Pack) != 0 || len(p.ExplanationTemplates) != 0 {
		t.Fatalf("a changed template loaded: %v", err)
	}
}

func TestAnUnlistedTemplateBesideListedOnesIsRefused(t *testing.T) {
	w := withTemplates(t)
	w.write("demo/templates/zz-ZZ.json", `{"a/b":"other"}`)
	p, err := w.load()
	if !errors.Is(err, packload.ErrUnlisted) || len(p.Pack) != 0 {
		t.Fatalf("an unlisted template: %v; want ErrUnlisted and an empty pack", err)
	}
}
