package main

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// signJWT signs claims as an ES256 token under kid. The header is exactly alg, kid and typ, the three members both verifiers accept. The signature is the 64-byte r||s form with the low-S half (the
// core's own session verifier insists on it; the OIDC adapter and the console accept either form, A2138 (4)).
func signJWT(key *ecdsa.PrivateKey, kid string, claims map[string]any) (string, error) {
	h, err := json.Marshal(map[string]string{"alg": "ES256", "typ": "JWT", "kid": kid})
	if err != nil {
		return "", fmt.Errorf("sign: %w", err)
	}
	c, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("sign: %w", err)
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(h) + "." + enc.EncodeToString(c)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign: %w", err)
	}
	sig := make([]byte, 2*sigHalf)
	r.FillBytes(sig[:sigHalf])
	session.LowS(s).FillBytes(sig[sigHalf:])
	return signing + "." + enc.EncodeToString(sig), nil
}
