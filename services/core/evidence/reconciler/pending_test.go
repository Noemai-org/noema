package reconciler_test

// RES-05 (REQ-RES-005; A31, A160, A1278; INV-19, INV-21, INV-25): what a source showed on an item that is not KNOWN reaches the pending markers, and nothing else. The rule set, the mapping and their words are
// SYNTHETIC; the payload store is the spy of reconciler_test.go.

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/payloadread"
	"github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

const (
	pwOne = "syn.src.one"
	pwTwo = "syn.src.two"
)

// pwBuild is the world over the synthetic rule set; waits false takes the seconds from every marker.
func pwBuild(t *testing.T, waits bool, specs ...spec) *world {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(mustRead(t, "..", "..", "trust", "reconcile", "testdata", "pending_wait.json"), &doc); err != nil {
		t.Fatal(err)
	}
	if !waits {
		for _, m := range doc["pending_markers"].([]any) {
			delete(m.(map[string]any), "wait_seconds")
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := reconcile.ParseRuleSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mapping.Parse(mustRead(t, filepath.Join("testdata", "pending_mapping.json")), rs, []string{pwOne, pwTwo}, "syn.map@1", mapping.Limits{MaxBytes: 1 << 20, MaxDepth: 32})
	if err != nil {
		t.Fatal(err)
	}
	w := build(t, specs...)
	if w.rec, err = reconciler.New(reconciler.Config{RuleSet: rs, Mapping: m, Payloads: payloadread.Reader{Screen: cleanScreen{}, Correlation: corrOf, Alert: noAlert{}, Payloads: w.st}, Clock: w.clk}); err != nil {
		t.Fatal(err)
	}
	return w
}

func pwSays(source, word string, st contracts.EnumsV1FactStatus) spec {
	return spec{source: source, payload: map[string]any{"said": word}, status: st}
}

func pwOpen() []spec {
	return []spec{pwSays(pwOne, "done", contracts.EnumsV1FactStatusKNOWN), pwSays(pwTwo, "open", contracts.EnumsV1FactStatusUNKNOWN)}
}

// The value of an UNKNOWN item makes the answer wait until the source's own time and the marker's seconds.
func TestRES05APendingValueOfAnItemThatIsNotKnownCarriesItsTime(t *testing.T) {
	w := pwBuild(t, true, pwOpen()...)
	end := read.Add(-time.Minute).Unix() + 600
	if got := classify(t, w); got.WaitUntil != end || got.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Fatalf("got %+v; want INSUFFICIENT_EVIDENCE waiting until %d", got, end)
	}
	w.clk.Advance(time.Unix(end-1, 0).Sub(w.clk.Now()))
	if got := classify(t, w); got.WaitUntil != end {
		t.Errorf("the last second: %+v; want a wait until %d", got, end)
	}
	w.clk.Advance(time.Second)
	if got := classify(t, w); got.WaitUntil != 0 || got.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Errorf("the end: %+v; want no wait", got)
	}
}

// With no seconds the payload is not read and nothing waits, as before the member existed.
func TestRES05WithNoTimeAnItemThatIsNotKnownIsNotRead(t *testing.T) {
	w := pwBuild(t, false, pwOpen()...)
	if got := classify(t, w); got.WaitUntil != 0 || got.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Errorf("got %+v; want no wait", got)
	}
	if slices.Contains(w.st.asked, "pay_b") {
		t.Error("the payload of the item that is not KNOWN was read")
	}
}

// Only an UNKNOWN item shows a value: an old, refused or missing answer shows none, and its payload is not read. Nor is one of a source that feeds no marked entity.
func TestRES05OnlyAnUnknownItemOfAMarkedEntityIsRead(t *testing.T) {
	for _, st := range []contracts.EnumsV1FactStatus{contracts.EnumsV1FactStatusSTALE, contracts.EnumsV1FactStatusUNAVAILABLE, contracts.EnumsV1FactStatusUNAUTHORIZED, contracts.EnumsV1FactStatusAMBIGUOUS} {
		w := pwBuild(t, true, pwSays(pwOne, "done", contracts.EnumsV1FactStatusUNKNOWN), pwSays(pwTwo, "open", st))
		if got := classify(t, w); got.WaitUntil != 0 || len(w.st.asked) != 0 {
			t.Errorf("%s: %+v, read %v; want no wait and nothing read", st, got, w.st.asked)
		}
	}
}

// A payload that is not the sealed one shows nothing; a store that fails is a fault and not an absence.
func TestRES05AShownValueComesOnlyFromTheSealedPayload(t *testing.T) {
	for _, other := range []string{`{"said":"open","more":1}`, `{"said":"open","more":1.5}`, `["open"]`} {
		w := pwBuild(t, true, pwOpen()...)
		w.st.payloads["pay_b"] = []byte(other)
		if got := classify(t, w); got.WaitUntil != 0 {
			t.Errorf("%s: %+v; want no wait", other, got)
		}
	}
	w := pwBuild(t, true, pwSays(pwTwo, "open", contracts.EnumsV1FactStatusUNKNOWN))
	w.st.err = errors.New("dial postgres://trust_rw:s3cret@db.internal")
	if _, err := w.rec.Classify(ctx(t), tenant, w.items); !errors.Is(err, reconciler.ErrRead) {
		t.Errorf("the store fails: %v; want ErrRead", err)
	}
}

// A160, INV-25: a shown value is no fact. A value a rule reads decides nothing, and the facts a confirmation binds hold no field of it.
func TestRES05AShownValueIsNoFact(t *testing.T) {
	w := pwBuild(t, true, pwSays(pwOne, "not", contracts.EnumsV1FactStatusUNKNOWN), pwSays(pwTwo, "open", contracts.EnumsV1FactStatusUNKNOWN))
	if got := classify(t, w); got.WaitUntil == 0 {
		t.Errorf("got %+v; the value of the first item reached the rule that reads it", got)
	}
	facts, err := w.rec.Facts(ctx(t), tenant, w.items[1])
	if err != nil || len(facts) != 1 || facts[0].Status != "UNKNOWN" || len(facts[0].Fields) != 0 {
		t.Errorf("facts %+v, %v; want one UNKNOWN with no field", facts, err)
	}
}
