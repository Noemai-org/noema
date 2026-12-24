package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_clarifications.go gives the composed Trust what it records a CLARIFY with (AMB-02; A803, A814, A1290; REQ-AMB-004, REQ-AMB-006; INV-12, INV-16, INV-21, EC-E16): the rounds and the
// set versions from the tenant's own Record login, the question's lifetime from the tenant's verified pack limits, and an id for each candidate set, so the question and the ranking the same
// transaction records name one set. Everything here fails closed: a fact that cannot be got ends the evaluation in UNKNOWN and nothing is recorded.

var (
	errClarificationsConfig = errors.New("cmd/core: the clarification facts need the Record logins, an id source and a Trust service with its Candidates")
	errNoLifetime           = errors.New("cmd/core: the tenant's packs state no single clarification lifetime")
	errSetID                = errors.New("cmd/core: a candidate set id cannot be made")
)

// clarificationsIn is what composeClarifications is made of. Router is nil without pack sets, and then the one verified pack answers for every tenant.
type clarificationsIn struct {
	Records  reconstruct.TenantDBs
	Verified packload.Pack
	Router   *packRouter
	IDs      chain.IDSource
	Logger   *slog.Logger
}

// composeClarifications sets the service's ClarificationFacts and names each candidate set the service is given without an id. A missing part is a start-up error, never a service that returns
// a CLARIFY it does not record.
func composeClarifications(in clarificationsIn, svc *intake.Service) error {
	if in.Records == nil || in.IDs == nil || svc == nil || isNilValue(svc.Ports.Candidates) {
		return errClarificationsConfig
	}
	svc.Clarifications = trustport.NewClarifyHistory(trustport.ClarifyHistoryConfig{
		Reads: func(tenantID string) chain.Queryer {
			db, err := in.Records.For(tenantID)
			if err != nil {
				return nil
			}
			q, _ := db.(chain.Queryer)
			return q
		},
		Expiry: questionLifetimes(in),
	})
	svc.Ports.Candidates = namedSets{base: svc.Ports.Candidates, ids: in.IDs}
	return nil
}

// questionLifetimes is how long a question of each tenant stays open.
func questionLifetimes(in clarificationsIn) func(context.Context, string) (time.Duration, error) {
	return lifetimes(in, lifetimeOf)
}

// lifetimes reads, once at the start, one lifetime of each tenant (the question's or its options'). Without pack sets it is the one verified pack's. With them it is what every pack of the tenant's set
// that Trust can decode states: two packs that differ, or one that states none, leave the tenant with none, and the start says so. A tenant with no set is never served another's (A1161).
func lifetimes(in clarificationsIn, of func(packload.Pack) (time.Duration, error)) func(context.Context, string) (time.Duration, error) {
	if in.Router == nil {
		life, err := of(in.Verified)
		warnNoLifetime(in.Logger, err)
		return func(context.Context, string) (time.Duration, error) { return life, err }
	}
	byTenant := map[string]time.Duration{}
	for tenant, routes := range in.Router.tenants {
		life, err := agreedLifetime(routes, of)
		if warnNoLifetime(in.Logger, err); err == nil {
			byTenant[tenant] = life
		}
	}
	return func(_ context.Context, tenantID string) (time.Duration, error) {
		if life, ok := byTenant[tenantID]; ok {
			return life, nil
		}
		return 0, errNoLifetime
	}
}

// agreedLifetime is the one lifetime that every pack of a tenant's set states. A pack trustpack cannot decode has no Trust port that answers for it, so it asks no question and is not read here.
func agreedLifetime(routes tenantRoutes, of func(packload.Pack) (time.Duration, error)) (time.Duration, error) {
	var agreed time.Duration
	for _, rp := range routes.packs {
		if rp.Pack == nil {
			continue
		}
		life, err := of(packload.Pack{Pack: rp.Pack.PackBytes(), Limits: rp.Pack.LimitsFiles()})
		if err != nil {
			return 0, err
		}
		if agreed != 0 && life != agreed {
			return 0, errNoLifetime
		}
		agreed = life
	}
	if agreed == 0 {
		return 0, errNoLifetime
	}
	return agreed, nil
}

// lifetimeOf reads `clarification_expiry_ms` of the pack's trust limits (A803 item 1); no number is held here (AGENT-16).
func lifetimeOf(v packload.Pack) (time.Duration, error) {
	return intake.LimitsExpiry{Limits: func(context.Context, string) (intake.ExpiryLimits, error) {
		limits, _, err := trustLimitsOf(v)
		return limits, err
	}}.Expiry(context.Background(), "")
}

func warnNoLifetime(l *slog.Logger, err error) {
	if err != nil && l != nil {
		l.Warn("a tenant's packs state no single clarification lifetime: a question of that tenant is answered UNKNOWN and not recorded")
	}
}

// namedSets gives the candidate set of a ranking an id when its read gave none, so the question can name the set the Writer records with it (A803 item 2, A1290). It changes nothing else, and
// adds no ranking to a port that cannot rank a resolved reference.
type namedSets struct {
	base intake.Candidates
	ids  chain.IDSource
}

var (
	_ intake.Candidates     = namedSets{}
	_ intake.ResolvedRanker = namedSets{}
)

func (n namedSets) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	tc, err := n.base.ScopedCandidates(ctx, tenantID, principalID, a)
	return n.name(tc, err)
}

func (n namedSets) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	rr, ok := n.base.(intake.ResolvedRanker)
	if !ok {
		return intake.TargetCandidates{}, intake.ErrCandidatesNotNeeded
	}
	tc, err := rr.RankResolved(ctx, tenantID, principalID, a)
	return n.name(tc, err)
}

func (n namedSets) name(tc intake.TargetCandidates, err error) (intake.TargetCandidates, error) {
	if err != nil || tc.Resolution == nil || tc.SetID != "" {
		return tc, err
	}
	id, err := n.ids.ID("cns")
	if err != nil {
		return intake.TargetCandidates{}, errSetID
	}
	tc.SetID = id
	return tc, nil
}

// packRoutes is the router of the tenants' pack sets, nil without one. It is the Trust ports' own, so a tenant whose set answers T4 to T6 is never given the single pack's lifetime.
func (w trustWired) packRoutes() *packRouter {
	if w.Routed == nil {
		return nil
	}
	return w.Routed.router
}
