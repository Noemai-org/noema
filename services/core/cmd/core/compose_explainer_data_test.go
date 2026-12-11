package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A1046 (relayed from the Founder, not yet committed; REQ-EXP-002, REQ-CTX-006, SEC-03; INV-11, INV-14, AGENT-16): the explainer's templates, forbidden-claim lists and masking limit come
// from the files the manifest pinned, its candidates from the candidates read, its locale from the admitted intent with the pack's first declared locale as the fallback. SYNTHETIC.

func TestTheLocaleIsTheTenantsBoundOneAndATenantWithNoneIsRefusedNeverGivenADefault(t *testing.T) {
	l := boundLocales{supported: []string{"en-NG", "pcm"}, bound: map[string]string{"ten_aa": "pcm", "ten_cc": "yo"}}
	if got, err := l.Locale(context.Background(), explanation.Subject{TenantID: "ten_aa"}, []string{"en-NG"}); err != nil || got != "pcm" {
		t.Errorf("a bound tenant: %q, %v; want its bound locale, whatever was detected", got, err)
	}
	for name, tenant := range map[string]string{"no binding": "ten_bb", "a bound locale with no templates": "ten_cc", "an unknown tenant": "ten_zz"} {
		if got, err := l.Locale(context.Background(), explanation.Subject{TenantID: tenant}, []string{"en-NG"}); !errors.Is(err, errNoBoundLocale) || got != "" {
			t.Errorf("%s: %q, %v; want the named refusal and no locale", name, got, err)
		}
	}
}

func TestACommonBoundLocaleIsNeededForTheFactsSourceAndIsNeverDefaulted(t *testing.T) {
	logins := map[string]*pgxpool.Pool{"ten_aa": nil, "ten_bb": nil}
	if got, gap := commonBoundLocale(logins, map[string]string{"ten_aa": "en-NG", "ten_bb": "en-NG"}); got != "en-NG" || gap != "" {
		t.Errorf("one locale: %q, %q", got, gap)
	}
	if got, gap := commonBoundLocale(logins, map[string]string{"ten_aa": "en-NG"}); got != "" || gap != "explainer: a tenant's bound locale" {
		t.Errorf("a tenant with none: %q, %q", got, gap)
	}
	if got, gap := commonBoundLocale(logins, map[string]string{"ten_aa": "en-NG", "ten_bb": "pcm"}); got != "" || gap != "explainer: one bound locale for all tenants" {
		t.Errorf("two locales: %q, %q", got, gap)
	}
}

func fixedNow() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC) }

type readFake struct {
	resp  contracts.CandidatesResponseV2
	err   error
	got   contracts.CandidatesRequestV1
	calls int
}

func (r *readFake) Read(_ context.Context, req contracts.CandidatesRequestV1) (contracts.CandidatesResponseV2, error) {
	r.calls++
	r.got = req
	return r.resp, r.err
}

func candidate(ref string) contracts.CandidatesResponseV2Candidate {
	return contracts.CandidatesResponseV2Candidate{CandidateId: "cand_1", ResourceRef: contracts.CommonV1ResourceRef(ref), AmountMinor: 100, Currency: "NGN", OccurredAt: "2026-12-01T10:00:00Z", AccountLast4: "1234"}
}

func TestTheCandidateAdapterAsksTheReadForTheCallersScopeAndFindsTheSubject(t *testing.T) {
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	scope := factsource.Scope{TenantID: "ten_aa", PrincipalID: "usr_1", CorrelationID: "corr_1"}
	fake := &readFake{resp: contracts.CandidatesResponseV2{TenantId: "ten_aa", Candidates: []contracts.CandidatesResponseV2Candidate{candidate("res_other"), candidate("res_a")}}}
	a := candidateAdapter{read: fake, kind: "payment", label: "SYNTHETIC records", now: func() time.Time { return now }}
	item, found, err := a.Resolved(context.Background(), scope, "res_a")
	if err != nil || !found || item.Candidate.ResourceRef != "res_a" || item.TenantID != "ten_aa" || item.Status != contracts.EnumsV1FactStatusKNOWN || !item.ReadAt.Equal(now) || item.SourceLabel != "SYNTHETIC records" {
		t.Fatalf("item %+v, found %v, err %v", item, found, err)
	}
	g := fake.got
	if string(g.TenantId) != "ten_aa" || string(g.PrincipalRef) != "usr_1" || string(g.CorrelationId) != "corr_1" || g.ResourceKind != "payment" || string(g.Filters.TimeWindow.To) != "2026-12-09T09:00:00Z" || g.Filters.TimeWindow.From == "" {
		t.Errorf("the read was asked %+v", g)
	}
}

func TestTheCandidateAdapterFindsNoneWhenTheSubjectIsNotAmongTheCandidatesAndNeverGuesses(t *testing.T) {
	a := candidateAdapter{read: &readFake{resp: contracts.CandidatesResponseV2{TenantId: "ten_aa", Candidates: []contracts.CandidatesResponseV2Candidate{candidate("res_other")}}}, kind: "payment", label: "l", now: fixedNow}
	if item, found, err := a.Resolved(context.Background(), factsource.Scope{TenantID: "ten_aa", PrincipalID: "usr_1", CorrelationID: "c"}, "res_a"); err != nil || found || item.Candidate.ResourceRef != "" {
		t.Errorf("got %+v, %v, %v; want not found", item, found, err)
	}
}

func TestTheCandidateAdapterRefusesAnAnswerForAnotherTenantAndKeepsTheReadsError(t *testing.T) {
	scope := factsource.Scope{TenantID: "ten_aa", PrincipalID: "usr_1", CorrelationID: "c"}
	other := candidateAdapter{read: &readFake{resp: contracts.CandidatesResponseV2{TenantId: "ten_bb", Candidates: []contracts.CandidatesResponseV2Candidate{candidate("res_a")}}}, kind: "k", label: "l", now: fixedNow}
	if _, found, err := other.Resolved(context.Background(), scope, "res_a"); err == nil || found {
		t.Errorf("another tenant's answer: found %v, %v", found, err)
	}
	boom := errors.New("boom")
	failing := candidateAdapter{read: &readFake{err: boom}, kind: "k", label: "l", now: fixedNow}
	if _, found, err := failing.Resolved(context.Background(), scope, "res_a"); !errors.Is(err, boom) || found {
		t.Errorf("a failed read: found %v, %v", found, err)
	}
}

func TestTheLocaleSourceReadsTheBoundLocalesOfTheTenants(t *testing.T) {
	tpl, err := explanation.ParseTemplates(map[string][]byte{"en-NG": []byte(`{"o/c":"Pending."}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := explainerLocales(tpl, map[string]string{"ten_aa": "en-NG"}).Locale(context.Background(), explanation.Subject{TenantID: "ten_aa"}, nil); err != nil || got != "en-NG" {
		t.Errorf("%q, %v", got, err)
	}
}
