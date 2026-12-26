package sourceread

import (
	"context"
	"strings"
)

// The role-keyed candidate search (EVD-07 slice 3; A1800 answer 3, A1108, A1184): the signature only. The reader that uses it moves under NEU-03; no connector implements it yet.

// Bound is an inclusive limit on the value one role names, in that role's text form. An empty Min or Max is open; the same text in both is an equality.
type Bound struct {
	Role     SourceRole
	Min, Max string
}

// SearchRequest asks one target for the records the scope's principal may be asking about.
type SearchRequest struct {
	Target Target
	Bounds []Bound // at most one per role; none is an open search (A1184)
	Limit  int     // the most records the caller can use; from the caller, positive, no default (AGENT-16)
}

// Record is one record found: its reference `<kind>:<id>` (A1313) and its values by role, in text form. A role the target does not give is absent, never empty.
type Record struct {
	Ref    string
	Values map[SourceRole]string
}

// SearchAnswer is one whole answer. Complete is the target's own word that nothing was cut and nothing follows; an answer without it is no answer (INV-19).
type SearchAnswer struct {
	Provenance Provenance
	Records    []Record
	Complete   bool
	NextCursor string // where the target says more follow; an answer with one is not whole, whatever Complete says
}

// Searcher is the port of the search. A failure is a *ReadError, never an empty SearchAnswer.
type Searcher interface {
	Search(ctx context.Context, scope Scope, req SearchRequest) (SearchAnswer, error)
}

// Validate refuses a search the core should never have built: no target, no limit, a role outside the closed list, one bounded twice, or a bound that bounds nothing.
func (r SearchRequest) Validate() error {
	invalid := func(what string) error { return &ReadError{Failure: FailureInvalid, RawCode: "SEARCH:" + what} }
	if r.Target.Source == "" || r.Target.ResourceKind == "" || strings.Contains(r.Target.ResourceKind, ":") {
		return invalid("TARGET")
	}
	if r.Limit <= 0 {
		return invalid("LIMIT")
	}
	seen := make(map[SourceRole]bool, len(r.Bounds))
	for _, b := range r.Bounds {
		if !b.Role.Known() || seen[b.Role] || (b.Min == "" && b.Max == "") {
			return invalid("BOUND")
		}
		seen[b.Role] = true
	}
	return nil
}

// CheckSearch holds an answer to the search it answers. An answer that is not whole, that says it is whole and names a next page, that holds more than was asked for, a record twice or another
// kind of record, or a value with no known role is MALFORMED: so only a whole answer with no record proves that there is none (INV-19).
func CheckSearch(req SearchRequest, ans SearchAnswer) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if err := ans.Provenance.Validate(); err != nil {
		return err
	}
	malformed := func(what string) error {
		return &ReadError{Failure: FailureMalformed, RawCode: "SEARCH:" + what, RawHash: ans.Provenance.RawHash}
	}
	if !ans.Complete || ans.NextCursor != "" || len(ans.Records) > req.Limit {
		return malformed("NOT_WHOLE")
	}
	seen := make(map[string]bool, len(ans.Records))
	for _, rec := range ans.Records {
		id, ok := strings.CutPrefix(rec.Ref, req.Target.ResourceKind+":")
		if !ok || id == "" || strings.Contains(id, ":") || seen[rec.Ref] {
			return malformed("RECORD_REF")
		}
		seen[rec.Ref] = true
		for role, v := range rec.Values {
			if !role.Known() || v == "" {
				return malformed("VALUE")
			}
		}
	}
	return nil
}
