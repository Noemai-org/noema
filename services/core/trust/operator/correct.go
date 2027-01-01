package operator

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// PermissionCorrect is the permission to correct a wrong anchor of the write-once anchor store (REC-07; REQ-AUD-007; A2241, A2301 to A2306). It is the word record/anchorcorrect checks (PermissionCorrect there).
const PermissionCorrect = "anchor.correct"

// CorrectActionHash is what a token carries to correct one wrong anchor of one tenant: the action, the tenant, the wrong anchor's key and version ID, and the reason the person was shown. A token is for that
// anchor and that reason and for no other, and no token for another action has these members (INV-12).
func CorrectActionHash(tenantID, wrongKey, wrongVersionID, reason string) (string, error) {
	return crypto.HashOf(map[string]any{"action": PermissionCorrect, "reason": reason, "tenant_id": tenantID, "wrong_key": wrongKey, "wrong_version_id": wrongVersionID})
}

// VerifyCorrect is Verify for the correction of one wrong anchor. Whether the person holds the permission, and whether their sign-in is fresh, is the caller's to check on what it returns.
func (v *Verifier) VerifyCorrect(token, tenantID, wrongKey, wrongVersionID, reason string) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := CorrectActionHash(tenantID, wrongKey, wrongVersionID, reason)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the action cannot be hashed: %w", err)
	}
	return v.forAction(c, tenantID, want)
}
