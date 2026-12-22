package exposure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// ExpiredGrant is one grant the sweep expired and what became of its room. ExposureEventID is set for ExpiredReleased.
type ExpiredGrant struct {
	GrantID         string
	DecisionID      string
	Action          Action
	ExposureEventID string
}

// ExpiryReport lists what one sweep did, in the order of the grants' expiry.
type ExpiryReport struct{ Handled []ExpiredGrant }

// The sweep's candidates (A1158): the tenant's grants that ended unspent, that is, grants still ISSUED at or past their expiry, and grants Execution already set to EXPIRED or VOID, whenever; none was ever spent (grant_spend, A1169) and the decision holds an unreleased reservation. The grant's own correlation
// comes from its signed document, so the event joins the decision's chain of causes. Trust reads its own table (decision_grant) and the reservation tables, and Execution's grant_spend, which
// Trust may select from; it reads no Outcome table. A grant whose decision reserved nothing, or whose room is already released, is left alone.
const qExpiredCandidates = `SELECT g.grant_id, g.decision_id, coalesce(g.json->>'correlation_id', '')
	FROM decision_grant g
	WHERE g.tenant_id = $1 AND ((g.status = 'ISSUED' AND g.expires_at <= $2) OR g.status IN ('EXPIRED', 'VOID'))
	  AND EXISTS (SELECT 1 FROM exposure_entry x WHERE x.tenant_id = g.tenant_id AND x.decision_id = g.decision_id
	              AND NOT EXISTS (SELECT 1 FROM exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id))
	  AND NOT EXISTS (SELECT 1 FROM grant_spend s WHERE s.tenant_id = g.tenant_id AND s.grant_id = g.grant_id)
	ORDER BY g.expires_at, g.grant_id`

type expiring struct{ grantID, decisionID, correlationID string }

// ProcessExpiredGrants expires every unspent grant of the tenant whose expiry is at or before now (Trust's clock) and gives the room of its decision back when no other grant of the decision is
// spent or live (A1130). Each grant is its own transaction: the grant moves to EXPIRED, the reservation is released with the reason GRANT_EXPIRED and EXPOSURE_RELEASED is appended, or none of it
// happens. A grant that was spent between the sweep and its transaction is not an error: the spend won. The refusals of the meter are errors, joined; the other grants are still handled.
func (d Driver) ProcessExpiredGrants(ctx context.Context, tenantID string, now time.Time) (ExpiryReport, error) {
	if d.Meter == nil {
		return ExpiryReport{}, ErrConfig
	}
	if !chain.ValidTenantID(tenantID) || now.IsZero() {
		return ExpiryReport{}, ErrRequest
	}
	if err := d.Meter.ready(ctx); err != nil {
		return ExpiryReport{}, err
	}
	due, err := d.Meter.expiring(ctx, tenantID, now)
	if err != nil {
		return ExpiryReport{}, err
	}
	var rep ExpiryReport
	var errs []error
	for _, g := range due {
		res, err := d.Meter.ReleaseExpiredGrant(ctx, ExpireGrantRequest{TenantID: tenantID, CorrelationID: g.correlationID, GrantID: g.grantID, Now: now})
		switch {
		case errors.Is(err, ErrGrantNotExpirable):
			continue // spent between the sweep and the call
		case err != nil:
			errs = append(errs, fmt.Errorf("grant %s: %w", g.grantID, err))
			continue
		case res.Replayed:
			continue // another run expired it first
		}
		h := ExpiredGrant{GrantID: g.grantID, DecisionID: res.DecisionID, Action: ExpiredKept}
		if res.RoomReleased {
			h.Action, h.ExposureEventID = ExpiredReleased, res.EventID
		}
		rep.Handled = append(rep.Handled, h)
	}
	return rep, errors.Join(errs...)
}

func (m *Meter) expiring(ctx context.Context, tenantID string, now time.Time) ([]expiring, error) {
	rows, err := m.Pool.Query(ctx, qExpiredCandidates, tenantID, now.UTC())
	if err != nil {
		return nil, refusal(err)
	}
	defer rows.Close()
	var due []expiring
	for rows.Next() {
		var g expiring
		if err := rows.Scan(&g.grantID, &g.decisionID, &g.correlationID); err != nil {
			return nil, refusal(err)
		}
		due = append(due, g)
	}
	if err := rows.Err(); err != nil {
		return nil, refusal(err)
	}
	return due, nil
}
