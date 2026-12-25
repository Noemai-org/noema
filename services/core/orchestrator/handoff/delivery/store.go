package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitter      = "core-workflows" // the orchestrator's Record identity (migration 0004)
	eventAlert   = "OPS_ALERT_RAISED"
	alertVersion = "3.0" // record-event-versions.json; record/chain holds every writer to it
)

// Handoff is one handoff whose delivery is not over.
type Handoff struct {
	TenantID, InvestigationID, CorrelationID, Ref string
	Progress
}

// DecisionID is the ESCALATE disposition the handoff is.
func (h Handoff) DecisionID() string { return "dec_" + h.Ref[len("hof_"):] }

// Store reads and writes the deliveries of the one tenant its login belongs to.
type Store struct {
	// Pool is the tenant's own orchestrator_rw login.
	Pool            *pgxpool.Pool
	Rec             *chain.Appender
	RollbackTimeout time.Duration
}

// due lists the latest handoff of each investigation that is ESCALATING. A handoff made in SHADOW, one for the console alone, one that arrived and one whose delivery ended take no place on a page.
const due = `SELECT i.investigation_id, i.correlation_id, h.ref, COALESCE(b.o_mode, ''), COALESCE(s.destination, ''), COALESCE(d.grant_id, ''), p.o_expires_at, COALESCE(p.o_void_reason, ''),
		COALESCE(p.o_spent, false), COALESCE(p.o_receipt_id, ''), COALESCE(p.o_verdict, '')
	FROM public.investigation i
	CROSS JOIN LATERAL (SELECT public.correlation_handoff_t(i.correlation_id) AS ref) h
	CROSS JOIN LATERAL public.handoff_binding_t(h.ref) b
	LEFT JOIN public.handoff_setting s ON s.tenant_id = i.tenant_id AND s.capability_id = b.o_capability_id AND s.config_version = b.o_config_version
	LEFT JOIN public.handoff_delivery d ON d.tenant_id = i.tenant_id AND d.handoff_ref = h.ref
	LEFT JOIN LATERAL public.handoff_grant_progress_t(d.grant_id) p ON true
	WHERE i.tenant_id = $1 AND i.state = 'ESCALATING' AND i.investigation_id > $2
	  AND b.o_mode IS DISTINCT FROM 'SHADOW' AND s.destination IS DISTINCT FROM 'CONSOLE_ONLY'
	  AND NOT EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = i.tenant_id AND v.handoff_ref = h.ref)
	  AND NOT EXISTS (SELECT 1 FROM public.handoff_alert a WHERE a.tenant_id = i.tenant_id AND a.handoff_ref = h.ref)
	ORDER BY i.investigation_id LIMIT $3`

// Due lists at most limit handoffs after the investigation named, in the order of their investigations.
func (s *Store) Due(ctx context.Context, tenantID, after string, limit int) ([]Handoff, error) {
	rows, err := s.Pool.Query(ctx, due, tenantID, after, limit)
	if err != nil {
		return nil, fmt.Errorf("handoff/delivery: read what is due: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Handoff, error) {
		h := Handoff{TenantID: tenantID}
		var expires *time.Time
		err := r.Scan(&h.InvestigationID, &h.CorrelationID, &h.Ref, &h.Mode, &h.Destination, &h.GrantID, &expires, &h.VoidReason, &h.Spent, &h.ReceiptID, &h.Verdict)
		if expires != nil {
			h.ExpiresAt = expires.UTC()
		}
		return h, err
	})
	if err != nil {
		return nil, fmt.Errorf("handoff/delivery: read what is due: %w", err)
	}
	return out, nil
}

// lock makes the choice of a grant and the end of a delivery follow one another: without it one worker could store a grant while another says that nothing will be sent.
func lock(ctx context.Context, tx pgx.Tx, tenantID, ref string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('handoff-delivery:' || $1 || '/' || $2, 0))`, tenantID, ref)
	return err
}

// Choose stores the grant as the one of the handoff and says which grant is: the one another worker stored first stays, and the grant given here is then never executed. It is empty when the delivery
// ended meanwhile: nothing may be executed.
func (s *Store) Choose(ctx context.Context, tenantID, ref, decisionID, grantID string) (chosen string, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, tenantID, ref); err != nil {
			return err
		}
		var ended bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.handoff_alert WHERE tenant_id = $1 AND handoff_ref = $2)`, tenantID, ref).Scan(&ended); err != nil || ended {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.handoff_delivery (tenant_id, handoff_ref, decision_id, grant_id) VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, handoff_ref) DO NOTHING`,
			tenantID, ref, decisionID, grantID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT grant_id FROM public.handoff_delivery WHERE tenant_id = $1 AND handoff_ref = $2`, tenantID, ref).Scan(&chosen)
	})
	if err != nil {
		return "", fmt.Errorf("handoff/delivery: store the grant of the handoff: %w", err)
	}
	return chosen, nil
}

// End raises the one alert of a handoff: the Record event and its row in one transaction, the event first. raised is false, and nothing is written, when another worker raised it, or when the handoff had
// no grant and another worker stored one meanwhile, or when its spent grant had no receipt and has one now.
func (s *Store) End(ctx context.Context, h Handoff, status Status) (raised bool, err error) {
	payload := contracts.HandoffAlertPayloadV1{SchemaVersion: "1.0", HandoffRef: h.Ref, InvestigationId: contracts.CommonV3InvestigationId(h.InvestigationID), Status: contracts.HandoffAlertPayloadV1Status(status)}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, h.TenantID, h.Ref); err != nil {
			return err
		}
		var over bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.handoff_alert WHERE tenant_id = $1 AND handoff_ref = $2)
			OR EXISTS (SELECT 1 FROM public.handoff_delivery WHERE tenant_id = $1 AND handoff_ref = $2 AND $3 = '')
			OR EXISTS (SELECT 1 FROM public.handoff_grant_progress_t($3) p WHERE $4 AND p.o_receipt_id IS NOT NULL)`, h.TenantID, h.Ref, h.GrantID, h.Spent && h.ReceiptID == "").Scan(&over); err != nil || over {
			return err
		}
		ev, err := s.Rec.Append(ctx, tx, chain.Event{TenantID: h.TenantID, CorrelationID: h.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: eventAlert, SchemaVersion: alertVersion, ObjectRef: h.Ref, Payload: payload})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.handoff_alert (tenant_id, handoff_ref, status, event_id) VALUES ($1, $2, $3, $4)`, h.TenantID, h.Ref, string(status), ev.EventID)
		raised = err == nil
		return err
	})
	if err != nil {
		return false, fmt.Errorf("handoff/delivery: raise the alert of the handoff: %w", err)
	}
	return raised, nil
}

func (s *Store) inTx(ctx context.Context, f func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.RollbackTimeout)
		defer cancel()
		return errors.Join(err, tx.Rollback(c))
	}
	return tx.Commit(ctx)
}
