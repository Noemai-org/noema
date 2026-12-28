package main

// RCV-02, ruling A1549 D-2 (PERD 30.2, 29.1; REQ-VER-001, REQ-VER-003, REQ-RCV-001, REQ-RCV-002; EC-E04; INV-04, INV-15, AGENT-08, AGENT-21), on the real stack of rcv06_rig_test.go: the target
// answers the write with an acknowledgement and writes nothing (its own `lying_ack` fault, AGENT-12). The real controller, the real verifier, the real Record and Trust's real steps T1 to T15 take part
// (rcv06_trust_test.go says which reads are doubles). This is a governed write, not the case creation of US-16: that needs a mock-case fault that does not exist yet (A1549 D-4). All data is SYNTHETIC.

import (
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

func TestRCV02A1549AnAcknowledgedWriteThatWroteNothingIsNeverAchievedNorDispatchedAgain(t *testing.T) {
	t.Parallel()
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
	// T12's own input: nothing before the write. After the verdict T11 already hands the matter over for the slot the write still holds, so the test asks T12's question itself: the real reader of the Record
	// says that this key's write was acknowledged with no effect, with room left in the budget.
	if len(r.counts) != 1 || r.counts[0].Used != 0 || r.counts[0].PostconditionUnverified {
		t.Fatalf("the T12 answers %+v; want one, with nothing sent yet", r.counts)
	}
	last, err := rcvTrust{r}.Count(rcvCtx(t), r.countKey)
	if err != nil {
		t.Fatal(err)
	}
	if last.Used != 1 || last.Limit != orchestrator.PERDMaxDispatchesPerKey || !last.PostconditionUnverified {
		t.Fatalf("the T12 answers %+v; want 1 of %d used and the postcondition unverified", r.counts, orchestrator.PERDMaxDispatchesPerKey)
	}
}

// PERD 30.2, A1964: the operator is told once, and the alert names the verdict that nobody could prove.
func TestRCV02A1964TheLyingTargetRaisesOneOperatorAlertThatNamesTheVerdict(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	r.tg.arm(t, "fp-lying_ack-1", "lying_ack", r.subject, nil)
	if _, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn); err != nil {
		t.Fatalf("%v (states %v, Record %v)", err, r.states(), r.events())
	}
	r.wantOneAlertPerUnprovedVerdict(t, 1)
}

// wantOneAlertPerUnprovedVerdict: the Record holds exactly n operator alerts and each names a stored verdict of the tenant that is not proved, in the run's own correlation.
func (r *rcvRig) wantOneAlertPerUnprovedVerdict(t *testing.T, n int) {
	t.Helper()
	if got := r.has("OPS_ALERT_RAISED", ""); got != n {
		t.Fatalf("operator alerts %d, want %d (Record %v)", got, n, r.events())
	}
	if got := r.count(`SELECT count(*) FROM record_event e JOIN outcome_verdict v ON v.tenant_id = e.tenant_id AND v.verdict_id = e.object_ref
		WHERE e.tenant_id = $1 AND e.correlation_id = $2 AND e.event_type = 'OPS_ALERT_RAISED' AND (v.verdict = 'UNKNOWN' OR v.reason = 'POSTCONDITION_UNVERIFIED')`, rcvTenant, rcvCorr); got != n {
		t.Fatalf("%d of %d operator alerts name an unproved verdict", got, n)
	}
}

// RCV-02 done_when, "no third dispatch ever", with REQ-RCV-002, REQ-RCV-003, INV-03, INV-17 and AGENT-08: the worst case on PostgreSQL. The target lies on every write, Trust (the stand-in,
// a defect on purpose) answers ALLOW with a new grant every time, and the process is restarted in every state it can stop in, with each grant ever issued, several times. The write that
// was acknowledged stays the only dispatch, the target holds no effect, and no run is reported complete. What holds it is not one check: the runner's limit, the held effect slot and the
// database's own budget are each in the way.
func TestRCV02ALyingTargetAnAllowingTrustAndEveryRestartNeverSendTheWriteAgain(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	before := r.tg.effects(t)
	for i := range 8 { // more lies than there could be writes
		r.tg.arm(t, fmt.Sprintf("fp-lying_ack-%d", i+1), "lying_ack", r.subject, nil)
	}
	r.forceAllow = true
	r.wantNothingResent(t, "the first run", before, func() (orchestrator.Result, error) { return r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn) })
	if len(r.grants) < 2 {
		t.Fatalf("grants %v: the defective Trust issued no second grant, so this proves nothing", r.grants)
	}
	for round := range 2 {
		for _, from := range []orchestrator.State{"PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING"} {
			for i, g := range append([]string(nil), r.grants...) {
				d := r.decisions[i]
				if len(d.GrantIDs) != 1 || d.GrantIDs[0] != g {
					t.Fatalf("decision %d is %+v, not the one of %s", i, d, g)
				}
				r.wantNothingResent(t, fmt.Sprintf("round %d, a restart in %s with %s", round, from, g), before, func() (orchestrator.Result, error) {
					return r.run.ResumeWrite(rcvCtx(t), rcvSession, rcvTurn, orchestrator.Investigation{ID: rcvTurn.InvestigationID, State: from, Version: 6}, d)
				})
			}
			if len(r.grants) > 12 {
				return // enough grants were tried; each more only repeats the same refusal
			}
		}
	}
}

// wantNothingResent runs one attempt and then reads the Record, the grants and the target's own truth: one dispatch in all, one spend, no effect, no ACHIEVED verdict, no completion.
func (r *rcvRig) wantNothingResent(t *testing.T, name string, effectsBefore int, attempt func() (orchestrator.Result, error)) {
	t.Helper()
	res, err := attempt()
	if res.Investigation.State == "COMPLETED" || res.Investigation.State == "EXPLAINING" || res.Answer != "" {
		t.Fatalf("%s: %+v; nothing was achieved", name, res)
	}
	if n := r.has("DISPATCH_ATTEMPTED", ""); n != 1 {
		t.Fatalf("%s: %d dispatches (err %v, Record %v); want the first one only", name, n, err, r.events())
	}
	if n := r.count(`SELECT count(*) FROM grant_spend WHERE tenant_id = $1`, rcvTenant); n != 1 {
		t.Fatalf("%s: %d grants spent; want 1", name, n)
	}
	if n := r.tg.effects(t); n != effectsBefore {
		t.Fatalf("%s: the target holds %d effects; want %d", name, n, effectsBefore)
	}
	if n := r.count(`SELECT count(*) FROM outcome_verdict WHERE tenant_id = $1 AND verdict = 'ACHIEVED'`, rcvTenant); n != 0 {
		t.Fatalf("%s: %d ACHIEVED verdicts", name, n)
	}
}
