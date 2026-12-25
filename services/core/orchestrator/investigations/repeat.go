package investigations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// This file counts the repeats of an evaluation that ended a wait and failed, and takes the investigation to ESCALATING after the last (A2160, OD-P-315; REQ-RES-005, REQ-STM-001; INV-07, INV-30, EC-E16). The
// count is the Record's: a repeat is one INVESTIGATION_RESUMED event about the investigation itself, appended before the repeat runs, so a process that stops in the middle of one has counted it.

// reasonRepeatsFailed is the fixed reason of the alert of an evaluation whose every repeat failed.
const reasonRepeatsFailed = "EVALUATION_REPEATS_FAILED"

// RepeatStep is what is to be done about a failed evaluation. The zero step is nothing.
type RepeatStep struct {
	Repeat int // the number of the repeat that begins, from 1
	GaveUp int // the number of repeats that failed: the investigation goes to ESCALATING
}

// Repeat records the next repeat of an evaluation a trigger began, or that the last one failed. It locks the row, asks next, and does what it says in the same transaction, so of two workers the second one's
// next sees what the first one recorded. An investigation that is no longer EVALUATING at inv's version is ErrStaleVersion. A repeat moves nothing; the escalation moves the row once, with the operator's
// alert. It never reaches ESCALATED: that needs a handoff that was verified (A1850).
func (s *Store) Repeat(ctx context.Context, tenantID string, m *orchestrator.Machine, inv orchestrator.Investigation, next func(ctx context.Context, correlationID string) (RepeatStep, error)) (RepeatStep, error) {
	if err := needDeadline(ctx); err != nil {
		return RepeatStep{}, err
	}
	if err := s.readyToWrite(); err != nil {
		return RepeatStep{}, err
	}
	if m == nil || next == nil || !tenantRe.MatchString(tenantID) || !investigationRe.MatchString(inv.ID) {
		return RepeatStep{}, fmt.Errorf("%w: a repeat names a tenant and an investigation", ErrRequest)
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return RepeatStep{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer rollback(ctx, tx)
	row, err := lockRow(ctx, tx, tenantID, inv.ID)
	if err != nil {
		return RepeatStep{}, err
	}
	if row.inv.State != "EVALUATING" || row.inv.Version != inv.Version {
		return RepeatStep{}, fmt.Errorf("%w: the row is %s at version %d", orchestrator.ErrStaleVersion, row.inv.State, row.inv.Version)
	}
	step, err := next(ctx, row.corr)
	if err != nil || step == (RepeatStep{}) {
		return RepeatStep{}, err
	}
	if step.GaveUp > 0 {
		err = s.giveUp(ctx, tx, tenantID, m, row, step.GaveUp)
	} else {
		_, err = s.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: row.corr, WrittenBy: emitter, Actor: emitter, EventType: eventResumed, ObjectRef: inv.ID,
			Payload: map[string]any{"investigation_id": inv.ID, "state_version": inv.Version, "repeat": step.Repeat}})
	}
	if err != nil {
		return RepeatStep{}, fmt.Errorf("%srecord the repeat: %w", errPrefix, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RepeatStep{}, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	return step, nil
}

func (s *Store) giveUp(ctx context.Context, tx pgx.Tx, tenantID string, m *orchestrator.Machine, row lockedRow, repeats int) error {
	_, ch, err := m.Apply(row.inv, orchestrator.Command{To: "ESCALATING", ExpectedVersion: row.inv.Version})
	if err != nil {
		return err
	}
	if err := s.move(ctx, tx, tenantID, row.corr, ch); err != nil {
		return err
	}
	return s.alert(ctx, tx, tenantID, row.corr, ch.ID, map[string]any{"reason": reasonRepeatsFailed, "repeats": repeats})
}

// RepeatsOf counts the recorded repeats of the evaluation that inv's version is. An earlier wait's do not count, nor does a person's resume, which names the intent. One that cannot be read is an error, never
// a smaller count.
func RepeatsOf(rows []chain.Row, inv orchestrator.Investigation) (int, error) {
	n := 0
	for _, r := range rows {
		if r.EventType != eventResumed || r.ObjectRef != inv.ID {
			continue
		}
		var p struct {
			Version int64 `json:"state_version"`
		}
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || p.Version < 1 {
			return 0, errors.New(errPrefix + "a recorded repeat cannot be read")
		}
		if p.Version == inv.Version {
			n++
		}
	}
	return n, nil
}
