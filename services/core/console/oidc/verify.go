package oidc

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
)

// Identity is what a verified ID token says about the person. It carries no token. The groups are the provider's words, not yet roles.
type Identity struct {
	Subject   string
	Groups    []string
	AuthTime  time.Time // the login time the provider signed (auth_time): the only source of a fresh sign-in
	IssuedAt  time.Time
	ExpiresAt time.Time
}

const (
	maxToken      = 16 << 10
	maxSubject    = 128
	maxGroups     = 1000
	maxGroupBytes = 1024
)

// refusedHeaderMembers are the header members that could name or change the key (RFC 7515 4.1): never accepted.
var refusedHeaderMembers = []string{"jwk", "jku", "x5u", "x5c", "crit", "zip"}

// VerifyIDToken checks an ID token against the configured algorithm, the mounted keys, the issuer, the audience, the time and the nonce of this sign-in, and the tenant, and returns the
// identity. Every refusal is ErrRefused. The algorithm is the configured one and no other: the header's alg is compared to it, never used to choose how to verify.
func (c *Client) VerifyIDToken(token, nonce string) (Identity, error) {
	if len(token) == 0 || len(token) > maxToken || nonce == "" {
		return Identity{}, refuse(ReasonSize)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, refuse(ReasonFormat)
	}
	hb, err := rawURL.DecodeString(parts[0])
	if err != nil {
		return Identity{}, refuse(ReasonFormat)
	}
	var hdr map[string]json.RawMessage
	if json.Unmarshal(hb, &hdr) != nil {
		return Identity{}, refuse(ReasonFormat)
	}
	for _, m := range refusedHeaderMembers {
		if _, bad := hdr[m]; bad {
			return Identity{}, refuse(ReasonKey)
		}
	}
	var alg, kid string
	if json.Unmarshal(hdr["alg"], &alg) != nil || alg != c.cfg.Alg {
		return Identity{}, refuse(ReasonAlg)
	}
	if json.Unmarshal(hdr["kid"], &kid) != nil || kid == "" {
		return Identity{}, refuse(ReasonKey)
	}
	sig, err := rawURL.DecodeString(parts[2])
	if err != nil {
		return Identity{}, refuse(ReasonFormat)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	switch c.cfg.Alg { // the configured algorithm chooses the check, never the header
	case "ES256":
		pub, ok := c.keys.ec[kid]
		if !ok {
			return Identity{}, refuse(ReasonKey)
		}
		if len(sig) != 64 || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			return Identity{}, refuse(ReasonSig)
		}
	case "RS256":
		pub, ok := c.keys.rsa[kid]
		if !ok {
			return Identity{}, refuse(ReasonKey)
		}
		if rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig) != nil {
			return Identity{}, refuse(ReasonSig)
		}
	default:
		return Identity{}, refuse(ReasonAlg)
	}
	cb, err := rawURL.DecodeString(parts[1])
	if err != nil {
		return Identity{}, refuse(ReasonFormat)
	}
	dec := json.NewDecoder(bytes.NewReader(cb))
	dec.UseNumber()
	var claims map[string]json.RawMessage
	if dec.Decode(&claims) != nil {
		return Identity{}, refuse(ReasonClaims)
	}
	return c.checkClaims(claims, nonce)
}

func str(claims map[string]json.RawMessage, name string) (string, bool) {
	raw, ok := claims[name]
	if !ok {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// whole reads a NumericDate that is a whole number of seconds; a float or a string is refused (stricter than RFC 7519, as edge/session is).
func whole(claims map[string]json.RawMessage, name string) (time.Time, bool) {
	raw, ok := claims[name]
	if !ok {
		return time.Time{}, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var n json.Number
	if dec.Decode(&n) != nil {
		return time.Time{}, false
	}
	v, err := n.Int64()
	if err != nil || v < 0 || v > 1<<40 {
		return time.Time{}, false
	}
	return time.Unix(v, 0).UTC(), true
}

func (c *Client) checkClaims(claims map[string]json.RawMessage, nonce string) (Identity, error) {
	now := c.cfg.Clock.Now()
	if iss, ok := str(claims, "iss"); !ok || iss != c.cfg.Issuer {
		return Identity{}, refuse(ReasonClaims)
	}
	if !c.audienceOK(claims) {
		return Identity{}, refuse(ReasonClaims)
	}
	exp, ok1 := whole(claims, "exp")
	iat, ok2 := whole(claims, "iat")
	if !ok1 || !ok2 {
		return Identity{}, refuse(ReasonTime)
	}
	skew := c.cfg.Skew
	if iat.After(now.Add(skew)) || now.After(exp.Add(skew)) || !exp.After(iat) || exp.Sub(iat) > c.cfg.MaxLifetime {
		return Identity{}, refuse(ReasonTime)
	}
	if n, ok := str(claims, "nonce"); !ok || n == "" || subtle.ConstantTimeCompare([]byte(n), []byte(nonce)) != 1 {
		return Identity{}, refuse(ReasonNonce)
	}
	sub, ok := str(claims, "sub")
	if !ok || sub == "" || len(sub) > maxSubject || !utf8.ValidString(sub) {
		return Identity{}, refuse(ReasonClaims)
	}
	if tn, ok := str(claims, "tenant_id"); !ok || subtle.ConstantTimeCompare([]byte(tn), []byte(c.cfg.TenantID)) != 1 {
		return Identity{}, refuse(ReasonTenant)
	}
	at, ok := whole(claims, "auth_time")
	if !ok || at.After(now.Add(skew)) || at.After(iat.Add(skew)) {
		return Identity{}, refuse(ReasonTime)
	}
	groups, ok := c.groups(claims)
	if !ok {
		return Identity{}, refuse(ReasonClaims)
	}
	return Identity{Subject: sub, Groups: groups, AuthTime: at, IssuedAt: iat, ExpiresAt: exp}, nil
}

// audienceOK: the audience is this client, alone or in a list whose authorised party is this client too.
func (c *Client) audienceOK(claims map[string]json.RawMessage) bool {
	raw, ok := claims["aud"]
	if !ok {
		return false
	}
	var one string
	var many []string
	switch {
	case json.Unmarshal(raw, &one) == nil:
		many = []string{one}
	case json.Unmarshal(raw, &many) != nil:
		return false
	}
	has := false
	for _, a := range many {
		if a == c.cfg.ClientID {
			has = true
		}
	}
	if !has {
		return false
	}
	azp, present := str(claims, "azp")
	if _, exists := claims["azp"]; exists && !present {
		return false
	}
	if len(many) > 1 && azp != c.cfg.ClientID {
		return false
	}
	return !present || azp == c.cfg.ClientID
}

// groups reads the configured claim: absent is none; present must be a list of strings within the bounds.
func (c *Client) groups(claims map[string]json.RawMessage) ([]string, bool) {
	raw, ok := claims[c.cfg.GroupsClaim]
	if !ok {
		return nil, true
	}
	var g []string
	if json.Unmarshal(raw, &g) != nil || len(g) > maxGroups {
		return nil, false
	}
	for _, x := range g {
		if len(x) > maxGroupBytes {
			return nil, false
		}
	}
	return g, true
}
