package outcomee2e_test

// TRU-08 (A297, A1546; US-08, US-20; REQ-TRU-005, REQ-AUD-001; INV-09): a decision made under 2.0 whose admission rule keeps 1.0 leaves BOTH versions in the Record, each with its own rule, before
// its DECISION_MADE. The Decision Record and its events are written by the real writer on real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestTheRecordShowsBothPolicyVersionsEachWithItsRule(t *testing.T) {
	rw := newRealGrantWorldWith(t,
		decide.PolicyRuleVersion{RuleID: "test.pol.admission", PolicyID: policyScope, Version: "1.0"},
		decide.PolicyRuleVersion{RuleID: "test.pol.permit", PolicyID: policyScope, Version: "2.0"})
	id := string(rw.write(t).Record.DecisionId)
	rows, err := rw.admin.Query(bg(t), `SELECT event_type, payload FROM record_event WHERE object_ref = $1 AND event_type IN ('POLICY_EVALUATED', 'DECISION_MADE') ORDER BY seq`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	last := ""
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&last, &raw); err != nil {
			t.Fatal(err)
		}
		if last != "POLICY_EVALUATED" {
			continue
		}
		var p struct {
			Version string   `json:"policy_version"`
			Rules   []string `json:"rule_ids"`
		}
		if err := json.Unmarshal(raw, &p); err != nil || len(p.Rules) != 1 {
			t.Fatalf("payload %s: %v; want one rule", raw, err)
		}
		got[p.Rules[0]] = p.Version
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["test.pol.admission"] != policyScope+"@1.0" || got["test.pol.permit"] != policyScope+"@2.0" || last != "DECISION_MADE" {
		t.Fatalf("the Record's rules %v, last event %q; want test.pol.admission at 1.0 and test.pol.permit at 2.0, then DECISION_MADE", got, last)
	}
}
