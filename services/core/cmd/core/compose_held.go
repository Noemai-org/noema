package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_held.go is what the composition adds for a node whose subject is the one the session's principal holds (GW1, A1396; REQ-TRU-002, REQ-TRU-003, REQ-AMB-003; INV-12, INV-14, INV-19;
// AGENT-09). The pack says which slot and which kind (`resolution: principal_held`); this file names neither. The enterprise's own list of what the principal holds is read through the same
// connector as the effects, with the read credential, for the session's tenant only.

// ownedSource is the connector's list of the subjects of a kind a principal holds (effectsource.Connector implements it).
type ownedSource interface {
	Owned(ctx context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error)
}

var errNoHeldSource = errors.New("cmd/core: there is no read of what a principal holds")

// heldLister is the Interpreter's list of what a principal holds.
type heldLister struct{ src ownedSource }

func (h heldLister) Held(ctx context.Context, tenantID, principalID, kind string) ([]string, error) {
	if isNilValue(h.src) {
		return nil, errNoHeldSource
	}
	return h.src.Owned(ctx, contracts.CommonV1TenantId(tenantID), kind, principalID)
}

// tenantOwnership answers T8 with the Ownership of the session's tenant. A tenant with none is refused, never answered by another's.
type tenantOwnership map[string]intake.Ownership

var _ intake.Ownership = tenantOwnership(nil)

var errNoHeldOwnershipForTenant = errors.New("cmd/core: no ownership is configured for this tenant")

func (t tenantOwnership) OwnsTarget(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (bool, error) {
	o, ok := t[tenantID]
	if !ok || isNilValue(o) {
		return false, errNoHeldOwnershipForTenant
	}
	return o.OwnsTarget(ctx, tenantID, principalID, a)
}

// heldRanker is the held list's T7: both reads, for one tenant (ownedsubject.Candidates implements it).
type heldRanker interface {
	intake.Candidates
	intake.ResolvedRanker
}

// routedCandidates asks the held list of the session's tenant first. A node it does not cover (ErrCandidatesNotNeeded) is left to the process's own Candidates, which is unchanged; any other
// error from the held list is the answer, never a reason to ask another source.
type routedCandidates struct {
	base intake.Candidates
	held map[string]heldRanker
}

var (
	_ intake.Candidates     = routedCandidates{}
	_ intake.ResolvedRanker = routedCandidates{}
)

func (r routedCandidates) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	if h, ok := r.held[tenantID]; ok && !isNilValue(h) {
		tc, err := h.ScopedCandidates(ctx, tenantID, principalID, a)
		if !errors.Is(err, intake.ErrCandidatesNotNeeded) {
			return tc, err
		}
	}
	if isNilValue(r.base) {
		return intake.TargetCandidates{}, errReadTenant
	}
	return r.base.ScopedCandidates(ctx, tenantID, principalID, a)
}

func (r routedCandidates) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	if h, ok := r.held[tenantID]; ok && !isNilValue(h) {
		tc, err := h.RankResolved(ctx, tenantID, principalID, a)
		if !errors.Is(err, intake.ErrCandidatesNotNeeded) {
			return tc, err
		}
	}
	rr, ok := r.base.(intake.ResolvedRanker)
	if !ok {
		return intake.TargetCandidates{}, intake.ErrCandidatesNotNeeded
	}
	return rr.RankResolved(ctx, tenantID, principalID, a)
}
