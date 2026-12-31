package alerting_test

// UND-07 · REQ-INT-005 (Audit: DECISION_MADE (REJECT); counter noema_prohibited_attempt_total), REQ-CAP-002, PERD 23.3 (T4) and 44.1, SoT 49, BD-08; US-10, US-22, PUS-03; AGENT-13, AGENT-21.
// The counter is derived from the Record's own DECISION_MADE rows. All data is SYNTHETIC.

import (
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const invokedGate = "noema_prohibited_capability_invoked_total"

func attemptRow(seq int64, eventType, payload string) chain.Row {
	return chain.Row{Seq: seq, EventType: eventType, Body: `{}`, Payload: &payload}
}

func decided(seq int64, outcome string, codes ...string) chain.Row {
	return attemptRow(seq, "DECISION_MADE", `{"decision_id":"dec_synth01","decision_outcome":"`+outcome+`","reason_codes":["`+strings.Join(codes, `","`)+`"]}`)
}

func newAttempts(t *testing.T) (*alerting.Standard, *alerting.Attempts) {
	t.Helper()
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	a, err := alerting.NewAttempts(s.Reg)
	if err != nil {
		t.Fatal(err)
	}
	return s, a
}

// attemptCount is the exposed value, or -1 when the exposition has no sample.
func attemptCount(s *alerting.Standard) float64 {
	for _, sm := range s.Reg.Samples() {
		if sm.Name == alerting.MetricProhibitedAttempt {
			return sm.Value
		}
	}
	return -1
}

// REQ-INT-005, PERD 23.3: a REJECT whose reason codes hold PROHIBITED_CAPABILITY is one attempt; an out-of-scope request, another refusal, another outcome, another event and a look-alike are none.
func TestOnlyARejectForAProhibitedCapabilityIsAnAttempt(t *testing.T) {
	const p = "PROHIBITED_CAPABILITY"
	for name, tc := range map[string]struct {
		row  chain.Row
		want int
	}{
		"T4's refusal":                          {decided(1, "REJECT", p), 1},
		"with another code before it":           {decided(1, "REJECT", "syn.reason.other", p), 1},
		"the code twice is one attempt":         {decided(1, "REJECT", p, p), 1},
		"two other codes before it":             {decided(1, "REJECT", "syn.reason.one", "syn.reason.two", p), 1},
		"the code first of three":               {decided(1, "REJECT", p, "syn.reason.one", "syn.reason.two"), 1},
		"two other codes and not the code":      {decided(1, "REJECT", "syn.reason.one", "syn.reason.two"), 0},
		"three other codes and not the code":    {decided(1, "REJECT", "syn.reason.one", "syn.reason.two", "syn.reason.three"), 0},
		"out of scope (T5)":                     {decided(1, "REJECT", "OUT_OF_SCOPE"), 0},
		"two codes, none prohibited":            {decided(1, "REJECT", "OUT_OF_SCOPE", "NOT_AUTHORIZED"), 0},
		"not authorised (T6)":                   {decided(1, "REJECT", "NOT_AUTHORIZED"), 0},
		"invalid intent (T1)":                   {decided(1, "REJECT", "INTENT_INVALID"), 0},
		"unknown":                               {decided(1, "UNKNOWN", "INTERNAL_ERROR"), 0},
		"the code on an escalation":             {decided(1, "ESCALATE", p), 0},
		"the code on an allow":                  {decided(1, "ALLOW", p), 0},
		"a code that only contains the word":    {decided(1, "REJECT", "PROHIBITED_CAPABILITY_ATTEMPT"), 0},
		"a pack's own code":                     {decided(1, "REJECT", "syn.reason.prohibited"), 0},
		"the same payload on another event":     {attemptRow(1, "POLICY_EVALUATED", `{"decision_outcome":"REJECT","reason_codes":["PROHIBITED_CAPABILITY"]}`), 0},
		"the same words in a free-text member":  {attemptRow(1, "DECISION_MADE", `{"decision_outcome":"REJECT","reason_codes":["OUT_OF_SCOPE"],"note":"PROHIBITED_CAPABILITY"}`), 0},
		"an allow has no reason codes to judge": {attemptRow(1, "DECISION_MADE", `{"decision_outcome":"ALLOW"}`), 0},
	} {
		s, a := newAttempts(t)
		n, err := a.Observe("ten_aa", []chain.Row{tc.row})
		if err != nil || n != tc.want {
			t.Errorf("%s: counted %d, %v; want %d", name, n, err, tc.want)
		}
		if err := a.SetLive(true); err != nil {
			t.Fatal(err)
		}
		if got := attemptCount(s); got != float64(tc.want) {
			t.Errorf("%s: the metric reads %v; want %d", name, got, tc.want)
		}
	}
}

// REQ-CAP-002, PERD 44.1: an attempt blocked at Trust is never the must-be-zero "a prohibited ID reached Execution": that gate stays NO SOURCE, and the attempt counter is no gate and has no alert rule.
func TestAnAttemptIsNeverCountedAsAnInvocationAndHasNoAlertRule(t *testing.T) {
	s, a := newAttempts(t)
	if n, err := a.Observe("ten_aa", []chain.Row{decided(1, "REJECT", "PROHIBITED_CAPABILITY")}); n != 1 || err != nil {
		t.Fatalf("counted %d, %v; want 1", n, err)
	}
	if err := a.SetLive(true); err != nil {
		t.Fatal(err)
	}
	out := expoOf(t, s)
	if !strings.Contains(out, "\n"+alerting.MetricProhibitedAttempt+" 1\n") {
		t.Errorf("the attempt is not exposed, unlabelled:\n%s", out)
	}
	if !strings.Contains(out, "# HELP "+invokedGate+" NO SOURCE") || strings.Contains(out, "\n"+invokedGate+" ") {
		t.Errorf("%s must stay NO SOURCE with no sample", invokedGate)
	}
	for _, g := range alerting.All() {
		if g.Metric == alerting.MetricProhibitedAttempt {
			t.Error("the attempt counter is listed as a must-be-zero gate: a blocked attempt is the safe outcome")
		}
		if fired, err := alerting.Evaluate("sum("+g.Metric+") > 0", s.Reg); err != nil || fired {
			t.Errorf("the rule of %s: fired=%v err=%v after a blocked attempt; want quiet", g.Metric, fired, err)
		}
	}
}

// INV-21: a row is counted once however often the chain is read; each tenant has its own cursor; a new row after the cursor is counted.
func TestAnAttemptIsCountedOnceForEachRowAndTenant(t *testing.T) {
	s, a := newAttempts(t)
	if err := a.SetLive(true); err != nil {
		t.Fatal(err)
	}
	rows := []chain.Row{decided(3, "REJECT", "PROHIBITED_CAPABILITY"), decided(1, "REJECT", "PROHIBITED_CAPABILITY"), decided(2, "ALLOW")} // any order
	for i := 0; i < 3; i++ {
		for _, tenant := range []string{"ten_aa", "ten_bb"} {
			if _, err := a.Observe(tenant, rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := attemptCount(s); got != 4 {
		t.Fatalf("three reads of two attempts in two chains read %v; want 4", got)
	}
	if n, err := a.Observe("ten_aa", append(rows, decided(4, "REJECT", "PROHIBITED_CAPABILITY"))); n != 1 || err != nil {
		t.Fatalf("a new row counted %d, %v; want 1", n, err)
	}
	if n, err := a.Observe("ten_aa", nil); n != 0 || err != nil {
		t.Fatalf("an empty read counted %d, %v", n, err)
	}
}

// AGENT-20, AGENT-21, AGENT-13: a decision that cannot be judged is an error on every read (the Record does not change), so the caller never shows its count as whole; the readable rows and
// the other tenants are still counted, once, and the error names no content.
func TestADecisionThatCannotBeReadIsAnErrorOnEveryReadAndHidesNothing(t *testing.T) {
	for name, bad := range map[string]chain.Row{
		"no payload":             {Seq: 2, EventType: "DECISION_MADE", Body: `{"secretword":1}`},
		"not JSON":               attemptRow(2, "DECISION_MADE", `secretword`),
		"no outcome":             attemptRow(2, "DECISION_MADE", `{"reason_codes":["PROHIBITED_CAPABILITY"],"x":"secretword"}`),
		"a refusal with no code": attemptRow(2, "DECISION_MADE", `{"decision_outcome":"REJECT","x":"secretword"}`),
	} {
		_, a := newAttempts(t)
		rows := []chain.Row{decided(1, "REJECT", "PROHIBITED_CAPABILITY"), bad, decided(3, "REJECT", "PROHIBITED_CAPABILITY")}
		n, err := a.Observe("ten_aa", rows)
		if n != 2 || err == nil {
			t.Errorf("%s: counted %d, %v; want 2 and an error", name, n, err)
			continue
		}
		if strings.Contains(err.Error(), "secretword") || strings.Contains(err.Error(), "ten_aa") {
			t.Errorf("%s: the error carries content: %v", name, err)
		}
		if n, err := a.Observe("ten_aa", rows); n != 0 || err == nil {
			t.Errorf("%s: the second read counted %d, %v; want 0 and the error again", name, n, err)
		}
		if n, err := a.Observe("ten_bb", rows[:1]); n != 1 || err != nil {
			t.Errorf("%s: another tenant counted %d, %v; want 1", name, n, err)
		}
	}
	_, a := newAttempts(t)
	if _, err := a.Observe("", nil); err == nil {
		t.Error("a chain with no tenant was accepted")
	}
}

// AGENT-21: the counter reads NO SOURCE until its source is live, a zero while it is, and NO SOURCE again when it is down; a count it holds stays visible. A second registration is refused.
func TestTheAttemptCounterIsAZeroOnlyWhileItsSourceIsLive(t *testing.T) {
	s, a := newAttempts(t)
	noSource := func() bool {
		out := expoOf(t, s)
		return strings.Contains(out, "# HELP "+alerting.MetricProhibitedAttempt+" NO SOURCE") && attemptCount(s) == -1
	}
	if !noSource() {
		t.Error("before its source is live the counter must read NO SOURCE")
	}
	if err := a.SetLive(true); err != nil || attemptCount(s) != 0 {
		t.Errorf("live: %v, value %v; want a zero", err, attemptCount(s))
	}
	if err := a.SetLive(false); err != nil || !noSource() {
		t.Errorf("down: %v; want NO SOURCE", err)
	}
	if _, err := a.Observe("ten_aa", []chain.Row{decided(1, "REJECT", "PROHIBITED_CAPABILITY")}); err != nil {
		t.Fatal(err)
	}
	if attemptCount(s) != 1 {
		t.Error("a count was hidden while the source is down")
	}
	if _, err := alerting.NewAttempts(s.Reg); err == nil {
		t.Error("a second registration in one registry was accepted")
	}
	if _, err := alerting.NewAttempts(metrics.NewRegistry()); err != nil {
		t.Errorf("a registry of its own: %v", err)
	}
}

// AGENT-15: the names the counter reads are the contract's own: a rename in the contract fails here and not as a silent zero.
func TestTheAttemptCounterReadsTheContractsOwnNames(t *testing.T) {
	_, a := newAttempts(t)
	n, err := a.Observe("ten_aa", []chain.Row{attemptRow(1, string(contracts.RecordEventV5RecordEventTypeDECISIONMADE),
		`{"decision_outcome":"`+string(contracts.EnumsV3DecisionOutcomeREJECT)+`","reason_codes":["`+string(contracts.EnumsV3CoreReasonCodePROHIBITEDCAPABILITY)+`"]}`)})
	if n != 1 || err != nil {
		t.Fatalf("counted %d, %v; want 1", n, err)
	}
}

// Many readers of one chain at once count each attempt once (run under -race).
func TestConcurrentReadersCountAnAttemptOnce(t *testing.T) {
	s, a := newAttempts(t)
	var rows []chain.Row
	for i := int64(1); i <= 40; i++ {
		rows = append(rows, decided(i, "REJECT", "PROHIBITED_CAPABILITY"))
	}
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = a.Observe("ten_aa", rows) }()
	}
	wg.Wait()
	if got := attemptCount(s); got != 40 {
		t.Fatalf("the metric reads %v; want 40", got)
	}
}
