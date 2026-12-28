package recorder_test

// TRU-08 (record-event minor 4.14, A2303; REQ-TRU-005, REQ-TRU-007, REQ-AUD-001; INV-09, INV-21): a policy version that was evaluated and of which no rule matched is recorded by an event of its own,
// POLICY_NO_RULE_MATCHED, never by a POLICY_EVALUATED with an empty rule list. An absent event does not say it. Real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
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

func (w *world) noRulePayloads(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range w.eventsOf(t, "POLICY_NO_RULE_MATCHED") {
		out = append(out, *r.Payload)
	}
	return out
}

// refusedForNoRule is the REJECT of an evaluation that matched no rule. Such a decision rests on no policy rule, so its record binds none and it names its turn.
func refusedForNoRule(t *testing.T, b *decide.BasisBuilder) recorder.Request {
	t.Helper()
	r := request(t, decision(t, decide.Reject, b), b)
	r.PolicyID, r.TurnID, r.TurnPrincipalID = "", turnA, principalA
	return r
}

func TestAPolicyThatWasEvaluatedAndMatchedNoRuleIsRecordedAsNoRuleMatched(t *testing.T) {
	w := newWorld(t)
	b := evaluatedOver(t, []decide.PolicyVersionRef{{PolicyID: "test.policy", Version: "3.2"}, {PolicyID: "test.policy", Version: "3.1"}, {PolicyID: "test.policy", Version: "3.2"}})
	res, err := w.write(t, refusedForNoRule(t, b), true)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, w.noRulePayloads(t), `{"policy_id":"test.policy","policy_version":"test.policy@3.1"}`, `{"policy_id":"test.policy","policy_version":"test.policy@3.2"}`)
	sameJSON(t, w.policyPayloads(t))
	dec := string(res.Record.DecisionId)
	if got := w.events(t); len(got) != 4 || got[0] != "POLICY_NO_RULE_MATCHED:"+dec || got[1] != got[0] || got[2] != "DECISION_MADE:"+dec || got[3] != "TRUST_REFUSED:"+dec {
		t.Fatalf("events %v, want one POLICY_NO_RULE_MATCHED for each version, then DECISION_MADE and its TRUST_REFUSED (A1955)", got)
	}
	minor, ok := contracts.EventMinor("POLICY_NO_RULE_MATCHED")
	for _, r := range w.eventsOf(t, "POLICY_NO_RULE_MATCHED") {
		var p contracts.RecordEventV4PolicyNoRuleMatchedPayload
		if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil || !ok || r.SchemaVersion != minor || r.WrittenBy != "core-trust" || r.Actor != "core-trust" {
			t.Errorf("version %q (the table: %q), by %q for %q, payload %s: %v; want the event the contract defines", r.SchemaVersion, minor, r.WrittenBy, r.Actor, *r.Payload, err)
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
	sameJSON(t, w.noRulePayloads(t), `{"policy_id":"test.policy","policy_version":"test.policy@3.1"}`)
	sameJSON(t, w.policyPayloads(t), `{"policy_id":"test.policy","policy_version":"test.policy@3.2","reason_codes":["test.reason.permitted"],"rule_ids":["test.policy.default.permit_reads"]}`)
}

func TestAFailedNoRuleMatchedAppendFailsTheWriteAndLeavesNothing(t *testing.T) { // EC-E16: a crash at the first event, at the second and at DECISION_MADE
	for nth, want := range []string{"append POLICY_NO_RULE_MATCHED", "append POLICY_NO_RULE_MATCHED", "append DECISION_MADE"} {
		w := newWorld(t)
		clk := clock.NewManual(epoch)
		w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: nth + 1})
		b := evaluatedOver(t, []decide.PolicyVersionRef{{PolicyID: "test.policy", Version: "3.1"}, {PolicyID: "test.policy", Version: "3.2"}})
		if _, err := w.write(t, refusedForNoRule(t, b), true); !errors.Is(err, errBoom) || !strings.Contains(err.Error(), want) {
			t.Fatalf("append %d: got %v, want the failure of %q", nth+1, err, want)
		}
		w.nothingRemains(t, want)
	}
}
