// Package seal seals a TOTP secret for storage (R55, written in OD-P-363 for SR to read). The construction is one and is the standard library's: AES-256 in Galois/Counter Mode
// (crypto/aes, crypto/cipher), a random 96-bit nonce for every seal, and the account's ID as the additional authenticated data so that a sealed secret cannot be moved to another
// account. A key has an ID; the set of keys and the ID of the current one come from a file-mounted configuration, so that a key rotates by adding a new one, sealing with it, and
// removing the old one once nothing is sealed with it. No other primitive is composed here. A sealed value is `keyid.nonce.ciphertext`, the last two in unpadded base64url.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

var enc = base64.RawURLEncoding

// Sealer seals with the current key and opens with any key in its set.
type Sealer struct {
	current string
	aead    map[string]cipher.AEAD
}

// New refuses an empty set, a current ID that is not in it, a key that is not 32 bytes and a key ID that is empty or holds a dot. There is no default key.
func New(current string, keys map[string][]byte) (*Sealer, error) {
	if len(keys) == 0 {
		return nil, errors.New("seal: at least one key is required; there is no default key")
	}
	s := &Sealer{current: current, aead: map[string]cipher.AEAD{}}
	for id, k := range keys {
		if id == "" || strings.Contains(id, ".") {
			return nil, errors.New("seal: a key ID must be non-empty and hold no dot")
		}
		if len(k) != 32 {
			return nil, fmt.Errorf("seal: key %q must be exactly 32 bytes (AES-256)", id)
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, fmt.Errorf("seal: key %q: %w", id, err)
		}
		g, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("seal: key %q: %w", id, err)
		}
		s.aead[id] = g
	}
	if _, ok := s.aead[current]; !ok {
		return nil, errors.New("seal: the current key ID is not in the key set")
	}
	return s, nil
}

// Seal encrypts a secret for one account with the current key and returns the sealed value and the key's ID.
func (s *Sealer) Seal(secret, accountID string) (sealed, keyID string, err error) {
	g := s.aead[s.current]
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", fmt.Errorf("seal: entropy: %w", err)
	}
	ct := g.Seal(nil, nonce, []byte(secret), []byte(accountID))
	return s.current + "." + enc.EncodeToString(nonce) + "." + enc.EncodeToString(ct), s.current, nil
}

// Open decrypts a sealed value for the account it was sealed for. Any failure, whatever its cause, is the same error.
func (s *Sealer) Open(sealed, accountID string) (string, error) {
	errOpen := errors.New("seal: the value cannot be opened")
	parts := strings.Split(sealed, ".")
	if len(parts) != 3 {
		return "", errOpen
	}
	g, ok := s.aead[parts[0]]
	if !ok {
		return "", errOpen
	}
	nonce, err1 := enc.DecodeString(parts[1])
	ct, err2 := enc.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(nonce) != g.NonceSize() {
		return "", errOpen
	}
	pt, err := g.Open(nil, nonce, ct, []byte(accountID))
	if err != nil {
		return "", errOpen
	}
	return string(pt), nil
}

// NeedsReseal is true for a value sealed with a key other than the current one, so that it is sealed again under the current key the next time it is opened.
func (s *Sealer) NeedsReseal(sealed string) bool {
	id, _, _ := strings.Cut(sealed, ".")
	return id != s.current
}
