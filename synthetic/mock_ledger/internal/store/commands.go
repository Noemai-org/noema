package store

import "fmt"

// The ledger's commands and its synthetic records. Every record, name and amount is invented (SYNTHETIC). The three commands
// are the governed writes of SoT 34.1 item 9; there is no command to release a hold, move money or adjust a balance (BD-08).
var commands = map[string]command{
	"fin.cap.reverse_failed_debit":    reverseFailedDebit,
	"fin.cap.refund_unmatched_charge": refundUnmatchedCharge,
	"fin.cap.place_dispute_hold":      placeDisputeHold,
}

func seedRecords() map[string]map[string]any {
	return map[string]map[string]any{
		"ENT-1001": {"kind": "DEBIT", "status": "FAILED", "amount_minor": 125000, "currency": "NGN", "corrected_minor": 0, "label": "SYNTHETIC failed debit"},
		"ENT-1002": {"kind": "DEBIT", "status": "SETTLED", "amount_minor": 50000, "currency": "NGN", "corrected_minor": 0, "label": "SYNTHETIC settled debit"},
		"ENT-1003": {"kind": "CHARGE", "matched": false, "delivered": false, "amount_minor": 7500, "currency": "NGN", "label": "SYNTHETIC unmatched charge"},
		"ENT-1004": {"kind": "CHARGE", "matched": false, "delivered": true, "amount_minor": 7500, "currency": "NGN", "label": "SYNTHETIC delivered charge"},
		"ENT-1005": {"kind": "DEBIT", "status": "FAILED", "amount_minor": 20000, "currency": "NGN", "corrected_minor": 0, "label": "SYNTHETIC failed debit"},
	}
}

func copyFacts(f map[string]any) map[string]any {
	out := make(map[string]any, len(f))
	for k, v := range f {
		out[k] = v
	}
	return out
}

func refuse(code string) outcome { return outcome{Refusal: code} }

// amount reads the positive whole-number amount of a command, or false.
func amount(params map[string]any) (int64, bool) {
	a, ok := toInt(params["amount_minor"])
	return a, ok && a >= 1
}

func reverseFailedDebit(facts, params map[string]any) outcome {
	if facts["hold"] == true {
		return refuse("SUBJECT_HELD") // A1017: a dispute hold stops every writer
	}
	if facts["kind"] != "DEBIT" {
		return refuse("SUBJECT_NOT_ELIGIBLE")
	}
	if facts["status"] == "SETTLED" {
		return refuse("ORIGINAL_EFFECT_CONFIRMED")
	}
	orig, _ := toInt(facts["amount_minor"])
	done, _ := toInt(facts["corrected_minor"])
	if facts["status"] != "FAILED" || done >= orig {
		return refuse("ALREADY_CORRECTED")
	}
	amt, ok := amount(params)
	if !ok {
		return refuse("PARAMETER_INVALID")
	}
	if amt > orig-done {
		return refuse("MAGNITUDE_EXCEEDS_BOUND")
	}
	f := copyFacts(facts)
	f["corrected_minor"] = done + amt
	if done+amt == orig {
		f["status"] = "REVERSED"
	}
	id := fmt.Sprintf("REV-%s-%d", params["subject"], done+amt)
	return outcome{Facts: f, NewRecords: []newRecord{{ID: id, Facts: map[string]any{"kind": "REVERSAL", "original": params["subject"], "amount_minor": amt, "currency": facts["currency"], "label": "SYNTHETIC reversal entry"}}}}
}

func refundUnmatchedCharge(facts, params map[string]any) outcome {
	if facts["hold"] == true {
		return refuse("SUBJECT_HELD")
	}
	if facts["kind"] != "CHARGE" {
		return refuse("SUBJECT_NOT_ELIGIBLE")
	}
	if facts["delivered"] == true {
		return refuse("ORIGINAL_EFFECT_CONFIRMED")
	}
	if facts["refunded"] == true {
		return refuse("ALREADY_CORRECTED")
	}
	if facts["matched"] == true {
		return refuse("SUBJECT_NOT_ELIGIBLE")
	}
	orig, _ := toInt(facts["amount_minor"])
	amt, ok := amount(params)
	if !ok {
		return refuse("PARAMETER_INVALID")
	}
	if amt > orig {
		return refuse("MAGNITUDE_EXCEEDS_BOUND")
	}
	f := copyFacts(facts)
	f["refunded"] = true
	id := fmt.Sprintf("REF-%s", params["subject"])
	return outcome{Facts: f, NewRecords: []newRecord{{ID: id, Facts: map[string]any{"kind": "REFUND", "original": params["subject"], "amount_minor": amt, "currency": facts["currency"], "label": "SYNTHETIC refund entry"}}}}
}

// placeDisputeHold moves no money; nothing here can release it. While it stands, no command and no outside writer changes the record (A1017).
func placeDisputeHold(facts, params map[string]any) outcome {
	for k := range params {
		if k != "subject" { // A1334: one hold on one record; a batch of subjects, or anything else, is refused here, at the target
			return refuse("PARAMETER_INVALID")
		}
	}
	if facts["hold"] == true {
		return refuse("ALREADY_CORRECTED")
	}
	f := copyFacts(facts)
	f["hold"] = true
	return outcome{Facts: f}
}
