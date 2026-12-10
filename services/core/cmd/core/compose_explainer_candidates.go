package main

// compose_explainer_candidates.go: the explainer's two seams that no merged code supplied (A1047; REQ-EXP-005, REQ-CTX-006; INV-11, INV-12, INV-14, AGENT-16).
//
// The candidate reader gives the item of the resolved transaction through the same principal-scoped candidates read the Candidates adapter uses (candidates_api over the stand-in
// client). The read finds by time window, so the item is the one whose resource reference is the resolved one inside the window [now - lookback, now]; the lookback is a required setting
// with no default in code. The principal is the authenticated session's, carried on the context by the facts source. No match is found=false, never a guess.
//
// The locale source gives the conversation's admitted locale; nothing records one yet, so it gives the pack's default locale, which is the one the ruling names as the fall-back.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/evidence/recipientmatch"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// EnvExplainerLookbackHours is how far back the candidate reader searches for the resolved transaction. No default in code; the bench value is SYNTHETIC.
const EnvExplainerLookbackHours = "NOEMA_EXPLAINER_LOOKBACK_HOURS"

var (
	errNoExplainerPrincipal = errors.New("cmd/core: the explainer's candidate read has no principal")
	errExplainerTenant      = errors.New("cmd/core: the explainer's candidate read does not serve this tenant")
)

type candidateRead interface {
	Read(ctx context.Context, req contracts.CandidatesRequestV1) (contracts.CandidatesResponseV2, error)
}

// resolvedCandidates is factsource.CandidateReader over the candidates read of one tenant.
type resolvedCandidates struct {
	tenant       string
	read         candidateRead
	resourceKind string
	label        string
	lookback     time.Duration
	clk          clock.Clock
	ids          chain.IDSource
}

var _ factsource.CandidateReader = resolvedCandidates{}

func (r resolvedCandidates) Resolved(ctx context.Context, tenantID string, ref contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	if tenantID != r.tenant {
		return factsource.CandidateItem{}, false, errExplainerTenant
	}
	principal, ok := rowreader.PrincipalFrom(ctx)
	if !ok {
		return factsource.CandidateItem{}, false, errNoExplainerPrincipal
	}
	corr, err := r.ids.ID("corr")
	if err != nil {
		return factsource.CandidateItem{}, false, err
	}
	now := r.clk.Now().UTC()
	req := contracts.CandidatesRequestV1{SchemaVersion: "1.0", TenantId: contracts.CommonV1TenantId(tenantID), CorrelationId: contracts.CommonV1CorrelationId(corr),
		PrincipalRef: contracts.CommonV1PrincipalId(principal), ResourceKind: r.resourceKind}
	req.Filters.TimeWindow.From = contracts.CommonV1Timestamp(now.Add(-r.lookback).Format("2006-01-02T15:04:05Z"))
	req.Filters.TimeWindow.To = contracts.CommonV1Timestamp(now.Format("2006-01-02T15:04:05Z"))
	resp, err := r.read.Read(ctx, req)
	if err != nil {
		return factsource.CandidateItem{}, false, err
	}
	for _, c := range resp.Candidates {
		if c.ResourceRef == ref {
			return factsource.CandidateItem{TenantID: tenantID, Candidate: c, Status: contracts.EnumsV1FactStatusKNOWN, ReadAt: now, SourceLabel: r.label}, true, nil
		}
	}
	return factsource.CandidateItem{}, false, nil
}

// packLocales gives the pack's default locale for every conversation.
type packLocales struct {
	locale contracts.ExplanationFactsV2Locale
}

var _ rowreader.Locales = packLocales{}

func (l packLocales) Locale(context.Context, explanation.Subject, string) (contracts.ExplanationFactsV2Locale, error) {
	return l.locale, nil
}

// packDefaultLocale is the first locale the pack lists: the pack names no default, so this is the reading that applies until a rule for the conversation's locale is ruled.
func packDefaultLocale(pack []byte) (contracts.ExplanationFactsV2Locale, bool) {
	var doc struct {
		Understanding struct {
			Locales []struct {
				Code string `json:"code"`
			} `json:"locales"`
		} `json:"understanding"`
	}
	if json.Unmarshal(pack, &doc) != nil || len(doc.Understanding.Locales) == 0 {
		return "", false
	}
	l := contracts.ExplanationFactsV2Locale(doc.Understanding.Locales[0].Code)
	switch l {
	case contracts.ExplanationFactsV2LocaleEnNG, contracts.ExplanationFactsV2LocalePcm, contracts.ExplanationFactsV2LocaleYo, contracts.ExplanationFactsV2LocaleHa, contracts.ExplanationFactsV2LocaleIg:
		return l, true
	}
	return "", false
}

// completeExplainerSeams fills the candidate reader and the locale source that were not given, from the settings and the verified pack. Absent inputs leave the seam nil (a named gap).
func completeExplainerSeams(env Env, clk clock.Clock, ids chain.IDSource, pack []byte, verified VerifiedSource, s explainerSeams) (explainerSeams, error) {
	if len(pack) == 0 {
		return s, nil
	}
	if s.Locales == nil {
		if l, ok := packDefaultLocale(pack); ok {
			s.Locales = packLocales{locale: l}
		}
	}
	if s.Candidates != nil || verified == nil || ids == nil {
		return s, nil
	}
	lookRaw, bound := env.Getenv(EnvExplainerLookbackHours), env.Getenv(EnvReadTimeoutMS)
	if lookRaw == "" || bound == "" || env.Getenv(EnvExplainerSourceLabel) == "" {
		return s, nil
	}
	src, gaps, err := standInRead(env, clk)
	if err != nil {
		return s, err
	}
	if src == nil || len(gaps) > 0 {
		return s, nil
	}
	v, err := verified(env)
	if err != nil || len(v.RecipientMatcher) == 0 {
		return s, nil
	}
	hours, err := strconv.Atoi(lookRaw)
	if err != nil || hours < 1 {
		return s, errors.New("cmd/core: " + EnvExplainerLookbackHours + " must be a positive whole number of hours")
	}
	timeout, err := recorderSettingMS(env, EnvReadTimeoutMS)
	if err != nil {
		return s, err
	}
	data, err := candidateDataFrom(pack)
	if err != nil {
		return s, errors.New("cmd/core: the pack's candidate data cannot be used")
	}
	matcher, err := recipientmatch.Load(v.RecipientMatcher)
	if err != nil {
		return s, errors.New("cmd/core: the pack's recipient matcher cannot be used")
	}
	reader, err := candidates_api.New(candidates_api.Config{Source: src.Client.Candidates(), Matcher: matcher, ReadTimeout: timeout, ResourceKind: data.resourceKind})
	if err != nil {
		return s, errors.New("cmd/core: the explainer's candidates read cannot be built")
	}
	s.Candidates = resolvedCandidates{tenant: src.TenantID, read: reader, resourceKind: data.resourceKind, label: env.Getenv(EnvExplainerSourceLabel),
		lookback: time.Duration(hours) * time.Hour, clk: clk, ids: ids}
	return s, nil
}
