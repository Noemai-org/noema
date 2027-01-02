package candidates_api_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

func unboundedReader(t *testing.T, s finread.Transactions, unbounded bool) candidates_api.Reader {
	t.Helper()
	r, err := candidates_api.New(candidates_api.Config{Source: via(s), SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: 2 * time.Second, ResourceKind: tKind, Fields: fieldstest.Table(), Unbounded: unbounded})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}

func unboundedRequest() contracts.CandidatesRequestV3 {
	return contracts.CandidatesRequestV3{SchemaVersion: "3.0", TenantId: tTenant, CorrelationId: tCorr, PrincipalRef: tPrincipal, ResourceKind: tKind, Filters: map[string]contracts.CandidatesRequestV3Filter{}}
}

func rows(n int) []finread.Candidate {
	out := []finread.Candidate{}
	for i := 0; i < n; i++ {
		out = append(out, row(fmt.Sprintf("txn_synth%04d", i), "2020-01-01T00:00:00Z", 500000))
	}
	return out
}

// A1184, A1187(3), US-07: the windowless read asks the source with no window, as the request's tenant and principal only.
func TestTheWindowlessReadIsScopedToTheRequestsTenantAndPrincipal(t *testing.T) {
	s := world()
	resp, err := unboundedReader(t, s, true).ReadUnbounded(context.Background(), unboundedRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.scope) != 1 || s.scope[0] != (finread.Scope{TenantID: tTenant, PrincipalID: tPrincipal}) {
		t.Fatalf("scope %+v", s.scope)
	}
	if q := s.got[0]; q.From != "" || q.To != "" || q.Limit != candidates_api.MaxCandidates+1 {
		t.Errorf("query %+v", q)
	}
	if len(resp.Candidates) != 3 {
		t.Errorf("%d candidates, want the principal's three", len(resp.Candidates))
	}
}

// A1187(3): a result that reaches the cap, or that the source does not mark complete, is incomplete and refused whole.
func TestAWindowlessResultThatReachesTheCapIsIncomplete(t *testing.T) {
	for name, page := range map[string]finread.CandidatePage{
		"at the cap":          {Items: rows(candidates_api.MaxCandidates), Complete: true},
		"one row, incomplete": {Items: rows(1)},
		"one row, more pages": {Items: rows(1), Complete: true, NextCursor: "next"},
	} {
		s := world()
		s.page = &page
		resp, err := unboundedReader(t, s, true).ReadUnbounded(context.Background(), unboundedRequest())
		if !errors.Is(err, candidates_api.ErrIncomplete) || len(resp.Candidates) != 0 {
			t.Errorf("%s: %d candidates, %v", name, len(resp.Candidates), err)
		}
	}
	s := world()
	s.page = &finread.CandidatePage{Items: rows(candidates_api.MaxCandidates - 1), Complete: true}
	if resp, err := unboundedReader(t, s, true).ReadUnbounded(context.Background(), unboundedRequest()); err != nil || len(resp.Candidates) != candidates_api.MaxCandidates-1 {
		t.Errorf("below the cap: %d candidates, %v", len(resp.Candidates), err)
	}
}

// A1187(3): a kind that is time-bounded, the default, has no windowless read.
func TestATimeBoundedReaderHasNoWindowlessRead(t *testing.T) {
	s := world()
	if _, err := unboundedReader(t, s, false).ReadUnbounded(context.Background(), unboundedRequest()); !errors.Is(err, candidates_api.ErrRequest) || len(s.got) != 0 {
		t.Errorf("%v, %d reads", err, len(s.got))
	}
}
