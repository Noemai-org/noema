package intake

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/decide"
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

// refuseWithoutIntent records the refusal of r at T1 and returns the error of a Record that failed. With no port nothing is recorded, as before A2156; the composition always sets it. A session with no tenant or no
// principal has no Record to write to and nobody to name.
func (s *Service) refuseWithoutIntent(ctx context.Context, r Request, step *stepScope) error {
	if s.Refusals == nil || r.Session.TenantID == "" || r.Session.PrincipalID == "" {
		return nil
	}
	refusal := NewRefusal(r.Session, r.CorrelationID, r.IntentRef, r.TurnID)
	if step != nil {
		key, err := stepRefusalKey(refusal, *step)
		if err != nil {
			return err
		}
		refusal.Key = key
	}
	return s.Refusals.RecordRefusal(ctx, refusal)
}

// stepRefusalKey is earlyKey for a later step that has no intent: the UUID of what the request holds, so that a step asked again is the same refusal. The reference enters it by its hash.
func stepRefusalKey(r RefusalRequest, step stepScope) (string, error) {
	facts := map[string]any{}
	for name, value := range step.facts {
		facts[name] = value
	}
	canon, err := crypto.CanonicalJSON(map[string]any{"tenant": r.TenantID, "principal": r.PrincipalID, "correlation": r.CorrelationID, "reference": r.ReferenceHash, "capability": step.capabilityID,
		"facts": facts})
	if err != nil {
		return "", err
	}
	return ids.NameUUID(canon), nil
}

// unproven is the answer when the Record of a refusal failed: UNKNOWN INTERNAL_ERROR, never a REJECT nobody can prove and never an acceptance.
func unproven(version int, trace []decide.TraceEntry) (decide.Decision, []decide.TraceEntry) {
	if n := len(trace); n > 0 {
		trace[n-1].Result = decide.StepFailed // #nosec G602 -- n is len(trace) and n > 0 is checked on the line above
	}
	return decide.InternalError(version), trace
}
