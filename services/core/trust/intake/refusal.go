package intake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

// ReasonIntentInvalid is the reason of every refusal at T1 (PERD 23.1).
const ReasonIntentInvalid = "INTENT_INVALID"

// Refusals records a refusal at T1 that has no admitted intent (A2156, Interim; TRU-14; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; EC-E16). Such a refusal names no intent, so it has no Decision Record and no
// grant, and the event this port writes is the only proof of it. An error means that the refusal is not proven: the caller still refuses, and says that the Record failed.
type Refusals interface {
	RecordRefusal(ctx context.Context, r RefusalRequest) error
}

// RefusalRequest is what the Record is told of one refusal. The raw reference is not in it: a caller wrote it, it may hold anything, and it may name another tenant's intent (AGENT-09, AGENT-13).
type RefusalRequest struct {
	TenantID, PrincipalID string // the authenticated session's (INV-12)
	CorrelationID         string // the investigation that asked, never the one of the intent that was named
	ReasonCodes           []string
	ReferenceHash         string
	Key                   string // what tells this request from the next, "" when nothing does; the same request asked again has the same key
}

// NewRefusal is the refusal of a request at T1 for its reference. The hash is over the raw bytes of the reference, whatever they are.
func NewRefusal(s Session, correlationID, rawReference, key string) RefusalRequest {
	sum := sha256.Sum256([]byte(rawReference))
	return RefusalRequest{TenantID: s.TenantID, PrincipalID: s.PrincipalID, CorrelationID: correlationID, ReasonCodes: []string{ReasonIntentInvalid}, ReferenceHash: "sha256:" + hex.EncodeToString(sum[:]), Key: key}
}
