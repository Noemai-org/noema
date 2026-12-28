package operator

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// PermissionBrakeClear is the permission to clear one scope of the emergency brake, or the tenant's own switch (EXE-12; REQ-EXE-008; A1959, A2165, A2268).
const PermissionBrakeClear = "brake.clear"

// BrakeClearActionHash is what a token carries to clear one scope of one tenant's brake: the scope's kind and key are in it, so a token clears that scope and no other. The tenant's own
// switch is the kind TENANT with an empty key.
func BrakeClearActionHash(tenantID, scopeKind, scopeKey string) (string, error) {
	return crypto.HashOf(map[string]any{"action": PermissionBrakeClear, "scope_key": scopeKey, "scope_kind": scopeKind, "tenant_id": tenantID})
}

// VerifyBrakeClear is Verify for the clearing of one scope of the brake. Whether the operator may clear, and whether their sign-in is fresh, is the caller's to check on what it returns.
func (v *Verifier) VerifyBrakeClear(token, tenantID, scopeKind, scopeKey string) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := BrakeClearActionHash(tenantID, scopeKind, scopeKey)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the action cannot be hashed: %w", err)
	}
	return v.forAction(c, tenantID, want)
}
