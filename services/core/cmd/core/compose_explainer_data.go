package main

// What the explainer reads from an enterprise read and from the admitted intent (A1046, A1047, relayed from the Founder and not yet committed; EXP-01; REQ-EXP-002, REQ-CTX-006; INV-11,
// INV-14, AGENT-16): the candidates come from the principal-scoped candidates read, the locale from the locales the admitted intent detected with the pack's first declared locale as the
// fallback. The templates are compose_explainer_templates.go's. The core names no locale.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/evidence/recipientmatch"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// firstLocaleOfPack is the first locale the pack declares for the conversation (its understanding half's list): the pack's default, the fallback of the locale choice (A1046). A pack that
// declares none gives none, and the explainer is not built.
func firstLocaleOfPack(pack []byte) (string, bool) {
	var doc struct {
		Understanding struct {
			Locales []struct {
				Code string `json:"code"`
			} `json:"locales"`
		} `json:"understanding"`
	}
	if json.Unmarshal(pack, &doc) != nil || len(doc.Understanding.Locales) == 0 || doc.Understanding.Locales[0].Code == "" {
		return "", false
	}
	return doc.Understanding.Locales[0].Code, true
}

// packLocales is the locale of the conversation an explanation answers: the first locale the admitted intent detected that the pack has templates for, otherwise the pack's default.
type packLocales struct {
	supported []string
	fallback  string
}

func (p packLocales) Locale(_ context.Context, _ explanation.Subject, detected []string) (contracts.ExplanationFactsV2Locale, error) {
	for _, d := range detected {
		if slices.Contains(p.supported, d) {
			return contracts.ExplanationFactsV2Locale(d), nil
		}
	}
	return contracts.ExplanationFactsV2Locale(p.fallback), nil
}

// candidateAdapter is the explainer's candidate reader over the principal-scoped candidates read (REQ-CTX-006): it asks for the caller's tenant, principal and correlation, over every
// time up to now, and takes the candidate whose resource is the subject. The read gives the newest candidates only, so an older subject is not found, and then the facts are unknowns.
type candidateAdapter struct {
	read interface {
		Read(context.Context, contracts.CandidatesRequestV1) (contracts.CandidatesResponseV2, error)
	}
	kind, label string
	now         func() time.Time
}

var errCandidateTenant = errors.New("cmd/core: the candidates read answered for another tenant")

func (a candidateAdapter) Resolved(ctx context.Context, scope factsource.Scope, ref contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	at := a.now().UTC()
	req := contracts.CandidatesRequestV1{
		SchemaVersion: "1.0", TenantId: contracts.CommonV1TenantId(scope.TenantID), CorrelationId: contracts.CommonV1CorrelationId(scope.CorrelationID),
		PrincipalRef: contracts.CommonV1PrincipalId(scope.PrincipalID), ResourceKind: a.kind,
		Filters: contracts.CandidatesRequestV1Filters{TimeWindow: contracts.CandidatesRequestV1FiltersTimeWindow{
			From: contracts.CommonV1Timestamp(time.Unix(0, 0).UTC().Format(time.RFC3339Nano)), To: contracts.CommonV1Timestamp(at.Format(time.RFC3339Nano))}},
	}
	resp, err := a.read.Read(ctx, req)
	if err != nil {
		return factsource.CandidateItem{}, false, err
	}
	if string(resp.TenantId) != scope.TenantID {
		return factsource.CandidateItem{}, false, errCandidateTenant
	}
	for _, c := range resp.Candidates {
		if c.ResourceRef == ref {
			return factsource.CandidateItem{TenantID: string(resp.TenantId), Candidate: c, Status: contracts.EnumsV1FactStatusKNOWN, ReadAt: at, SourceLabel: a.label}, true, nil
		}
	}
	return factsource.CandidateItem{}, false, nil
}

// explainerCandidates builds the candidate adapter over the same stand-in source the Candidates and Ownership adapters read (A935), or nothing when the source, the read bound, the pack's
// candidate data or its recipient matcher is not there (a named gap). A setting that is given and invalid is an error that names it.
func explainerCandidates(env Env, clk clock.Clock, v packload.Pack, pack []byte) (factsource.CandidateReader, error) {
	src, missing, err := standInRead(env, clk)
	if err != nil {
		return nil, err
	}
	bound, given, err := givenSetting(env, EnvReadTimeoutMS, recorderSettingMS)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 || src == nil || src.Client == nil || !given || len(v.RecipientMatcher) == 0 || env.Getenv == nil || env.Getenv(EnvExplainerSourceLabel) == "" {
		return nil, nil
	}
	data, err := candidateDataFrom(pack)
	if err != nil {
		return nil, inputsFail("the pack's candidate data cannot be used", err)
	}
	matcher, err := recipientmatch.Load(v.RecipientMatcher)
	if err != nil {
		return nil, inputsFail("the pack's recipient matcher cannot be used", err)
	}
	reader, err := candidates_api.New(candidates_api.Config{Source: src.Client.Candidates(), Matcher: matcher, ReadTimeout: bound, ResourceKind: data.resourceKind})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the explainer's candidates read cannot be built")
	}
	return candidateAdapter{read: scopedRead{tenant: src.TenantID, reader: reader}, kind: data.resourceKind, label: env.Getenv(EnvExplainerSourceLabel), now: clk.Now}, nil
}

// explainerLocales is the locale source over the loaded templates and the pack: the locales that have templates, and the pack's first declared locale as the default. It is nothing when
// the pack declares no locale or that locale has no templates: a default that could not be rendered is not a default.
func explainerLocales(t explanation.Templates, pack []byte) rowreader.Locales {
	fallback, ok := firstLocaleOfPack(pack)
	if !ok || !slices.Contains(t.Locales(), fallback) {
		return nil
	}
	return packLocales{supported: t.Locales(), fallback: fallback}
}
