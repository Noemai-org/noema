package main

import "testing"

// A815 (INV-12, INV-20): the clearing names the row and the decision and says an operator cleared it; it carries no person (the actor of the event is the certificate's name).
func TestTheClearingPayloadNamesTheRowTheDecisionAndTheOperator(t *testing.T) {
	p := clearedPayload("recev_1001", "dec_A1")
	if p["freeze_event_id"] != "recev_1001" || p["decision_id"] != "dec_A1" || p["cleared_by"] != "OPERATOR" || len(p) != 3 {
		t.Fatalf("payload %v", p)
	}
}
