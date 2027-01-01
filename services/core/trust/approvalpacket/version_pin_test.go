package approvalpacket_test

// CON-03 (A2224(b)); REQ-TRU-015, REQ-TRU-017; INV-25, AGENT-15: a stored version 3 packet keeps its hash for ever. The text below is the canonical form a version 3 packet had on main
// before approval-packet.v4 existed; its hash was taken from that build and is written here as a literal, so a change to the Go type, the codec or the canonical form cannot move it unseen.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
)

const storedV3Text = `{"action":{"capability_id":"zz.widget_correction","summary":"Correct the amount of a widget the enterprise already made","target":"widget ending 2144"},"confirmation_request_id":"cfr_2Q8","correlation_id":"corr_4c21f9","decision_id":"dec_9F1","eligibility":{"evidence_set_hash":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","reason_code":"zz.reason.charge_differs_from_widget"},"expires_at":"2026-10-01T09:58:00Z","hashes":{"evidence_set_hash":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","intent_hash":"sha256:1111111111111111111111111111111111111111111111111111111111111111","params_hash":"sha256:2222222222222222222222222222222222222222222222222222222222222222","plan_hash":"sha256:3333333333333333333333333333333333333333333333333333333333333333"},"next_step":{"on_approve":"The correction is sent once through the connector and the outcome is verified before it is reported.","on_decline":"Nothing is written and the case is escalated to a person."},"policy":{"policy_version":"zz.pol@3.2"},"safety":{"connector_tier":"A","risk_signals":["new_payee","high_amount"],"slot_status":"RESERVED"},"schema_version":"3.0","tenant_id":"ten_demo"}`

const storedV3Hash = "sha256:133897b4e70d25b2452d3f8c5d45bd3dd6d93579b842320a45bd61f216e69e0b"

func TestAStoredVersionThreePacketKeepsItsHash(t *testing.T) {
	sum := sha256.Sum256([]byte(storedV3Text))
	if got := "sha256:" + hex.EncodeToString(sum[:]); got != storedV3Hash {
		t.Fatalf("the literal text hashes to %s, not the pinned %s", got, storedV3Hash)
	}
	var p contracts.ApprovalPacketV3
	if err := json.Unmarshal([]byte(storedV3Text), &p); err != nil {
		t.Fatalf("version 3 packet no longer decodes: %v", err)
	}
	h, err := approvalpacket.Hash(p)
	if err != nil || h != storedV3Hash {
		t.Fatalf("re-hash %q, %v; want the pinned %s", h, err, storedV3Hash)
	}
}
