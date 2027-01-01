package main

// The explainer's candidate reader (A1175; EXP-01; REQ-EXP-002, REQ-CTX-006; INV-11, INV-12, INV-14, AGENT-16): the candidate item of the resolved transaction comes from the same
// principal-scoped candidates read the Candidates and Ownership adapters use. It asks as the caller's tenant and principal under the decision's correlation id (the scope the facts source
// puts on the context), over every time up to now, and takes the candidate whose resource is the subject. The read gives the newest candidates only, so an older subject is not found and
// its facts are unknowns. Every field name, role and kind is the pack's; the core names none.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/evidence/partymatch"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

var (
	errCandidateScope  = errors.New("cmd/core: the candidate read has no scope for this tenant")
	errCandidateTenant = errors.New("cmd/core: the candidates read answered for another tenant")
)

// candidateAdapter implements factsource.CandidateReader over the candidates read.
type candidateAdapter struct {
	read interface {
		Read(context.Context, contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error)
	}
	fields      candidatefields.Table
	kind, label string
	now         func() time.Time
}

var _ factsource.CandidateReader = candidateAdapter{}

func (a candidateAdapter) Resolved(ctx context.Context, tenantID string, ref contracts.CommonV1ResourceRef) (factsource.CandidateItem, bool, error) {
	scope, ok := factsource.ScopeFrom(ctx)
	if !ok || scope.TenantID != tenantID {
		return factsource.CandidateItem{}, false, errCandidateScope
	}
	key, ok := a.fields.Key(sourceread.RoleOccurredAt)
	if !ok {
		return factsource.CandidateItem{}, false, errCandidateScope
	}
	at := a.now().UTC()
	window, err := json.Marshal(struct {
		Kind string `json:"kind"`
		From string `json:"from"`
		To   string `json:"to"`
	}{"WINDOW", time.Unix(0, 0).UTC().Format(time.RFC3339Nano), at.Format(time.RFC3339Nano)})
	if err != nil {
		return factsource.CandidateItem{}, false, err
	}
	req := contracts.CandidatesRequestV2{
		SchemaVersion: "2.0", TenantId: contracts.CommonV1TenantId(scope.TenantID), CorrelationId: contracts.CommonV1CorrelationId(scope.CorrelationID),
		PrincipalRef: contracts.CommonV1PrincipalId(scope.PrincipalID), ResourceKind: a.kind,
		Filters: map[string]contracts.CandidatesRequestV2Filter{key: contracts.CandidatesRequestV2Filter(window)},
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

// explainerCandidates builds the adapter over the stand-in source the Candidates and Ownership adapters read (A935), or nothing when the source, the read bound, the pack's candidate data or
// its party matcher is not there (a named gap). A setting that is given and invalid is an error that names it.
func explainerCandidates(env Env, clk clock.Clock, v packload.Pack, pack []byte) (factsource.CandidateReader, error) {
	srcs, missing, err := standInReads(env, clk)
	if err != nil {
		return nil, err
	}
	bound, given, err := givenSetting(env, EnvReadTimeoutMS, recorderSettingMS)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 || len(srcs) == 0 || !given || len(v.RecipientMatcher) == 0 || env.Getenv == nil || env.Getenv(EnvExplainerSourceLabel) == "" {
		return nil, nil
	}
	data, err := candidateDataFrom(pack)
	if err != nil {
		return nil, inputsFail("the pack's candidate data cannot be used", err)
	}
	fields, err := candidatefields.Parse(pack)
	if err != nil {
		return nil, inputsFail("the pack's candidate fields cannot be used", err)
	}
	matcher, err := partymatch.Load(v.RecipientMatcher)
	if err != nil {
		return nil, inputsFail("the pack's party matcher cannot be used", err)
	}
	reads := readsByTenant{} // one read per served tenant (A1402): a request of a tenant goes to that tenant's read and to no other (INV-11)
	for _, src := range srcs {
		if src == nil || src.Client == nil {
			return nil, nil
		}
		reader, err := candidates_api.New(candidates_api.Config{Source: src.CandidateSearch(), SourceID: candidateSourceID(env, data.resourceKind), Matcher: matcher, ReadTimeout: bound, ResourceKind: data.resourceKind, Fields: fields})
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the explainer's candidates read cannot be built")
		}
		reads[src.TenantID] = scopedRead{tenant: src.TenantID, reader: reader}
	}
	return candidateAdapter{read: reads, fields: fields, kind: data.resourceKind, label: env.Getenv(EnvExplainerSourceLabel), now: clk.Now}, nil
}
