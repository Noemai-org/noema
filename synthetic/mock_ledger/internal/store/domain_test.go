package store

import (
	"context"
	"strings"
	"testing"
)

// SYNTHETIC. SoT 34.1 item 9, INV-31, INV-32: the three governed writes of the ledger and what each refuses.

func applyOne(t *testing.T, st *Store, cmd string, params map[string]any, i int, slot string) ApplyResult {
	t.Helper()
	subject := params["subject"].(string)
	s, ok, err := st.ReadState(context.Background(), subject)
	if err != nil || !ok {
		t.Fatalf("read %s: %v %v", subject, ok, err)
	}
	r, err := st.Apply(context.Background(), ApplyRequest{Command: cmd, Params: params, IdempotencyKey: key(i), ExpectedVersion: s.VersionToken, SlotKey: slot})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAReversalOfAFailedDebitCreatesOneLinkedEntryAndMarksTheOriginal(t *testing.T) {
	st := newStore(t)
	if r := applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1001", "amount_minor": 125000}, 1, "fin.debit:ENT-1001"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
	tr, _ := st.Truth(context.Background())
	if tr.Records["ENT-1001"]["status"] != "REVERSED" {
		t.Fatalf("original: %v", tr.Records["ENT-1001"])
	}
	n := 0
	for id, f := range tr.Records {
		if strings.HasPrefix(id, "REV-") && f["original"] == "ENT-1001" && f["amount_minor"] == float64(125000) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d reversal entries linked to the original, want 1", n)
	}
}

func TestADebitThatSettledIsNotReversedAndMoreThanTheOriginalIsNotReturned(t *testing.T) {
	st := newStore(t)
	if r := applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1002", "amount_minor": 50000}, 1, "fin.debit:ENT-1002"); r.Code != "ORIGINAL_EFFECT_CONFIRMED" {
		t.Fatalf("got %+v", r)
	}
	if r := applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1001", "amount_minor": 125001}, 2, "fin.debit:ENT-1001"); r.Code != "MAGNITUDE_EXCEEDS_BOUND" {
		t.Fatalf("got %+v", r)
	}
	if r := applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1001", "amount_minor": 0}, 3, "fin.debit:ENT-1001"); r.Code != "PARAMETER_INVALID" {
		t.Fatalf("got %+v", r)
	}
}

func TestAReversedDebitIsNotReversedTwiceUnderANewSlot(t *testing.T) {
	st := newStore(t)
	applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1001", "amount_minor": 125000}, 1, "fin.debit:ENT-1001")
	if r := applyOne(t, st, "fin.cap.reverse_failed_debit", map[string]any{"subject": "ENT-1001", "amount_minor": 1}, 2, "another-slot"); r.Code != "ALREADY_CORRECTED" {
		t.Fatalf("got %+v", r)
	}
}

func TestAnUnmatchedUndeliveredChargeIsRefundedAndADeliveredOneIsNot(t *testing.T) {
	st := newStore(t)
	if r := applyOne(t, st, "fin.cap.refund_unmatched_charge", map[string]any{"subject": "ENT-1004", "amount_minor": 7500}, 1, "fin.charge:ENT-1004"); r.Code != "ORIGINAL_EFFECT_CONFIRMED" {
		t.Fatalf("got %+v", r)
	}
	if r := applyOne(t, st, "fin.cap.refund_unmatched_charge", map[string]any{"subject": "ENT-1003", "amount_minor": 7501}, 2, "fin.charge:ENT-1003"); r.Code != "MAGNITUDE_EXCEEDS_BOUND" {
		t.Fatalf("got %+v", r)
	}
	if r := applyOne(t, st, "fin.cap.refund_unmatched_charge", map[string]any{"subject": "ENT-1003", "amount_minor": 7500}, 3, "fin.charge:ENT-1003"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
}

func TestADisputeHoldMovesNoMoneyAndASecondHoldIsRefused(t *testing.T) {
	st := newStore(t)
	before, _ := st.Truth(context.Background())
	if r := applyOne(t, st, "fin.cap.place_dispute_hold", map[string]any{"subject": "ENT-1002"}, 1, "fin.hold:ENT-1002"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
	after, _ := st.Truth(context.Background())
	if len(after.Records) != len(before.Records) || after.Records["ENT-1002"]["amount_minor"] != before.Records["ENT-1002"]["amount_minor"] || after.Records["ENT-1002"]["hold"] != true {
		t.Fatalf("a hold changed more than the hold: %v", after.Records["ENT-1002"])
	}
	if r := applyOne(t, st, "fin.cap.place_dispute_hold", map[string]any{"subject": "ENT-1002"}, 2, "fin.hold:ENT-1002-b"); r.Code != "ALREADY_CORRECTED" {
		t.Fatalf("got %+v", r)
	}
}

func TestABatchHoldIsRefusedAtTheTarget(t *testing.T) { // A1334
	st := newStore(t)
	if r := applyOne(t, st, "fin.cap.place_dispute_hold", map[string]any{"subject": "ENT-1002", "subjects": []any{"ENT-1002", "ENT-1003"}}, 1, "fin.hold:batch"); r.Result != "REFUSED" || r.Code != "PARAMETER_INVALID" {
		t.Fatalf("got %+v", r)
	}
	truth, _ := st.Truth(context.Background())
	if truth.Records["ENT-1002"]["hold"] == true || truth.Records["ENT-1003"]["hold"] == true {
		t.Fatal("a batch hold stood a hold")
	}
}

func TestThereIsNoCommandToReleaseAHoldMoveOrAdjust(t *testing.T) {
	want := []string{"fin.cap.place_dispute_hold", "fin.cap.refund_unmatched_charge", "fin.cap.reverse_failed_debit"}
	got := CommandIDs()
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v", got)
		}
	}
}

// A1017: a held record refuses every writer, the other money command included.
func TestAHeldChargeRefusesItsRefund(t *testing.T) {
	st := newStore(t)
	if r := applyOne(t, st, "fin.cap.place_dispute_hold", map[string]any{"subject": "ENT-1003"}, 1, "fin.hold:ENT-1003"); r.Result != "APPLIED" {
		t.Fatalf("got %+v", r)
	}
	if r := applyOne(t, st, "fin.cap.refund_unmatched_charge", map[string]any{"subject": "ENT-1003", "amount_minor": 7500}, 2, "fin.charge:ENT-1003"); r.Code != "SUBJECT_HELD" {
		t.Fatalf("got %+v", r)
	}
}
