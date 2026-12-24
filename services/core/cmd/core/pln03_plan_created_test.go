package main

import "testing"

// PLN-03 (REQ-AG-003, REQ-AUD-002; INV-17, EC-E16; A1956; SYNTHETIC): in the composed core, over PostgreSQL, a granted write has its plan on the Record, before its grant and with the plan
// hash the grant binds. A question to the user records no plan.
func TestAGrantedWriteHasItsPlanOnTheRecordBeforeItsGrant(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	id := w.ask()
	if n := w.events("PLAN_CREATED"); n != 0 {
		t.Errorf("%d PLAN_CREATED events with a CONFIRM, want none: nothing is planned to run yet", n)
	}
	w.seal("BB2", us18Pack.Before)
	w.accept(id)
	if n := w.events("PLAN_CREATED"); n != 1 {
		t.Fatalf("%d PLAN_CREATED events of a granted write, want 1", n)
	}
	n := w.count(`SELECT count(*) FROM record_event p JOIN record_event g ON g.tenant_id = p.tenant_id AND g.event_type = 'GRANT_ISSUED' AND g.seq > p.seq
		JOIN decision_grant d ON d.tenant_id = p.tenant_id AND d.json->>'plan_hash' = p.payload->>'plan_hash' AND d.decision_id = p.payload->>'decision_id'
		WHERE p.tenant_id = $1 AND p.event_type = 'PLAN_CREATED' AND p.payload->>'intent_node' = $2 AND p.payload->'steps'->0->>'capability_id' = $3`, confTenant, us18Pack.IntentNode, us18Pack.Capability)
	if n != 1 {
		t.Errorf("%d plans that come before their grant and name its decision and its plan hash, want 1", n)
	}
	w.chainVerifies()
}
