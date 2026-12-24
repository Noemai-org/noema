package operator_test

// TRU-25 (REQ-TRU-017; INV-12): the action hash of a choice of a channel covers all of it, and is no other action's. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

func TestEveryPartOfAChoiceIsInItsHash(t *testing.T) {
	conn, ref, other := contracts.HandoffSettingV1ConnectorId("synthetic_kind"), contracts.HandoffSettingV1ChannelRef("desk_one"), contracts.HandoffSettingV1ChannelRef("desk_two")
	base := contracts.HandoffSettingChangeRequestV1{SchemaVersion: "1.0", Destination: "CONNECTOR", ConnectorId: &conn, ChannelRef: &ref, Label: "Synthetic desk"}
	seen := map[string]string{}
	add := func(name, tenant string, change func(*contracts.HandoffSettingChangeRequestV1)) {
		r := base
		change(&r)
		h, err := operator.HandoffSettingHash(tenant, r)
		if err != nil {
			t.Fatal(err)
		}
		if was, ok := seen[h]; ok {
			t.Errorf("%s has the hash of %s", name, was)
		}
		seen[h] = name
	}
	add("the choice", "ten_aa", func(*contracts.HandoffSettingChangeRequestV1) {})
	add("another tenant", "ten_bb", func(*contracts.HandoffSettingChangeRequestV1) {})
	add("another capability", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.CapabilityId = "tst.cap.one" })
	add("another version", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.ExpectedVersion = 1 })
	add("another destination", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.Destination = "CONSOLE_ONLY" })
	add("no connector", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.ConnectorId = nil })
	add("another channel", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.ChannelRef = &other })
	add("another label", "ten_aa", func(r *contracts.HandoffSettingChangeRequestV1) { r.Label = "Other desk" })
	bare, err := crypto.HashOf(map[string]any{"tenant_id": "ten_aa", "schema_version": "1.0", "capability_id": "", "expected_version": int64(0), "destination": "CONNECTOR", "connector_id": "synthetic_kind", "channel_ref": "desk_one", "label": "Synthetic desk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := seen[bare]; ok {
		t.Error("the hash does not name the action it is for")
	}
}
