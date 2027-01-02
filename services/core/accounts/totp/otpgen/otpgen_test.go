package otpgen_test

import (
	"testing"

	"github.com/pquerna/otp"

	"github.com/Noemai-org/noema/services/core/accounts/totp"
	"github.com/Noemai-org/noema/services/core/accounts/totp/otpgen"
)

var _ totp.Generator = otpgen.Generator{}

// RFC 6238 appendix B test vectors (SHA-1, the ASCII secret "12345678901234567890" in base32, a 30 s step), eight digits. They are public test values, not secrets.
func TestTheLibraryGivesTheRFC6238Vectors(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	g, err := otpgen.New(otp.DigitsEight, otp.AlgorithmSHA1)
	if err != nil {
		t.Fatal(err)
	}
	for unix, want := range map[int64]string{59: "94287082", 1111111109: "07081804", 1111111111: "14050471", 1234567890: "89005924", 2000000000: "69279037"} {
		got, err := g.Code(secret, uint64(unix/30))
		if err != nil || got != want {
			t.Errorf("t=%d: got %q %v, want %q", unix, got, err, want)
		}
	}
}

// The digits and the algorithm are required values, not defaults.
func TestDigitsAndAlgorithmAreRequired(t *testing.T) {
	if _, err := otpgen.New(0, otp.AlgorithmSHA1); err == nil {
		t.Fatal("no digits was accepted")
	}
	if _, err := otpgen.New(otp.DigitsSix, otp.AlgorithmMD5); err == nil {
		t.Fatal("MD5 was accepted")
	}
}

func TestABadSecretIsAnErrorNeverACode(t *testing.T) {
	g, _ := otpgen.New(otp.DigitsSix, otp.AlgorithmSHA1)
	if code, err := g.Code("not base32 !!", 1); err == nil || code != "" {
		t.Fatalf("got %q %v", code, err)
	}
}
