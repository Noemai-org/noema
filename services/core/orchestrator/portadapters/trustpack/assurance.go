package trustpack

import (
	"encoding/json"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The two params of assurance-requirement.v1 (BEN-39 P8; A1557; OD-P-232 open).
const (
	requiredAssuranceParam = "required_assurance"
	actorKindParam         = "actor_kind"
)

// StepUpActorKinds is what the pack's CONFIRM rules require as STEP_UP assurance, by capability ID: the actor kinds a rule's `required_assurance: STEP_UP` names (assurance-requirement.v1;
// A1557), sorted, for each capability the rule applies to. It holds the pack's data only; no kind is ever added here (A1557: no default; the real pack sets none). It refuses the whole
// answer, with ErrPack, for a rule it cannot read soundly: the member on a rule that is not CONFIRM, a requirement other than the string STEP_UP, no actor kind or one outside the
// contract's, or an actor kind with no requirement.
func (p *Pack) StepUpActorKinds() (map[string][]string, error) {
	doc, err := p.document()
	if err != nil {
		return nil, err
	}
	sets := map[string]map[string]bool{}
	for _, r := range doc.Policy.Rules {
		kind, ok, err := stepUpKindOf(r)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		for _, c := range r.AppliesTo {
			if sets[string(c)] == nil {
				sets[string(c)] = map[string]bool{}
			}
			sets[string(c)][kind] = true
		}
	}
	out := make(map[string][]string, len(sets))
	for c, kinds := range sets {
		list := make([]string, 0, len(kinds))
		for k := range kinds {
			list = append(list, k)
		}
		sort.Strings(list)
		out[c] = list
	}
	return out, nil
}

// stepUpKindOf reads one rule: the actor kind its STEP_UP requirement names (true), nothing for a rule with neither member (false), or ErrPack.
func stepUpKindOf(r contracts.PolicyRuleV1) (string, bool, error) {
	if r.Params == nil {
		return "", false, nil
	}
	rawReq, hasReq := (*r.Params)[requiredAssuranceParam]
	rawKind, hasKind := (*r.Params)[actorKindParam]
	if !hasReq && !hasKind {
		return "", false, nil
	}
	if !hasReq || !hasKind || r.Effect != contracts.PolicyRuleV1EffectCONFIRM {
		return "", false, packErr("a rule's assurance requirement is not usable")
	}
	var req string
	var kind contracts.EnumsV4ActorKind
	if json.Unmarshal(rawReq, &req) != nil || req != string(contracts.EnumsV4AssuranceSTEPUP) || json.Unmarshal(rawKind, &kind) != nil {
		return "", false, packErr("a rule's assurance requirement is not usable")
	}
	return string(kind), true, nil
}
