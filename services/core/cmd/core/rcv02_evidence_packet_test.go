package main

// RCV-02 D-1 (A1549; PERD REQ-RCV-003; SoT INV-03, INV-21, INV-30): the evidence packet of an escalation is a read-only projection of the Record by correlation ID, with no store of its
// own. After the real runner hands an unknown verdict off (a governed ESCALATE, A1436), the reconstruction of the correlation, read through the one read path, holds every receipt, verdict
// and verification read the Record holds for it, each with its contract-defined payload, and building it writes nothing. Delivery of the RecoveryRequest is not claimed (A1433). SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

func TestRCV02TheEvidencePacketIsAReadOnlyProjectionOfTheRecord(t *testing.T) {
	r := newRCVRig(t)
	r.outageBeforeVerify("fp-target_db_unavailable-1")
	if _, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn); err != nil {
		t.Fatalf("run: %v (states %v, Record %v)", err, r.states(), r.events())
	}
	rows := r.chainRows(t)
	want := map[string]string{} // event id -> type, for the evidence kinds REQ-RCV-003 names
	for _, row := range rows {
		if row.CorrelationID != rcvCorr {
			continue
		}
		switch row.EventType {
		case "RECEIPT", "VERDICT", "VERIFICATION_READ":
			want[row.EventID] = row.EventType
		}
	}
	kinds := map[string]int{}
	for _, k := range want {
		kinds[k]++
	}
	if kinds["RECEIPT"] < 1 || kinds["VERDICT"] < 1 || kinds["VERIFICATION_READ"] < 1 {
		t.Fatalf("the Record holds receipts, verdicts and reads %v; want at least one of each (Record %v)", kinds, r.events())
	}
	before := len(rows)

	res, err := reconstruct.BuildWith(rcvCtx(t), r.pools["record_read"], rcvTenant, rcvCorr, reconstruct.Options{Payloads: true})
	if err != nil {
		t.Fatalf("reconstruct: %v", err)
	}
	if res.Dropped != 0 || res.Omitted != 0 {
		t.Fatalf("the packet dropped %d members and omitted %d payloads; want none", res.Dropped, res.Omitted)
	}
	var body struct {
		Chain struct {
			Verified bool `json:"verified"`
		} `json:"chain"`
		Events []struct {
			ID string `json:"event_id"`
		} `json:"events"`
		Payloads []struct {
			ID      string         `json:"record_event_id"`
			Type    string         `json:"event_type"`
			Payload map[string]any `json:"payload"`
		} `json:"payloads"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil {
		t.Fatal(err)
	}
	if !body.Chain.Verified {
		t.Fatal("the packet's chain is not verified")
	}
	inEvents, inPayloads := map[string]bool{}, map[string]bool{}
	for _, e := range body.Events {
		inEvents[e.ID] = true
	}
	for _, p := range body.Payloads {
		if len(p.Payload) > 0 {
			inPayloads[p.ID] = true
		}
	}
	for id, kind := range want {
		if !inEvents[id] {
			t.Errorf("the packet lacks the %s %s the Record holds", kind, id)
		}
		if !inPayloads[id] {
			t.Errorf("the packet serves no payload for the %s %s", kind, id)
		}
	}
	if after := len(r.chainRows(t)); after != before {
		t.Fatalf("building the packet changed the Record: %d events, then %d; want a read only", before, after)
	}
}
