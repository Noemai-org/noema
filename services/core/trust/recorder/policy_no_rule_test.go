package recorder_test

// TRU-08 (record-event minor 4.14; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, INV-21): a policy version that was evaluated and of which no rule matched is recorded with an empty rule list. An
// absent event does not say it. Real PostgreSQL. All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// evaluatedOver is evaluatedRules(t) for an evaluation that used the given versions, whether or not a rule of them matched.
func evaluatedOver(t *testing.T, versions []decide.PolicyVersionRef, rules ...decide.PolicyRuleVersion) *decide.BasisBuilder {
	t.Helper()
	b, err := decide.NewBasisBuilder("test.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.RecordEvidence("evs_01ABC", []decide.Freshness{freshness()}); err != nil {
		t.Fatal(err)
	}
	if err := b.RecordPolicy(rules, versions...); err != nil {
		t.Fatal(err)
	}
	return b
}

// refusedForNoRule is the REJECT of an evaluation that matched no rule. Such a decision rests on no policy rule, so its record binds none and it names its turn.
func refusedForNoRule(t *testing.T, b *decide.BasisBuilder) recorder.Request {
	t.Helper()
	r := request(t, decision(t, decide.Reject, b), b)
	r.PolicyID, r.TurnID, r.TurnPrincipalID = "", turnA, principalA
	return r
}

func TestAPolicyThatWasEvaluatedAndMatchedNoRuleIsRecordedWithAnEmptyRuleList(t *testing.T) {
	w := newWorld(t)
	b := evaluatedOver(t, []decide.PolicyVersionRef{{PolicyID: "test.policy", Version: "3.2"}, {PolicyID: "test.policy", Version: "3.1"}, {PolicyID: "test.policy", Version: "3.2"}})
	res, err := w.write(t, refusedForNoRule(t, b), true)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"test.policy","policy_version":"test.policy@3.1","rule_ids":[]}`, `{"policy_id":"test.policy","policy_version":"test.policy@3.2","rule_ids":[]}`)
	dec := string(res.Record.DecisionId)
	if got := w.events(t); len(got) != 4 || got[0] != "POLICY_EVALUATED:"+dec || got[1] != got[0] || got[2] != "DECISION_MADE:"+dec || got[3] != "TRUST_REFUSED:"+dec {
		t.Fatalf("events %v, want one POLICY_EVALUATED for each version, then DECISION_MADE and its TRUST_REFUSED (A1955)", got)
	}
	for _, r := range w.eventsOf(t, "POLICY_EVALUATED") {
		if faults := contractFaults(t, *r.Payload); r.SchemaVersion != "4.14" || len(faults) != 0 {
			t.Errorf("schema_version %q, faults %v; want 4.14, the first minor with an empty list, and none", r.SchemaVersion, faults)
		}
	}
	if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != 4 {
		t.Errorf("chain verify: %d %v", n, err)
	}
}

func TestAVersionWithNoMatchingRuleIsRecordedBesideTheOneThatDecided(t *testing.T) { // INV-09
	w := newWorld(t)
	b := evaluatedOver(t, []decide.PolicyVersionRef{{PolicyID: "test.policy", Version: "3.1"}, {PolicyID: "test.policy", Version: "3.2"}}, twoVersions[0])
	if _, err := w.write(t, policyRequest(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"test.policy","policy_version":"test.policy@3.1","rule_ids":[]}`,
		`{"policy_id":"test.policy","policy_version":"test.policy@3.2","reason_codes":["test.reason.permitted"],"rule_ids":["test.policy.default.permit_reads"]}`)
}
