package oidcidp

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"io"
	"math/big"
)

// keySet is the provider's public keys, all of the kind of the one configured algorithm. It holds no private key and it is never modified after it is built.
type keySet struct {
	ec  map[string]*ecdsa.PublicKey
	rsa map[string]*rsa.PublicKey
}

// The bounds of a key document, to keep a hostile or broken document from costing more than it can say: a megabyte, twenty keys.
const (
	maxKeysDoc   = 1 << 20
	maxKeys      = 20
	minRSABits   = 2048
	minRSAExp    = 65537
	maxRSAExp    = 1<<31 - 1
	p256CoordLen = 32
)

// allowedMembers are the members of a JSON Web Key this parser reads or knowingly ignores. A member that carries a private key (d, p, q, dp, dq, qi, k, oth) or anything else is a refusal: the
// document is public keys and nothing more.
var allowedMembers = map[string]bool{"kty": true, "kid": true, "use": true, "alg": true, "crv": true, "x": true, "y": true, "n": true, "e": true, "key_ops": true, "x5t": true, "x5t#S256": true, "x5c": true}

// parseKeys reads a key document for alg. A document that is wrong in any way is refused whole: a key of the other kind (key confusion), one that declares another algorithm or a use other than signing, a curve
// other than P-256, a point off the curve, an RSA key under 2048 bits or with a weak exponent, a private member, a key with no identifier, a repeated identifier, an empty set and a set over twenty keys.
func parseKeys(doc []byte, alg string) (*keySet, error) {
	if len(doc) == 0 || len(doc) > maxKeysDoc {
		return nil, config("the key document is empty or too large")
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.DisallowUnknownFields()
	var set struct {
		Keys []map[string]json.RawMessage `json:"keys"`
	}
	if err := dec.Decode(&set); err != nil {
		return nil, config("the key document is not a key set")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, config("the key document has data after the key set")
	}
	if len(set.Keys) == 0 || len(set.Keys) > maxKeys {
		return nil, config("the key set holds no key or too many")
	}
	ks := &keySet{ec: map[string]*ecdsa.PublicKey{}, rsa: map[string]*rsa.PublicKey{}}
	for _, k := range set.Keys {
		for m := range k {
			if !allowedMembers[m] {
				return nil, config("a key has a member that is not a public key member")
			}
		}
		str := func(name string) (string, bool) {
			raw, ok := k[name]
			if !ok {
				return "", false
			}
			var s string
			if json.Unmarshal(raw, &s) != nil {
				return "\x00", true
			}
			return s, true
		}
		kid, ok := str("kid")
		if !ok || kid == "" || kid == "\x00" || len(kid) > 256 {
			return nil, config("a key has no usable identifier")
		}
		if _, dup := ks.ec[kid]; dup {
			return nil, config("a key identifier is repeated")
		}
		if _, dup := ks.rsa[kid]; dup {
			return nil, config("a key identifier is repeated")
		}
		if use, ok := str("use"); ok && use != "sig" {
			return nil, config("a key is not for signatures")
		}
		if a, ok := str("alg"); ok && a != alg {
			return nil, config("a key declares another algorithm")
		}
		kty, _ := str("kty")
		switch {
		case alg == "ES256" && kty == "EC":
			if crv, _ := str("crv"); crv != "P-256" {
				return nil, config("an EC key is not on P-256")
			}
			xs, _ := str("x")
			ys, _ := str("y")
			x, errx := rawURL.DecodeString(xs)
			y, erry := rawURL.DecodeString(ys)
			if errx != nil || erry != nil || len(x) != p256CoordLen || len(y) != p256CoordLen {
				return nil, config("an EC key has a bad coordinate")
			}
			if _, err := ecdh.P256().NewPublicKey(append([]byte{4}, append(x, y...)...)); err != nil {
				return nil, config("an EC key is not a point on the curve")
			}
			ks.ec[kid] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		case alg == "RS256" && kty == "RSA":
			ns, _ := str("n")
			es, _ := str("e")
			n, errn := rawURL.DecodeString(ns)
			e, erre := rawURL.DecodeString(es)
			if errn != nil || erre != nil || len(e) == 0 || len(e) > 4 {
				return nil, config("an RSA key is malformed")
			}
			nn, ee := new(big.Int).SetBytes(n), new(big.Int).SetBytes(e)
			if nn.BitLen() < minRSABits || nn.Bit(0) == 0 || ee.Cmp(big.NewInt(minRSAExp)) < 0 || ee.Cmp(big.NewInt(maxRSAExp)) > 0 || ee.Bit(0) == 0 {
				return nil, config("an RSA key is too small or has a weak exponent")
			}
			ks.rsa[kid] = &rsa.PublicKey{N: nn, E: int(ee.Int64())}
		default:
			return nil, config("a key is not of the kind of the configured algorithm")
		}
	}
	return ks, nil
}
