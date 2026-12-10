package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1046 (relayed from the Founder, not yet committed; REQ-EXP-002, REQ-CTX-006, SEC-03; INV-11, INV-14, AGENT-16): the explainer's templates, forbidden-claim lists and masking limit come
// from the files the manifest pinned, its candidates from the candidates read, its locale from the admitted intent with the pack's first declared locale as the fallback. SYNTHETIC.

func TestTheLocaleIsTheAdmittedOneWhenItHasTemplatesAndTheFirstDeclaredOtherwise(t *testing.T) {
	l := packLocales{supported: []string{"en-NG", "pcm"}, fallback: "en-NG"}
	for name, c := range map[string]struct {
		detected []string
		want     contracts.ExplanationFactsV2Locale
	}{
		"the first admitted one":                  {[]string{"pcm", "en-NG"}, contracts.ExplanationFactsV2LocalePcm},
		"the first admitted one with templates":   {[]string{"yo", "pcm"}, contracts.ExplanationFactsV2LocalePcm},
		"none admitted: the pack's default":       {nil, contracts.ExplanationFactsV2LocaleEnNG},
		"none with templates: the pack's default": {[]string{"yo", "ha"}, contracts.ExplanationFactsV2LocaleEnNG},
	} {
		if got, err := l.Locale(context.Background(), explanation.Subject{}, c.detected); err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

func TestThePacksFirstDeclaredLocaleIsTheDefaultAndAPackWithNoneGivesNone(t *testing.T) {
	if got, ok := firstLocaleOfPack([]byte(`{"understanding":{"locales":[{"code":"en-NG","label":"a"},{"code":"pcm","label":"b"}]}}`)); !ok || got != "en-NG" {
		t.Errorf("got %q, %v", got, ok)
	}
	for _, raw := range []string{`{}`, `{"understanding":{"locales":[]}}`, `not json`, `{"understanding":{"locales":[{"code":"","label":"a"}]}}`} {
		if got, ok := firstLocaleOfPack([]byte(raw)); ok || got != "" {
			t.Errorf("%s: got %q, %v; want none", raw, got, ok)
		}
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

func TestTheLocaleSourceIsBuiltOnlyWhenThePacksDefaultHasTemplates(t *testing.T) {
	tpl, err := explanation.ParseTemplates(map[string][]byte{"en-NG": []byte(`{"o/c":"Pending."}`)})
	if err != nil {
		t.Fatal(err)
	}
	const withEN = `{"understanding":{"locales":[{"code":"en-NG","label":"a"},{"code":"pcm","label":"b"}]}}`
	if explainerLocales(tpl, []byte(withEN)) == nil {
		t.Error("no locale source for a pack whose default has templates")
	}
	for name, pack := range map[string]string{"no locale": `{}`, "a default with no templates": `{"understanding":{"locales":[{"code":"pcm","label":"b"}]}}`} {
		if explainerLocales(tpl, []byte(pack)) != nil {
			t.Errorf("%s: a locale source was built", name)
		}
	}
}
