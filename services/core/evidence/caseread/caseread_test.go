package caseread_test

// A1047 (REQ-VER-001, REQ-EXE-003; INV-04, INV-14, AGENT-13, AGENT-16): Outcome's reader over the case adapter maps a query and a page without adding a word, maps each read failure to the
// verifier's three kinds (never to "absent"), has no write path and is built from the two case settings with no default. Identifiers and the token are SYNTHETIC.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// stubCase answers FindCases and keeps the query it was asked. Its other methods fail the test: this reader may only read cases by find.
type stubCase struct {
	t    *testing.T
	page adapters.CasePage
	err  error
	got  adapters.CaseQuery
}

func (s *stubCase) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	s.got = q
	return s.page, s.err
}
func (s *stubCase) CreateCase(context.Context, adapters.CreateCaseInput) adapters.WriteResult {
	s.t.Fatal("the reader wrote")
	return adapters.WriteResult{}
}
func (s *stubCase) RouteCase(context.Context, adapters.RouteCaseInput) adapters.WriteResult {
	s.t.Fatal("the reader wrote")
	return adapters.WriteResult{}
}
func (s *stubCase) GetCase(context.Context, string, string) (adapters.CaseRecord, error) {
	s.t.Fatal("the reader read one case, which the verifier never asks")
	return adapters.CaseRecord{}, nil
}

// INV-04: a query is passed as asked (tenant, key or principal and transaction, cursor), and nothing else is added: no page size of its own (AGENT-16).
func TestAQueryReachesTheAdapterAsAskedAndWithNoPageSize(t *testing.T) {
	s := &stubCase{t: t, page: adapters.CasePage{Complete: true}}
	r := caseread.Reader{Cases: s}
	q := verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "prn_01", SubjectRef: "txn_01", Cursor: "c1"}
	if _, err := r.FindRecords(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	want := adapters.CaseQuery{TenantID: "ten_aa", PrincipalID: "prn_01", TransactionRef: "txn_01", Cursor: "c1"}
	if s.got != want {
		t.Errorf("adapter query %+v; want %+v", s.got, want)
	}
	if _, err := r.FindRecords(context.Background(), verifier.TargetQuery{TenantID: "ten_aa", IdempotencyKey: "idem_01"}); err != nil || s.got.IdempotencyKey != "idem_01" || s.got.PrincipalID != "" {
		t.Errorf("by key: query %+v, err %v", s.got, err)
	}
}

// INV-19: a page keeps its completeness marker and its cursor; an empty complete page is "no such case", and an incomplete one is not absence.
func TestAPageKeepsItsItemsItsCursorAndItsCompletenessMarker(t *testing.T) {
	s := &stubCase{t: t, page: adapters.CasePage{Complete: false, NextCursor: "c2", Items: []adapters.CaseRecord{{
		CaseID: "case_01", TenantID: "ten_aa", PrincipalID: "prn_01", IdempotencyKey: "idem_01", TransactionRef: "txn_01", Status: "OPEN", OwnerQueue: "queue_a",
		CreatedByIntent: "int_01", Epoch: 2, Reference: "ref_must_not_travel", Priority: "P1", VersionToken: "v1", ReasonCode: "R"}}}}
	got, err := caseread.Reader{Cases: s}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "prn_01"})
	want := verifier.TargetPage{Complete: false, NextCursor: "c2", Items: []verifier.TargetRecord{{ID: "case_01", TenantID: "ten_aa", PrincipalID: "prn_01", IdempotencyKey: "idem_01",
		SubjectRef: "txn_01", Status: "OPEN", Attributes: map[string]string{"owner_queue": "queue_a"}, CreatedByIntent: "int_01", Epoch: 2}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("page %+v, err %v; want %+v", got, err, want)
	}
}

// INV-07, INV-19: each adapter read failure is one of the verifier's three kinds, and none is an empty complete page.
func TestEachReadFailureIsOneOfTheVerifiersThreeKindsAndNeverAnAbsence(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want verifier.ReadKind
	}{
		"unavailable":   {&adapters.ReadError{Failure: adapters.ReadUnavailable}, verifier.ReadUnavailable},
		"malformed":     {&adapters.ReadError{Failure: adapters.ReadMalformed}, verifier.ReadMalformed},
		"not found":     {&adapters.ReadError{Failure: adapters.ReadNotFound}, verifier.ReadRefused},
		"invalid":       {&adapters.ReadError{Failure: adapters.ReadInvalid}, verifier.ReadRefused},
		"unauthorized":  {&adapters.ReadError{Failure: adapters.ReadUnauthorized}, verifier.ReadRefused},
		"not a failure": {errors.New("connection reset"), verifier.ReadUnavailable},
	} {
		page, err := caseread.Reader{Cases: &stubCase{t: t, err: c.err}}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "prn_01"})
		var re *verifier.ReadError
		if !errors.As(err, &re) || re.Kind != c.want || page.Complete || len(page.Items) != 0 {
			t.Errorf("%s: page %+v, err %v; want a ReadError of kind %s and no page", name, page, err, c.want)
		}
	}
}

// A reader with no adapter is refused, never an empty page.
func TestAReaderWithNoAdapterIsRefused(t *testing.T) {
	page, err := caseread.Reader{}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "prn_01"})
	if err == nil || page.Complete {
		t.Fatalf("page %+v, err %v; want an error", page, err)
	}
}

func env(m map[string]string) func(string) string { return func(n string) string { return m[n] } }

func tokenFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "case.token")
	if err := os.WriteFile(p, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}

// AGENT-16: none of the settings is no reader, no gap and no error; one names the other.
func TestTheSettingsGiveNothingNameTheMissingOneOrBuildTheReaderAndDialNothing(t *testing.T) {
	if r, g, err := caseread.Build(env(nil)); r != nil || len(g) != 0 || err != nil {
		t.Fatalf("none: reader %v, gaps %v, err %v", r, g, err)
	}
	if r, g, err := caseread.Build(env(map[string]string{caseread.EnvURL: "http://case.invalid:8080"})); r != nil || err != nil || len(g) != 1 || g[0] != caseread.EnvRuntimeTokenFile {
		t.Fatalf("url only: reader %v, gaps %v, err %v", r, g, err)
	}
	if r, g, err := caseread.Build(env(map[string]string{caseread.EnvRuntimeTokenFile: "/synthetic/token"})); r != nil || err != nil || len(g) != 1 || g[0] != caseread.EnvURL {
		t.Fatalf("token only: reader %v, gaps %v, err %v", r, g, err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	r, g, err := caseread.Build(env(map[string]string{caseread.EnvURL: srv.URL, caseread.EnvRuntimeTokenFile: tokenFile(t)}))
	if r == nil || len(g) != 0 || err != nil || calls.Load() != 0 {
		t.Fatalf("both: reader %v, gaps %v, err %v, requests %d; want a reader and nothing dialled", r, g, err, calls.Load())
	}
}

// AGENT-13: a setting that cannot be applied is an error that names the settings and quotes no URL, path or token.
func TestASettingThatCannotBeAppliedIsAnErrorThatQuotesNoValue(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"a URL that is not http(s)":   {caseread.EnvURL: "ftp://user:pw-marker@host.invalid", caseread.EnvRuntimeTokenFile: tokenFile(t)},
		"a token file that is absent": {caseread.EnvURL: "http://case.invalid:8080", caseread.EnvRuntimeTokenFile: "/synthetic/absent-marker/token"},
	} {
		r, _, err := caseread.Build(env(m))
		if r != nil || err == nil {
			t.Errorf("%s: reader %v, err %v; want an error", name, r, err)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, caseread.EnvURL) {
			t.Errorf("%s: the error names no setting: %q", name, msg)
		}
		for _, leak := range []string{"pw-marker", "absent-marker", "case.invalid"} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: the error quotes %q: %q", name, leak, msg)
			}
		}
	}
}
