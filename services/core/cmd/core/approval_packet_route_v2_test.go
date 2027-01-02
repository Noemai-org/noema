package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// CON-03, A2224(b) (REQ-TRU-015, REQ-SEC-003; AGENT-15): the route serves the view as approval-packet-view.v2, the version that carries the shared digit guard in its schema. The view is the
// same projection of the stored packet; only the contract version it names changes. The page reads both versions (the UI pull request that precedes this one), so the move loses nothing.
func TestTheApproverGetsTheViewAsVersion2(t *testing.T) {
	rows := &apvPackets{found: true, row: apvStored(t, nil)}
	h, iss := apvSetup(t, rows, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["schema_version"]) != `"2.0"` {
		t.Errorf("schema_version %s, want \"2.0\"", raw["schema_version"])
	}
	var got contracts.ApprovalPacketViewV2
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("the answer is not approval-packet-view.v2: %v\n%s", err, rec.Body.String())
	}
	if string(got.PacketHash) != rows.row.Hash || string(got.ConfirmationRequestId) != apvRequestID {
		t.Errorf("identity members %+v", got)
	}
}
