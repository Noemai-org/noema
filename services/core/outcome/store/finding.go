package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const findingKeyCon = "effect_slot_finding_key"

// FindingStore implements effectfinding.Store on PostgreSQL (OUT-06 slice 2, A1091; REQ-VER-008, REQ-AUD-001; INV-37; PERD 32.4, EC-E16).
//
// Record is one transaction on Outcome's own tenant login: the VERIFICATION_READ event is appended first (core-outcome, schema_version 4.2, object_ref the read's id, payload the contract's
// EffectFindingPayload), and only then is the slot finding written through effect_slot_record_effect_finding, naming the event as its read reference. If either fails, both are rolled back: a finding is
// on the Record when and only when the slot holds it. The database, not this code, bounds what Outcome may write (outcome_rw) and takes the tenant from the login (DEBT-04).
//
// Find reads the tenant's chain as its record_read login, verifies it from genesis and answers from the event, so a redelivery is recognised from the Record and from nothing else.
type FindingStore struct {
	Pool *pgxpool.Pool // the tenant's outcome_rw login
	// Reader is the tenant's record_read login: the one path into the Record that Outcome's own login does not have.
	Reader chain.Queryer
	Rec    *chain.Appender
	// RollbackTimeout bounds the rollback after a failed write. It must be positive and is the deployment owner's to set (REQ-AGT-005): a store without one refuses to write.
	RollbackTimeout time.Duration
	// Watcher opens the post-remedy watch of a remedy that reached ACHIEVED with this FOUND finding, in the finding's own transaction (A1147). It must share this store's pool and Record appender. A
	// finding that asks for a watch is refused, with nothing written, when it is nil.
	Watcher *postremedy.Writer
}

var _ effectfinding.Store = (*FindingStore)(nil)

// Find returns the finding already on the Record for a read: the VERIFICATION_READ of this tenant and correlation whose object_ref is the read's id. A read id under another correlation is an error, never
// "not found": the id names one read, and a finding of a different write under it must not be taken for none. The chain is verified before it is believed.
func (s *FindingStore) Find(ctx context.Context, tenantID, correlationID, readID string) (effectfinding.Recorded, bool, error) {
	if err := needDeadline(ctx); err != nil {
		return effectfinding.Recorded{}, false, err
	}
	if s.Reader == nil {
		return effectfinding.Recorded{}, false, errors.New(errPrefix + "the finding store needs a Record reader")
	}
	rows, err := chain.ReadChain(ctx, s.Reader)
	if err != nil {
		return effectfinding.Recorded{}, false, fmt.Errorf("%sread the Record: %w", errPrefix, err)
	}
	if _, err := chain.VerifyRows(tenantID, rows); err != nil {
		return effectfinding.Recorded{}, false, fmt.Errorf("%sthe Record does not verify: %w", errPrefix, err)
	}
	for _, r := range rows {
		if r.EventType != eventRead || r.ObjectRef != readID {
			continue
		}
		if r.CorrelationID != correlationID {
			return effectfinding.Recorded{}, false, fmt.Errorf("%sthe read %s is on the Record under another correlation", errPrefix, readID)
		}
		var body struct {
			TenantID string `json:"tenant_id"`
		}
		if json.Unmarshal([]byte(r.Body), &body) != nil || body.TenantID != tenantID || r.Payload == nil {
			return effectfinding.Recorded{}, false, fmt.Errorf("%sthe event %s is not this tenant's finding", errPrefix, r.EventID)
		}
		var p struct {
			Answer          effectverify.Kind `json:"finding_answer"`
			PredicateResult string            `json:"predicate_result"`
		}
		if json.Unmarshal([]byte(*r.Payload), &p) != nil || p.Answer == "" {
			return effectfinding.Recorded{}, false, fmt.Errorf("%sthe event %s holds no finding", errPrefix, r.EventID)
		}
		return effectfinding.Recorded{EventID: r.EventID, Answer: p.Answer, PredicateResult: p.PredicateResult}, true, nil
	}
	return effectfinding.Recorded{}, false, nil
}

// Record appends the finding and records the slot finding in one transaction, the append first. If another delivery of the same read stored its slot finding first (the finding id is unique per tenant), it
// returns effectfinding.ErrAlreadyRecorded and stores nothing.
//
// A NOT_YET_KNOWN finding has no slot finding and so no unique key in the database: two deliveries of the same read that both pass Find at once could append two such events. That is harmless (both say
// NOT_YET_KNOWN about the same write, and recovery reads the latest) and is the only duplicate the store cannot refuse.
func (s *FindingStore) Record(ctx context.Context, w effectfinding.Write) (effectfinding.Recorded, error) {
	if err := needDeadline(ctx); err != nil {
		return effectfinding.Recorded{}, err
	}
	if s.RollbackTimeout <= 0 {
		return effectfinding.Recorded{}, errors.New(errPrefix + "the finding store needs a positive rollback timeout")
	}
	if s.Pool == nil || s.Rec == nil {
		return effectfinding.Recorded{}, errors.New(errPrefix + "the finding store needs a pool and an appender")
	}
	payload, err := w.Finding.Payload()
	if err != nil {
		return effectfinding.Recorded{}, err
	}
	if w.Slot != nil && (w.Slot.Epoch < 1 || w.Slot.Epoch > math.MaxInt32) {
		return effectfinding.Recorded{}, fmt.Errorf("%sthe slot epoch is out of range", errPrefix)
	}
	if wantsFindingWatch(w) && s.Watcher == nil {
		return effectfinding.Recorded{}, errNoWatcher
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return effectfinding.Recorded{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	rec, err := s.write(ctx, tx, w, payload)
	if err != nil {
		rbErr := rollback(ctx, tx, s.RollbackTimeout)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == pgUniqueViolation && pe.ConstraintName == findingKeyCon {
			return effectfinding.Recorded{}, errors.Join(effectfinding.ErrAlreadyRecorded, rbErr)
		}
		return effectfinding.Recorded{}, errors.Join(err, rbErr)
	}
	if err := tx.Commit(ctx); err != nil {
		return effectfinding.Recorded{}, fmt.Errorf("%scommit finding %s: %w", errPrefix, w.ReadID, err)
	}
	return rec, nil
}

// write appends the event and then writes the slot finding that names it. The order is the rule (PERD 32.4): the Record comes first.
func (s *FindingStore) write(ctx context.Context, tx pgx.Tx, w effectfinding.Write, payload any) (effectfinding.Recorded, error) {
	stored, err := s.Rec.Append(ctx, tx, chain.Event{TenantID: w.TenantID, CorrelationID: w.CorrelationID, WrittenBy: writer, Actor: writer, EventType: eventRead,
		ObjectRef: w.ReadID, SchemaVersion: effectfinding.SchemaVersion, Payload: payload})
	if err != nil {
		return effectfinding.Recorded{}, fmt.Errorf("%sappend %s: %w", errPrefix, eventRead, err)
	}
	if w.Slot != nil {
		if _, err := tx.Exec(ctx, `SELECT effect_slot_record_effect_finding($1, $2, $3, $4, $5, $6)`,
			w.ReadID, w.Slot.Key, int32(w.Slot.Epoch), string(w.Slot.State), w.Slot.AsOf.UTC(), stored.EventID); err != nil { // #nosec G115 -- Slot.Epoch is checked 1..MaxInt32 at the top of this function
			return effectfinding.Recorded{}, fmt.Errorf("%sthe slot finding: %w", errPrefix, err)
		}
	}
	if w.Settle {
		// A1167 (A985): an EFFECT_CONFIRMED finding of an UNKNOWN slot takes it to APPLIED, here, in the finding's own transaction. The database refuses a slot that is not UNKNOWN, and then the finding and
		// its event go with it. An absent finding never gets here: the writer sets Settle for a confirmed finding only, and this checks it again.
		if w.Slot == nil || w.Slot.State != effectfinding.SlotEffectConfirmed {
			return effectfinding.Recorded{}, fmt.Errorf("%sa settle rests on an EFFECT_CONFIRMED slot finding only", errPrefix)
		}
		if _, err := tx.Exec(ctx, `SELECT effect_slot_settle($1, $2, $3)`, w.Slot.Key, int32(w.Slot.Epoch), w.ReadID); err != nil { // #nosec G115 -- Slot.Epoch is checked 1..MaxInt32 at the top of this function
			return effectfinding.Recorded{}, fmt.Errorf("%sthe settle of the slot: %w", errPrefix, err)
		}
	}
	if wantsFindingWatch(w) {
		// the remedy reached ACHIEVED with this finding: its watch opens now, in this transaction, after the finding and its slot finding (A1147)
		if err := openWatch(ctx, tx, s.Watcher, w.TenantID, w.CorrelationID, w.Watch); err != nil {
			return effectfinding.Recorded{}, err
		}
	}
	return effectfinding.Recorded{EventID: stored.EventID, Answer: w.Finding.Answer}, nil
}

// wantsFindingWatch reports whether a finding is stored with a watch: only a FOUND finding that asked for one. The finding writer sets it only for an ACHIEVED verdict, and the store opens none for an
// answer that is not FOUND, whatever it is handed.
func wantsFindingWatch(w effectfinding.Write) bool {
	return w.Watch != nil && w.Finding.Answer == effectverify.Found
}
