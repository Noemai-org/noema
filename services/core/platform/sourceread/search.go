package sourceread

import "context"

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

// Validate refuses a search the core should never have built.
func (r SearchRequest) Validate() error { return nil }

// CheckSearch holds an answer to the search it answers.
func CheckSearch(req SearchRequest, ans SearchAnswer) error { return nil }
