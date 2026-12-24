package recorder

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// TRU-08 (A297, A1546, A1752; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, EC-E16): POLICY_EVALUATED, the policy the decision applied, written by core-trust in the decision's own transaction,
// before DECISION_MADE. One event stands for ONE policy version: a decision that applied rules of two (an AT_ADMISSION rule of the older, an AT_DECISION rule of the newer) writes two, so that
// no reader has to guess which rule came from which version. One per version is the safer reading, not a ruling.

type appliedPolicy struct {
	id, version    string
	rules, reasons []string
}

// appendPolicyEvaluated appends one event for each policy version of the evaluated set, in the order of policy ID and version, each naming the rules of that version that applied and the reasons
// those rules state (never the decision's own reasons, which another step may have given). A set with no rule writes none.
func (w *Writer) appendPolicyEvaluated(ctx context.Context, tx pgx.Tx, r Request, decisionID string) error {
	basis, err := r.Evaluated.Basis()
	if err != nil {
		return err
	}
	applied, err := appliedPolicies(basis.PolicyRules)
	if err != nil {
		return err
	}
	for _, p := range applied {
		payload := map[string]any{"policy_id": p.id, "policy_version": p.id + "@" + p.version, "rule_ids": p.rules}
		if len(p.reasons) > 0 {
			payload["reason_codes"] = p.reasons
		}
		if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "POLICY_EVALUATED", SchemaVersion: "4.10",
			ObjectRef: decisionID, Payload: payload}); err != nil {
			return fmt.Errorf("%sappend POLICY_EVALUATED: %w", errPrefix, err)
		}
	}
	return nil
}

// appliedPolicies groups the rules by policy ID and version. Every list is sorted and holds each value once, so the order of the evaluation changes nothing (INV-21). A reason that is neither a
// core nor a pack code is refused: the Record holds no free text.
func appliedPolicies(rules []decide.PolicyRuleVersion) ([]appliedPolicy, error) {
	sorted := slices.Clone(rules)
	slices.SortFunc(sorted, func(a, b decide.PolicyRuleVersion) int {
		return cmp.Or(cmp.Compare(a.PolicyID, b.PolicyID), cmp.Compare(a.Version, b.Version), cmp.Compare(a.RuleID, b.RuleID), cmp.Compare(a.ReasonCode, b.ReasonCode))
	})
	var out []appliedPolicy
	for _, r := range sorted {
		if n := len(out); n == 0 || out[n-1].id != r.PolicyID || out[n-1].version != r.Version {
			out = append(out, appliedPolicy{id: r.PolicyID, version: r.Version})
		}
		p := &out[len(out)-1]
		p.rules = append(p.rules, r.RuleID)
		if r.ReasonCode == "" {
			continue
		}
		if !isReasonCode(r.ReasonCode) {
			return nil, fmt.Errorf("%w: a policy rule states a reason that is not a reason code", ErrRequest)
		}
		p.reasons = append(p.reasons, r.ReasonCode)
	}
	for i := range out {
		slices.Sort(out[i].reasons)
		out[i].rules, out[i].reasons = slices.Compact(out[i].rules), slices.Compact(out[i].reasons)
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
