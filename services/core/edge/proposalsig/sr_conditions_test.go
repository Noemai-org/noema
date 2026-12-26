package proposalsig_test

// SYNTHETIC data only. Tests that SR's read of noema#1858 asked for: two mutants of rfc9421.go survived the earlier tests.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

// "Token link: the signing key must be the key the token is tied to." The match is exact: a signature whose keyid is only the start of the token's
// key ID, or the token's key ID with something added, is refused. ING-01, design v4.3 §5.3 (Token link).
func TestAKeyIDThatIsAPrefixOrAnExtensionOfTheTokensKeyIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	mustRefuse(t, "the token's key ID extends the signature's keyid", edgeVerify(verifier(t, nil),
		proposalsig.RegisteredKey{ID: synthKeyID + "2", Public: &k.PublicKey}, r, body))

	longer := strings.Replace(profileParams(t0.Unix(), t0.Add(30e9).Unix()), `keyid="`+synthKeyID+`"`, `keyid="`+synthKeyID+`2"`, 1)
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: longer})
	mustRefuse(t, "the signature's keyid extends the token's key ID", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// RFC 9421 §2.5 step 4 and §2.2: a covered value must be printable ASCII. A request whose covered header holds a control character or a byte outside
// ASCII is refused even when the agent signed exactly those bytes. ING-01, design v4.3 §5.3.
func TestACoveredValueThatIsNotPrintableASCIIIsRefusedEvenWhenSigned(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for name, value := range map[string]string{
		"a control character": "Bearer " + synthToken + "\x01",
		"DEL":                 "Bearer " + synthToken + "\x7f",
		"a byte above ASCII":  "Bearer " + synthToken + "\xc3\xa9",
	} {
		v := value
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{headers: func(h http.Header) { h.Set("Authorization", v) }})
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}
