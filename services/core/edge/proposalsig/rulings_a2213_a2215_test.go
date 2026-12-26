package proposalsig_test

// ING-01: the Architect's rulings A2213 (the attestation pass header), A2214 (Noema's public address is a required setting) and A2215 (the profile
// tag), and the rest of design v4.3 §5.3 that the profile tests do not reach: the token link, the closed list of covered components, the closed list of
// parameters, the digest algorithm and the nonce memory. Every value is SYNTHETIC (AGENT-25).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// A2213: the header is Noema-Attestation-Pass. A2215: the tag is noema-agent-v1.
func TestTheNamesAreTheRuledOnes(t *testing.T) {
	if proposalsig.PassHeader != "Noema-Attestation-Pass" {
		t.Errorf("pass header %q; A2213 rules Noema-Attestation-Pass", proposalsig.PassHeader)
	}
	if proposalsig.ProfileTag != "noema-agent-v1" {
		t.Errorf("profile tag %q; A2215 rules noema-agent-v1", proposalsig.ProfileTag)
	}
}

// A2213: the pass is always covered when present. A request whose signature leaves the pass out is refused; a signature that names the pass when the
// request carries none is refused; two copies are refused (the profile tests). ING-01, A2213, design v4.3 §5.3.
func TestThePassIsAlwaysCoveredWhenPresent(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{components: baseComponents(false)})
	if r.Header.Get(proposalsig.PassHeader) == "" {
		t.Fatal("the fixture carries no pass")
	}
	mustRefuse(t, "a pass the signature does not cover", edgeVerify(verifier(t, nil), registered(k), r, body))

	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{noPass: true, components: baseComponents(true)})
	mustRefuse(t, "a covered pass that is not there", edgeVerify(verifier(t, nil), registered(k), r, body))

	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{headers: func(h http.Header) { h.Set(proposalsig.PassHeader, "") }})
	mustRefuse(t, "an empty pass", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// A2214: the public address is required, with no default, and must be an origin. ING-01, A2214.
func TestThePublicAddressIsARequiredSetting(t *testing.T) {
	ok := proposalsig.VerifierConfig{PublicAddress: publicAddress, FreshnessWindow: time.Minute, Skew: 5 * time.Second, Clock: clock.NewManual(t0), Nonces: &nonceMemory{}}
	if _, err := proposalsig.NewVerifier(ok); err != nil {
		t.Fatalf("a complete configuration: %v", err)
	}
	for _, addr := range []string{"", "noema.synthetic.example", "/v1", "ftp://noema.synthetic.example", "https://", "https://user@noema.synthetic.example",
		"https://noema.synthetic.example/v1", "https://noema.synthetic.example/", "https://noema.synthetic.example?x=1", "https://noema.synthetic.example#f",
		" https://noema.synthetic.example", "https://NOEMA.synthetic.example", "https://noema.synthetic.example:443"} {
		c := ok
		c.PublicAddress = addr
		if _, err := proposalsig.NewVerifier(c); err == nil {
			t.Errorf("public address %q accepted; A2214 requires one origin, written one way", addr)
		}
	}
	for name, change := range map[string]func(*proposalsig.VerifierConfig){
		"no clock":          func(c *proposalsig.VerifierConfig) { c.Clock = nil },
		"no nonce memory":   func(c *proposalsig.VerifierConfig) { c.Nonces = nil },
		"no skew":           func(c *proposalsig.VerifierConfig) { c.Skew = 0 },
		"window not > skew": func(c *proposalsig.VerifierConfig) { c.FreshnessWindow = c.Skew },
	} {
		c := ok
		change(&c)
		if _, err := proposalsig.NewVerifier(c); err == nil {
			t.Errorf("%s: accepted; every setting is required (A2101)", name)
		}
	}
}

// A2214: "The signature check compares against it, never against the address the request claims." A request the agent signed for another address is
// refused at Noema, and a request that claims Noema's address in its Host but was signed for another is refused too. ING-01, A2214.
func TestTheSignatureIsCheckedAgainstTheConfiguredAddress(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, other := range []string{"https://other.synthetic.example/v1/proposals", "http://noema.synthetic.example/v1/proposals",
		"https://noema.synthetic.example:8443/v1/proposals", "https://noema.synthetic.example/v1/proposals?x=1"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{targetURI: other})
		mustRefuse(t, "signed for "+other, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
	// A request that arrives in origin form (no scheme or host in the request line) is checked against the configured address.
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	r.URL.Scheme, r.URL.Host = "", ""
	if err := edgeVerify(verifier(t, nil), registered(k), r, body); err != nil {
		t.Fatalf("origin form at the configured address: %v", err)
	}
	// The scheme's own port written in Host is the same address (RFC 9110 §4.2.3); the target the signature covers is still the configured one.
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	r.URL.Scheme, r.URL.Host, r.Host = "", "", "noema.synthetic.example:443"
	if err := edgeVerify(verifier(t, nil), registered(k), r, body); err != nil {
		t.Fatalf("Host with the scheme's own port: %v", err)
	}
}

// "Every verb is a POST." A request signed correctly for any other method, with a JSON body, is refused. ING-01, design v4.3 §5.3 (Body).
func TestASignedRequestForAnotherMethodIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete, "post"} {
		r := signAgentRequest(t, k, m, proposalTarget, body, sigOpts{})
		mustRefuse(t, "a signed "+m+" with a body", edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// A2215: a signature whose tag is not exactly noema-agent-v1 is refused. ING-01, A2215.
func TestATagOtherThanTheProfileTagIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, tag := range []string{`;tag="noema-agent-v2"`, `;tag="NOEMA-AGENT-V1"`, `;tag=noema-agent-v1`, `;tag=""`, `;tag="noema-agent-v1 "`} {
		tag := tag
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{tag: &tag})
		mustRefuse(t, "tag "+tag, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// "Extra signatures: ignored." Another signature in the same fields, with another tag, does not stop the Noema signature; two Noema signatures are
// refused, because which one counts is then the request's choice. ING-01, design v4.3 §5.3 (Extra signatures).
func TestExtraSignaturesAreIgnoredButTwoProfileSignaturesAreRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	extraIn := `, proxy=("@method");created=1;keyid="other";tag="other-app"`
	extraSig := `, proxy=:` + base64.StdEncoding.EncodeToString(make([]byte, 64)) + `:`
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{extraInput: extraIn, extraSig: extraSig})
	if err := edgeVerify(verifier(t, nil), registered(k), r, body); err != nil {
		t.Fatalf("an extra signature with another tag: %v", err)
	}
	twice := `, again=("@method");created=1;keyid="agk_SYNTH01";nonce="x";expires=2;tag="noema-agent-v1"`
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{extraInput: twice, extraSig: `, again=:` + base64.StdEncoding.EncodeToString(make([]byte, 64)) + `:`})
	mustRefuse(t, "two signatures tagged noema-agent-v1", edgeVerify(verifier(t, nil), registered(k), r, body))

	// A label in Signature-Input with no member in Signature is an error (RFC 9421 §4).
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{label: "noema"})
	r.Header.Set("Signature", strings.Replace(r.Header.Get("Signature"), "noema=", "other=", 1))
	mustRefuse(t, "a profile signature with no signature value", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// "Token link: the signing key must be the key the token is tied to." A signature by another registered key's ID is refused. ING-01, design v4.3 §5.3.
func TestTheSigningKeyMustBeTheKeyTheTokenIsTiedTo(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	mustRefuse(t, "keyid is not the token's key", edgeVerify(verifier(t, nil), proposalsig.RegisteredKey{ID: "agk_SYNTH02", Public: &k.PublicKey}, r, body))
	mustRefuse(t, "no registered key", edgeVerify(verifier(t, nil), proposalsig.RegisteredKey{ID: synthKeyID}, r, body))
}

// The covered components are a closed list (agent-request-signature.v1 CoveredComponent): another component, a component with a parameter, the same
// component twice or a missing one is refused. ING-01, design v4.3 §5.3 (Must be covered; Extra signatures).
func TestTheCoveredComponentsAreAClosedList(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	cases := map[string][]string{
		"another component":    append(baseComponents(true), "@authority"),
		"twice":                append(baseComponents(true), "content-type"),
		"a parameter":          {"@method", "@target-uri", "content-digest", `content-type";sf`, "authorization", "noema-attestation-pass"},
		"no method":            {"@target-uri", "content-digest", "content-type", "authorization", "noema-attestation-pass"},
		"no target address":    {"@method", "content-digest", "content-type", "authorization", "noema-attestation-pass"},
		"no digest":            {"@method", "@target-uri", "content-type", "authorization", "noema-attestation-pass"},
		"no authorization":     {"@method", "@target-uri", "content-digest", "content-type", "noema-attestation-pass"},
		"the signature itself": append(baseComponents(true), "signature"),
		"@signature-params":    append(baseComponents(true), "@signature-params"),
		"a field written as @": {"@method", "@target-uri", "@content-digest", "content-type", "authorization", "noema-attestation-pass"},
	}
	for name, comps := range cases {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{components: comps})
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
	// Any order of the closed list is the signer's choice (RFC 9421 §3.1 step 4); the base follows the order given.
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{components: []string{"noema-attestation-pass", "authorization", "content-type",
		"content-digest", "@target-uri", "@method"}})
	if err := edgeVerify(verifier(t, nil), registered(k), r, body); err != nil {
		t.Fatalf("the closed list in another order: %v", err)
	}
}

// The parameters are a closed list: keyid, created, expires, nonce and tag, each once, each of its own type. ING-01, design v4.3 §5.3 (Must be present).
func TestTheParametersAreAClosedList(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	c, e := t0.Unix(), t0.Add(30*time.Second).Unix()
	full := profileParams(c, e)
	cases := map[string]string{
		"no keyid":             strings.Replace(full, `;keyid="agk_SYNTH01"`, "", 1),
		"no created":           strings.Replace(full, ";created=", ";x=", 1),
		"no expires":           strings.Replace(full, ";expires=", ";y=", 1),
		"no nonce":             strings.Replace(full, `;nonce="bm9uY2Utc3ludGgtOTQyMQ"`, "", 1),
		"an unknown one":       full + `;context="x"`,
		"keyid twice":          full + `;keyid="agk_SYNTH01"`,
		"created a string":     strings.Replace(full, ";created=", `;created="`, 1),
		"keyid a token":        strings.Replace(full, `;keyid="agk_SYNTH01"`, ";keyid=agk_SYNTH01", 1),
		"a negative time":      strings.Replace(full, ";created=", ";created=-", 1),
		"an empty nonce":       strings.Replace(full, `;nonce="bm9uY2Utc3ludGgtOTQyMQ"`, `;nonce=""`, 1),
		"a nonce with a space": strings.Replace(full, `;nonce="bm9uY2Utc3ludGgtOTQyMQ"`, `;nonce="a b"`, 1),
	}
	for name, params := range cases {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: params})
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// The digest is RFC 9530 SHA-256 only, one member, recomputed over the exact bytes. ING-01, design v4.3 §5.3 (Body).
func TestTheDigestIsSHA256Only(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	s256 := sha256.Sum256(body)
	good := base64.StdEncoding.EncodeToString(s256[:])
	for name, d := range map[string]string{
		"sha-512 only":   "sha-512=:" + base64.StdEncoding.EncodeToString(make([]byte, 64)) + ":",
		"two algorithms": "sha-256=:" + good + ":, sha-512=:" + base64.StdEncoding.EncodeToString(make([]byte, 64)) + ":",
		"a parameter":    "sha-256=:" + good + ":;x=1",
		"short":          "sha-256=:" + base64.StdEncoding.EncodeToString(s256[:16]) + ":",
		"not a sequence": "sha-256=" + good,
		"another body":   "sha-256=:" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + ":",
		"unpadded":       "sha-256=:" + strings.TrimRight(good, "=") + ":",
	} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{digest: d})
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// The signature value is one Byte Sequence of 64 bytes, r then s, with s in its low form (edge/session's one-spelling rule). ING-01, RFC 9421 §3.3.4.
func TestTheSignatureValueIsSixtyFourBytesInLowForm(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	raw := r.Header.Get("Signature")
	val, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(raw, "noema=:"), ":"))
	n := elliptic.P256().Params().N
	high := new(big.Int).Sub(n, new(big.Int).SetBytes(val[32:]))
	flipped := append([]byte{}, val[:32]...)
	flipped = append(flipped, high.FillBytes(make([]byte, 32))...)
	for name, v := range map[string]string{
		"the high form of s": "noema=:" + base64.StdEncoding.EncodeToString(flipped) + ":",
		"63 bytes":           "noema=:" + base64.StdEncoding.EncodeToString(val[:63]) + ":",
		"a token":            "noema=abc",
		"a parameter":        raw + ";x=1",
	} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		r.Header.Set("Signature", v)
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// The nonce is claimed only after the signature and its freshness check out, so a forged request cannot use up a real one; a nonce memory that cannot
// answer is never an acceptance. ING-01, design v4.3 §5.3 (Replay).
func TestTheNonceMemory(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	mem := &nonceMemory{}
	v := verifier(t, mem)
	forged := signAgentRequest(t, key(t), http.MethodPost, proposalTarget, body, sigOpts{})
	mustRefuse(t, "a forged request", edgeVerify(v, registered(k), forged, body))
	if err := edgeVerify(v, registered(k), signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{}), body); err != nil {
		t.Fatalf("the real request after a forged one with its nonce: %v", err)
	}
	if until := mem.seen[synthKeyID+" "+synthNonce]; !until.Equal(t0.Add(30*time.Second + 5*time.Second)) {
		t.Errorf("the nonce is held until %v; it must be held until the last instant the signature is accepted (expires plus the skew)", until)
	}

	down := &nonceMemory{fail: errors.New("SYNTHETIC: the nonce memory cannot answer")}
	_, err := verifier(t, down).Verify(context.Background(), signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{}), body, registered(k))
	if err == nil || !errors.Is(err, proposalsig.ErrUnavailable) {
		t.Errorf("a nonce memory that cannot answer: err %v; want ErrUnavailable, never an acceptance", err)
	}
}

// Freshness (A1518) holds on the new verifier: created in the future, expired, and longer than the window are refused. ING-01, A1518.
func TestFreshnessHoldsUnderTheProfile(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for name, p := range map[string]string{
		"created in the future":  profileParams(t0.Add(10*time.Second).Unix(), t0.Add(20*time.Second).Unix()),
		"expired":                profileParams(t0.Add(-90*time.Second).Unix(), t0.Add(-10*time.Second).Unix()),
		"longer than the window": profileParams(t0.Unix(), t0.Add(2*time.Minute).Unix()),
		"expires before created": profileParams(t0.Unix(), t0.Add(-time.Second).Unix()),
	} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: p})
		mustRefuse(t, name, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// RFC 8941 strict parsing (RFC 9421 §7.5.3): the Signature-Input examples of RFC 9421 parse and serialize back to the same bytes; a broken one is an
// error. ING-01, RFC 9421 §2.3, §4.1, §7.5.3.
func TestStructuredFieldsAgainstRFC9421Examples(t *testing.T) {
	for _, member := range []string{
		`("@target-uri" "@authority" "date" "cache-control");keyid="test-key-rsa-pss";alg="rsa-pss-sha512";created=1618884475;expires=1618884775`,
		`();created=1618884473;keyid="test-key-rsa-pss";nonce="b3k2pp5k7z-50gnwp.yemd"`,
		`("@authority" "content-digest" "@query-param";name="Pet");created=1618884473;keyid="test-key-rsa-pss";tag="header-example"`,
		`("@status" "content-digest" "content-type" "@authority";req "@method";req "@path";req "content-digest";req);created=1618884479;keyid="test-key-ecc-p256"`,
	} {
		got, err := proposalsig.RoundTripInnerListForTest("sig=" + member)
		if err != nil || got != member {
			t.Errorf("%s: got %q, %v", member, got, err)
		}
	}
	for _, bad := range []string{`sig=("@method);created=1`, `sig=("@method" "x");created=1, sig=();created=2`, `sig=("@method";a;a)`, `sig=("@method"`, `sig=(@method)`,
		`sig=("@method") ;created=1`, `sig=("@method");created=1;created=2`, `sig=("é")`} {
		if _, err := proposalsig.RoundTripInnerListForTest(bad); err == nil {
			t.Errorf("%s: parsed; RFC 8941 refuses it, or the profile refuses a repeated key", bad)
		}
	}
}

// The ECDSA primitive is RFC 9421 §3.3.4 itself: the signature of RFC 9421 Appendix B.2.4, made by test-key-ecc-p256 (Appendix B.1.3), verifies over its
// published base. The low-S rule is the edge's own and is not part of this check. ING-01, RFC 9421 §3.3.4, Appendix B.2.4.
func TestTheECDSAPrimitiveAgainstRFC9421AppendixB24(t *testing.T) {
	base := `"@status": 200` + "\n" +
		`"content-type": application/json` + "\n" +
		`"content-digest": sha-512=:mEWXIS7MaLRuGgxOBdODa3xqM1XdEvxoYhvlCFJ41QJgJc4GTsPp29l5oGX69wWdXymyU0rjJuahq4l5aGgfLQ==:` + "\n" +
		`"content-length": 23` + "\n" +
		`"@signature-params": ("@status" "content-type" "content-digest" "content-length");created=1618884473;keyid="test-key-ecc-p256"`
	sig, err := base64.StdEncoding.DecodeString("wNmSUAhwb5LxtOtOpNa6W5xj067m5hFrj0XQ4fvpaCLx0NKocgPquLgyahnzDnDAUy5eCdlYUEkLIj+32oiasw==")
	if err != nil {
		t.Fatal(err)
	}
	x, _ := base64.RawURLEncoding.DecodeString("qIVYZVLCrPZHGHjP17CTW0_-D9Lfw0EkjqF7xB4FivA")
	y, _ := base64.RawURLEncoding.DecodeString("Mc4nN9LTDOBhfoUeg8Ye9WedFRhnZXZJA12Qp0zZ6F0")
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
	if !proposalsig.VerifyP256SHA256ForTest(pub, []byte(base), sig) {
		t.Fatal("RFC 9421 Appendix B.2.4 does not verify")
	}
	if proposalsig.VerifyP256SHA256ForTest(pub, []byte(base+" "), sig) {
		t.Fatal("a changed base verifies")
	}
}

// A2245, SR condition 1 on noema#1858: in production a request arrives in origin form, so only Host names the host. A Host that differs from the configured public
// address is refused on its own, with the request line carrying no host and a signature that covers the configured address. ING-01, A2214, A2245.
func TestAHostAloneThatDiffersFromThePublicAddressIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, host := range []string{"attacker.synthetic.example", "noema.synthetic.example:8443", "noema.synthetic.example.attacker.synthetic.example"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		r.URL.Scheme, r.URL.Host, r.Host = "", "", host
		mustRefuse(t, "Host "+host, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
	// The request line's host alone, with Host the configured one, is refused too.
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	r.URL.Host, r.Host = "attacker.synthetic.example", "noema.synthetic.example"
	mustRefuse(t, "request-line host", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// SR condition 2 on noema#1858: a signature that is inside the window, was not created in the future and expires after it was created, but has expired, is refused by the
// expiry rule alone (A1518 rule 4). The case of TestFreshnessHoldsUnderTheProfile is refused by the window first. ING-01, A1518.
func TestAnExpiredSignatureInsideTheWindowIsRefusedByTheExpiryRule(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: profileParams(t0.Add(-30*time.Second).Unix(), t0.Add(-10*time.Second).Unix())})
	mustRefuse(t, "expired inside the window", edgeVerify(verifier(t, nil), registered(k), r, body))
	// The same span ending inside the skew is accepted: the rule is the expiry, not the span.
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: profileParams(t0.Add(-20*time.Second).Unix(), t0.Add(-2*time.Second).Unix())})
	if err := edgeVerify(verifier(t, nil), registered(k), r, body); err != nil {
		t.Fatalf("expired inside the skew: %v; want accepted", err)
	}
}
