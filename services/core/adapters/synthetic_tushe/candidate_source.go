package synthetic_tushe

import (
	"context"
	"regexp"
	"strconv"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// CandidateSource answers the role-keyed candidate search (sourceread.Searcher; A1108, A1184; REQ-CTX-006) over the stand-in's principal-scoped transaction search. The core asks by role, with a
// bound on the time and one on the quantity; this connector turns those into the stand-in's own query and turns each row into its values by role. It reads as the scope's tenant and principal and
// nothing else (INV-12), and it is a read: there is no method here that writes (BD-08). SYNTHETIC rows only (AGENT-25).
type CandidateSource struct{ Transactions finread.Transactions }

var _ sourceread.Searcher = CandidateSource{}

var lastFourDigits = regexp.MustCompile(`[0-9]{4}$`)

func invalidSearch(what string) error {
	return &sourceread.ReadError{Failure: sourceread.FailureInvalid, RawCode: "SEARCH:" + what}
}

// Search implements sourceread.Searcher. A bound on any role but the time and the quantity is refused with no call: this source cannot filter on it, and a filter that is ignored would return
// rows the caller believes were filtered. A read that failed is the stand-in's own error, unchanged. A row the stand-in's own port refuses makes the whole answer MALFORMED, carrying the hash of
// the bytes, never an ordinary candidate (Candidate.Validate).
func (s CandidateSource) Search(ctx context.Context, scope sourceread.Scope, req sourceread.SearchRequest) (sourceread.SearchAnswer, error) {
	if err := scope.Validate(); err != nil {
		return sourceread.SearchAnswer{}, err
	}
	if err := req.Validate(); err != nil {
		return sourceread.SearchAnswer{}, err
	}
	if s.Transactions == nil {
		return sourceread.SearchAnswer{}, invalidSearch("NO_SOURCE")
	}
	q := finread.TransactionQuery{Limit: req.Limit}
	for _, b := range req.Bounds {
		switch b.Role {
		case sourceread.RoleOccurredAt:
			q.From, q.To = b.Min, b.Max
		case sourceread.RoleQuantityMinor:
			lo, hi, err := quantityBound(b)
			if err != nil {
				return sourceread.SearchAnswer{}, err
			}
			q.AmountMinMinor, q.AmountMaxMinor = lo, hi
		default:
			return sourceread.SearchAnswer{}, invalidSearch("ROLE")
		}
	}
	if err := q.Validate(); err != nil {
		return sourceread.SearchAnswer{}, err
	}
	page, err := s.Transactions.FindCandidates(ctx, finread.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, q)
	if err != nil {
		return sourceread.SearchAnswer{}, err
	}
	prov := sourceread.Provenance{RawHash: page.Provenance.RawHash, DataSource: page.Provenance.DataSource, Synthetic: page.Provenance.Synthetic}
	out := sourceread.SearchAnswer{Provenance: prov, Complete: page.Complete, NextCursor: page.NextCursor, Records: make([]sourceread.Record, 0, len(page.Items))}
	for _, c := range page.Items {
		if c.Validate() != nil {
			return sourceread.SearchAnswer{}, unanswered(page.Provenance, sourceread.FailureMalformed, "CANDIDATE")
		}
		out.Records = append(out.Records, record(req.Target.ResourceKind, c))
	}
	return out, nil
}

// quantityBound reads the two ends of a quantity bound as minor units; an empty end is open (0 for the minimum, 0 for "no maximum", as the stand-in's query has it).
func quantityBound(b sourceread.Bound) (lo, hi int64, err error) {
	for _, p := range []struct {
		text string
		into *int64
	}{{b.Min, &lo}, {b.Max, &hi}} {
		if p.text == "" {
			continue
		}
		n, perr := strconv.ParseInt(p.text, 10, 64)
		if perr != nil || n < 0 {
			return 0, 0, invalidSearch("BOUND")
		}
		*p.into = n
	}
	return lo, hi, nil
}

// record is one row's values by role. A value the row does not give is absent, never empty: the account's last four digits when its reference does not end in four, and the counterparty's
// suffix when the stand-in does not say (AMB-03).
func record(kind string, c finread.Candidate) sourceread.Record {
	v := map[sourceread.SourceRole]string{
		sourceread.RoleQuantityMinor: strconv.FormatInt(c.AmountMinor, 10),
		sourceread.RoleUnit:          c.Currency,
		sourceread.RoleOccurredAt:    c.OccurredAt,
		sourceread.RoleDirection:     c.Direction,
		sourceread.RolePartyName:     c.Counterparty,
	}
	if s := lastFourDigits.FindString(c.AccountRef); s != "" {
		v[sourceread.RoleContainerSuffix] = s
	}
	if c.CounterpartySuffix != "" {
		v[sourceread.RolePartySuffix] = c.CounterpartySuffix
	}
	return sourceread.Record{Ref: kind + ":" + c.TransactionRef, Values: v}
}
