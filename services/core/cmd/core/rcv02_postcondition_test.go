package main

// RCV-02, ruling A1549 D-2 (PERD 30.2, 29.1; REQ-VER-001, REQ-VER-003, REQ-RCV-001, REQ-RCV-002; EC-E04; INV-04, INV-15, AGENT-08, AGENT-21), on the real stack of rcv06_rig_test.go: the target
// answers the write with an acknowledgement and writes nothing (its own `lying_ack` fault, AGENT-12). The real controller, the real verifier and the real Record take part; Trust is the rig's
// stand-in, which asks the real count. This is a governed write, not the case creation of US-16: that needs a mock-case fault that does not exist yet (A1549 D-4). All data is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func TestRCV02A1549AnAcknowledgedWriteThatWroteNothingIsNeverAchievedNorDispatchedAgain(t *testing.T) {
	r := newRCVRig(t)
	before := r.tg.effects(t)
	r.tg.arm(t, "fp-lying_ack-1", "lying_ack", r.subject, nil)
	res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	if err != nil {
		t.Fatalf("%v (states %v, Record %v)", err, r.states(), r.events())
	}
	// No completion claim, and the end is the escalation.
	rcvStatesWant(t, r, "INTERPRETING", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING", "ESCALATING")
	if res.Answer != "" {
		t.Errorf("the run answered %q; nothing was achieved", res.Answer)
	}
	// The target said yes and wrote nothing; the verdict says so, with a RecoveryRequest, and no verdict says ACHIEVED.
	g := r.grants[0]
	var state, verdict, reason string
	if err := r.admin.QueryRow(rcvCtx(t), `SELECT x.execution_state, v.verdict, v.reason FROM outcome_verdict v JOIN execution_receipt x ON x.receipt_id = v.receipt_id WHERE v.tenant_id = $1 AND x.grant_id = $2`,
		rcvTenant, g).Scan(&state, &verdict, &reason); err != nil || state != "ACKNOWLEDGED" || verdict != "NOT_ACHIEVED" || reason != "POSTCONDITION_UNVERIFIED" {
		t.Fatalf("receipt %q, verdict %q %q, %v; want ACKNOWLEDGED, NOT_ACHIEVED POSTCONDITION_UNVERIFIED", state, verdict, reason, err)
	}
	if r.has("RECOVERY_REQUESTED", "") != 1 || r.count(`SELECT count(*) FROM outcome_verdict WHERE tenant_id = $1 AND verdict = 'ACHIEVED'`, rcvTenant) != 0 {
		t.Errorf("Record %v; want one RECOVERY_REQUESTED and no ACHIEVED verdict", r.events())
	}
	// Nothing was sent again: one grant, one dispatch, no effect. The fault was armed for one write, so a second one would have been applied and seen here.
	if n := r.tg.effects(t); n != before || len(r.grants) != 1 || r.has("DISPATCH_ATTEMPTED", "") != 1 {
		t.Errorf("effects %d (before %d), grants %v, Record %v; want no effect, one grant, one dispatch", n, before, r.grants, r.events())
	}
	// T12's own input after the verdict: the real reader of the Record tells Trust that this key's write was acknowledged with no effect, with room left in the budget.
	last := r.counts[len(r.counts)-1]
	if len(r.counts) != 2 || r.counts[0].PostconditionUnverified || last.Used != 1 || last.Limit != orchestrator.PERDMaxDispatchesPerKey || !last.PostconditionUnverified {
		t.Fatalf("the T12 answers %+v; want nothing before the write, then 1 of %d used and the postcondition unverified", r.counts, orchestrator.PERDMaxDispatchesPerKey)
	}
}
