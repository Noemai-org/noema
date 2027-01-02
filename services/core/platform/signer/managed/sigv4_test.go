package managed

// SEC-24 step 4 (A2015; REQ-SEC-005; SoT §47.4; INV-29): the request signing is Signature Version 4 written in this repository from the standard library alone. It is pinned to a published test vector
// (the "get-vanilla" case of the SigV4 test suite: an example credential the specification itself prints, not a key of any account), so a change that alters one byte of the algorithm fails.

import "testing"

func TestSigV4MatchesThePublishedVector(t *testing.T) {
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	got := signV4(v4Request{
		Method: "GET", Path: "/", Headers: map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z"},
		PayloadHash: emptyHash, KeyID: "AKIDEXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", AmzDate: "20150830T123600Z", Region: "us-east-1", Service: "service",
	})
	const want = "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=host;x-amz-date, Signature=5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"
	if got != want {
		t.Fatalf("SigV4 does not match the published vector:\n got  %s\n want %s", got, want)
	}
}
