package investigations

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// This file is the inbox of inbound events (OUT-04; REQ-API-008, REQ-RCV-004; INV-12, INV-19, INV-20, INV-30, EC-E16, EC-E07): one row per logical event, its INBOUND_EVENT_RECEIVED in the same transaction,
// and what became of it. An event is a hint that a subject may have changed: nothing here reads a value from it, and no state follows from what it says.

const eventInbound = "INBOUND_EVENT_RECEIVED"

// Inbound is an event as the inbox takes it.
type Inbound struct {
	Source, EventID, EventType, SubjectRef, BodyHash string
	OccurredAt                                       time.Time
}

// Accepted is what the inbox did with a delivery.
type Accepted string

// The answers of Accept.
const (
	AcceptedNew       Accepted = "NEW"
	AcceptedRepeat    Accepted = "REPEAT"
	AcceptedConflict  Accepted = "CONFLICT"   // the id was taken before with another body: the first stands
	AcceptedNoSubject Accepted = "NO_SUBJECT" // no investigation of the tenant is about the subject: the row is settled and nothing is on the Record, because there is no conversation to put it in
	AcceptedMisfit    Accepted = "MISFIT"     // the database refuses its values
)

var (
	inboundIDRe = regexp.MustCompile(`\Aibe_[0-9A-Za-z]{2,32}\z`)
	// underWay are the states a run holds: a notice for one of them waits until the run has ended.
	underWay = []string{"RECEIVED", "INTERPRETING", "EVALUATING"}
)

const stateWaiting = "WAITING"

// Accept puts an event in the inbox once. A new one appends INBOUND_EVENT_RECEIVED to each conversation about the subject that is not over yet, or to the latest when all are, in the same
// transaction: it is evidence that a notice arrived, attached where a person looks for it, and it changes nothing that was decided (REQ-RCV-004). at is the core's own clock.
func (s *Store) Accept(ctx context.Context, tenantID, inboundID string, e Inbound, at time.Time) (Accepted, error) {
	if err := needDeadline(ctx); err != nil {
		return "", err
	}
	if err := s.readyToWrite(); err != nil {
		return "", err
	}
	if !tenantRe.MatchString(tenantID) || !inboundIDRe.MatchString(inboundID) || at.IsZero() {
		return "", fmt.Errorf("%w: an inbound event names a tenant, its own id and a time", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	tag, err := tx.Exec(ctx, `INSERT INTO inbound_event (tenant_id, inbound_event_id, source, event_id, event_type, occurred_at, received_at, subject_ref, body_hash) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT ON CONSTRAINT inbound_event_once DO NOTHING`, tenantID, inboundID, e.Source, e.EventID, e.EventType, e.OccurredAt, at, e.SubjectRef, e.BodyHash)
	if refusedValue(err) {
		return AcceptedMisfit, nil
	}
	if err != nil {
		return "", fmt.Errorf("%skeep the event: %w", errPrefix, err)
	}
	if tag.RowsAffected() == 0 {
		var hash string
		if err := tx.QueryRow(ctx, `SELECT body_hash FROM inbound_event WHERE tenant_id = $1 AND source = $2 AND event_id = $3`, tenantID, e.Source, e.EventID).Scan(&hash); err != nil {
			return "", fmt.Errorf("%sread the event taken before: %w", errPrefix, err)
		}
		if hash != e.BodyHash {
			return AcceptedConflict, nil
		}
		return AcceptedRepeat, nil
	}
	about, err := aboutSubject(ctx, tx, tenantID, e.SubjectRef)
	if err != nil {
		return "", err
	}
	answer := AcceptedNew
	if len(about) == 0 {
		answer = AcceptedNoSubject
		if err := settle(ctx, tx, tenantID, e.SubjectRef, inboundID, "NO_SUBJECT", at); err != nil {
			return "", err
		}
	}
	for _, a := range about {
		if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: a.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: eventInbound, ObjectRef: inboundID,
			Payload: map[string]any{"source": e.Source}}); err != nil {
			return "", fmt.Errorf("%sappend %s: %w", errPrefix, eventInbound, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return answer, nil
}

// refusedValue says whether the database refused a value (a data exception or a check), so that one bad delivery is counted and never holds the ones behind it. A foreign key is not one: the tenant is the core's.
func refusedValue(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (pe.Code == "23514" || (len(pe.Code) == 5 && pe.Code[:2] == "22"))
}

// About is an investigation about a subject, with the latest admitted version of its intent.
type About struct {
	Investigation orchestrator.Investigation
	CorrelationID string
	IntentRef     string
	// WaitUntil is the time the decision that made it wait named (AboutOf and the lists of waittrigger.go read it); the zero time when it does not wait, or when nothing named one.
	WaitUntil time.Time
	// Triggered is when the wait that led to this evaluation ended (as WaitUntil, read by the same lists); the zero time for an evaluation no trigger began.
	Triggered time.Time
	// IntentNode is the node of that intent, which says whose pack applies (read by the same lists); empty with no admitted intent.
	IntentNode string
}

// aboutSubject lists the investigations whose latest intent names the subject and that wait or are under way; when there is none, the latest one of the subject alone.
func aboutSubject(ctx context.Context, tx pgx.Tx, tenantID, subject string) ([]About, error) {
	rows, err := tx.Query(ctx, `WITH about AS (
		SELECT i.investigation_id, i.state, i.state_version, i.correlation_id, a.intent_id, a.version, i.updated_at
		  FROM admitted_intent a JOIN investigation i ON i.tenant_id = a.tenant_id AND i.correlation_id = a.correlation_id
		 WHERE a.tenant_id = $1 AND a.subject_ref = $2
		   AND NOT EXISTS (SELECT 1 FROM admitted_intent n WHERE n.tenant_id = a.tenant_id AND n.correlation_id = a.correlation_id AND n.version > a.version)),
		open AS (SELECT * FROM about WHERE state = ANY ($3))
		SELECT investigation_id, state, state_version, correlation_id, intent_id, version FROM (SELECT * FROM open UNION ALL
			(SELECT * FROM about WHERE NOT EXISTS (SELECT 1 FROM open) ORDER BY updated_at DESC, investigation_id DESC LIMIT 1)) one ORDER BY investigation_id`,
		tenantID, subject, append(slices.Clone(underWay), stateWaiting))
	if err != nil {
		return nil, fmt.Errorf("%slist the investigations of the subject: %w", errPrefix, err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (About, error) {
		var a About
		var state, intent string
		var version int
		err := r.Scan(&a.Investigation.ID, &state, &a.Investigation.Version, &a.CorrelationID, &intent, &version)
		a.Investigation.State, a.IntentRef = orchestrator.State(state), fmt.Sprintf("%s@%d", intent, version)
		return a, err
	})
}

// Notified is a subject with open events: the latest of them, when it came, and the investigations it still has to reach.
type Notified struct {
	SubjectRef string
	Latest     string // the inbound_event_id of the latest open event
	seq        int64
	ReceivedAt time.Time
	Waiting    []About // WAITING, and not triggered by this event or a later one
	Busy       bool    // one is under way and was not started by this event
}

// OpenEvents lists the subjects with open events, the longest open first, at most limit. Events of one subject are one item: they all ask for the same thing, one fresh reading.
func (s *Store) OpenEvents(ctx context.Context, tenantID string, limit int) ([]Notified, error) {
	if err := needDeadline(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.Pool == nil || !tenantRe.MatchString(tenantID) || limit < 1 {
		return nil, fmt.Errorf("%w: the open events are asked of a tenant, with a bound", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	rows, err := tx.Query(ctx, `SELECT subject_ref, (array_agg(inbound_event_id ORDER BY seq DESC))[1], max(seq), max(received_at) FROM inbound_event WHERE tenant_id = $1 AND disposition IS NULL
		GROUP BY subject_ref ORDER BY min(seq) LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("%slist the open events: %w", errPrefix, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Notified, error) {
		var n Notified
		return n, r.Scan(&n.SubjectRef, &n.Latest, &n.seq, &n.ReceivedAt)
	})
	if err != nil {
		return nil, fmt.Errorf("%slist the open events: %w", errPrefix, err)
	}
	for i := range out {
		about, err := aboutSubject(ctx, tx, tenantID, out[i].SubjectRef)
		if err != nil {
			return nil, err
		}
		for _, a := range about {
			state := string(a.Investigation.State)
			if state != stateWaiting && !slices.Contains(underWay, state) {
				continue
			}
			var reached bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM wait_trigger t JOIN inbound_event o ON o.tenant_id = t.tenant_id AND o.inbound_event_id = t.inbound_event_id
				WHERE t.tenant_id = $1 AND t.investigation_id = $2 AND o.seq >= $3)`, tenantID, a.Investigation.ID, out[i].seq).Scan(&reached); err != nil {
				return nil, fmt.Errorf("%sread the triggers: %w", errPrefix, err)
			}
			switch {
			case reached:
			case state == stateWaiting:
				out[i].Waiting = append(out[i].Waiting, a)
			default:
				out[i].Busy = true
			}
		}
	}
	return out, nil
}

// Settle closes the open events of the subject up to the one named, once every investigation they are about was reached or is past waiting. A later event stays open.
func (s *Store) Settle(ctx context.Context, tenantID, subject, latest string, at time.Time) error {
	if err := needDeadline(ctx); err != nil {
		return err
	}
	if s == nil || s.Pool == nil || !tenantRe.MatchString(tenantID) || !inboundIDRe.MatchString(latest) || at.IsZero() {
		return fmt.Errorf("%w: to settle names a tenant, an event and a time", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	if err := settle(ctx, tx, tenantID, subject, latest, "", at); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return nil
}

// settle writes the disposition given, or, when none is, whether an investigation left its wait for one of the events.
func settle(ctx context.Context, tx pgx.Tx, tenantID, subject, latest, disposition string, at time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE inbound_event e SET settled_at = $4, disposition = CASE WHEN $5 <> '' THEN $5
		WHEN EXISTS (SELECT 1 FROM wait_trigger t JOIN inbound_event o ON o.tenant_id = t.tenant_id AND o.inbound_event_id = t.inbound_event_id
			WHERE t.tenant_id = e.tenant_id AND o.subject_ref = e.subject_ref AND o.seq >= e.seq) THEN 'TRIGGERED' ELSE 'NOT_WAITING' END
		WHERE e.tenant_id = $1 AND e.subject_ref = $2 AND e.seq <= (SELECT m.seq FROM inbound_event m WHERE m.tenant_id = $1 AND m.inbound_event_id = $3) AND e.disposition IS NULL`, tenantID, subject, latest, at, disposition); err != nil {
		return fmt.Errorf("%ssettle the events: %w", errPrefix, err)
	}
	return nil
}
