package main

// RCV-02 (PERD REQ-RCV-003, REQ-RCV-001 acceptance; SoT INV-03, INV-17, AGENT-08): the Record checkers CheckBudget and CheckRetryOrder (execution/recovery) applied to the Record that the
// real runner and Execution side of rcv06_rig_test.go wrote, read through the one read path (record_read_chain_t as record_read). Until now they ran only on hand-built rows. Each run
// below must give no violation, and a dispatch copied with a later attempt must give one: the checkers read the real payloads, not only their own test shapes. SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func (r *rcvRig) chainRows(t *testing.T) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(rcvCtx(t), r.pools["record_read"])
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// wantCleanRecord applies both checkers to the tenant's whole chain and asks for no violation; it returns the DISPATCH_ATTEMPTED rows.
func (r *rcvRig) wantCleanRecord(t *testing.T) ([]chain.Row, []chain.Row) {
	t.Helper()
	rows := r.chainRows(t)
	if v := recovery.CheckBudget(rcvTenant, rows, orchestrator.PERDMaxDispatchesPerKey); len(v) != 0 {
		t.Errorf("CheckBudget on the real Record: %+v", v)
	}
	if v := recovery.CheckRetryOrder(rows); len(v) != 0 {
		t.Errorf("CheckRetryOrder on the real Record: %+v", v)
	}
	var dispatches []chain.Row
	for _, row := range rows {
		if row.EventType == "DISPATCH_ATTEMPTED" {
			dispatches = append(dispatches, row)
		}
	}
	return rows, dispatches
}

// retried is a copy of a real DISPATCH_ATTEMPTED row with another attempt and seq, placed after every row: a dispatch that no verdict and no ALLOW preceded.
func retried(t *testing.T, d chain.Row, attempt, seq int64) chain.Row {
	t.Helper()
	var m map[string]any
	if d.Payload == nil || json.Unmarshal([]byte(*d.Payload), &m) != nil {
		t.Fatalf("the real DISPATCH_ATTEMPTED has no payload object: %+v", d)
	}
	m["attempt"] = attempt
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	d.Payload, d.Seq = &p, seq
	return d
}

func TestRCV02TheRecordCheckersFindNothingOnTheRealRecordAndCatchACopiedRetry(t *testing.T) {
	for name, arm := range map[string]func(r *rcvRig){
		"a lost reply found by key (COMPLETED)":             func(r *rcvRig) { r.tg.arm(t, "fp-commit_then_drop-1", "commit_then_drop", r.subject, nil) },
		"an unknown verdict handed off (governed ESCALATE)": func(r *rcvRig) { r.outageBeforeVerify("fp-target_db_unavailable-1") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t)
			arm(r)
			if _, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn); err != nil {
				t.Fatalf("run: %v (states %v, Record %v)", err, r.states(), r.events())
			}
			rows, dispatches := r.wantCleanRecord(t)
			if len(dispatches) != 1 {
				t.Fatalf("DISPATCH_ATTEMPTED rows %d; want 1 (Record %v)", len(dispatches), r.events())
			}
			if a, ok := attemptOf(dispatches[0]); !ok || a != 1 {
				t.Fatalf("the real dispatch's attempt is %d (readable %v); want 1", a, ok)
			}
			last := rows[len(rows)-1].Seq
			// A second attempt with no ALLOW after the verdict: CheckRetryOrder must name it.
			second := append(append([]chain.Row(nil), rows...), retried(t, dispatches[0], 2, last+1))
			if v := recovery.CheckRetryOrder(second); len(v) != 1 || v[0].Attempt != 2 {
				t.Errorf("CheckRetryOrder on a copied second attempt: %+v; want one violation of attempt 2", v)
			}
			// Three dispatches of the real key: CheckBudget must name the third.
			third := append(second, retried(t, dispatches[0], 3, last+2))
			if v := recovery.CheckBudget(rcvTenant, third, orchestrator.PERDMaxDispatchesPerKey); len(v) != 1 || v[0].Reason != recovery.BudgetExceeded || v[0].Count != 3 {
				t.Errorf("CheckBudget on a copied third dispatch: %+v; want one BUDGET_EXCEEDED at count 3", v)
			}
		})
	}
}

func attemptOf(d chain.Row) (int64, bool) {
	var m struct {
		Attempt int64 `json:"attempt"`
	}
	if d.Payload == nil || json.Unmarshal([]byte(*d.Payload), &m) != nil || m.Attempt < 1 {
		return 0, false
	}
	return m.Attempt, true
}
