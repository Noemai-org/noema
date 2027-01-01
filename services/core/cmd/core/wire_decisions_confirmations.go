package main

import (
	"context"
	"errors"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"slices"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// wire_decisions_confirmations.go composes the Confirmations adapter of Trust (STM-01; A1034, A1047; REQ-TRU-009, REQ-TRU-003; INV-03, INV-12, INV-25; AGENT-16) from what the composition
// holds: each tenant's confirmation store (the Trust login of that tenant, with the Record events), the approver requirement the pack's CONFIRM rule asks of the capability the intent
// requests, and the pack's confirmation TTL ceiling as the longest a request lives. The adapter writes nothing. An approval is answered only by the confirmation route, which refuses every
// approval until the approver's AMR lists are in the pack (A1034); this adapter only reads what was answered.

// needConfirmCeiling is the fixed text of the gap that remains when the pack gives no confirmation TTL ceiling: the code holds no default expiry.
const needConfirmCeiling = "the pack's confirmation TTL ceiling"

// needPlannerPort is the fixed text of the gap when the Planner the plan hash is asked of is not built.
const needPlannerPort = "the Planner"

var errConfirmPolicy = errors.New("cmd/core: the confirmation policy needs the verified pack and its confirmation TTL ceiling")

// packConfirmationPolicy is trustport.ConfirmationPolicy over the pack's CONFIRM rules.
type packConfirmationPolicy struct {
	requirements map[string]string
	stepUp       map[string][]string // the actor kinds each capability's CONFIRM rule requires STEP_UP of (A1557); the real pack names none
	ttl          time.Duration
	// governed is the terms of the approval of each governed write the pack gives packet texts for (A1337); empty when the pack pins no packet labels or governs no write.
	governed map[string]trustport.ConfirmationTerms
	// confirmed is the packet of each write that is not governed and that a CONFIRM rule asks about, from the pack's own texts (A1967); a capability with none keeps a request with no packet.
	confirmed map[string]*intake.PacketTerms
}

var _ trustport.ConfirmationPolicy = packConfirmationPolicy{}
var _ trustport.GovernedConfirmationPolicy = packConfirmationPolicy{}

// newPackConfirmationPolicy reads the approver requirement of each capability from the pack. A nil pack and a ceiling that is not positive are an error: there is no default expiry.
func newPackConfirmationPolicy(p *trustpack.Pack, ceiling time.Duration) (packConfirmationPolicy, error) {
	if p == nil || ceiling <= 0 {
		return packConfirmationPolicy{}, errConfirmPolicy
	}
	reqs, err := p.ConfirmationRequirements()
	if err != nil {
		return packConfirmationPolicy{}, err
	}
	stepUp, err := p.StepUpActorKinds()
	if err != nil {
		return packConfirmationPolicy{}, err
	}
	governed, err := governedTerms(p, ceiling)
	if err != nil {
		return packConfirmationPolicy{}, err
	}
	confirmed, err := confirmedPackets(p, reqs)
	if err != nil {
		return packConfirmationPolicy{}, err
	}
	return packConfirmationPolicy{requirements: reqs, stepUp: stepUp, ttl: ceiling, governed: governed, confirmed: confirmed}, nil
}

// GovernedTerms is the terms of the approval of the governed write the stored intent asks for (A1337): the approver requirement, the expiry and the packet texts the pack gives that capability. A
// capability the pack gives none for has no terms (Required false), and the evaluation then ends in an error: no approval is asked for a packet nobody can build.
func (c packConfirmationPolicy) GovernedTerms(ctx context.Context, a intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	if err := ctx.Err(); err != nil {
		return trustport.ConfirmationTerms{}, err
	}
	terms := c.governed[a.RequestedCapability]
	if terms.Required { // BEN-39 P8 (A1557): a governed write's approval carries its capability's STEP_UP kinds too, so the step-up rule fails closed on both paths
		terms.StepUpKinds = slices.Clone(c.stepUp[a.RequestedCapability])
	}
	return terms, nil
}

// Terms is the requirement of the capability the stored intent asks for (A370). A capability with no CONFIRM rule, and an intent that asks for none, are not asked for a confirmation.
func (c packConfirmationPolicy) Terms(ctx context.Context, a intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	if err := ctx.Err(); err != nil {
		return trustport.ConfirmationTerms{}, err
	}
	req, ok := c.requirements[a.RequestedCapability]
	if !ok || a.RequestedCapability == "" {
		return trustport.ConfirmationTerms{}, nil
	}
	terms := trustport.ConfirmationTerms{Required: true, Requirement: req, ExpiresIn: c.ttl, StepUpKinds: slices.Clone(c.stepUp[a.RequestedCapability]), Packet: c.confirmed[a.RequestedCapability]}
	// A1597, A1598: a CONFIRM rule on a write that moves no money still asks for the requirement of its own rule (SELF stays SELF), and its request carries the pack's non-monetary packet, so the answer
	// rests on a stored packet as the database requires (0071). Any other capability keeps a request with no packet, byte for byte as before.
	if g, ok := c.governed[a.RequestedCapability]; ok && g.Packet != nil && g.Packet.NonMonetary {
		terms.Packet = g.Packet
	}
	return terms, nil
}

// latestReader is the one read of a tenant's confirmation store that the adapter uses.
type latestReader interface {
	Latest(ctx context.Context, tenantID, principalID, intentID string, version int) (trustpg2.RequestRecord, bool, error)
}

// confirmationStore is trustport.ConfirmationStore over the per-tenant stores. A tenant with no store is an error, never an empty answer (INV-12).
type confirmationStore struct{ byTenant map[string]latestReader }

var _ trustport.ConfirmationStore = confirmationStore{}

var errConfirmStore = errors.New("cmd/core: the confirmation store of the tenant cannot be read")

func (s confirmationStore) Latest(ctx context.Context, tenantID, principalID, intentID string, version int) (trustport.StoredRequest, bool, error) {
	r, ok := s.byTenant[tenantID]
	if !ok || isNilValue(r) {
		return trustport.StoredRequest{}, false, errConfirmStore
	}
	rec, found, err := r.Latest(ctx, tenantID, principalID, intentID, version)
	if err != nil {
		return trustport.StoredRequest{}, false, err
	}
	if !found {
		return trustport.StoredRequest{}, false, nil
	}
	out := trustport.StoredRequest{Request: rec.Request, Signed: rec.Signed}
	if rec.Answer != nil {
		out.Answer = &trustport.StoredAnswer{EventID: rec.Answer.EventID, Event: rec.Answer.Event}
	}
	return out, true, nil
}

// decisionConfirmations builds the adapter when the stores, the Planner, the pack and the ceiling are all present, and names what is missing otherwise. It never builds part of it.
func decisionConfirmations(in decisionInputs, stores map[string]*trustpg2.Requests, planner intake.Planner) (intake.Confirmations, []string, error) {
	var missing []string
	if len(stores) == 0 {
		missing = append(missing, needRequestRead)
	}
	if in.Pack == nil {
		missing = append(missing, needPack)
	}
	if in.ConfirmationTTLCeiling <= 0 {
		missing = append(missing, needConfirmCeiling)
	}
	if absent(planner) {
		missing = append(missing, needPlannerPort)
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	policy, err := newPackConfirmationPolicy(in.Pack, in.ConfirmationTTLCeiling)
	if err != nil {
		return nil, nil, err
	}
	by := make(map[string]latestReader, len(stores))
	for tenant, st := range stores {
		if st != nil {
			by[tenant] = st
		}
	}
	src, err := decisionStanding(in)
	if err != nil {
		return nil, nil, err
	}
	path, err := trustport.NewConfirmationPath(trustport.ConfirmationDeps{Policy: policy, Store: confirmationStore{byTenant: by}, Planner: planner, Clock: in.Clock, Standing: src})
	if err != nil {
		return nil, nil, err
	}
	return routeGuardedConfirmations{inner: path, routeBuildable: confirmationRouteBuildable(in.Env)}, nil, nil // A2136: no route, no confirmation asked for
}

// decisionStanding is the standing source of the grant path (A1787): the same router the route has, over the same Trust logins and the same bound. Without the bound or the logins it is nil, and the path
// then refuses every approval (fail closed), so a missing setting never lets an approval become a grant.
func decisionStanding(in decisionInputs) (confirm.StandingSource, error) {
	if in.Env.Getenv(EnvConfirmationTimeout) == "" {
		return nil, nil
	}
	timeout, err := recorderSettingMS(in.Env, EnvConfirmationTimeout)
	if err != nil {
		return nil, err
	}
	router, _, err := composeStanding(in.Env, in.RequestPools, timeout)
	if err != nil || router == nil {
		return nil, err
	}
	return router, nil
}
