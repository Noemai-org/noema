package ownedsubject

import (
	"context"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// This file is T7 for a node whose subject is the one the principal holds (A1396; REQ-AMB-002, REQ-AMB-003, REQ-TRU-003; INV-12, INV-19; AGENT-09). The candidates are the enterprise's own
// list of what the principal holds, never a search over transactions. A resolved subject stands only when it is the one and only subject held (AUTO_RESOLVED, which Trust's Recorder appends as
// CANDIDATES_RESOLVED, A1290); every other answer is a ranking that did not resolve, and Trust treats the slot as unresolved (A1297). An unresolved slot is offered the held subjects with the
// node's own disambiguation data, and Trust asks or hands off; nothing here guesses.

// fullBP is the score of a held subject: a subject the enterprise says the principal holds matches in full. It is the ranking's own unit (basis points).
const fullBP = 10000

// heldFeature is the one feature of the ranking: that the enterprise lists the subject among the principal's own.
const heldFeature = "held"

// CandidateNode is the pack's data for one intent node: the slot, its kind and the disambiguation data (floor, most candidates, digit run) the pack gives.
type CandidateNode struct {
	Slot           string
	ResourceKind   string
	Disambiguation intake.Disambiguation
}

// CandidatesConfig is everything the adapter needs. None of it has a default.
type CandidatesConfig struct {
	TenantID string
	Holder   Holder
	Nodes    map[string]CandidateNode
}

// Candidates implements intake.Candidates and intake.ResolvedRanker for one tenant. The zero value refuses every call.
type Candidates struct {
	tenantID string
	holder   Holder
	nodes    map[string]CandidateNode
	ready    bool
}

var (
	_ intake.Candidates     = Candidates{}
	_ intake.ResolvedRanker = Candidates{}
)

var slotShape = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)

// NewCandidates builds the adapter. A missing part, a tenant off its shape, no node, a slot off its shape and a resource kind off its shape are ErrConfig. The pack's data is copied.
func NewCandidates(cfg CandidatesConfig) (Candidates, error) {
	if !tenantShape.MatchString(cfg.TenantID) || cfg.Holder == nil || len(cfg.Nodes) == 0 {
		return Candidates{}, ErrConfig
	}
	nodes := make(map[string]CandidateNode, len(cfg.Nodes))
	for id, n := range cfg.Nodes {
		if id == "" || !slotShape.MatchString(n.Slot) || !kindShape.MatchString(n.ResourceKind) {
			return Candidates{}, ErrConfig
		}
		nodes[id] = n
	}
	return Candidates{tenantID: cfg.TenantID, holder: cfg.Holder, nodes: nodes, ready: true}, nil
}

// ScopedCandidates is the T7 read for a slot that is not resolved: the subjects the principal holds.
func (c Candidates) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return c.ask(ctx, tenantID, principalID, a, false)
}

// RankResolved is the check of a slot that is resolved (A1297).
func (c Candidates) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return c.ask(ctx, tenantID, principalID, a, true)
}

func (c Candidates) ask(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent, resolved bool) (intake.TargetCandidates, error) {
	none := intake.TargetCandidates{}
	if !c.ready {
		return none, ErrConfig
	}
	if _, ok := ctx.Deadline(); !ok {
		return none, ErrNoDeadline
	}
	if !tenantShape.MatchString(tenantID) || !principalShape.MatchString(principalID) {
		return none, ErrSession
	}
	if tenantID != c.tenantID {
		return none, ErrTenant
	}
	if a.TenantID != tenantID || a.PrincipalID != principalID || a.IntentID == "" || a.Version < 1 || !corrShape.MatchString(a.CorrelationID) {
		return none, &opError{kind: ErrIntent}
	}
	node, ok := c.nodes[a.IntentNode]
	if !ok {
		return none, intake.ErrCandidatesNotNeeded
	}
	if status, present := a.View.RequiredSlots[node.Slot]; !present || (status == decide.SlotResolved) != resolved {
		return none, intake.ErrCandidatesNotNeeded
	}
	held, err := c.holder.Owned(ctx, contracts.CommonV1TenantId(tenantID), node.ResourceKind, principalID)
	if err != nil {
		return none, &opError{kind: ErrRead, cause: err}
	}
	ranked := make([]intake.RankedCandidate, 0, len(held))
	scored := make([]candidaterank.Scored, 0, len(held))
	for _, ref := range held {
		id, found := strings.CutPrefix(ref, node.ResourceKind+":")
		if !found || !refIDShape.MatchString(id) || strings.Contains(id, "..") {
			return none, &opError{kind: ErrRead}
		}
		ranked = append(ranked, intake.RankedCandidate{Candidate: decide.Candidate{ID: ref}, Score: fullBP})
		scored = append(scored, candidaterank.Scored{ID: ref, ScoreBP: fullBP, Features: candidaterank.Features{{ID: heldFeature, BP: fullBP}}})
	}
	out := intake.TargetCandidates{Disambiguation: node.Disambiguation, Ranked: ranked}
	if resolved {
		out.Resolution, out.ReferenceSlot = resolutionOf(scored, a.TargetRef), node.Slot
	}
	return out, nil
}

// resolutionOf is the ranking of the held subjects against the reference the intent holds: AUTO_RESOLVED only when that reference is the one and only subject held.
func resolutionOf(held []candidaterank.Scored, target string) *candidaterank.Resolution {
	res := candidaterank.Resolution{Ranked: held, AboveFloor: len(held), WhyNot: []candidaterank.Why{}}
	if len(held) > 0 {
		res.TopBP = fullBP
	}
	switch {
	case len(held) == 0:
		res.State = candidaterank.NoCandidates
	case len(held) == 1 && held[0].ID == target:
		res.State, res.MarginBP, res.ResolvedID, res.ResolvedRef = candidaterank.AutoResolved, fullBP, held[0].ID, held[0].ID
	case len(held) == 1:
		res.State, res.WhyNot = candidaterank.Ambiguous, []candidaterank.Why{candidaterank.MarginNotMet}
	default:
		res.State, res.SecondBP, res.WhyNot = candidaterank.Ambiguous, fullBP, []candidaterank.Why{candidaterank.TieAtTop}
	}
	return &res
}
