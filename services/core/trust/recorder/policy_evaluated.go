package recorder

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// TRU-08 (A297, A1546, A1752; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, EC-E16): POLICY_EVALUATED, the policy the decision was judged by, written by core-trust in the decision's own transaction,
// before DECISION_MADE. One event stands for ONE policy version: a decision that applied rules of two (an AT_ADMISSION rule of the older, an AT_DECISION rule of the newer) writes two, so that
// no reader has to guess which rule came from which version. One per version is the safer reading, not a ruling.

type evaluatedPolicy struct {
	id, version    string
	rules, reasons []string
}

// appendPolicyEvaluated appends one event for each policy version of the evaluated set, in the order of policy ID and version, each naming the rules of that version that applied and the reasons
// those rules state (never the decision's own reasons, which another step may have given). A version that was evaluated and of which no rule matched has a
// POLICY_NO_RULE_MATCHED in that place (A2303): a POLICY_EVALUATED always names a rule. A decision made before the policy was evaluated writes neither.
func (w *Writer) appendPolicyEvaluated(ctx context.Context, tx pgx.Tx, r Request, decisionID string) error {
	basis, err := r.Evaluated.Basis()
	if err != nil {
		return err
	}
	evaluated, err := evaluatedPolicies(r.Evaluated.PolicyVersions(), basis.PolicyRules)
	if err != nil {
		return err
	}
	for _, p := range evaluated {
		ev := policyEvent(r, decisionID, p)
		if _, err := w.Appender.Append(ctx, tx, ev); err != nil {
			return fmt.Errorf("%sappend %s: %w", errPrefix, ev.EventType, err)
		}
	}
	return nil
}

// policyEvent is the event of one policy version: POLICY_EVALUATED with the rules of it that applied, or, when no rule of it matched, POLICY_NO_RULE_MATCHED (A2303).
func policyEvent(r Request, decisionID string, p evaluatedPolicy) chain.Event {
	version := p.id + "@" + p.version
	if len(p.rules) == 0 {
		return chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "POLICY_NO_RULE_MATCHED", SchemaVersion: "4.14",
			ObjectRef: decisionID, Payload: map[string]any{"policy_id": p.id, "policy_version": version}}
	}
	payload := map[string]any{"policy_id": p.id, "policy_version": version, "rule_ids": p.rules}
	if len(p.reasons) > 0 {
		payload["reason_codes"] = p.reasons
	}
	return chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "POLICY_EVALUATED", SchemaVersion: "4.10", ObjectRef: decisionID, Payload: payload}
}

// evaluatedPolicies gives each version, in the order given, the rules of it that applied. The version list holds every version a rule names (BasisBuilder.RecordPolicy). The rules and the reasons
// are sorted and hold each value once, so the order of the evaluation changes nothing (INV-21). A reason that is neither a core nor a pack code is refused: the Record holds no free text.
func evaluatedPolicies(versions []decide.PolicyVersionRef, rules []decide.PolicyRuleVersion) ([]evaluatedPolicy, error) {
	out := make([]evaluatedPolicy, 0, len(versions))
	for _, v := range versions {
		p := evaluatedPolicy{id: v.PolicyID, version: v.Version}
		for _, r := range rules {
			if r.PolicyID != v.PolicyID || r.Version != v.Version {
				continue
			}
			p.rules = append(p.rules, r.RuleID)
			if r.ReasonCode == "" {
				continue
			}
			if !isReasonCode(r.ReasonCode) {
				return nil, fmt.Errorf("%w: a policy rule states a reason that is not a reason code", ErrRequest)
			}
			p.reasons = append(p.reasons, r.ReasonCode)
		}
		slices.Sort(p.rules)
		slices.Sort(p.reasons)
		p.rules, p.reasons = slices.Compact(p.rules), slices.Compact(p.reasons)
		out = append(out, p)
	}
	return out, nil
}

func isReasonCode(code string) bool {
	if _, err := decide.Core(code); err == nil {
		return true
	}
	vertical, _, _ := strings.Cut(code, ".")
	_, err := decide.Pack(vertical, code)
	return err == nil
}
