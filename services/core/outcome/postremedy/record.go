package postremedy

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const slotEffectConfirmd = "EFFECT_CONFIRMED"

// verifiedRows reads the tenant's whole chain through the Record read login and verifies it from genesis before anything on it is believed (the same read as outcome/store.FindingStore.Find).
func (w *Writer) verifiedRows(ctx context.Context, tenantID string) ([]chain.Row, error) {
	rows, err := chain.ReadChain(ctx, w.Reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadableRecord, err)
	}
	if _, err := chain.VerifyRows(tenantID, rows); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadableRecord, err)
	}
	return rows, nil
}

// bodyTenant is the tenant the signed body of a row names.
func bodyTenant(r chain.Row) string {
	var b struct {
		TenantID string `json:"tenant_id"`
	}
	if json.Unmarshal([]byte(r.Body), &b) != nil {
		return ""
	}
	return b.TenantID
}

// openedFor finds the POST_REMEDY_WATCH_OPENED that Outcome wrote for a decision: its watch id, or false when the Record holds none. An event of that type and emitter that is not the contract's payload
// is an error of its own, never skipped: a watch that cannot be read cannot be shown to be absent.
func openedFor(rows []chain.Row, tenantID, decisionID string) (watchID string, found bool, err error) {
	for _, r := range rows {
		if r.EventType != EventWatchOpened || r.WrittenBy != Emitter {
			continue
		}
		var p contracts.RecordEventV4PostRemedyWatchOpenedPayload
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || bodyTenant(r) != tenantID {
			return "", false, fmt.Errorf("%sthe event %s is not a watch of this tenant's", errPrefix, r.EventID)
		}
		if string(p.DecisionId) == decisionID {
			return string(p.PostRemedyWatchId), true, nil
		}
	}
	return "", false, nil
}

// incidentFor reports whether the Record holds an INCIDENT_OPENED that Outcome wrote for a decision: the incident the room is kept for, which Trust reads from the Record and nothing else. An event of
// that type and emitter that is not the contract's payload is an error of its own, never skipped.
func incidentFor(rows []chain.Row, tenantID, decisionID string) (bool, error) {
	for _, r := range rows {
		if r.EventType != EventIncidentOpened || r.WrittenBy != Emitter {
			continue
		}
		var p contracts.RecordEventV4IncidentOpenedPayload
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || bodyTenant(r) != tenantID {
			return false, fmt.Errorf("%sthe event %s is not an incident of this tenant's", errPrefix, r.EventID)
		}
		if string(p.DecisionId) == decisionID {
			return true, nil
		}
	}
	return false, nil
}

// lateEvidence checks the read a late success rests on against the verified Record and returns the payload_hash of its chain row, which is the evidence hash the close carries (A1133). The row must be a
// VERIFICATION_READ that core-outcome wrote for this tenant, under the event id the caller names, with the finding's id as its object_ref, whose payload says FOUND, and it must come after the event
// that opened the watch: a read from before the watch is not the watch's evidence. ok is false for anything else, and nothing in the caller's request is believed beyond the two names.
func lateEvidence(rows []chain.Row, tenantID, eventID, findingID, openedEventID string) (hash string, ok bool) {
	var openedSeq int64
	for _, r := range rows {
		if r.EventID == openedEventID {
			openedSeq = r.Seq
		}
	}
	for _, r := range rows {
		if r.EventID != eventID {
			continue
		}
		if openedSeq == 0 || r.Seq <= openedSeq || r.EventType != EventRead || r.WrittenBy != Emitter || r.ObjectRef != findingID || bodyTenant(r) != tenantID || r.Payload == nil {
			return "", false
		}
		var p struct {
			Answer string `json:"finding_answer"`
		}
		if json.Unmarshal([]byte(*r.Payload), &p) != nil || p.Answer != AnswerFound {
			return "", false
		}
		return r.PayloadHash, true
	}
	return "", false
}
