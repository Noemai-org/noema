package verifier_test

// EVD-07 (REQ-VER-001, REQ-VER-002; INV-19, INV-04, AGENT-07): a page that says it is whole and also names a next one contradicts itself. It is no answer: never a proven absence, never a success.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestAPageThatIsWholeAndNamesANextOneIsUnknown(t *testing.T) {
	lie := func(cs ...verifier.TargetRecord) step {
		return step{page: verifier.TargetPage{Items: cs, Complete: true, NextCursor: "p2"}}
	}
	for name, edit := range map[string]func(*world){
		"an empty list under the key":      func(w *world) { w.read.byKey, w.read.byTx = []step{lie()}, []step{complete()} },
		"both lists empty":                 func(w *world) { w.read.byKey, w.read.byTx = []step{lie()}, []step{lie()} },
		"the record under the key":         func(w *world) { w.read.byKey = []step{lie(theCase())} },
		"the records of the subject":       func(w *world) { w.read.byTx = []step{lie(theCase())} },
		"a second page that says the same": func(w *world) { w.read.byTx = []step{{page: verifier.TargetPage{NextCursor: "p1"}}, lie(theCase())} },
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := newWorld(t, edit).decided(t)
			want(t, res, verifier.Unknown, verifier.ReasonIncompleteRead)
		})
	}
}
