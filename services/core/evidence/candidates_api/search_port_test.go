package candidates_api_test

// PCK-07 B3 (A1052, A1108, A1184; REQ-CTX-006, REQ-CTX-007; INV-12, INV-14, INV-19): the reader asks one source for records by role, through the generic search port, and holds a connector's
// answer to the port's own rules. These tests use a source that is a plain role-keyed fake: no connector, and no name of any enterprise system's row. SYNTHETIC.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type searcher struct {
	ans   sourceread.SearchAnswer
	err   error
	asked []sourceread.SearchRequest
	who   []sourceread.Scope
}

func (s *searcher) Search(_ context.Context, sc sourceread.Scope, req sourceread.SearchRequest) (sourceread.SearchAnswer, error) {
	s.asked, s.who = append(s.asked, req), append(s.who, sc)
	return s.ans, s.err
}

var wholeProv = sourceread.Provenance{RawHash: "sha256:" + strings.Repeat("1", 64), DataSource: "stand-in", Synthetic: true}

func rec(id, at string, qty string) sourceread.Record {
	return sourceread.Record{Ref: tKind + ":" + id, Values: map[sourceread.SourceRole]string{
		sourceread.RoleQuantityMinor: qty, sourceread.RoleUnit: "UAA", sourceread.RoleOccurredAt: at, sourceread.RoleDirection: "OUTGOING",
		sourceread.RolePartyName: "Tunde Synthetic", sourceread.RoleContainerSuffix: "1234"}}
}

func whole(recs ...sourceread.Record) sourceread.SearchAnswer {
	return sourceread.SearchAnswer{Provenance: wholeProv, Records: recs, Complete: true}
}

func portReader(t *testing.T, s sourceread.Searcher) candidates_api.Reader {
	t.Helper()
	r, err := candidates_api.New(candidates_api.Config{Source: s, SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: fieldstest.Table()})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTheReaderAsksOneSourceByRoleAndAsTheSessionsPrincipal(t *testing.T) {
	s := &searcher{ans: whole(rec("txn_synth0001", "2026-11-01T08:00:00Z", "500000"))}
	res, err := portReader(t, s).Read(context.Background(), fieldstest.Request(request()))
	if err != nil || len(res.Candidates) != 1 {
		t.Fatalf("read: %v, %d candidates", err, len(res.Candidates))
	}
	if len(s.asked) != 1 {
		t.Fatalf("asked %d times; want once", len(s.asked))
	}
	got := s.asked[0]
	if got.Target != (sourceread.Target{Source: tSource, ResourceKind: tKind}) || got.Limit != candidates_api.MaxCandidates+1 {
		t.Errorf("target %+v, limit %d", got.Target, got.Limit)
	}
	if len(got.Bounds) != 1 || got.Bounds[0] != (sourceread.Bound{Role: sourceread.RoleOccurredAt, Min: "2026-11-01T00:00:00Z", Max: "2026-11-02T00:00:00Z"}) {
		t.Errorf("bounds %+v; want the one window, by the time role", got.Bounds)
	}
	if s.who[0] != (sourceread.Scope{TenantID: tTenant, PrincipalID: tPrincipal}) {
		t.Errorf("scope %+v; want the request's tenant and principal (INV-12)", s.who[0])
	}
	if string(res.Candidates[0].ResourceRef) != tKind+":txn_synth0001" {
		t.Errorf("resource ref %q", res.Candidates[0].ResourceRef)
	}
}

func TestAnAnswerThePortRefusesIsRefusedNotShapedAndNeverAnEmptyList(t *testing.T) {
	ok := rec("txn_synth0001", "2026-11-01T08:00:00Z", "500000")
	noQty := rec("txn_synth0002", "2026-11-01T08:00:00Z", "")
	delete(noQty.Values, sourceread.RoleQuantityMinor)
	otherKind := rec("txn_synth0003", "2026-11-01T08:00:00Z", "5")
	otherKind.Ref = "x.other:txn_synth0003"
	badSuffix := rec("txn_synth0004", "2026-11-01T08:00:00Z", "5")
	badSuffix.Values[sourceread.RoleContainerSuffix] = "12x4"
	zero := rec("txn_synth0005", "2026-11-01T08:00:00Z", "0")
	many := make([]sourceread.Record, candidates_api.MaxCandidates+1)
	for i := range many {
		many[i] = rec("txn_synth"+strings.Repeat("a", i%5)+string(rune('a'+i)), "2026-11-01T08:00:00Z", "5")
	}
	noProv := whole(ok)
	noProv.Provenance = sourceread.Provenance{}
	for name, c := range map[string]struct {
		s    *searcher
		want error
	}{
		"not complete":     {&searcher{ans: sourceread.SearchAnswer{Provenance: wholeProv, Records: []sourceread.Record{ok}}}, candidates_api.ErrIncomplete},
		"next page":        {&searcher{ans: sourceread.SearchAnswer{Provenance: wholeProv, Complete: true, NextCursor: "c2"}}, candidates_api.ErrIncomplete},
		"too many":         {&searcher{ans: whole(many...)}, candidates_api.ErrTooMany},
		"no provenance":    {&searcher{ans: noProv}, candidates_api.ErrMalformed},
		"another kind":     {&searcher{ans: whole(otherKind)}, candidates_api.ErrMalformed},
		"a record twice":   {&searcher{ans: whole(ok, ok)}, candidates_api.ErrMalformed},
		"no quantity":      {&searcher{ans: whole(noQty)}, candidates_api.ErrMalformed},
		"zero quantity":    {&searcher{ans: whole(zero)}, candidates_api.ErrMalformed},
		"suffix not four":  {&searcher{ans: whole(badSuffix)}, candidates_api.ErrMalformed},
		"unreadable bytes": {&searcher{err: &sourceread.ReadError{Failure: sourceread.FailureMalformed, RawCode: "X", RawHash: wholeProv.RawHash}}, candidates_api.ErrMalformed},
		"source down":      {&searcher{err: &sourceread.ReadError{Failure: sourceread.FailureUnavailable, RawCode: "503"}}, candidates_api.ErrRead},
		"any other error":  {&searcher{err: errors.New("boom")}, candidates_api.ErrRead},
	} {
		res, err := portReader(t, c.s).Read(context.Background(), fieldstest.Request(request()))
		if !errors.Is(err, c.want) || res.Candidates != nil {
			t.Errorf("%s: err = %v, candidates %v; want %v and no list", name, err, res.Candidates, c.want)
		}
	}
}

func TestAWholeAnswerWithNoRecordIsAnEmptyListAndOnlyThatProvesAbsence(t *testing.T) {
	res, err := portReader(t, &searcher{ans: whole()}).Read(context.Background(), fieldstest.Request(request()))
	if err != nil || res.Candidates == nil || len(res.Candidates) != 0 {
		t.Errorf("err = %v, candidates %v; want a non-nil empty list", err, res.Candidates)
	}
}

func TestTheReaderNeedsTheSourceTheSearchReads(t *testing.T) {
	_, err := candidates_api.New(candidates_api.Config{Source: &searcher{}, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: fieldstest.Table()})
	if !errors.Is(err, candidates_api.ErrConfig) {
		t.Errorf("a reader with no source id: %v; want ErrConfig", err)
	}
}

// The reader names no connector: no non-test file of the package imports anything under adapters/ (A1052; INV-14).
func TestNoFileOfTheReaderImportsAConnector(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v, %d files", err, len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "services/core/adapters") {
			t.Errorf("%s imports a connector", f)
		}
	}
}
