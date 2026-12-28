package proposalsig_test

// ING-01 (A2248, design v4.3 §5.3; REQ-TRU-019; INV-12; SYNTHETIC values, AGENT-25): the legacy signature header (the status read, until the follow verb replaces it) and the RFC 9421 profile
// read one nonce bound, 22 to 128 base64url characters. SR on noema#1858: `headerRe` still read 16 to 64 while `nonceRe` read 22 to 128 (two parsers, two bounds).

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

func legacyLine(nonce string) string {
	return "kid=agk_SYNTH01, created=1798189200, expires=1798189230, nonce=" + nonce + ", sig=" + strings.Repeat("A", 86)
}

func TestTheLegacyHeaderReadsTheSameNonceBoundAsTheProfile(t *testing.T) {
	for n := 1; n <= 140; n++ {
		_, err := proposalsig.ParseHeader([]string{legacyLine(strings.Repeat("a", n))})
		if want := n >= 22 && n <= 128; (err == nil) != want {
			t.Errorf("a legacy-header nonce of %d characters: err %v, want accepted=%v (A2248: 22 to 128)", n, err, want)
		}
	}
}
