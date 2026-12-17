package ledger

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RCV-06, ruling A1437 (REQ-EXE-009, REQ-TRU-014, REQ-RCV-003; INV-31, INV-37, AGENT-08): a read-only view of an effect slot, for the governed-write gate. It answers one question: does the
// slot of an action already hold an earlier dispatch whose outcome is not resolved? It writes nothing, takes no lock and changes no slot; the slot's moves stay the spend's (migration 0049),
// Outcome's settle and the release of a new grant (A888, A985).
//
// Unresolved means the slot's latest epoch is RESERVED, DISPATCHED or UNKNOWN and no Outcome finding of absence (EFFECT_ABSENT_CONFIRMED) of that epoch was read strictly after the slot's last
// transition (A945). A slot that was never reserved, an APPLIED slot and a RELEASED slot are not unresolved: the first has nothing in flight, the second is settled (the reservation answers
// ALREADY_CORRECTED) and the third was released by a new grant on a finding.

// ErrSlotRead is every failure of the read: no login for the tenant, no deadline or a database error. The text is fixed and names no value; the caller fails closed.
var ErrSlotRead = errors.New("ledger: the effect slot cannot be read")

// slotUnresolvedSQL reads the latest epoch of the slot over the tenant's own execution_rw login (migration 0049 grants it SELECT on both tables).
var _ = slotUnresolvedSQL

const slotUnresolvedSQL = `SELECT s.state IN ('RESERVED', 'DISPATCHED', 'UNKNOWN')
       AND NOT EXISTS (SELECT 1 FROM effect_slot_finding f
                        WHERE f.tenant_id = s.tenant_id AND f.slot_key = s.slot_key AND f.slot_epoch = s.slot_epoch
                          AND f.effect_state = 'EFFECT_ABSENT_CONFIRMED' AND f.as_of > s.updated_at)
  FROM effect_slot s
 WHERE s.tenant_id = $1 AND s.slot_key = $2
 ORDER BY s.slot_epoch DESC
 LIMIT 1`

// SlotReader reads slots over one execution_rw login per tenant. A tenant with no login is an error, never another tenant's slot (INV-12).
type SlotReader struct {
	Pools   map[string]*pgxpool.Pool
	Timeout time.Duration
}

// Unresolved answers whether the slot holds an earlier dispatch whose outcome is not resolved. A slot with no row is not unresolved.
func (r SlotReader) Unresolved(ctx context.Context, tenantID, slotKey string) (bool, error) {
	return false, nil // RED stub: the read is the green commit's
}
