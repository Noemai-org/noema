package recorder_test

// TRU-08 (A297, A1546, A1752; US-08, US-20; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, INV-21, EC-E16): the Writer appends POLICY_EVALUATED in the decision's own transaction, before
// DECISION_MADE, one event for each policy version whose rules applied, each naming that version and its own rules. No rule, no event. Real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func polRule(id, policy, version, reason string) decide.PolicyRuleVersion {
	return decide.PolicyRuleVersion{RuleID: id, PolicyID: policy, Version: version, ReasonCode: reason}
}

// evaluatedRules is evaluated(t) with the given rules as the policy the evaluation applied.
func evaluatedRules(t *testing.T, rules ...decide.PolicyRuleVersion) *decide.BasisBuilder {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.RecordEvidence("evs_01ABC", []decide.Freshness{freshness()}); err != nil {
		t.Fatal(err)
	}
	if err := b.RecordPolicy(rules); err != nil {
		t.Fatal(err)
	}
	return b
}

var twoVersions = []decide.PolicyRuleVersion{
	polRule("fin.pol.default.permit_reads", "fin.pol", "3.2", "fin.reason.permitted"),
	polRule("fin.pol.tenant.admission_hold", "fin.pol", "3.1", "fin.reason.admission_hold"),
	polRule("fin.pol.default.permit_case_writes", "fin.pol", "3.2", "fin.reason.permitted"),
}

func (w *world) policyPayloads(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range w.eventsOf(t, "POLICY_EVALUATED") {
		out = append(out, *r.Payload)
	}
	return out
}

func sameJSON(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d POLICY_EVALUATED events %v, want %d", len(got), got, len(want))
	}
	for i := range want {
		var g, x any
		if json.Unmarshal([]byte(got[i]), &g) != nil || json.Unmarshal([]byte(want[i]), &x) != nil || !reflect.DeepEqual(g, x) {
			t.Errorf("event %d payload %s\nwant %s", i, got[i], want[i])
		}
	}
}

func TestADecisionOverTwoPolicyVersionsRecordsEachVersionWithItsOwnRules(t *testing.T) { // A297, INV-09, US-08, US-20
	w := newWorld(t)
	b := evaluatedRules(t, twoVersions...)
	res, err := w.write(t, withStepEvents(request(t, decision(t, decide.Reject, b), b)), true)
	if err != nil {
		t.Fatal(err)
	}
	dec := string(res.Record.DecisionId)
	got := w.events(t)
	if len(got) != 5 || got[2] != "POLICY_EVALUATED:"+dec || got[3] != "POLICY_EVALUATED:"+dec || got[4] != "DECISION_MADE:"+dec {
		t.Fatalf("events %v, want the step events, POLICY_EVALUATED twice, then DECISION_MADE", got)
	}
	sameJSON(t, w.policyPayloads(t),
		`{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","reason_codes":["fin.reason.admission_hold"],"rule_ids":["fin.pol.tenant.admission_hold"]}`,
		`{"policy_id":"fin.pol","policy_version":"fin.pol@3.2","reason_codes":["fin.reason.permitted"],"rule_ids":["fin.pol.default.permit_case_writes","fin.pol.default.permit_reads"]}`)
	for _, r := range w.eventsOf(t, "POLICY_EVALUATED") {
		if r.WrittenBy != "core-trust" || r.Actor != "core-trust" || r.SchemaVersion != "3.0" || r.CorrelationID != "corr_ABC123" {
			t.Errorf("the event is %+v", r)
		}
	}
	if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != 5 {
		t.Errorf("chain verify: %d %v", n, err)
	}
}

func TestTwoPoliciesWithOneVersionStringAreTwoEvents(t *testing.T) { // INV-09
	w := newWorld(t)
	b := evaluatedRules(t, polRule("fin.other.rule", "fin.other", "3.1", "NOT_AUTHORIZED"), polRule("fin.pol.rule", "fin.pol", "3.1", "NOT_AUTHORIZED"))
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t),
		`{"policy_id":"fin.other","policy_version":"fin.other@3.1","reason_codes":["NOT_AUTHORIZED"],"rule_ids":["fin.other.rule"]}`,
		`{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","reason_codes":["NOT_AUTHORIZED"],"rule_ids":["fin.pol.rule"]}`)
}

func TestTheOrderInWhichTheRulesWereEvaluatedNeverChangesTheEvents(t *testing.T) { // INV-21
	var first []string
	for i, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 0, 2, 0}} {
		w := newWorld(t)
		var rules []decide.PolicyRuleVersion
		for _, n := range order {
			rules = append(rules, twoVersions[n])
		}
		b := evaluatedRules(t, rules...)
		if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
			t.Fatal(err)
		}
		got := w.policyPayloads(t)
		if i == 0 {
			first = got
		}
		if len(got) != 2 || !reflect.DeepEqual(got, first) {
			t.Errorf("order %v gives %v, want %v", order, got, first)
		}
	}
}

func TestADecisionThatAppliedNoRuleRecordsNoPolicyEvaluated(t *testing.T) { // A663, A574
	w := newWorld(t)
	if _, err := w.write(t, earlyRequest(t, turnA, principalA), true); err != nil {
		t.Fatal(err)
	}
	if got := w.events(t); len(got) != 1 || !strings.HasPrefix(got[0], "DECISION_MADE:") {
		t.Fatalf("events %v, want DECISION_MADE alone", got)
	}
}

func TestAnEarlyDecisionWhosePolicyWasEvaluatedStillRecordsIt(t *testing.T) { // REQ-AUD-001: the rules are in the evaluated set, though the record binds no policy
	w := newWorld(t)
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.RecordPolicy(twoVersions[:1]); err != nil {
		t.Fatal(err)
	}
	r := request(t, decision(t, decide.Escalate, b), b)
	r.PolicyID, r.TurnID, r.TurnPrincipalID = "", turnA, principalA
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"fin.pol","policy_version":"fin.pol@3.2","reason_codes":["fin.reason.permitted"],"rule_ids":["fin.pol.default.permit_reads"]}`)
}

func TestARuleWithNoReasonLeavesTheReasonsOutAndNeverTakesTheDecisions(t *testing.T) { // A1752: absent stays absent
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil { // the decision's own reason is NOT_AUTHORIZED
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","rule_ids":["fin.pol.default.permit_case_writes"]}`)
}

func TestTheReasonsComeFromTheEvaluatedSetAndNeverFromTheDecisionsCopy(t *testing.T) { // TRU-13
	w := newWorld(t)
	b := evaluatedRules(t, polRule("fin.pol.rule", "fin.pol", "3.1", "NOT_AUTHORIZED"))
	claimed, err := b.Basis()
	if err != nil {
		t.Fatal(err)
	}
	claimed.PolicyRules[0].ReasonCode = "fin.reason.permitted"
	d, err := resolved(t).Allow(pass)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = d.WithBasis(claimed); err != nil {
		t.Fatal(err)
	}
	if _, err := w.write(t, request(t, d, b, step(t)), true); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"fin.pol","policy_version":"fin.pol@3.1","reason_codes":["NOT_AUTHORIZED"],"rule_ids":["fin.pol.rule"]}`)
}

func TestARetryWritesNoSecondPolicyEvaluated(t *testing.T) { // A186
	w := newWorld(t)
	b := evaluatedRules(t, twoVersions...)
	r := request(t, decision(t, decide.Reject, b), b)
	for range 2 {
		if _, err := w.write(t, r, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.events(t); len(got) != 3 {
		t.Fatalf("events %v after a retry, want the three of the first write", got)
	}
}

func TestConcurrentWritersOfOneInputRecordItsPolicyOnce(t *testing.T) { // A186
	w := newWorld(t)
	b := evaluatedRules(t, twoVersions...)
	r := request(t, decision(t, decide.Reject, b), b)
	c := ctx(t)
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := w.trust.Begin(c)
			if err != nil {
				errs[i] = err
				return
			}
			defer func() { _ = tx.Rollback(c) }()
			if _, err = w.w.Write(c, tx, r); err == nil {
				err = tx.Commit(c)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if got := w.events(t); len(got) != 3 {
		t.Fatalf("events %v, want two POLICY_EVALUATED and one DECISION_MADE", got)
	}
}

func TestARolledBackDecisionLeavesNoPolicyEvaluated(t *testing.T) { // EC-E16
	w := newWorld(t)
	b := evaluatedRules(t, twoVersions...)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), false); err != nil {
		t.Fatal(err)
	}
	w.nothingRemains(t, "a rolled-back decision")
}

func TestAFailedPolicyEvaluatedAppendFailsTheWriteAndLeavesNothing(t *testing.T) { // EC-E16: a crash at the first event, at the second and at DECISION_MADE
	for nth, want := range []string{"append POLICY_EVALUATED", "append POLICY_EVALUATED", "append DECISION_MADE"} {
		w := newWorld(t)
		clk := clock.NewManual(epoch)
		w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: nth + 1})
		b := evaluatedRules(t, twoVersions...)
		res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), want) {
			t.Fatalf("append %d: got %v, want the failure of %q", nth+1, err, want)
		}
		if res.Record.DecisionId != "" || len(res.Grants) != 0 {
			t.Errorf("append %d: a failed write returned %+v", nth+1, res)
		}
		w.nothingRemains(t, want)
	}
}

func TestARuleTheRecordMayNotHoldFailsTheWriteAndLeavesNothing(t *testing.T) { // A184, AGENT-13: fail closed, never a decision without its policy
	for name, c := range map[string]struct {
		rule decide.PolicyRuleVersion
		want error
	}{
		"a rule ID with a long digit run": {polRule("fin.pol.rule_41111111", "fin.pol", "3.1", "NOT_AUTHORIZED"), nil},
		"a reason that is free text":      {polRule("fin.pol.rule", "fin.pol", "3.1", "the customer said so"), recorder.ErrRequest},
	} {
		w := newWorld(t)
		b := evaluatedRules(t, c.rule)
		_, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: got %v, want a refusal", name, err)
		}
		w.nothingRemains(t, name)
	}
}
