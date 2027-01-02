package oidcidp

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

// maxCredential bounds a token that is looked at: a token of a person's session is a few hundred bytes to a few kilobytes.
const maxCredential = 16 << 10

// allowedHeader are the only header members: a token that names its own key (jwk, jku, x5u, x5c), carries critical extensions (crit) or anything the core does not understand is refused.
var allowedHeader = map[string]bool{"alg": true, "kid": true, "typ": true}

// verify checks a credential and returns the verified claims, the kid of the key that signed it and nothing else. Every refusal is session.ErrInvalid with a reason that names the check and never the token.
func (a *Authority) verify(credential string) (Claims, string, error) {
	ks := a.keys()
	if ks == nil {
		return nil, "", invalid("no keys")
	}
	if len(credential) == 0 || len(credential) > maxCredential {
		return nil, "", invalid("size")
	}
	parts := strings.Split(credential, ".")
	if len(parts) != 3 {
		return nil, "", invalid("not three parts")
	}
	hb, err := rawURL.DecodeString(parts[0])
	if err != nil {
		return nil, "", invalid("header encoding")
	}
	var hdr map[string]json.RawMessage
	if json.Unmarshal(hb, &hdr) != nil {
		return nil, "", invalid("header")
	}
	for m := range hdr {
		if !allowedHeader[m] {
			return nil, "", invalid("header member")
		}
	}
	var alg, kid string
	if json.Unmarshal(hdr["alg"], &alg) != nil || alg != a.cfg.Alg { // the configured algorithm and no other: the header only has to agree
		return nil, "", invalid("algorithm")
	}
	if json.Unmarshal(hdr["kid"], &kid) != nil || kid == "" {
		return nil, "", invalid("key")
	}
	sig, err := rawURL.DecodeString(parts[2])
	if err != nil {
		return nil, "", invalid("signature encoding")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	switch a.cfg.Alg { // the configured algorithm chooses the check, never the header
	case "ES256":
		pub, ok := ks.ec[kid]
		if !ok {
			return nil, "", invalid("key")
		}
		if len(sig) != 64 || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			return nil, "", invalid("signature")
		}
	case "RS256":
		pub, ok := ks.rsa[kid]
		if !ok {
			return nil, "", invalid("key")
		}
		if rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig) != nil {
			return nil, "", invalid("signature")
		}
	default:
		return nil, "", invalid("algorithm")
	}
	cb, err := rawURL.DecodeString(parts[1])
	if err != nil {
		return nil, "", invalid("claims encoding")
	}
	var claims Claims
	dec := json.NewDecoder(bytes.NewReader(cb))
	dec.UseNumber()
	if dec.Decode(&claims) != nil || claims == nil {
		return nil, "", invalid("claims")
	}
	return claims, kid, nil
}

// whole reads a NumericDate that is a whole number of seconds; a float, a string and a missing claim are refused (stricter than RFC 7519, as edge/session is).
func whole(c Claims, name string) (time.Time, bool) {
	raw, ok := c[name]
	if !ok {
		return time.Time{}, false
	}
	if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] == '"' { // json.Number would take a quoted number: a time claim is a JSON number, never a string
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

func claimString(c Claims, name string) (string, bool) {
	raw, ok := c[name]
	var s string
	if !ok || json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// audienceOK: the audience is a string equal to the configured one, or a list of strings that holds it.
func (a *Authority) audienceOK(c Claims) bool {
	raw, ok := c["aud"]
	if !ok {
		return false
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == a.cfg.Audience
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil {
		return false
	}
	for _, x := range many {
		if x == a.cfg.Audience {
			return true
		}
	}
	return false
}

// principal checks the claims of a verified token and builds the principal.
func (a *Authority) principal(c Claims, kid string) (session.Principal, error) {
	if iss, ok := claimString(c, "iss"); !ok || iss != a.cfg.Issuer {
		return session.Principal{}, invalid("issuer")
	}
	if !a.audienceOK(c) {
		return session.Principal{}, invalid("audience")
	}
	exp, ok1 := whole(c, "exp")
	iat, ok2 := whole(c, "iat")
	if !ok1 || !ok2 {
		return session.Principal{}, invalid("time")
	}
	now := a.cfg.Clock.Now()
	if iat.After(now.Add(a.cfg.Skew)) || !exp.Add(a.cfg.Skew).After(now) || !exp.After(iat) || exp.Sub(iat) > a.cfg.MaxLifetime {
		return session.Principal{}, invalid("time")
	}
	if _, present := c["nbf"]; present { // optional (RFC 7519 section 4.1.5); when it is there it is a whole number of seconds and the token is not valid before it
		nbf, ok := whole(c, "nbf")
		if !ok || nbf.After(now.Add(a.cfg.Skew)) {
			return session.Principal{}, invalid("time")
		}
	}
	sub, ok := claimString(c, "sub")
	if !ok || len(sub) > session.MaxSubjectLen || !utf8.ValidString(sub) {
		return session.Principal{}, invalid("subject")
	}
	subj, err := a.cfg.Mapping.Resolve(c)
	if err != nil {
		return session.Principal{}, invalid("mapping")
	}
	if !a.tenants[subj.Tenant] {
		return session.Principal{}, invalid("tenant")
	}
	if _, ok := session.ParseRole(string(subj.Role)); !ok {
		return session.Principal{}, invalid("role")
	}
	ptype, ok := session.PrincipalTypeOf(string(subj.Role))
	if !ok {
		return session.Principal{}, invalid("role")
	}
	if perr := principalid.Check(sub); perr != nil { // an identifier the Record cannot carry is no principal (A2135: the facts go to the Record through session.WithPrincipalRefusals)
		reason := session.PrincipalRefusalForm
		if errors.Is(perr, principalid.ErrColon) {
			reason = session.PrincipalRefusalColon
		}
		return session.Principal{}, &session.PrincipalFormError{PrincipalRefusal: session.PrincipalRefusal{TenantID: subj.Tenant, AuthnRef: authnRef(kid, sub, iat.Unix()), Reason: reason, IDDigest: principalid.Digest(sub), Expires: exp}}
	}
	return session.Principal{ID: sub, Tenant: subj.Tenant, Role: subj.Role, PrincipalType: ptype, AssertedBy: a.cfg.Issuer, AuthnRef: authnRef(kid, sub, iat.Unix()), IssuedAt: iat, ExpiresAt: exp}, nil
}

// authnRef is a reference to the session, never the token: "ses_" and 32 hex characters of the SHA-256 of the JSON array [kid, sub, iat], the shape of a SessionId in common.v1.
func authnRef(kid, sub string, iat int64) string {
	raw, err := json.Marshal([]any{kid, sub, iat})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "ses_" + hex.EncodeToString(sum[:])[:32]
}
