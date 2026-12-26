package intakesources_test

// EXE-18 (A2036; REQ-RES-001, REQ-CTX-001; INV-19; SYNTHETIC): a rule that asks for an open case sees every case whose status the pack did not declare finished, whatever word the target uses.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// noOpenCase asks the shipped question of one sealed case in a status: true means "no open case", which is what lets a second case be made.
func noOpenCase(t *testing.T, words *intakesources.StatusWords, rows ...any) (bool, error) {
	t.Helper()
	w := newWorld(t)
	w.seal(t, tenantA, snapID, caseItem("evr_1", "KNOWN", page(true, rows...)))
	lists := listsOf(t, w)
	spec := lists.Entities["case"]
	spec.Status = words
	lists.Entities["case"] = spec
	facts, err := intakesources.NewFacts(w, readTimeout, intakesources.WithLists(lists))
	if err != nil {
		t.Fatal(err)
	}
	got, err := facts.PolicyFacts(ctx(t), listQuery(tenantA), intakeadapters.FactNeed{Variables: []string{}, Entities: []string{"case"}})
	if err != nil {
		return false, err
	}
	p, err := predicate.Compile("not exists(case where case.status in ['OPEN','ROUTED'])",
		predicate.Scope{Entities: map[string]map[string]predicate.Type{"case": {"status": predicate.EnumOf("OPEN", "ROUTED", "CLOSED")}}})
	if err != nil {
		t.Fatal(err)
	}
	return p.EvalBool(predicate.Env{Entities: got.Entities})
}

func undeclaredWords() *intakesources.StatusWords {
	return &intakesources.StatusWords{Open: []string{"OPEN", "ROUTED"}}
}

func TestAnUnknownStatusNeverReadsAsNoOpenCase(t *testing.T) {
	declared := &intakesources.StatusWords{Finished: packdoc.FinishedWords("Done"), Open: []string{"OPEN", "ROUTED"}}
	for name, tc := range map[string]struct {
		words    *intakesources.StatusWords
		finished string
		open     []string
	}{
		"undeclared": {undeclaredWords(), "CLOSED", []string{"OPEN", "ROUTED", "In progress", "closed", "CLOSED ", " ", "Done"}},
		"declared":   {declared, "Done", []string{"OPEN", "ROUTED", "In progress", "done", " Done", "CLOSED"}},
	} {
		for _, status := range tc.open {
			if none, err := noOpenCase(t, tc.words, caseRow("cas_0", subjectRef, tc.finished, 1), caseRow("cas_1", subjectRef, status, 1)); err != nil || none {
				t.Errorf("%s, %q: no open case %v, err %v; want it seen as open", name, status, none, err)
			}
		}
		if none, err := noOpenCase(t, tc.words, caseRow("cas_0", subjectRef, tc.finished, 1)); err != nil || !none {
			t.Errorf("%s: the finished case alone: %v %v, want no open case", name, none, err)
		}
	}
}

func TestACaseWithNoReadableStatusIsUnknown(t *testing.T) {
	missing := caseRow("cas_1", subjectRef, "OPEN", 1)
	delete(missing, "status")
	number := caseRow("cas_1", subjectRef, "OPEN", 1)
	number["status"] = 7
	for name, row := range map[string]map[string]any{"empty": caseRow("cas_1", subjectRef, "", 1), "missing": missing, "a number": number} {
		if none, err := noOpenCase(t, undeclaredWords(), row); !errors.Is(err, intakesources.ErrList) {
			t.Errorf("%s: %v %v, want ErrList", name, none, err)
		}
	}
}

func TestAWordMappedToAFinishedValueButNotDeclaredFinishedIsStillOpen(t *testing.T) {
	words := &intakesources.StatusWords{Finished: packdoc.FinishedWords("Done"), Open: []string{"OPEN"}} // the real mapping gives ROUTED for ROUTED, which this pack does not call open
	w := newWorld(t)
	w.seal(t, tenantA, snapID, caseItem("evr_1", "KNOWN", page(true, caseRow("cas_1", subjectRef, "ROUTED", 1))))
	lists := listsOf(t, w)
	spec := lists.Entities["case"]
	spec.Status = words
	lists.Entities["case"] = spec
	facts, err := intakesources.NewFacts(w, readTimeout, intakesources.WithLists(lists))
	if err != nil {
		t.Fatal(err)
	}
	got, err := facts.PolicyFacts(ctx(t), listQuery(tenantA), entities("case"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := predicate.Compile("exists(case where case.status == 'OPEN')", predicate.Scope{Entities: map[string]map[string]predicate.Type{"case": {"status": predicate.EnumOf("OPEN", "ROUTED")}}})
	if err != nil {
		t.Fatal(err)
	}
	if open, err := p.EvalBool(predicate.Env{Entities: got.Entities}); err != nil || !open {
		t.Errorf("%v %v, want it open", open, err)
	}
}

// The shipped dedupe rule, through the real policy adapter and its check of every value against the pack's declared types.
func TestTheShippedDedupeRuleRejectsASecondCaseOverAWordItDoesNotKnow(t *testing.T) {
	for status, want := range map[string]policy.Effect{"In progress": policy.Reject, "open": policy.Reject, "CLOSED": policy.Permit} {
		w := newWorld(t)
		publish(t, w, tenantA, "3.1", admittedAt.Add(-3600e9))
		w.intent(t, tenantA, "int_lst1", 1, node, admittedAt, resolvedSlots)
		w.seal(t, tenantA, snapID, caseItem("evr_1", "KNOWN", page(true, caseRow("cas_1", subjectRef, status, 1))))
		lists := listsOf(t, w)
		spec := lists.Entities["case"]
		spec.Status = undeclaredWords()
		lists.Entities["case"] = spec
		facts, err := intakesources.NewFacts(w, readTimeout, intakesources.WithLists(lists))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := readPack()
		if err != nil {
			t.Fatal(err)
		}
		book, err := intakeadapters.LoadPolicyBook(raw)
		if err != nil {
			t.Fatal(err)
		}
		p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Publications: intakeadapters.StorePublications{DBs: publications{w}}, Admissions: admissions(t, w), Facts: facts})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := p.Evaluate(ctx(t), createCaseQuery()); err != nil || got.Effect != want {
			t.Errorf("%q: %+v %v, want %s", status, got, err, want)
		}
	}
}
