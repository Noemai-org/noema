package ledger_test

// RCV-06, ruling A1437 (REQ-EXE-009, REQ-TRU-014, REQ-RCV-003; INV-12, INV-31, AGENT-08). SYNTHETIC data only.
//
// The governed gate asks one read-only question of the effect slot: does it already hold an earlier dispatch whose outcome is not resolved? A DISPATCHED slot does. A finding of absence of
// that epoch read after the slot's last move resolves it; one read before that move does not (A945). A slot never reserved holds nothing. A tenant with no login is an error, never an answer.

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/ledger"
)

func (w *world) slotReader() ledger.SlotReader {
	return ledger.SlotReader{Pools: map[string]*pgxpool.Pool{tenant: w.exec}, Timeout: 5 * time.Second}
}

// plantFinding plants a finding row of the slot's epoch 1 through the admin login, `offset` from the slot's last move. Outcome's own writer is tested in outcome/store; only the row matters here.
func (w *world) plantFinding(t *testing.T, id, key, state, offset string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO effect_slot_finding (tenant_id, finding_id, slot_key, slot_epoch, as_of, read_ref, effect_state)
		SELECT tenant_id, $2, slot_key, slot_epoch, updated_at + $5::interval, 'evt_synthetic', $4 FROM effect_slot WHERE tenant_id = $1 AND slot_key = $3 AND slot_epoch = 1`,
		tenant, id, key, state, offset); err != nil {
		t.Fatalf("plant finding: %v", err)
	}
}

func TestA1437ADispatchedSlotHoldsAnUnresolvedEarlierDispatch(t *testing.T) {
	w := newWorld(t)
	g := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(g, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("spend: %+v, %v", res, err)
	}
	r := w.slotReader()
	if held, err := r.Unresolved(ctx(t), tenant, "orig:TX1"); err != nil || !held {
		t.Fatalf("a DISPATCHED slot: held %v, %v; want held", held, err)
	}
	// A finding of absence read before the slot's last move says nothing about this dispatch (A945).
	w.plantFinding(t, "fnd_early", "orig:TX1", "EFFECT_ABSENT_CONFIRMED", "-1 second")
	if held, err := r.Unresolved(ctx(t), tenant, "orig:TX1"); err != nil || !held {
		t.Fatalf("an absence read before the last move: held %v, %v; want still held", held, err)
	}
	// A finding of absence read after it resolves the slot: the earlier dispatch is known not to have taken effect.
	w.plantFinding(t, "fnd_late", "orig:TX1", "EFFECT_ABSENT_CONFIRMED", "1 second")
	if held, err := r.Unresolved(ctx(t), tenant, "orig:TX1"); err != nil || held {
		t.Fatalf("an absence read after the last move: held %v, %v; want not held", held, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1 AND slot_key = 'orig:TX1' AND state = 'DISPATCHED'`, tenant); n != 1 {
		t.Errorf("the read changed the slot: DISPATCHED rows = %d, want 1", n)
	}
}

func TestA1437ASlotNeverReservedHoldsNothing(t *testing.T) {
	w := newWorld(t)
	if held, err := w.slotReader().Unresolved(ctx(t), tenant, "orig:NONE"); err != nil || held {
		t.Fatalf("held %v, %v; want not held and no error", held, err)
	}
}

func TestA1437ASlotReadWithNoLoginOrNoDeadlineIsAnErrorNeverAnAnswer(t *testing.T) {
	w := newWorld(t)
	for name, r := range map[string]ledger.SlotReader{
		"another tenant": w.slotReader(),
		"no deadline":    {Pools: map[string]*pgxpool.Pool{tenant: w.exec}},
	} {
		tn := tenant
		if name == "another tenant" {
			tn = "ten_OTHER"
		}
		if held, err := r.Unresolved(ctx(t), tn, "orig:TX1"); !errors.Is(err, ledger.ErrSlotRead) || held {
			t.Errorf("%s: held %v, %v; want ErrSlotRead", name, held, err)
		}
	}
	if _, err := w.slotReader().Unresolved(ctx(t), tenant, ""); !errors.Is(err, ledger.ErrSlotRead) {
		t.Errorf("an empty key: %v; want ErrSlotRead", err)
	}
}
