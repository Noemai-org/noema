package trustpg

import (
	"context"
	"encoding/json"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	eventReceipt = "RECEIPT"
	eventVerdict = "VERDICT"
	// reasonUnverified is Outcome's reason for a verdict on a write the target acknowledged and whose effect it does not show (PERD 29.1; VerifierReason of the Record contract).
	reasonUnverified = "POSTCONDITION_UNVERIFIED"
)

// PostconditionUnverified is whether the tenant's Record holds, for any dispatch of the key, a verdict whose reason is POSTCONDITION_UNVERIFIED (PERD 30.2, A1549 D-2; REQ-RCV-001). A
// verdict names its receipt, the receipt its grant, and the grant's DISPATCH_ATTEMPTED the key. Like the dispatch count it fails closed: a verdict whose reason cannot be read counts, one
// whose receipt or dispatch cannot be traced counts against every key of its correlation, and a question that cannot be answered is an error, never false.
func (k *KeyDispatches) PostconditionUnverified(ctx context.Context, key intake.DispatchKey) (bool, error) {
	rows, err := k.rows(ctx, key)
	if err != nil {
		return false, err
	}
	grantOf := map[string]string{}       // receipt to grant
	dispatches := map[string][]*string{} // grant to the payloads of its DISPATCH_ATTEMPTED events
	var suspect []string                 // the receipts of the verdicts that count; empty for a verdict that names none
	for _, r := range rows {
		if r.CorrelationID != key.CorrelationID {
			continue
		}
		switch r.EventType {
		case eventDispatchAttempted:
			dispatches[r.ObjectRef] = append(dispatches[r.ObjectRef], r.Payload)
		case eventReceipt:
			if id := receiptOf(r); id != "" {
				grantOf[id] = r.ObjectRef
			}
		case eventVerdict:
			if receipt, counts := unverifiedReceipt(r); counts {
				suspect = append(suspect, receipt)
			}
		}
	}
	for _, receipt := range suspect {
		sent := dispatches[grantOf[receipt]]
		if len(sent) == 0 {
			return true, nil
		}
		for _, payload := range sent {
			if countsAgainst(payload, key) {
				return true, nil
			}
		}
	}
	return false, nil
}

// receiptOf is the receipt a RECEIPT event is about, or "" when it cannot be read.
func receiptOf(r chain.Row) string {
	var p struct {
		ReceiptID string `json:"receipt_id"`
	}
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return ""
	}
	return p.ReceiptID
}

// unverifiedReceipt reads a VERDICT event: whether it counts, because its reason is POSTCONDITION_UNVERIFIED or cannot be read, and the receipt it names ("" when that cannot be read).
func unverifiedReceipt(r chain.Row) (receipt string, counts bool) {
	var p struct {
		Reason  string `json:"reason"`
		Verdict struct {
			ReceiptID string `json:"receipt_id"`
		} `json:"verdict"`
	}
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return "", true
	}
	return p.Verdict.ReceiptID, p.Reason == "" || p.Reason == reasonUnverified
}
