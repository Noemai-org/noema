package agentauth

import "slices"

// TokenClaims are the claims of the key-bound token that matter to the session check.
type TokenClaims struct {
	Agent         string
	KeyThumbprint string
	Person        string
}

// SessionHeader is the signed session header's agent and key chain, after its signature has been verified by the caller.
type SessionHeader struct {
	Agent    string
	KeyChain []string
}

// Agree refuses a call unless the header and the token name the same agent and the token's key is in the header's key chain. A token with no key binding is refused.
func Agree(t TokenClaims, h SessionHeader) error {
	if t.KeyThumbprint == "" || t.Agent == "" || t.Agent != h.Agent || !slices.Contains(h.KeyChain, t.KeyThumbprint) {
		return ErrRefused
	}
	return nil
}

// KeyChange is the finding on a change of an agent's key.
type KeyChange int

const (
	KeyUnchanged KeyChange = iota
	KeyRotated
	KeyUnrecognised
)

// ClassifyKeyChange keeps the connection only for a rotation the old key signed and the caller verified; every other change is unrecognised and breaks it (design 8.3C.4).
func ClassifyKeyChange(oldKey, newKey string, verified func(oldKey, newKey string) bool) KeyChange {
	switch {
	case oldKey == newKey:
		return KeyUnchanged
	case verified != nil && verified(oldKey, newKey):
		return KeyRotated
	}
	return KeyUnrecognised
}
