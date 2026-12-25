// Package handoff is Outcome's verification that a handoff arrived (EXE-18; REQ-TRU-010, REQ-VER-004, REQ-AUD-001; INV-04, INV-12, INV-30; A1869, A1879, A1891, A2048). There are two
// proofs. An operator opened it, its own setting is the console, and Outcome read that opening back. Or a receipt of a step of that handoff which hands the matter over has Outcome's ACHIEVED verdict,
// whatever the setting is. Nothing else counts: not a dispatch, not a receipt, not an HTTP answer. It moves no investigation and sends nothing. The database holds every row to the same rule (migration 0110).
package handoff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	writer          = "core-outcome"
	eventVerdict    = "VERDICT"
	verdictVersion  = "3.0" // record-event-versions.json; record/chain holds every writer to it
	timestampLayout = "2006-01-02T15:04:05.000Z"
	uniqueViolation = "23505"
)

// ErrConfig is returned for a verifier built without what it needs, or a sweep asked for without a tenant, a limit or a deadline.
var ErrConfig = errors.New("outcome/handoff: the verifier is not configured")

// Report counts the handoffs one sweep verified.
type Report struct{ Opened, StepVerified int }

// Verifier verifies the handoffs of the one tenant its login belongs to.
type Verifier struct {
	// Pool is the tenant's own outcome_rw login.
	Pool *pgxpool.Pool
	Rec  *chain.Appender
	// Delivers are the capabilities whose step hands the matter over. An achieved verdict of any other step of a handoff proves nothing of it. With none, only openings are verified.
	Delivers        []string
	RollbackTimeout time.Duration
}

// The two questions. Each names only what can be verified now, so that what never can does not fill a page. The mode is asked of the
// database's one list of the modes in which a matter is handed off (migration 0108): ASSISTED and GOVERNED, and nothing else. A step of any decision of a matter is a step of its one handoff (A2037).
const (
	openedDue = `SELECT o.handoff_ref, b.o_correlation_id, o.handoff_ref, o.event_id
		FROM public.handoff_opened o
		CROSS JOIN LATERAL public.handoff_binding_t(o.handoff_ref) b
		JOIN public.handoff_setting s ON s.tenant_id = o.tenant_id AND s.capability_id = b.o_capability_id AND s.config_version = b.o_config_version AND s.destination = 'CONSOLE_ONLY'
		WHERE o.tenant_id = $1 AND b.o_handoff_ref = o.handoff_ref AND public.handoff_mode_live(b.o_mode)
		  AND NOT EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = o.tenant_id AND v.handoff_ref = o.handoff_ref)
		ORDER BY o.opened_at, o.handoff_ref LIMIT $2`
	stepDue = `SELECT DISTINCT ON (b.o_handoff_ref) b.o_handoff_ref, b.o_correlation_id, o.verdict_id, e.o_event_id
		FROM public.decision_record d
		JOIN public.decision_grant g ON g.tenant_id = d.tenant_id AND g.decision_id = d.decision_id AND g.json ->> 'capability_id' = ANY($3::text[])
		JOIN public.execution_receipt r ON r.tenant_id = g.tenant_id AND r.grant_id = g.grant_id
		JOIN public.outcome_verdict o ON o.tenant_id = r.tenant_id AND o.receipt_id = r.receipt_id AND o.verdict = 'ACHIEVED'
		CROSS JOIN LATERAL public.verdict_event_t(o.verdict_id) e
		CROSS JOIN LATERAL public.handoff_binding_t('hof_' || substr(d.disposition_decision_id, 5)) b
		WHERE d.tenant_id = $1 AND d.disposition_decision_id IS NOT NULL AND public.handoff_mode_live(b.o_mode)
		  AND NOT EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = d.tenant_id AND v.handoff_ref = b.o_handoff_ref)
		ORDER BY b.o_handoff_ref, e.o_at, e.o_event_id LIMIT $2`
	// verify takes the instant from the event itself.
	verify = `INSERT INTO public.handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at)
		SELECT $1, $2, $3, $4, e.o_event_id, e.o_at FROM public.verdict_event_t($5) e WHERE e.o_event_id = $6`
)

// due is one handoff that can be verified: object is what its VERDICT event is about, proof the opening's event or the VERDICT event of the step.
type due struct{ ref, correlation, object, proof string }

// SweepDue verifies at most limit handoffs of each basis, each in its own transaction: one that fails does not stop the others, and its error is returned with what was verified. A handoff another
// sweep verified meanwhile is no error and leaves nothing on the Record.
func (v *Verifier) SweepDue(ctx context.Context, tenantID string, limit int) (Report, error) {
	if _, deadline := ctx.Deadline(); v.Pool == nil || v.Rec == nil || v.Rec.Clock == nil || v.RollbackTimeout <= 0 || slices.Contains(v.Delivers, "") || tenantID == "" || limit <= 0 || !deadline {
		return Report{}, ErrConfig
	}
	var rep Report
	opened, err := v.read(ctx, openedDue, tenantID, limit)
	errs := []error{err}
	for _, d := range opened {
		done, err := v.one(ctx, func(tx pgx.Tx) error { return v.opened(ctx, tx, tenantID, d) })
		errs = append(errs, err)
		if done {
			rep.Opened++
		}
	}
	steps, err := v.read(ctx, stepDue, tenantID, limit, v.Delivers) // no declared capability, no row
	errs = append(errs, err)
	for _, d := range steps {
		done, err := v.one(ctx, func(tx pgx.Tx) error { return insert(ctx, tx, tenantID, d, "STEP_VERIFIED", d.proof) })
		errs = append(errs, err)
		if done {
			rep.StepVerified++
		}
	}
	return rep, errors.Join(errs...)
}

func (v *Verifier) read(ctx context.Context, q string, args ...any) ([]due, error) {
	rows, err := v.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("outcome/handoff: read what is due: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (d due, err error) {
		return d, r.Scan(&d.ref, &d.correlation, &d.object, &d.proof)
	})
	if err != nil {
		return nil, fmt.Errorf("outcome/handoff: read what is due: %w", err)
	}
	return out, nil
}

// one runs f in a transaction and says whether it verified the handoff. The unique key decides between two sweeps.
func (v *Verifier) one(ctx context.Context, f func(pgx.Tx) error) (bool, error) {
	tx, err := v.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("outcome/handoff: begin: %w", err)
	}
	if err = f(tx); err == nil {
		if err = tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("outcome/handoff: commit: %w", err)
		}
		return true, nil
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), v.RollbackTimeout)
	defer cancel()
	if rerr := tx.Rollback(rctx); rerr != nil {
		return false, errors.Join(err, fmt.Errorf("outcome/handoff: rollback: %w", rerr))
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == uniqueViolation && pg.TableName == "handoff_verified" {
		return false, nil
	}
	return false, err
}

// opened says on the Record that the opening was read back, and verifies the handoff by that event (A1891).
func (v *Verifier) opened(ctx context.Context, tx pgx.Tx, tenantID string, d due) error {
	payload := contracts.HandoffVerdictPayloadV1{SchemaVersion: contracts.HandoffVerdictPayloadV1SchemaVersion10, HandoffRef: d.ref, Basis: contracts.HandoffVerdictPayloadV1BasisOPENED,
		Verdict: contracts.HandoffVerdictPayloadV1Verdict{Verdict: contracts.HandoffVerdictPayloadV1VerdictVerdictACHIEVED, EvidenceReads: []contracts.CommonV3RecordEventId{contracts.CommonV3RecordEventId(d.proof)},
			VerifiedAt: contracts.CommonV3Timestamp(v.Rec.Clock.Now().UTC().Format(timestampLayout))}}
	st, err := v.Rec.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: d.correlation, WrittenBy: writer, Actor: writer, EventType: eventVerdict, ObjectRef: d.ref, SchemaVersion: verdictVersion, Payload: payload})
	if err != nil {
		return fmt.Errorf("outcome/handoff: append %s: %w", eventVerdict, err)
	}
	return insert(ctx, tx, tenantID, d, "OPENED", st.EventID)
}

// insert stores the row of the VERDICT event. No row means that the event is not there: an error, never a verified handoff.
func insert(ctx context.Context, tx pgx.Tx, tenantID string, d due, basis, event string) error {
	tag, err := tx.Exec(ctx, verify, tenantID, d.ref, d.correlation, basis, d.object, event)
	if err != nil {
		return fmt.Errorf("outcome/handoff: verify: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("outcome/handoff: the VERDICT event of the handoff is not on the Record")
	}
	return nil
}
