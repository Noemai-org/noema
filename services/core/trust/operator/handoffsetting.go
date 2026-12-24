package operator

import (
	"fmt"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// PermissionHandoffSetting is the permission to choose where a tenant's handoffs go (TRU-25; REQ-TRU-017; A1867). It is its own: a token that may change a mode chooses no channel, and the reverse.
const PermissionHandoffSetting = "handoff.setting"

// HandoffSettingHash is the action hash of a token for one choice of a channel: the SHA-256 of the RFC 8785 text of the permission, the tenant and every member of the request that is present. The `action`
// member keeps it apart from every other action, so a token minted for one is never a token for the other.
func HandoffSettingHash(tenantID string, r contracts.HandoffSettingChangeRequestV1) (string, error) {
	m := map[string]any{"action": PermissionHandoffSetting, "tenant_id": tenantID, "schema_version": string(r.SchemaVersion), "capability_id": string(r.CapabilityId),
		"expected_version": r.ExpectedVersion, "destination": string(r.Destination), "label": string(r.Label)}
	if r.ConnectorId != nil {
		m["connector_id"] = string(*r.ConnectorId)
	}
	if r.ChannelRef != nil {
		m["channel_ref"] = string(*r.ChannelRef)
	}
	return crypto.HashOf(m)
}

// VerifyHandoffSetting is Verify for the choice of a channel, and also holds the operator to the permission and to a STEP_UP login: a changed channel sends the next handoffs somewhere else, so every change
// needs it, in either direction. It returns a refusal of trust/modes for those two.
func (v *Verifier) VerifyHandoffSetting(token, tenantID string, req contracts.HandoffSettingChangeRequestV1) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := HandoffSettingHash(tenantID, req)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the request's action cannot be hashed: %w", err)
	}
	got, err := v.forAction(c, tenantID, want)
	if err != nil {
		return Verified{}, err
	}
	if !slices.Contains(got.Operator.Permissions, PermissionHandoffSetting) {
		return Verified{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not choose where handoffs go"}
	}
	if got.Operator.Assurance != modes.AssuranceStepUp {
		return Verified{}, &modes.Refusal{Code: modes.CodeStepUpRequired, Reason: "choosing where handoffs go needs a fresh step-up login"}
	}
	return got, nil
}
