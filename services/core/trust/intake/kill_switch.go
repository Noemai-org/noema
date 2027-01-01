package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// recordKillSwitch records the UNKNOWN that the tenant's kill switch made at T3 (A2161, Interim; TRU-14; REQ-OPS-002, REQ-AUD-001; EC-E16, INV-03, INV-21): once, before it is returned, with no step and no grant. The
// Recorder's DECISION_MADE names WRITES_DISABLED, and there is no TRUST_REFUSED: that event is for a REJECT. No other UNKNOWN is recorded. With no key (a first evaluation that names no well-formed turn) it is returned
// and not recorded, as a refusal is. When the Record fails the result is UNKNOWN INTERNAL_ERROR.
func (e *evaluation) recordKillSwitch(ctx context.Context, d decide.Decision, trace []decide.TraceEntry) (decide.Decision, []decide.TraceEntry) {
	key, err := e.killSwitchKey(stoppedBy(d))
	if err != nil {
		return unproven(e.version, trace)
	}
	if key == "" {
		return d, trace
	}
	if ctx.Err() != nil {
		return unproven(e.version, trace)
	}
	held, err := e.withBasis(d)
	if err != nil {
		return unproven(e.version, trace)
	}
	digest, err := e.bb.Digest()
	if err != nil {
		return unproven(e.version, trace)
	}
	a := e.intent
	rec, err := e.record(ctx, RecordRequest{TenantID: a.TenantID, CorrelationID: a.CorrelationID, PrincipalID: a.PrincipalID, IntentID: a.IntentID, IntentHash: a.IntentHash, IntentVersion: a.Version,
		Decision: held, Evaluated: e.bb.Sealed(), BasisDigest: digest, TurnID: key})
	if err != nil || !decisionIDRe.MatchString(rec.DecisionID) || len(rec.GrantIDs) != 0 || rec.ConfirmationRequestID != "" {
		return unproven(e.version, trace)
	}
	e.late.recorded = RecordResult{DecisionID: rec.DecisionID}
	return held, trace
}

// killSwitchKey is a key made from the early key and the reason, never the turn itself: the Record holds one decision for each key, and the same turn asked again when the switch is off is another decision. The same turn
// under the switch has the same key, so it is one decision however often it is asked.
func (e *evaluation) killSwitchKey(by string) (string, error) {
	early, err := e.earlyKey()
	if err != nil || early == "" {
		return "", err
	}
	canon, err := crypto.CanonicalJSON(map[string]any{"tenant": e.intent.TenantID, "principal": e.intent.PrincipalID, "intent": e.intent.IntentID, "version": e.intent.Version, "key": early, "stopped_by": by})
	if err != nil {
		return "", err
	}
	return ids.NameUUID(canon), nil
}

// stoppedBy names what held the evaluation, for the key: the kill switch keeps the name it always had, so no decision already recorded under the switch changes its key.
func stoppedBy(d decide.Decision) string {
	if d.HeldBySecuritySignal() {
		return "security_signal"
	}
	return "kill_switch"
}
