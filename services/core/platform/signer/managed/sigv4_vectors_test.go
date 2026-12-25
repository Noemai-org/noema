package managed

// SEC-24 (A2146, A2015; REQ-SEC-005; SoT §47.4; INV-29): the request signing is pinned to more of the published Signature Version 4 test suite (the "get-vanilla" case is in sigv4_test.go): the
// vectors below are the suite's own cases, with its example credential (AKIDEXAMPLE and the secret the specification prints, which belong to no account). Each expected value is the suite's published
// signature; the double's separate implementation of the algorithm checks the same requests (keyservicetest), so the signer and the verifier of the signature are written twice.

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestSigV4MatchesMorePublishedVectors(t *testing.T) {
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	form := sha256.Sum256([]byte("Param1=value1"))
	base := v4Request{KeyID: "AKIDEXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", AmzDate: "20150830T123600Z", Region: "us-east-1", Service: "service", Path: "/", PayloadHash: emptyHash}
	hdr := func(extra map[string]string) map[string]string {
		h := map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z"}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	for name, tc := range map[string]struct {
		mut  func(*v4Request)
		want string
	}{
		"post-vanilla":                     {func(r *v4Request) { r.Method, r.Headers = "POST", hdr(nil) }, "5da7c1a2acd57cee7505fc6676e4e544621c30862966e37dddb68e92efbe5d6b"},
		"get-vanilla-query-order-key-case": {func(r *v4Request) { r.Method, r.Headers, r.Query = "GET", hdr(nil), map[string]string{"Param2": "value2", "Param1": "value1"} }, "b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500"},
		"get-vanilla-empty-query-key":      {func(r *v4Request) { r.Method, r.Headers, r.Query = "GET", hdr(nil), map[string]string{"Param1": "value1"} }, "a67d582fa61cc504c4bae71f336f98b97f1ea3c7a6bfe1b6e45aec72011b9aeb"},
		"post-x-www-form-urlencoded": {func(r *v4Request) {
			r.Method, r.PayloadHash, r.Headers = "POST", hex.EncodeToString(form[:]), hdr(map[string]string{"content-type": "application/x-www-form-urlencoded"})
		}, "ff11897932ad3f4e8b18135d722051e5ac45fc38421b1da7b9d196a0fe09473a"},
	} {
		r := base
		tc.mut(&r)
		got := signV4(r)
		if want := "Signature=" + tc.want; len(got) < len(want) || got[len(got)-len(want):] != want {
			t.Errorf("%s: %s, want a signature of %s", name, got, tc.want)
		}
	}
}

// A request that names a session token signs it: changing the token changes the signature, so a token cannot be swapped after signing (A2132).
func TestTheSessionTokenIsPartOfTheSignature(t *testing.T) {
	r := v4Request{Method: "POST", Path: "/", PayloadHash: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", KeyID: "AKIDEXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY",
		AmzDate: "20150830T123600Z", Region: "us-east-1", Service: "kms"}
	r.Headers = map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z", "x-amz-security-token": "tokenA"}
	a := signV4(r)
	r.Headers = map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z", "x-amz-security-token": "tokenB"}
	if a == signV4(r) {
		t.Fatal("two session tokens gave one signature")
	}
}
