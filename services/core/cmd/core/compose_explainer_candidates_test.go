package main

// A1047 (REQ-EXP-005, REQ-CTX-006; INV-11, INV-12): the explainer's candidate reader answers for its one tenant and the session's principal, finds the resolved transaction by its reference
// and nothing else, and the locale source gives the pack's first locale. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type fakeCandRead struct {
	got  contracts.CandidatesRequestV1
	resp contracts.CandidatesResponseV2
	err  error
}

func (f *fakeCandRead) Read(_ context.Context, r contracts.CandidatesRequestV1) (contracts.CandidatesResponseV2, error) {
	f.got = r
	return f.resp, f.err
}

type fixedClk struct{ t time.Time }

func (c fixedClk) Now() time.Time { return c.t }

type seqIDs struct{}

func (seqIDs) ID(prefix string) (string, error) { return prefix + "_01TESTAAAAAAAAAAAAAAAAAAAA", nil }

func candRead(f *fakeCandRead) resolvedCandidates {
	return resolvedCandidates{tenant: "ten_aa", read: f, resourceKind: "txn.payment", label: "SYNTHETIC", lookback: 48 * time.Hour,
		clk: fixedClk{time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}, ids: seqIDs{}}
}

func TestTheCandidateReaderFindsTheResolvedReferenceForTheSessionsPrincipal(t *testing.T) {
	f := &fakeCandRead{resp: contracts.CandidatesResponseV2{Candidates: []contracts.CandidatesResponseV2Candidate{{ResourceRef: "txn.payment:a"}, {ResourceRef: "txn.payment:b"}}}}
	ctx := rowreader.WithPrincipal(context.Background(), "usr_aa")
	item, found, err := candRead(f).Resolved(ctx, "ten_aa", "txn.payment:b")
	if err != nil || !found || item.Candidate.ResourceRef != "txn.payment:b" || item.Status != contracts.EnumsV1FactStatusKNOWN || item.TenantID != "ten_aa" {
		t.Fatalf("item %+v found %v err %v", item, found, err)
	}
	if f.got.PrincipalRef != "usr_aa" || string(f.got.Filters.TimeWindow.From) != "2026-12-07T10:00:00Z" || string(f.got.Filters.TimeWindow.To) != "2026-12-09T10:00:00Z" {
		t.Errorf("request %+v", f.got)
	}
	if _, found, _ := candRead(f).Resolved(ctx, "ten_aa", "txn.payment:zz"); found {
		t.Error("an unlisted reference was found")
	}
}

func TestTheCandidateReaderRefusesAnotherTenantAndNoPrincipalAndSurfacesReadErrors(t *testing.T) {
	f := &fakeCandRead{}
	if _, _, err := candRead(f).Resolved(rowreader.WithPrincipal(context.Background(), "usr_aa"), "ten_bb", "txn.payment:a"); !errors.Is(err, errExplainerTenant) {
		t.Errorf("another tenant: %v", err)
	}
	if _, _, err := candRead(f).Resolved(context.Background(), "ten_aa", "txn.payment:a"); !errors.Is(err, errNoExplainerPrincipal) {
		t.Errorf("no principal: %v", err)
	}
	f.err = errors.New("boom")
	if _, _, err := candRead(f).Resolved(rowreader.WithPrincipal(context.Background(), "usr_aa"), "ten_aa", "txn.payment:a"); err == nil {
		t.Error("a read error was swallowed")
	}
}

func TestTheLocaleSourceIsThePacksFirstLocale(t *testing.T) {
	l, ok := packDefaultLocale([]byte(`{"understanding":{"locales":[{"code":"en-NG"},{"code":"yo"}]}}`))
	if !ok || l != contracts.ExplanationFactsV2LocaleEnNG {
		t.Fatalf("%q %v", l, ok)
	}
	if _, ok := packDefaultLocale([]byte(`{"understanding":{"locales":[{"code":"xx"}]}}`)); ok {
		t.Error("an unknown locale was accepted")
	}
}
