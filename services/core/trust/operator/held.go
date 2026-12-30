package operator

import (
	"fmt"
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// The two permissions of a decision on a held action (UI-08; O9 of docs#485; A2022: an action's name is the permission it needs). An override has its own: only an enterprise operator who holds it may
// override. The other three decisions (a refusal, a re-check and a recorded outcome) need `held.decide`. The console checks the same two names (console/web, access.Map); as with a mode change, the caller
// checks the permission: this package only says what the token holds.
const (
	PermissionHeldOverride = "held.override"
	PermissionHeldDecide   = "held.decide"
)

// HeldAction is the one decision a token is for: the action (the investigation the hold is on), the version of the hold the person was shown, the decision, a hash of the person's own words and, for a recorded
// outcome only, what they say they saw. The words themselves are not in the hash text: their hash is, so the token binds the exact words without carrying them.
type HeldAction struct {
	Ref        string // inv_...
	Version    string // h and 64 letters: the hold's version (migration 0243)
	Decision   string // OVERRIDE, REFUSE, RECHECK or RECORD_OUTCOME
	ReasonHash string // sha256: and 64 lower-case hex digits
	Observed   string // HAPPENED or DID_NOT_HAPPEN for RECORD_OUTCOME; empty otherwise
}

var (
	heldRefRe     = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	heldVersionRe = regexp.MustCompile(`\Ah[a-z]{64}\z`)
	heldHashRe    = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
)

// HeldPermission is the permission a decision needs, and false for a word that is no decision.
func HeldPermission(decision string) (string, bool) {
	switch decision {
	case "OVERRIDE":
		return PermissionHeldOverride, true
	case "REFUSE", "RECHECK", "RECORD_OUTCOME":
		return PermissionHeldDecide, true
	}
	return "", false
}

func (a HeldAction) check() (string, error) {
	perm, ok := HeldPermission(a.Decision)
	switch {
	case !ok:
		return "", fmt.Errorf("operator: %q is not a decision on a held action", a.Decision)
	case !heldRefRe.MatchString(a.Ref) || !heldVersionRe.MatchString(a.Version) || !heldHashRe.MatchString(a.ReasonHash):
		return "", fmt.Errorf("operator: the action, the version or the hash of the words is not of its shape")
	case (a.Decision == "RECORD_OUTCOME") != (a.Observed != ""), a.Observed != "" && a.Observed != "HAPPENED" && a.Observed != "DID_NOT_HAPPEN":
		return "", fmt.Errorf("operator: an attestation is for a recorded outcome only, and is HAPPENED or DID_NOT_HAPPEN")
	}
	return perm, nil
}

// HeldActionHash is the hash a token must carry for one decision on a held action of one tenant: the SHA-256 of the RFC 8785 text of the permission the decision needs (as `action`), the tenant, the action,
// the version, the decision, the hash of the words and, when there is one, the attestation. No mode change, release or opening has the same members, so a token for one is never a token for another, and an
// override and a refusal never share a hash.
func HeldActionHash(tenantID string, a HeldAction) (string, error) {
	perm, err := a.check()
	if err != nil {
		return "", err
	}
	m := map[string]any{"action": perm, "action_ref": a.Ref, "decision": a.Decision, "hold_version": a.Version, "reason_hash": a.ReasonHash, "tenant_id": tenantID}
	if a.Observed != "" {
		m["observed"] = a.Observed
	}
	return crypto.HashOf(m)
}

// VerifyHeld checks the token as Verify does, and that it is for this decision on this hold version of this tenant. Whether the operator holds the permission (HeldPermission), and whether their sign-in is
// strong enough (`Verified.Operator.Assurance`, the deployment's step-up policy: with none, no login is STEP_UP), is the caller's to check on what it returns.
func (v *Verifier) VerifyHeld(token, tenantID string, a HeldAction) (Verified, error) {
	c, err := v.read(token)
	if err != nil {
		return Verified{}, err
	}
	want, err := HeldActionHash(tenantID, a)
	if err != nil {
		return Verified{}, fmt.Errorf("operator: the action cannot be hashed: %w", err)
	}
	return v.forAction(c, tenantID, want)
}
