package trustport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// RateLimits is the pack's side of the rate check: the limit a capability's descriptor declares (limits.rate_per_principal_per_hour, REQ-TRU-012). declared is false for a capability
// with no limit. *trustpack.Pack implements it.
type RateLimits interface {
	RatePerPrincipalPerHour(capabilityID string) (limit int, declared bool)
}

// TenantRateLimits is the rate a capability's descriptor declares in the pack the tenant is bound to (A1161: each tenant has its own pack set), for the Rates adapter (BEN-39 P7).
// An error is an error, never "no limit": a capability the tenant's packs do not declare, or a pack that cannot answer, stops T11 (UNKNOWN). The composition's pack router
// implements it; OnePackLimits gives the one pack of a single-pack composition.
type TenantRateLimits interface {
	RateOf(tenantID, capabilityID string) (limit int, declared bool, err error)
}

// OnePackLimits answers every tenant from one pack: the composition that loads a single pack (no routing), whose capabilities are the same for every tenant it serves.
type OnePackLimits struct{ Pack RateLimits }

var _ TenantRateLimits = OnePackLimits{}

// RateOf is the pack's declared limit for the capability. A missing pack is ErrConfig.
func (o OnePackLimits) RateOf(_, capabilityID string) (int, bool, error) {
	if o.Pack == nil {
		return 0, false, ErrConfig
	}
	limit, declared := o.Pack.RatePerPrincipalPerHour(capabilityID)
	return limit, declared, nil
}

// ErrRateLimited is the grant-issue transaction's refusal (BEN-39 P7, A1675): counted again under the lock of the tenant, the principal and the capability, the grants the
// transaction issued would take the principal past the capability's declared hourly rate. Nothing is committed: T11's own REJECT RATE_LIMITED is the answer of the check before it,
// and this is the hard limit behind that check.
var ErrRateLimited = errors.New("trustport: the principal's grants for the capability would exceed its declared hourly rate")

// rateLockName is the key of the transaction-scoped advisory lock of one principal's rate for one capability in one tenant (A1675). The capability is last, so the key is
// unambiguous for any tenant and principal ID.
func rateLockName(tenantID, principalID, capabilityID string) string {
	return "t11-rate|" + tenantID + "|" + principalID + "|" + capabilityID
}

// heldRate is one rate-limited capability of a request whose lock the grant-issue transaction holds, with the limit its descriptor declares.
type heldRate struct {
	capability string
	limit      int
}

// grantCountSQL counts the grants Trust issued to one principal for one capability in the last hour of the database clock (TRU-11; migration 0041 is its index). It is the one
// count of T11's check before the decision and of the grant-issue transaction's count again. A handoff never counts against a rate (BEN-39 release 2): the grant of an
// escalation action, whose decision names its ESCALATE disposition (REQ-TRU-010), is left out, read through the decision's primary key.
const grantCountSQL = `SELECT count(*) FROM decision_grant g
		WHERE g.tenant_id = $1 AND g.json ->> 'principal_id' = $2 AND g.json ->> 'capability_id' = $3 AND g.created_at > now() - interval '1 hour'
		AND NOT EXISTS (SELECT 1 FROM decision_record d
			WHERE d.decision_id = g.decision_id AND d.tenant_id = g.tenant_id AND d.disposition_decision_id IS NOT NULL)`

// holdRates takes, in the grant-issue transaction tx, the advisory lock of the tenant, the principal and each capability of the request that declares a rate (A1675), once per
// capability and in a fixed order, and returns them with their limits. The lock is held to the commit, so the principal's grants for the capability are issued one transaction
// after another. A capability that declares no limit is not locked. A limit that cannot be read is an error, and so is a declared limit with no tenant or principal (ErrSession).
func holdRates(ctx context.Context, tx pgx.Tx, limits TenantRateLimits, tenantID, principalID string, capabilities []string) ([]heldRate, error) {
	caps := slices.Clone(capabilities)
	slices.Sort(caps)
	caps = slices.Compact(caps)
	var held []heldRate
	for _, c := range caps {
		limit, declared, err := limits.RateOf(tenantID, c)
		if err != nil {
			return nil, fmt.Errorf("trustport: the capability's rate: %w", err)
		}
		if !declared {
			continue
		}
		if tenantID == "" || principalID == "" {
			return nil, ErrSession
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, rateLockName(tenantID, principalID, c)); err != nil {
			return nil, fmt.Errorf("trustport: the rate's lock: %w", err)
		}
		held = append(held, heldRate{capability: c, limit: limit})
	}
	return held, nil
}

// withinRates counts the principal's grants again in tx, after the transaction issued its own and under the locks holdRates took, so the count holds every grant committed
// before the lock was granted and every grant this transaction issued. More than the limit is ErrRateLimited: the caller rolls back and nothing is issued. A stored decision
// returned again issues nothing new, so a retry at the limit is not refused. A count that fails is an error.
func withinRates(ctx context.Context, tx pgx.Tx, tenantID, principalID string, held []heldRate) error {
	for _, h := range held {
		var n int
		if err := tx.QueryRow(ctx, grantCountSQL, tenantID, principalID, h.capability).Scan(&n); err != nil {
			return fmt.Errorf("trustport: count the principal's grants: %w", err)
		}
		if n > h.limit {
			return ErrRateLimited
		}
	}
	return nil
}

// Rates implements intake.Rates (TRU-11, REQ-TRU-012): has the principal used up the hourly rate of the capability. It counts the grants Trust issued to the principal for the
// capability in the last hour, on the database clock, as the tenant's own trust_rw login; the limit is the descriptor's, in the pack of the session's tenant.
type Rates struct {
	pools   TenantPools
	limits  TenantRateLimits
	timeout time.Duration
}

var _ intake.Rates = (*Rates)(nil)

// NewRates builds the adapter over one pack's limits (OnePackLimits). A missing part or a timeout below one is ErrConfig.
func NewRates(pools TenantPools, limits RateLimits, timeout time.Duration) (*Rates, error) {
	if limits == nil {
		return nil, ErrConfig
	}
	return NewTenantRates(pools, OnePackLimits{Pack: limits}, timeout)
}

// NewTenantRates builds the adapter over the limits of each tenant's own packs (BEN-39 P7, A1497 item 2). A missing part or a timeout below one is ErrConfig.
func NewTenantRates(pools TenantPools, limits TenantRateLimits, timeout time.Duration) (*Rates, error) {
	if pools == nil || limits == nil || timeout <= 0 {
		return nil, ErrConfig
	}
	return &Rates{pools: pools, limits: limits, timeout: timeout}, nil
}

// AgentRates is the T11 port as production composes it (BEN-39 P7, A1726: a Mode 2 pull request does not change Mode 1): it asks Rates for a write an agent
// proposed and answers "not over the rate" for every other, with nothing read. Before P7 production composed no Rates port, so T11's rate never ran for a person's
// write; turning it on for Mode 1 is its own pull request with a GW1 replay (A1726). A missing Rates is ErrConfig for an agent's write.
type AgentRates struct{ Rates intake.Rates }

var _ intake.Rates = AgentRates{}

// Exceeded asks Rates only for an agent's write (q.ProposedByAgent).
func (a AgentRates) Exceeded(ctx context.Context, q intake.RateQuery) (bool, error) {
	if !q.ProposedByAgent {
		return false, nil
	}
	if a.Rates == nil {
		return false, ErrConfig
	}
	return a.Rates.Exceeded(ctx, q)
}

// Exceeded is true when the principal's grants for the capability in the last hour have reached the descriptor's limit.
//
// A capability that declares no limit is not limited and nothing is read for it. The count is of every grant whatever its status, so a voided grant does not give the hour back. The
// grant of a step of a handoff, one whose decision follows a recorded ESCALATE, is not counted (A2037). A
// missing tenant, principal or capability is ErrSession, a tenant with no login is ErrNoPool, and a read that fails is an error: T11 ends UNKNOWN on each of them and never reads
// "not over the rate" from an error. The statement is bound to the tenant of the query, and the tenant's own login sees only that tenant's rows (row security, migration 0012).
func (r *Rates) Exceeded(ctx context.Context, q intake.RateQuery) (bool, error) {
	if r == nil || r.pools == nil || r.limits == nil || r.timeout <= 0 {
		return false, ErrConfig
	}
	if q.TenantID == "" || q.PrincipalID == "" || q.CapabilityID == "" {
		return false, ErrSession
	}
	limit, declared, err := r.limits.RateOf(q.TenantID, q.CapabilityID)
	if err != nil {
		return false, fmt.Errorf("trustport: the capability's rate: %w", err)
	}
	if !declared {
		return false, nil
	}
	pool, err := r.pools.For(q.TenantID)
	if err != nil {
		return false, fmt.Errorf("trustport: the tenant's login: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var n int
	err = pool.QueryRow(ctx, grantCountSQL, q.TenantID, q.PrincipalID, q.CapabilityID).Scan(&n)
	if err != nil {
		return false, storeErr(ctx)
	}
	return n >= limit, nil
}
