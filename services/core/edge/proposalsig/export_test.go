package proposalsig

import "crypto/ecdsa"

// RoundTripInnerListForTest parses a one-member Dictionary whose member is an Inner List and serializes the member back (RFC 8941 §4.1.1.1, §4.2.2).
func RoundTripInnerListForTest(dict string) (string, error) {
	d, err := parseDictionary(dict)
	if err != nil {
		return "", err
	}
	if len(d) != 1 || !d[0].inner {
		return "", errSF
	}
	return serializeInnerList(d[0].list, d[0].params), nil
}

// VerifyP256SHA256ForTest is the RFC 9421 §3.3.4 primitive.
func VerifyP256SHA256ForTest(pub *ecdsa.PublicKey, base, sig []byte) bool {
	return verifyP256SHA256(pub, base, sig)
}
