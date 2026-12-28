package sourceread_test

// EVD-07 slice 3 (A1800 answer 3, A1108, A1184; INV-19, INV-14): the role-keyed candidate search. An answer that is not whole, that contradicts itself or that names another kind of record is
// MALFORMED, so an empty answer proves an absence only when the target says it is whole. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func aSearch() sourceread.SearchRequest {
	return sourceread.SearchRequest{Target: sourceread.Target{Source: "acme.src.primary", ResourceKind: "acme.thing"}, Limit: 2,
		Bounds: []sourceread.Bound{{Role: sourceread.RoleOccurredAt, Min: "2026-11-11T08:00:00Z"}}}
}

func found(refs ...string) sourceread.SearchAnswer {
	a := sourceread.SearchAnswer{Complete: true, Provenance: sourceread.Provenance{RawHash: "sha256:" + strings.Repeat("ab", 32), DataSource: "stand-in", Synthetic: true}}
	for _, r := range refs {
		a.Records = append(a.Records, sourceread.Record{Ref: r, Values: map[sourceread.SourceRole]string{sourceread.RoleQuantityMinor: "5000"}})
	}
	return a
}

func searchFailure(err error) sourceread.ReadFailure {
	if e := sourceread.ErrorOf(err); e != nil {
		return e.Failure
	}
	return ""
}

func TestASearchTheCoreShouldNeverHaveBuiltIsInvalid(t *testing.T) {
	if err := aSearch().Validate(); err != nil {
		t.Fatalf("a sound search is refused: %v", err)
	}
	open := aSearch()
	open.Bounds = nil
	if err := open.Validate(); err != nil {
		t.Errorf("an open search (A1184) is refused: %v", err)
	}
	for name, edit := range map[string]func(*sourceread.SearchRequest){
		"no source":         func(r *sourceread.SearchRequest) { r.Target.Source = "" },
		"no kind":           func(r *sourceread.SearchRequest) { r.Target.ResourceKind = "" },
		"a kind with an id": func(r *sourceread.SearchRequest) { r.Target.ResourceKind = "acme.thing:1" },
		"no limit":          func(r *sourceread.SearchRequest) { r.Limit = 0 },
		"an unknown role":   func(r *sourceread.SearchRequest) { r.Bounds[0].Role = "SHOE_SIZE" },
		"a bound of nothing": func(r *sourceread.SearchRequest) {
			r.Bounds[0].Min = ""
		},
		"a role bounded twice": func(r *sourceread.SearchRequest) { r.Bounds = append(r.Bounds, r.Bounds[0]) },
	} {
		req := aSearch()
		edit(&req)
		if got := searchFailure(req.Validate()); got != sourceread.FailureInvalid {
			t.Errorf("%s: %q, want INVALID", name, got)
		}
		if got := searchFailure(sourceread.CheckSearch(req, found())); got != sourceread.FailureInvalid {
			t.Errorf("%s: its answer is checked as %q, want INVALID", name, got)
		}
	}
}

func TestASearchAnswerThatIsNotWholeOrContradictsItselfIsMalformed(t *testing.T) {
	for name, ans := range map[string]sourceread.SearchAnswer{"none": found(), "one": found("acme.thing:T1"), "as many as asked": found("acme.thing:T1", "acme.thing:T2")} {
		if err := sourceread.CheckSearch(aSearch(), ans); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, edit := range map[string]func(*sourceread.SearchAnswer){
		"not complete":                    func(a *sourceread.SearchAnswer) { a.Complete = false },
		"empty and not complete":          func(a *sourceread.SearchAnswer) { a.Complete, a.Records = false, nil },
		"complete and more follow":        func(a *sourceread.SearchAnswer) { a.NextCursor = "p2" },
		"empty, complete and more follow": func(a *sourceread.SearchAnswer) { a.Records, a.NextCursor = nil, "p2" },
		"more than asked":                 func(a *sourceread.SearchAnswer) { *a = found("acme.thing:T1", "acme.thing:T2", "acme.thing:T3") },
		"a record twice":                  func(a *sourceread.SearchAnswer) { *a = found("acme.thing:T1", "acme.thing:T1") },
		"another kind":                    func(a *sourceread.SearchAnswer) { a.Records[0].Ref = "acme.other:T1" },
		"no id":                           func(a *sourceread.SearchAnswer) { a.Records[0].Ref = "acme.thing:" },
		"an unknown role":                 func(a *sourceread.SearchAnswer) { a.Records[0].Values["SHOE_SIZE"] = "9" },
		"an empty value":                  func(a *sourceread.SearchAnswer) { a.Records[0].Values[sourceread.RoleUnit] = "" },
		"no wire hash":                    func(a *sourceread.SearchAnswer) { a.Provenance.RawHash = "" },
		"not labelled":                    func(a *sourceread.SearchAnswer) { a.Provenance.Synthetic = false },
	} {
		ans := found("acme.thing:T1")
		edit(&ans)
		if got := searchFailure(sourceread.CheckSearch(aSearch(), ans)); got != sourceread.FailureMalformed {
			t.Errorf("%s: %q, want MALFORMED", name, got)
		}
	}
}
