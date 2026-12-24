package slotsettle

import (
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// facts.go reads Outcome's output from the verified rows of the tenant's chain, for one correlation. Execution never imports Outcome: the hand-off is the Record (INV-38, SoT 51). A row is believed only when the
// emitter is the one that owns its type (core-outcome for a verdict and a finding, core-execution for a receipt and for the package's own events), and a row of the correlation that does not decode as its
// contract defines it is an error, never "no verdict" (fail closed, as execution/recovery's findings do).

const (
	eventReceipt = "RECEIPT"
	eventVerdict = "VERDICT"
	eventRead    = "VERIFICATION_READ"
)

type verdictFact struct {
	seq     int64
	verdict contracts.EnumsV3Verdict
}

type findingFact struct {
	seq       int64
	findingID string
	answer    contracts.RecordEventV4EffectFindingPayloadFindingAnswer
}

type facts struct {
	receipts map[string]string      // receipt id to the grant it was written for (RECEIPT rows of the correlation)
	verdicts map[string]verdictFact // grant id to the latest verdict of Outcome about the receipt of that grant
	findings map[string]findingFact // event id of a find_effect finding to what it says
	events   map[string]bool        // slotEventKey of the slot events already on the Record
}

func slotEventKey(eventType, slotKey string, epoch int64) string {
	return fmt.Sprintf("%s|%s|%d", eventType, slotKey, epoch)
}

func (f facts) grants() []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range f.receipts {
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

// factsOf reads the correlation's rows. Rows of other correlations are never looked at.
func factsOf(rows []chain.Row, correlationID string) (facts, error) {
	f := facts{receipts: map[string]string{}, verdicts: map[string]verdictFact{}, findings: map[string]findingFact{}, events: map[string]bool{}}
	type rawVerdict struct {
		receiptID string
		fact      verdictFact
	}
	var raw []rawVerdict
	for _, r := range rows {
		if r.CorrelationID != correlationID || r.AboutHandoff() { // a verdict about a handoff is about no receipt (A1891)
			continue
		}
		switch {
		case r.EventType == eventReceipt && r.WrittenBy == writer:
			var p contracts.RecordEventV4ReceiptServedPayload
			if err := decode(r, &p); err != nil {
				return facts{}, err
			}
			if r.ObjectRef != string(p.GrantId) {
				return facts{}, fmt.Errorf("%w: the receipt event %s names another grant than its payload", ErrRecord, r.EventID)
			}
			f.receipts[string(p.ReceiptId)] = string(p.GrantId)
		case r.EventType == eventVerdict && r.WrittenBy == outcomeWriter:
			var p contracts.RecordEventV4VerdictServedPayload
			if err := decode(r, &p); err != nil {
				return facts{}, err
			}
			raw = append(raw, rawVerdict{receiptID: string(p.Verdict.ReceiptId), fact: verdictFact{seq: r.Seq, verdict: p.Verdict.Verdict}})
		case r.EventType == eventRead && r.WrittenBy == outcomeWriter:
			isFinding, err := hasFindingAnswer(r)
			if err != nil {
				return facts{}, err
			}
			if !isFinding {
				continue // a plain read of the target is no finding
			}
			var p contracts.RecordEventV4EffectFindingPayload
			if err := decode(r, &p); err != nil {
				return facts{}, err
			}
			f.findings[r.EventID] = findingFact{seq: r.Seq, findingID: r.ObjectRef, answer: p.FindingAnswer}
		case r.EventType == EventApplied && r.WrittenBy == writer:
			var p contracts.RecordEventV4EffectSlotAppliedPayload
			if err := decode(r, &p); err != nil {
				return facts{}, err
			}
			f.events[slotEventKey(EventApplied, string(p.SlotKey), p.SlotEpoch)] = true
		case r.EventType == EventUnknown && r.WrittenBy == writer:
			var p contracts.RecordEventV4EffectSlotUnknownPayload
			if err := decode(r, &p); err != nil {
				return facts{}, err
			}
			f.events[slotEventKey(EventUnknown, string(p.SlotKey), p.SlotEpoch)] = true
		}
	}
	for _, v := range raw {
		grant, ok := f.receipts[v.receiptID]
		if !ok {
			continue // a verdict of a receipt that is no receipt of this correlation is no verdict of its slots
		}
		if cur, seen := f.verdicts[grant]; !seen || v.fact.seq > cur.seq {
			f.verdicts[grant] = v.fact
		}
	}
	return f, nil
}

func decode(r chain.Row, into any) error {
	if r.Payload == nil {
		return fmt.Errorf("%w: the %s event %s has no payload", ErrRecord, r.EventType, r.EventID)
	}
	if err := json.Unmarshal([]byte(*r.Payload), into); err != nil {
		return fmt.Errorf("%w: the %s event %s: %w", ErrRecord, r.EventType, r.EventID, err)
	}
	return nil
}

// hasFindingAnswer reports whether a VERIFICATION_READ payload is a find_effect finding (it has a finding_answer) and not a plain read.
func hasFindingAnswer(r chain.Row) (bool, error) {
	if r.Payload == nil {
		return false, nil
	}
	var head map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*r.Payload), &head); err != nil {
		return false, fmt.Errorf("%w: the %s event %s: %w", ErrRecord, r.EventType, r.EventID, err)
	}
	_, ok := head["finding_answer"]
	return ok, nil
}
