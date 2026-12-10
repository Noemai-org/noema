package postremedy

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitterTrust       = "core-trust"
	eventReserved      = "EXPOSURE_RESERVED"
	eventVerifiedRead  = "VERIFICATION_READ"
	answerFound        = "FOUND"
	slotEffectConfirmd = "EFFECT_CONFIRMED"
)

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

// reservedFor reads the exposure Trust reserved for a decision from the Record: its EXPOSURE_RESERVED, written by core-trust. found is false when the Record holds none.
func reservedFor(rows []chain.Row, tenantID, decisionID string) (u string, magnitude int64, found bool, err error) {
	for _, r := range rows {
		if r.EventType != eventReserved || r.WrittenBy != emitterTrust || r.ObjectRef != decisionID {
			continue
		}
		var p contracts.RecordEventV4ExposureReservedPayload
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || bodyTenant(r) != tenantID || string(p.DecisionId) != decisionID {
			return "", 0, false, fmt.Errorf("%sthe event %s is not this decision's reservation", errPrefix, r.EventID)
		}
		return string(p.Unit), p.Magnitude, true, nil
	}
	return "", 0, false, nil
}

// isFoundFinding reports whether the Record holds, under this event id, a VERIFICATION_READ that core-outcome wrote for this tenant, whose object_ref is the finding's id and whose payload says FOUND.
func isFoundFinding(rows []chain.Row, tenantID, eventID, findingID string) bool {
	for _, r := range rows {
		if r.EventID != eventID {
			continue
		}
		if r.EventType != eventVerifiedRead || r.WrittenBy != Emitter || r.ObjectRef != findingID || bodyTenant(r) != tenantID || r.Payload == nil {
			return false
		}
		var p struct {
			Answer string `json:"finding_answer"`
		}
		return json.Unmarshal([]byte(*r.Payload), &p) == nil && p.Answer == answerFound
	}
	return false
}
