package ledger_test

// EXE-14 slice 2 (A943, A888, A944; REQ-EXE-009; INV-03, INV-31, INV-37, AGENT-08). SYNTHETIC data only.
//
// A governed write reserves its effect slot in the spend transaction: the reservation, the spend of the grant and the Record events of the spend commit together or not at all. The
// slot is then DISPATCHED, because the spend is the last step before the write. A slot that is not free (another holder, or the same key to be verified by it, or already corrected)
// means no spend, no event and no dispatch. The grant stays ISSUED. The slot key and epoch are those of the grant (decision-grant.v2).

import (
	"fmt"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// slotGrant issues a decision-grant.v2 grant for a governed write on the slot `key`: its own target, so every grant has its own dispatch key (the key's budget never answers in place of the slot).
func slotGrant(w *world, t *testing.T, n int, key string) controller.Grant {
	t.Helper()
	return w.issue(t, n, func(g *controller.Grant) {
		g.SchemaVersion, g.SlotKey, g.SlotEpoch = "2.0", key, 1
		g.TargetRef = fmt.Sprintf("TX%d", n)
	})
}

func governedSpend(g controller.Grant, logical string) controller.SpendCommand {
	return controller.SpendCommand{Grant: g, IdempotencyKey: "idem-" + g.GrantID, LogicalAction: logical, GovernedWrite: true}
}

type slotRow struct {
	Epoch                      int
	State, Capability, Logical string
	LastGrant                  string
}

func (w *world) slot(t *testing.T, key string) slotRow {
	t.Helper()
	var r slotRow
	if err := w.admin.QueryRow(ctx(t), `SELECT slot_epoch, state, capability_id, logical_key, last_grant_id FROM effect_slot WHERE tenant_id = $1 AND slot_key = $2 ORDER BY slot_epoch DESC LIMIT 1`, tenant, key).
		Scan(&r.Epoch, &r.State, &r.Capability, &r.Logical, &r.LastGrant); err != nil {
		t.Fatalf("slot %s: %v", key, err)
	}
	return r
}

// Nothing of the grant was written: it is ISSUED, not spent, and has no idempotency record, no GRANT_SPENT and no DISPATCH_ATTEMPTED.
func (w *world) wroteNothingFor(t *testing.T, g controller.Grant) {
	t.Helper()
	if n := w.countOf(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'ISSUED'`, tenant, g.GrantID); n != 1 {
		t.Errorf("the grant %s is no longer ISSUED", g.GrantID)
	}
	if n := w.countOf(t, `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, tenant, g.GrantID); n != 0 {
		t.Errorf("grant_spend rows of %s = %d, want 0", g.GrantID, n)
	}
	if n := w.countOf(t, `SELECT count(*) FROM idempotency_record WHERE tenant_id = $1 AND idempotency_key = $2`, tenant, "idem-"+g.GrantID); n != 0 {
		t.Errorf("idempotency records of %s = %d, want 0", g.GrantID, n)
	}
	if n := w.countOf(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type IN ('GRANT_SPENT','DISPATCH_ATTEMPTED')`, tenant, g.GrantID); n != 0 {
		t.Errorf("Record events of the spend of %s = %d, want 0", g.GrantID, n)
	}
}

// A943, A888: the spend of a governed write reserves the slot in its own transaction, and the slot is DISPATCHED when the spend commits.
func TestAGovernedSpendReservesTheGrantsSlotInTheSpendTransactionAndMarksItDispatched(t *testing.T) {
	w := newWorld(t)
	g := slotGrant(w, t, 1, "orig:TX1")
	res, err := w.led.Spend(ctx(t), governedSpend(g, "REVERSE_FAILED_DEBIT"))
	if err != nil || !res.Spent || res.SlotAnswer != "" {
		t.Fatalf("result %+v, %v; want the grant spent and the slot reserved", res, err)
	}
	// A1005: the slot's logical key is the write's idempotency key; the capability is an attribute of the slot and no part of its key (INV-31).
	if got := w.slot(t, "orig:TX1"); got != (slotRow{1, "DISPATCHED", capab, "idem-" + g.GrantID, g.GrantID}) {
		t.Fatalf("the slot after the spend: %+v", got)
	}
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1`, tenant); n != 1 {
		t.Fatalf("effect_slot rows = %d, want 1", n)
	}
}

// An ordinary write reserves no slot.
func TestAnOrdinarySpendReservesNoSlot(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1)
	if res, err := w.led.Spend(ctx(t), spendOf(g)); err != nil || !res.Spent {
		t.Fatalf("result %+v, %v", res, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1`, tenant); n != 0 {
		t.Fatalf("effect_slot rows = %d, want 0", n)
	}
}

// A888, INV-37: a second holder of the same original (another capability's write, or the same capability with another logical key) gets REMEDY_SLOT_TAKEN: nothing is spent, recorded or dispatched.
func TestAGovernedSpendOfAnotherHolderOfTheSlotWritesNothing(t *testing.T) {
	w := newWorld(t)
	first := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(first, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("the first holder: %+v, %v", res, err)
	}
	second := slotGrant(w, t, 2, "orig:TX1")
	res, err := w.led.Spend(ctx(t), governedSpend(second, "REFUND_UNMATCHED_CHARGE"))
	if err != nil || res.Spent || res.SlotAnswer != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("result %+v, %v; want REMEDY_SLOT_TAKEN and nothing spent", res, err)
	}
	w.wroteNothingFor(t, second)
	if got := w.slot(t, "orig:TX1"); got.LastGrant != first.GrantID || got.State != "DISPATCHED" {
		t.Fatalf("the slot stays with its holder: %+v", got)
	}
}

// A986: a grant refused because its slot is held stays ISSUED (no new void reason) and cannot be spent while the slot is held: each further attempt is refused the same way and writes nothing.
func TestAGrantRefusedByAHeldSlotStaysIssuedAndCannotBeSpentWhileTheSlotIsHeld(t *testing.T) {
	w := newWorld(t)
	first := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(first, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("the first holder: %+v, %v", res, err)
	}
	refused := slotGrant(w, t, 2, "orig:TX1")
	for attempt := 1; attempt <= 3; attempt++ {
		res, err := w.led.Spend(ctx(t), governedSpend(refused, "REFUND_UNMATCHED_CHARGE"))
		if err != nil || res.Spent || res.SlotAnswer != "REMEDY_SLOT_TAKEN" {
			t.Fatalf("attempt %d: %+v, %v; want REMEDY_SLOT_TAKEN and nothing spent", attempt, res, err)
		}
		w.wroteNothingFor(t, refused)
	}
	if n := w.countOf(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'VOID'`, tenant, refused.GrantID); n != 0 {
		t.Fatalf("a grant refused by a held slot is not void: %d", n)
	}
}

// A888: the same holder under a new grant, on a slot that has been dispatched, is told to verify by the key and not to send: nothing is spent or recorded.
func TestAGovernedSpendOfTheSameHolderOnADispatchedSlotIsToVerifyByKeyAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	first := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(first, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("the first spend: %+v, %v", res, err)
	}
	retry := slotGrant(w, t, 2, "orig:TX1")
	same := governedSpend(retry, "REVERSE_FAILED_DEBIT")
	same.IdempotencyKey = "idem-" + first.GrantID // A1005: the same write is the same idempotency key, under a new grant
	res, err := w.led.Spend(ctx(t), same)
	if err != nil || res.Spent || res.SlotAnswer != "VERIFY_BY_KEY" {
		t.Fatalf("result %+v, %v; want VERIFY_BY_KEY and nothing spent", res, err)
	}
	w.wroteNothingFor(t, retry)
}

// A1005, A916: the slot's holder is told by the write's idempotency key and not by the logical action: a second write of the same capability with the same logical action but another
// idempotency key is another holder, so REMEDY_SLOT_TAKEN, never VERIFY_BY_KEY (which would let a different write be verified as the first).
func TestAGovernedSpendOfAnotherWriteWithTheSameLogicalActionIsRemedySlotTaken(t *testing.T) {
	w := newWorld(t)
	first := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(first, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("the first spend: %+v, %v", res, err)
	}
	other := slotGrant(w, t, 2, "orig:TX1")
	res, err := w.led.Spend(ctx(t), governedSpend(other, "REVERSE_FAILED_DEBIT")) // its idempotency key is its own
	if err != nil || res.Spent || res.SlotAnswer != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("result %+v, %v; want REMEDY_SLOT_TAKEN and nothing spent", res, err)
	}
	w.wroteNothingFor(t, other)
}

// A1005, SR P1 on noema#1364, INV-37: the epoch signed in the grant is the epoch the spend reserves. A grant for another epoch than the one the slot is at (a stale grant, for a slot that has
// been released since, or a grant with no epoch) writes nothing, spends nothing and leaves the slot as it was: the grant stays ISSUED and a decision older than a finding never writes.
func TestAGovernedSpendWhoseGrantEpochIsNotTheReservedEpochWritesNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		epoch int64
	}{{"a grant for a later epoch", 2}, {"a grant with no epoch", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			g := w.issue(t, 1, func(g *controller.Grant) {
				g.SchemaVersion, g.SlotKey, g.SlotEpoch = "2.0", "orig:TX1", tc.epoch
			})
			res, err := w.led.Spend(ctx(t), governedSpend(g, "REVERSE_FAILED_DEBIT"))
			if err != nil || res.Spent || res.SlotAnswer != "SLOT_EPOCH_STALE" {
				t.Fatalf("result %+v, %v; want SLOT_EPOCH_STALE and nothing spent", res, err)
			}
			w.wroteNothingFor(t, g)
			if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1`, tenant); n != 0 {
				t.Fatalf("effect_slot rows = %d, want 0: the reservation rolled back with the spend", n)
			}
		})
	}
}

// A1005, A943: a decision-grant.v2 grant that names a slot key needs its slot whatever the plan step says: GovernedWrite is a hint of the plan source and never the reason a slot is skipped.
func TestAV2GrantWithASlotKeyReservesItsSlotEvenWhenTheStepIsNotMarkedGoverned(t *testing.T) {
	w := newWorld(t)
	g := slotGrant(w, t, 1, "orig:TX1")
	cmd := governedSpend(g, "REVERSE_FAILED_DEBIT")
	cmd.GovernedWrite = false
	if res, err := w.led.Spend(ctx(t), cmd); err != nil || !res.Spent {
		t.Fatalf("result %+v, %v; want the grant spent and its slot reserved", res, err)
	}
	if got := w.slot(t, "orig:TX1"); got.State != "DISPATCHED" || got.LastGrant != g.GrantID {
		t.Fatalf("the slot after the spend: %+v", got)
	}
}

// A943, A944: a governed write whose grant names no slot key is refused by the database in the spend transaction itself (fail closed): an error, and nothing written.
func TestAGovernedSpendWithAGrantThatNamesNoSlotKeyIsRefusedAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1) // a v1 grant: no slot key
	res, err := w.led.Spend(ctx(t), governedSpend(g, "REVERSE_FAILED_DEBIT"))
	if err == nil || res.Spent {
		t.Fatalf("result %+v, %v; want an error and nothing spent", res, err)
	}
	w.wroteNothingFor(t, g)
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1`, tenant); n != 0 {
		t.Fatalf("effect_slot rows = %d, want 0", n)
	}
}

// REQ-EXE-009 acceptance: concurrent remedy attempts on one original give one effect. Eight holders race for one slot: exactly one grant is spent, the others are told the slot is taken
// (or, when the database has to serialise them, are refused the same way), and the table holds one row.
func TestConcurrentGovernedSpendsOfOneSlotSpendExactlyOneGrant(t *testing.T) {
	w := newWorld(t)
	const racers = 8
	grants := make([]controller.Grant, racers)
	for i := range grants {
		grants[i] = slotGrant(w, t, i+1, "orig:TX1")
	}
	results := make([]controller.SpendResult, racers)
	errs := make([]error, racers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range grants {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = w.led.Spend(ctx(t), governedSpend(grants[i], fmt.Sprintf("REMEDY_%d", i)))
		}(i)
	}
	close(start)
	wg.Wait()
	spent := 0
	for i, r := range results {
		if errs[i] == nil && r.Spent {
			spent++
			continue
		}
		if errs[i] == nil && r.SlotAnswer != "REMEDY_SLOT_TAKEN" {
			t.Errorf("racer %d: %+v, want REMEDY_SLOT_TAKEN or a refusal", i, r)
		}
		w.wroteNothingFor(t, grants[i])
	}
	if spent != 1 {
		t.Fatalf("spent grants = %d, want exactly 1 (errors %v)", spent, errs)
	}
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1 AND slot_key = 'orig:TX1'`, tenant); n != 1 {
		t.Fatalf("effect_slot rows = %d, want 1", n)
	}
}
