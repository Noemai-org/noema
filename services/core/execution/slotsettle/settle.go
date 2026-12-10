package slotsettle

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	stateReserved   = "RESERVED"
	stateDispatched = "DISPATCHED"
	stateApplied    = "APPLIED"
	stateUnknown    = "UNKNOWN"
	stateReleased   = "RELEASED"

	effectConfirmed = "EFFECT_CONFIRMED"
	effectAbsent    = "EFFECT_ABSENT_CONFIRMED"
)

func (s *Settler) check() error {
	if s == nil || s.TenantID == "" || s.Pool == nil || s.Reader == nil || s.Rec == nil || s.RollbackTimeout <= 0 {
		return ErrConfig
	}
	return nil
}

// slotRow is a slot of the tenant, as the execution login reads it (row security gives it its own tenant's rows only).
type slotRow struct {
	key        string
	epoch      int32
	capability string
	state      string
	grant      string
}

// decision is what one slot is to do: a move (to, and the finding it rests on) or a reason to be left alone.
type decision struct {
	to        To
	findingID string
	skip      Reason
}

// Settle reads the tenant's verified Record for one correlation and settles the slots whose write Outcome has spoken about (A1113; INV-37, INV-38).
//
//   - A FOUND finding of the slot, under an ACHIEVED verdict of the receipt of the slot's holding grant, takes a DISPATCHED slot to APPLIED and writes EFFECT_SLOT_APPLIED naming the finding.
//   - A verdict UNKNOWN of that receipt takes a DISPATCHED slot to UNKNOWN and writes EFFECT_SLOT_UNKNOWN.
//   - Anything else moves nothing and says why: no verdict (silence, a receipt, a status code, a NOT_YET_KNOWN answer), a verdict that settles nothing, an absence (a release needs a new decision and
//     a new grant, and is not built here), contradictory findings, a slot that is not DISPATCHED. An UNKNOWN slot is never moved by Execution, and is left alone without a read or a write (A985, A1146):
//     it is moved only by the A985 finding, through the table trigger of migration 0059.
//
// Each move and its event are one transaction, the event appended first (PERD 32.4), through the tenant's execution login; a failure of either keeps neither. A replay finds the slot already moved, or the
// event already on the Record, and writes nothing. The context needs a deadline.
func (s *Settler) Settle(ctx context.Context, correlationID string) (Result, error) {
	if err := s.check(); err != nil {
		return Result{}, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, fmt.Errorf("%w: the context needs a deadline", ErrRequest)
	}
	if !correlationRe.MatchString(correlationID) {
		return Result{}, fmt.Errorf("%w: the correlation", ErrRequest)
	}
	rows, err := chain.ReadChain(ctx, s.Reader)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrRecord, err)
	}
	if _, err := chain.VerifyRows(s.TenantID, rows); err != nil {
		return Result{}, fmt.Errorf("%w: the chain does not verify: %w", ErrRecord, err)
	}
	f, err := factsOf(rows, correlationID)
	if err != nil {
		return Result{}, err
	}
	grants := f.grants()
	if len(grants) == 0 {
		return Result{}, nil
	}
	slots, err := s.slots(ctx, grants)
	if err != nil {
		return Result{}, err
	}
	var res Result
	for _, sl := range slots {
		d, err := s.decide(ctx, sl, f)
		if err != nil {
			return res, err
		}
		if d.skip != "" {
			res.Skips = append(res.Skips, Skip{SlotKey: sl.key, SlotEpoch: int64(sl.epoch), Reason: d.skip})
			continue
		}
		m, moved, err := s.move(ctx, correlationID, sl, d)
		if err != nil {
			return res, err
		}
		if !moved {
			res.Skips = append(res.Skips, Skip{SlotKey: sl.key, SlotEpoch: int64(sl.epoch), Reason: ReasonMovedByAnother})
			continue
		}
		res.Moves = append(res.Moves, m)
	}
	return res, nil
}

// slots reads the slots the correlation's receipts name by their holding grant.
func (s *Settler) slots(ctx context.Context, grants []string) ([]slotRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT slot_key, slot_epoch, capability_id, state, last_grant_id FROM effect_slot WHERE last_grant_id = ANY($1) ORDER BY slot_key, slot_epoch`, grants)
	if err != nil {
		return nil, fmt.Errorf("slotsettle: read the slots: %w", err)
	}
	defer rows.Close()
	var out []slotRow
	for rows.Next() {
		var r slotRow
		if err := rows.Scan(&r.key, &r.epoch, &r.capability, &r.state, &r.grant); err != nil {
			return nil, fmt.Errorf("slotsettle: read a slot: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("slotsettle: read the slots: %w", err)
	}
	return out, nil
}

// evidence is what the slot's own findings say, kept only where the Record agrees: a confirmation counts only when the event it names is, on the verified chain, a core-outcome finding of that read id
// with the answer FOUND. An absence counts whether or not the Record holds its event (the safer reading: it can only hold a slot back).
type evidence struct {
	confirmed *findingFact
	absent    bool
}

func (s *Settler) evidenceOf(ctx context.Context, sl slotRow, f facts) (evidence, error) {
	rows, err := s.Pool.Query(ctx, `SELECT finding_id, effect_state, read_ref FROM effect_slot_finding WHERE slot_key = $1 AND slot_epoch = $2`, sl.key, sl.epoch)
	if err != nil {
		return evidence{}, fmt.Errorf("slotsettle: read the findings of a slot: %w", err)
	}
	defer rows.Close()
	var ev evidence
	for rows.Next() {
		var id, state, ref string
		if err := rows.Scan(&id, &state, &ref); err != nil {
			return evidence{}, fmt.Errorf("slotsettle: read a finding of a slot: %w", err)
		}
		switch state {
		case effectAbsent:
			ev.absent = true
		case effectConfirmed:
			ff, ok := f.findings[ref]
			if !ok || ff.findingID != id || ff.answer != contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND {
				continue
			}
			if ev.confirmed == nil || ff.seq > ev.confirmed.seq {
				c := ff
				ev.confirmed = &c
			}
		}
	}
	if err := rows.Err(); err != nil {
		return evidence{}, fmt.Errorf("slotsettle: read the findings of a slot: %w", err)
	}
	return ev, nil
}

func (s *Settler) decide(ctx context.Context, sl slotRow, f facts) (decision, error) {
	switch sl.state {
	case stateReserved:
		return decision{skip: ReasonSlotNotDispatched}, nil
	case stateApplied, stateReleased:
		return decision{skip: ReasonSlotSettled}, nil
	case stateUnknown:
		// Execution never moves a slot out of UNKNOWN, whatever Outcome says (A1146 under A985): only the A985 finding does, through the table trigger of migration 0059. It is not read, not written, not an error.
		return decision{skip: ReasonSlotUnknown}, nil
	}
	v, hasVerdict := f.verdicts[sl.grant]
	if !hasVerdict {
		return decision{skip: ReasonNoVerdict}, nil
	}
	// the slot is DISPATCHED: an event of a move of this slot already on the Record is a replay, whatever the slot says now (the event and the move are one transaction, so this is a slot a later
	// writer put back, and no second event is written for it)
	if epoch := int64(sl.epoch); f.events[slotEventKey(EventApplied, sl.key, epoch)] || f.events[slotEventKey(EventUnknown, sl.key, epoch)] {
		return decision{skip: ReasonSlotSettled}, nil
	}
	switch v.verdict {
	case contracts.EnumsV3VerdictUNKNOWN:
		return decision{to: ToUnknown}, nil
	case contracts.EnumsV3VerdictACHIEVED:
		ev, err := s.evidenceOf(ctx, sl, f)
		if err != nil {
			return decision{}, err
		}
		switch {
		case ev.absent:
			return decision{skip: ReasonContradictoryEvidence}, nil
		case ev.confirmed == nil:
			return decision{skip: ReasonNoFoundFinding}, nil
		}
		return decision{to: ToApplied, findingID: ev.confirmed.findingID}, nil
	}
	ev, err := s.evidenceOf(ctx, sl, f)
	if err != nil {
		return decision{}, err
	}
	if ev.absent {
		return decision{skip: ReasonAbsenceIsNotASettlement}, nil
	}
	return decision{skip: ReasonVerdictNotSettling}, nil
}

// payloadOf builds the payload of the event of a move and checks every string of it against the contract's patterns before anything is written.
func payloadOf(sl slotRow, d decision) (eventType string, payload any, err error) {
	switch {
	case !slotKeyRe.MatchString(sl.key), !grantIDRe.MatchString(sl.grant), !packIDRe.MatchString(sl.capability), sl.epoch < 1, sl.epoch > math.MaxInt32:
		return "", nil, fmt.Errorf("%w: slot %q", ErrPayload, sl.key)
	}
	key, grant, capability := contracts.CommonV2SlotKey(sl.key), contracts.CommonV1GrantId(sl.grant), contracts.CommonV1PackId(sl.capability)
	if d.to == ToUnknown {
		return EventUnknown, contracts.RecordEventV4EffectSlotUnknownPayload{SlotKey: key, SlotEpoch: int64(sl.epoch), GrantId: grant, CapabilityId: capability}, nil
	}
	if !findingIDRe.MatchString(d.findingID) {
		return "", nil, fmt.Errorf("%w: the finding id of slot %q", ErrPayload, sl.key)
	}
	return EventApplied, contracts.RecordEventV4EffectSlotAppliedPayload{SlotKey: key, SlotEpoch: int64(sl.epoch), GrantId: grant, CapabilityId: capability, FindingId: contracts.CommonV1Id(d.findingID)}, nil
}

// move appends the event and advances the slot in one transaction on the tenant's execution login. The event is appended first: if it cannot be, nothing happens (PERD 32.4). The slot's state is read again
// after the append, which waits its turn on the chain head: a caller that lost the race finds the slot moved, rolls the event back and reports MOVED_BY_ANOTHER. The advance is the holder's own
// (effect_slot_advance, by the slot's holding grant, A944): it takes DISPATCHED to APPLIED or UNKNOWN and no other arrow.
func (s *Settler) move(ctx context.Context, correlationID string, sl slotRow, d decision) (Move, bool, error) {
	eventType, payload, err := payloadOf(sl, d)
	if err != nil {
		return Move{}, false, err
	}
	minor, ok := contracts.EventMinor(eventType) // the version that defines the payload, from the one contract table (A1136, D8); a type the table lacks is refused before anything is written
	if !ok {
		return Move{}, false, fmt.Errorf("%w: %s has no version in the contract table", ErrPayload, eventType)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Move{}, false, fmt.Errorf("slotsettle: begin: %w", err)
	}
	stored, err := s.Rec.Append(ctx, tx, chain.Event{TenantID: s.TenantID, CorrelationID: correlationID, WrittenBy: writer, Actor: writer, EventType: eventType, SchemaVersion: minor, ObjectRef: sl.grant, Payload: payload})
	if err != nil {
		return Move{}, false, errors.Join(fmt.Errorf("slotsettle: append %s: %w", eventType, err), s.rollback(ctx, tx))
	}
	var state string
	if err := tx.QueryRow(ctx, `SELECT state FROM effect_slot WHERE slot_key = $1 AND slot_epoch = $2`, sl.key, sl.epoch).Scan(&state); err != nil {
		return Move{}, false, errors.Join(fmt.Errorf("slotsettle: read the slot: %w", err), s.rollback(ctx, tx))
	}
	if state != stateDispatched {
		return Move{}, false, s.rollback(ctx, tx)
	}
	if _, err := tx.Exec(ctx, `SELECT effect_slot_advance($1, $2, $3, $4)`, sl.key, sl.epoch, string(d.to), sl.grant); err != nil {
		return Move{}, false, errors.Join(fmt.Errorf("slotsettle: move the slot to %s: %w", d.to, err), s.rollback(ctx, tx))
	}
	if err := tx.Commit(ctx); err != nil {
		return Move{}, false, fmt.Errorf("slotsettle: commit: %w", err)
	}
	return Move{SlotKey: sl.key, SlotEpoch: int64(sl.epoch), GrantID: sl.grant, To: d.to, EventID: stored.EventID, FindingID: d.findingID}, true, nil
}

// rollback rolls the transaction back on a context that keeps the caller's values but not its cancellation, with a deadline of its own, so that a stalled database cannot hold the connection.
func (s *Settler) rollback(ctx context.Context, tx pgx.Tx) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.RollbackTimeout)
	defer cancel()
	if err := tx.Rollback(rctx); err != nil {
		return fmt.Errorf("slotsettle: rollback: %w", err)
	}
	return nil
}
