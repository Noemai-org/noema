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

// PostconditionUnverified is whether the tenant's Record holds, for any dispatch of the key's capability and target, a verdict whose reason is POSTCONDITION_UNVERIFIED (PERD 30.2, A1549 D-2;
// REQ-RCV-001). It looks in every correlation of the tenant: such a write is never sent again (A1954), and a follow-up or a new conversation about the same target has a correlation of its own. A
// verdict names its receipt, the receipt its grant, and the grant's DISPATCH_ATTEMPTED the key. Like the dispatch count it fails closed: a verdict whose reason cannot be read counts, one
// whose receipt or dispatch cannot be traced counts against every key of its own correlation and of no other, and a question that cannot be answered is an error, never false.
func (k *KeyDispatches) PostconditionUnverified(ctx context.Context, key intake.DispatchKey) (bool, error) {
	rows, err := k.rows(ctx, key)
	if err != nil {
		return false, err
	}
	type ref struct{ correlation, id string }
	grantOf := map[ref]string{}       // receipt to grant, each within its correlation
	dispatches := map[ref][]*string{} // grant to the payloads of its DISPATCH_ATTEMPTED events
	var suspect []suspectVerdict      // the verdicts that count
	for _, r := range rows {
		switch r.EventType {
		case eventDispatchAttempted:
			grant := ref{r.CorrelationID, r.ObjectRef}
			dispatches[grant] = append(dispatches[grant], r.Payload)
		case eventReceipt:
			if id := receiptOf(r); id != "" {
				grantOf[ref{r.CorrelationID, id}] = r.ObjectRef
			}
		case eventVerdict:
			if r.AboutHandoff() {
				continue // it says that a person has the case, and nothing of a write
			}
			own := r.CorrelationID == key.CorrelationID
			if receipt, counts, read := unverifiedReceipt(r); counts && (own || read) {
				suspect = append(suspect, suspectVerdict{correlation: r.CorrelationID, receipt: receipt, own: own})
			}
		}
	}
	for _, v := range suspect {
		sent := dispatches[ref{v.correlation, grantOf[ref{v.correlation, v.receipt}]}]
		if len(sent) == 0 && v.own {
			return true, nil
		}
		for _, payload := range sent {
			if names(payload, key) || v.own && countsAgainst(payload, key) {
				return true, nil
			}
		}
	}
	return false, nil
}

// suspectVerdict is a verdict that counts: the receipt it names, empty when it names none, and whether it is of the key's own correlation.
type suspectVerdict struct {
	correlation, receipt string
	own                  bool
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

// unverifiedReceipt reads a VERDICT event: whether it counts, because its reason is POSTCONDITION_UNVERIFIED or cannot be read; whether the reason was read; and the receipt it names ("" when that
// cannot be read).
func unverifiedReceipt(r chain.Row) (receipt string, counts, read bool) {
	var p struct {
		Reason  string `json:"reason"`
		Verdict struct {
			ReceiptID string `json:"receipt_id"`
		} `json:"verdict"`
	}
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return "", true, false
	}
	return p.Verdict.ReceiptID, p.Reason == "" || p.Reason == reasonUnverified, p.Reason != ""
}
