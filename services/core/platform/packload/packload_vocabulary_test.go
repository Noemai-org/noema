package packload_test

// SYNTHETIC. A1151 (EXP-07; INV-14, INV-21): the manifest may list one file of kind `explanation_vocabulary`. It is hash-pinned like the others and a second one is refused. A manifest
// that lists none still loads and serves none: whoever composes the explainer names that gap.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const (
	vocabularyRel  = "demo/explanation/vocabulary.json"
	vocabularyBody = `{"schema_version":"1.0","pack_id":"demo","label":"SYNTHETIC"}`
)

func withVocabulary(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write(vocabularyRel, vocabularyBody)
	w.list = append(w.list, entry{"explanation_vocabulary", vocabularyRel, sum(vocabularyBody)})
	w.seal()
	return w
}

func TestAListedExplanationVocabularyLoadsWithItsVerifiedBytes(t *testing.T) {
	p, err := withVocabulary(t).load()
	if err != nil || string(p.ExplanationVocabulary) != vocabularyBody {
		t.Fatalf("%q %v", p.ExplanationVocabulary, err)
	}
}

func TestAManifestWithNoExplanationVocabularyLoadsAndServesNone(t *testing.T) {
	p, err := newWorld(t).load()
	if err != nil || p.ExplanationVocabulary != nil {
		t.Fatalf("%q %v", p.ExplanationVocabulary, err)
	}
}

func TestAChangedOrSecondExplanationVocabularyIsRefused(t *testing.T) {
	w := withVocabulary(t)
	w.write(vocabularyRel, vocabularyBody+" ")
	p, err := w.load()
	wantErr(t, "changed", err, packload.ErrHash, p)
	w = withVocabulary(t)
	w.write("demo/explanation/other.json", vocabularyBody)
	p, err = w.load()
	wantErr(t, "a second file beside it", err, packload.ErrUnlisted, p)
	w.list = append(w.list, entry{"explanation_vocabulary", "demo/explanation/other.json", sum(vocabularyBody)})
	w.seal()
	if _, err = w.load(); !errors.Is(err, packload.ErrManifest) {
		t.Fatalf("two entries: %v", err)
	}
}
