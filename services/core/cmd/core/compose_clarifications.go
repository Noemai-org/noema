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
// set versions from the tenant's own Record login, the question's lifetime from the verified limits of the pack that declares the intent (A1972), and an id for each candidate set, so the question and the ranking the same
// transaction records name one set. Everything here fails closed: a fact that cannot be got ends the evaluation in UNKNOWN and nothing is recorded.

var (
	errClarificationsConfig = errors.New("cmd/core: the clarification facts need the Record logins, an id source and a Trust service with its Candidates")
	errNoLifetime           = errors.New("cmd/core: no pack of the tenant states a clarification lifetime for the question")
	errSetID                = errors.New("cmd/core: a candidate set id cannot be made")
)

// clarificationsIn is what composeClarifications is made of. Router is nil without pack sets, and then the one verified pack answers for every tenant.
type clarificationsIn struct {
	Records  reconstruct.TenantDBs
	Verified packload.Pack
	Router   *packRouter
	IDs      chain.IDSource
	Logger   *slog.Logger
	// Questions is what the tenants' packs can ask a person (A1971). Nil leaves Trust asking only about candidates; the process always gives it.
	Questions intake.PackQuestions
}

// composeClarifications sets the service's ClarificationFacts and names each candidate set the service is given without an id. A missing part is a start-up error, never a service that returns
// a CLARIFY it does not record.
func composeClarifications(in clarificationsIn, svc *intake.Service) error {
	if in.Records == nil || in.IDs == nil || svc == nil || isNilValue(svc.Ports.Candidates) {
		return errClarificationsConfig
	}
	history := trustport.NewClarifyHistory(trustport.ClarifyHistoryConfig{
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
	svc.Clarifications, svc.Choices = history, history // the same Record says what was asked and what the person chose (A1969)
	svc.Questions = in.Questions
	svc.Ports.Candidates = namedSets{base: svc.Ports.Candidates, ids: in.IDs}
	return nil
}

// questionLifetimes is how long a question stays open.
func questionLifetimes(in clarificationsIn) lifetimeFor {
	return lifetimes(in, lifetimeOf)
}

// lifetimeFor is one lifetime (a question's or its options') by tenant and intent node.
type lifetimeFor func(ctx context.Context, tenantID, intentNode string) (time.Duration, error)

// tenantLifetimes is what the packs of one tenant's set state: by pack, and the shortest of them, which answers for an intent no pack is known to declare. shortest is zero when a pack states
// none, as nothing then bounds that question.
type tenantLifetimes struct {
	byRef    map[string]time.Duration
	shortest time.Duration
}

// lifetimes reads one lifetime once, at the start. Without pack sets it is the one verified pack's. With them it is what the pack that declares the question's intent states and, when no pack is
// known for the intent, the shortest any pack of the tenant's set states (A1972). A tenant with no set is never served another's (A1161).
func lifetimes(in clarificationsIn, of func(packload.Pack) (time.Duration, error)) lifetimeFor {
	if in.Router == nil {
		life, err := of(in.Verified)
		warnNoLifetime(in.Logger, err != nil)
		return func(context.Context, string, string) (time.Duration, error) { return life, err }
	}
	byTenant := map[string]tenantLifetimes{}
	for tenant, routes := range in.Router.tenants {
		byTenant[tenant] = statedLifetimes(routes, of)
		warnNoLifetime(in.Logger, byTenant[tenant].shortest == 0)
	}
	return func(_ context.Context, tenantID, intentNode string) (time.Duration, error) {
		stated := byTenant[tenantID]
		life := stated.shortest
		if ref, declared := in.Router.tenants[tenantID].nodes[intentNode]; declared {
			life = stated.byRef[ref]
		}
		if life <= 0 {
			return 0, errNoLifetime
		}
		return life, nil
	}
}

// statedLifetimes reads each pack of a tenant's set. A pack trustpack cannot decode has no Trust port that answers for it, so it asks no question: it has no lifetime and shortens no other's.
func statedLifetimes(routes tenantRoutes, of func(packload.Pack) (time.Duration, error)) tenantLifetimes {
	out, unstated := tenantLifetimes{byRef: map[string]time.Duration{}}, false
	for ref, rp := range routes.packs {
		if rp.Pack == nil {
			continue
		}
		life, err := of(packload.Pack{Pack: rp.Pack.PackBytes(), Limits: rp.Pack.LimitsFiles()})
		if err != nil {
			unstated = true
			continue
		}
		out.byRef[ref] = life
		if out.shortest == 0 || life < out.shortest {
			out.shortest = life
		}
	}
	if unstated {
		out.shortest = 0
	}
	return out
}

// lifetimeOf reads `clarification_expiry_ms` of the pack's trust limits (A803 item 1); no number is held here (AGENT-16).
func lifetimeOf(v packload.Pack) (time.Duration, error) {
	return intake.LimitsExpiry{Limits: func(context.Context, string) (intake.ExpiryLimits, error) {
		limits, _, err := trustLimitsOf(v)
		return limits, err
	}}.Expiry(context.Background(), "")
}

func warnNoLifetime(l *slog.Logger, missing bool) {
	if missing && l != nil {
		l.Warn("a tenant has no pack, or a pack with no clarification lifetime: a question it does not cover is answered UNKNOWN and not recorded")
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
