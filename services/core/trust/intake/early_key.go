package intake

import (
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// earlyKey is the key a REJECT with a null basis is recorded under (A1955; A581, A590; INV-12, INV-25). For the first evaluation of a turn it is the turn. A later step, which a worker asks
// for, answers no turn, and two steps of one turn are two decisions: its key is made from what the request already holds, so a retry of the step finds its record and another step never does. That
// is the tenant, the verified principal of the session, the correlation, the intent and its version, the step's capability, its facts and the decision it follows. A first evaluation that names no
// well-formed turn has no key (""), as A680 says: every caller of the composition names one. The evidence is left out, because a retry reads fresh evidence and is still the same step. The key has the form the Record's column asks for, a UUID; version 8 says that it was made from other values and is no client's random ID. Interim: the key is an [OPEN] entry.
func (e *evaluation) earlyKey() (string, error) {
	if e.step == nil {
		if !turnIDRe.MatchString(e.req.TurnID) {
			return "", nil
		}
		return e.req.TurnID, nil
	}
	a, facts := e.intent, map[string]any{}
	for name, value := range e.step.facts {
		facts[name] = value
	}
	canon, err := crypto.CanonicalJSON(map[string]any{"tenant": a.TenantID, "principal": e.req.Session.PrincipalID, "correlation": a.CorrelationID, "intent": a.IntentID, "version": a.Version,
		"capability": e.step.capabilityID, "facts": facts, "follows": e.step.disposition})
	if err != nil {
		return "", err
	}
	return ids.NameUUID(canon), nil
}
