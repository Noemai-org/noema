package operator

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// PermissionHandoffSetting is the permission to choose where a tenant's handoffs go (TRU-25; REQ-TRU-017; A1867). It is its own: a token that may change a mode chooses no channel, and the reverse.
const PermissionHandoffSetting = "handoff.setting"

// HandoffSettingHash is the action hash of a token for one choice of a channel: the SHA-256 of the RFC 8785 text of the permission, the tenant and every member of the request that is present. The `action`
// member keeps it apart from every other action, so a token minted for one is never a token for the other.
func HandoffSettingHash(tenantID string, r contracts.HandoffSettingChangeRequestV1) (string, error) {
	return "", nil
}

// VerifyHandoffSetting is Verify for the choice of a channel, and also holds the operator to the permission and to a STEP_UP login: a changed channel sends the next handoffs somewhere else, so every change
// needs it, in either direction. It returns a refusal of trust/modes for those two.
func (v *Verifier) VerifyHandoffSetting(token, tenantID string, req contracts.HandoffSettingChangeRequestV1) (Verified, error) {
	return Verified{}, errors.New("operator: not built")
}
