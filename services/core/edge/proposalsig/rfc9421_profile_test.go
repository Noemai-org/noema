package proposalsig_test

// ING-01, A2068, design v4.3 §5.3: attack tests of the agent request signature against the RFC 9421 profile of design v4.3 §5.3, with the Architect's
// rulings A2213 (the attestation pass header), A2214 (the configured public address) and A2215 (the profile tag).
//
// The agent's side here is written from RFC 9421 itself (§2.3, §2.5, §3.1, §3.3.4, §4.1, §4.2) and RFC 9530 (§2), independently of the verifier:
// signAgentRequest builds the signature base line by line, so a verifier that builds a different base fails the baseline.
//
// Every key, token, body, address and nonce here is SYNTHETIC (AGENT-25). The keys are generated in the test.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SYNTHETIC values. publicAddress stands for Noema's configured public address (A2214); proposalTarget is a request to it.
const (
	publicAddress    = "https://noema.synthetic.example"
	proposalTarget   = publicAddress + "/v1/proposals"
	synthToken       = "synthetic.agent.token"
	synthKeyID       = "agk_SYNTH01"
	synthNonce       = "bm9uY2Utc3ludGgtOTQyMQ"
	synthBody        = `{"synthetic":true,"ask":"SYNTHETIC"}`
	synthContentType = "application/json"
	synthPass        = "SYNTHETIC-attestation-pass-01"
)

// sigOpts changes what the agent signs, so a test can sign a request the profile must refuse.
type sigOpts struct {
	tag        *string           // nil: the profile tag
	components []string          // nil: the profile's list for the request
	params     string            // nil-equivalent "": the profile's parameters; otherwise the exact parameter text after the inner list
	targetURI  string            // "": the request's own address
	label      string            // "": "noema"
	extraInput string            // appended to Signature-Input as another dictionary member
	extraSig   string            // appended to Signature as another dictionary member
	noPass     bool              // send no attestation pass
	digest     string            // "": the RFC 9530 sha-256 digest of the body
	headers    func(http.Header) // run before signing, so the agent signs the headers it sets
}

func baseComponents(withPass bool) []string {
	c := []string{"@method", "@target-uri", "content-digest", "content-type", "authorization"}
	if withPass {
		c = append(c, "noema-attestation-pass")
	}
	return c
}

func profileParams(created, expires int64) string {
	return fmt.Sprintf(`;keyid="%s";created=%d;expires=%d;nonce="%s";tag="%s"`, synthKeyID, created, expires, synthNonce, "noema-agent-v1")
}

// componentValue is RFC 9421 §2.1 and §2.2.1, §2.2.2 for the components of the profile, from the agent's own view of the request it sends.
func componentValue(r *http.Request, targetURI, name string) string {
	switch name {
	case "@method":
		return r.Method
	case "@target-uri":
		return targetURI
	default:
		return strings.Join(r.Header.Values(name), ", ")
	}
}

// signAgentRequest is the agent's side: a request with a JSON body, a content type, a bearer token, an attestation pass and an RFC 9530 digest, signed
// under RFC 9421 with ecdsa-p256-sha256. It signs the base RFC 9421 §2.5 defines, over the components and parameters opts names.
func signAgentRequest(t testing.TB, k *ecdsa.PrivateKey, method, target string, body []byte, opts sigOpts) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(string(body)))
	r.Header.Set("Content-Type", synthContentType)
	r.Header.Set("Authorization", "Bearer "+synthToken)
	if !opts.noPass {
		r.Header.Set("Noema-Attestation-Pass", synthPass)
	}
	digest := opts.digest
	if digest == "" {
		sum := sha256.Sum256(body)
		digest = "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
	}
	r.Header.Set("Content-Digest", digest)
	if opts.headers != nil {
		opts.headers(r.Header)
	}
	components := opts.components
	if components == nil {
		components = baseComponents(!opts.noPass)
	}
	params := opts.params
	if params == "" {
		params = profileParams(t0.Unix(), t0.Add(30*time.Second).Unix())
		if opts.tag != nil {
			params = strings.Replace(params, `;tag="noema-agent-v1"`, *opts.tag, 1)
		}
	}
	targetURI := opts.targetURI
	if targetURI == "" {
		targetURI = target
	}
	quoted := make([]string, len(components))
	var base strings.Builder
	for i, c := range components {
		quoted[i] = `"` + c + `"`
		name := c
		if j := strings.IndexByte(c, '"'); j >= 0 { // a component written with a parameter, as `content-type";sf`
			name = c[:j]
			quoted[i] = `"` + c
		}
		fmt.Fprintf(&base, "%s: %s\n", quoted[i], componentValue(r, targetURI, name))
	}
	sigParams := "(" + strings.Join(quoted, " ") + ")" + params
	base.WriteString(`"@signature-params": ` + sigParams)
	label := opts.label
	if label == "" {
		label = "noema"
	}
	input := label + "=" + sigParams + opts.extraInput
	sig := label + "=:" + base64.StdEncoding.EncodeToString(signP256(t, k, []byte(base.String()))) + ":" + opts.extraSig
	r.Header.Set("Signature-Input", input)
	r.Header.Set("Signature", sig)
	return r
}

// signP256 is RFC 9421 §3.3.4: SHA-256 of the base, ECDSA over P-256, r and s as 32-byte big-endian integers. s is given in its low form (the edge's
// one-spelling rule, edge/session).
func signP256(t testing.TB, k *ecdsa.PrivateKey, base []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(base)
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	half := new(big.Int).Rsh(elliptic.P256().Params().N, 1)
	if s.Cmp(half) > 0 {
		s.Sub(elliptic.P256().Params().N, s)
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out
}

// nonceMemory is a test double of the nonce memory (the verifier's port): it holds each (key, nonce) once.
type nonceMemory struct {
	mu   sync.Mutex
	seen map[string]time.Time
	fail error
}

func (m *nonceMemory) Claim(_ context.Context, keyID, nonce string, until time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	if m.seen == nil {
		m.seen = map[string]time.Time{}
	}
	if _, ok := m.seen[keyID+" "+nonce]; ok {
		return proposalsig.ErrNonceUsed
	}
	m.seen[keyID+" "+nonce] = until
	return nil
}

func verifier(t testing.TB, mem proposalsig.NonceMemory) *proposalsig.Verifier {
	t.Helper()
	if mem == nil {
		mem = &nonceMemory{}
	}
	v, err := proposalsig.NewVerifier(proposalsig.VerifierConfig{PublicAddress: publicAddress, FreshnessWindow: time.Minute, Skew: 5 * time.Second,
		Clock: clock.NewManual(t0), Nonces: mem})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func registered(k *ecdsa.PrivateKey) proposalsig.RegisteredKey {
	return proposalsig.RegisteredKey{ID: synthKeyID, Public: &k.PublicKey}
}

// edgeVerify runs the whole check of one received request.
func edgeVerify(v *proposalsig.Verifier, key proposalsig.RegisteredKey, r *http.Request, body []byte) error {
	_, err := v.Verify(context.Background(), r, body, key)
	return err
}

func mustRefuse(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, proposalsig.ErrInvalid) {
		t.Errorf("%s: accepted (err %v); design v4.3 §5.3 requires a refusal", what, err)
		return
	}
	// One refusal for every check (RFC 9421 §8.3; RFC 9457 §5): the error itself names no check, so nothing that logs or returns it tells an
	// attacker which part of a forged request was wrong (SR's condition on noema#1858).
	if err.Error() != proposalsig.ErrInvalid.Error() {
		t.Errorf("%s: the refusal names the check that failed (%q); every refusal must read exactly %q", what, err.Error(), proposalsig.ErrInvalid.Error())
	}
}

// The baseline the attack tests start from: the untouched signed request verifies, with and without a pass. If this fails, every test below proves
// nothing. ING-01, A2068, design v4.3 §5.3.
func TestProfileBaselineASignedRequestVerifies(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, noPass := range []bool{false, true} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{noPass: noPass})
		got, err := verifier(t, nil).Verify(context.Background(), r, body, registered(k))
		if err != nil {
			t.Fatalf("baseline (no pass %v): %v", noPass, err)
		}
		if got.KeyID != synthKeyID || got.Nonce != synthNonce || got.PassPresent == noPass {
			t.Fatalf("baseline (no pass %v): verified %+v", noPass, got)
		}
	}
}

// "Two copies of any covered header ... are refused." A second copy added after signing is refused, for each covered header.
// ING-01, A2068, A2213, design v4.3 §5.3 (Repeated headers).
func TestProfileTwoCopiesOfACoveredHeaderAreRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, h := range []string{"Content-Type", "Authorization", "Content-Digest", "Noema-Attestation-Pass"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		r.Header.Add(h, r.Header.Get(h))
		mustRefuse(t, "a second "+h+" after the signed one", edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// "Two copies ... of the signature header are refused." ING-01, A2068, design v4.3 §5.3 (Repeated headers).
func TestProfileTwoSignatureHeadersAreRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, h := range []string{"Signature", "Signature-Input"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		r.Header.Add(h, r.Header.Get(h))
		mustRefuse(t, "the same "+h+" twice", edgeVerify(verifier(t, nil), registered(k), r, body))
	}
	other := signAgentRequest(t, key(t), http.MethodPost, proposalTarget, body, sigOpts{})
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	r.Header.Add("Signature", other.Header.Get("Signature"))
	mustRefuse(t, "a second Signature header from another key", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// "A missing or uncovered item is a refusal." Each header the profile covers, removed after signing, is refused.
// ING-01, A2068, design v4.3 §5.3 (Must be covered; Extra signatures).
func TestProfileAMissingCoveredHeaderIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, h := range []string{"Content-Type", "Authorization", "Content-Digest", "Noema-Attestation-Pass", "Signature", "Signature-Input"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		r.Header.Del(h)
		mustRefuse(t, "no "+h, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// Each item the profile says must be covered, changed after signing, is refused.
// ING-01, A2068, A2214, design v4.3 §5.3 (Must be covered; Address).
func TestProfileEveryCoveredItemChangedAfterSigningIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	changes := map[string]func(*http.Request){
		"content type": func(r *http.Request) { r.Header.Set("Content-Type", "application/json; charset=utf-8") },
		// The address the request claims never replaces the configured one (A2214); a request that claims another one is refused.
		"host":                       func(r *http.Request) { r.Host = "attacker.synthetic.example"; r.URL.Host = r.Host },
		"scheme":                     func(r *http.Request) { r.URL.Scheme = "http" },
		"path":                       func(r *http.Request) { r.URL.Path = "/v1/proposals/other"; r.URL.RawPath = "" },
		"query":                      func(r *http.Request) { r.URL.RawQuery = "tenant_id=ten_SYNTH02" },
		"method":                     func(r *http.Request) { r.Method = http.MethodPut },
		"authorization header value": func(r *http.Request) { r.Header.Set("Authorization", "bearer "+synthToken) },
		"attestation pass":           func(r *http.Request) { r.Header.Set("Noema-Attestation-Pass", "SYNTHETIC-attestation-pass-other") },
		"content digest": func(r *http.Request) {
			r.Header.Set("Content-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(make([]byte, 32))+":")
		},
	}
	for name, change := range changes {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
		change(r)
		mustRefuse(t, name+" changed after signing", edgeVerify(verifier(t, nil), registered(k), r, body))
	}
}

// "Every verb is a POST with a JSON body." A correctly signed GET, a signed POST with no body and a signed POST whose content type is not JSON are
// each refused. ING-01, A2068, design v4.3 §5.3 (Body).
func TestProfileEveryVerbIsAPostWithABody(t *testing.T) {
	k := key(t)
	r := signAgentRequest(t, k, http.MethodGet, proposalTarget, nil, sigOpts{})
	mustRefuse(t, "a signed GET with no body", edgeVerify(verifier(t, nil), registered(k), r, nil))

	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, nil, sigOpts{})
	mustRefuse(t, "a signed POST with no body", edgeVerify(verifier(t, nil), registered(k), r, nil))

	body := []byte(synthBody)
	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{headers: func(h http.Header) { h.Set("Content-Type", "text/plain") }})
	mustRefuse(t, "a signed POST whose content type is not JSON", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// "Each nonce works once per key." The same signed request presented twice, inside its freshness window, is refused the second time.
// ING-01, A2068, design v4.3 §5.3 (Replay).
func TestProfileANonceWorksOncePerKey(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	v := verifier(t, nil)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	if err := edgeVerify(v, registered(k), r, body); err != nil {
		t.Fatalf("first arrival: %v", err)
	}
	mustRefuse(t, "the same nonce and key a second time", edgeVerify(v, registered(k), r, body))
}

// "Must be present: ... a tag naming Noema's profile." A signature that carries no tag is refused (A2215).
// ING-01, A2068, A2215, design v4.3 §5.3 (Must be present).
func TestProfileASignatureWithoutAProfileTagIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	none := ""
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{tag: &none})
	if strings.Contains(r.Header.Get("Signature-Input"), "tag=") {
		t.Fatal("the fixture still carries a tag")
	}
	mustRefuse(t, "no profile tag", edgeVerify(verifier(t, nil), registered(k), r, body))
}

// "One algorithm, taken from the registered key, never from the request." An alg parameter is refused, whatever it names, and a registered key that is
// not P-256 is refused. ING-01, A2068, design v4.3 §5.3 (Algorithm).
func TestProfileTheAlgorithmNeverComesFromTheRequest(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	for _, alg := range []string{"ecdsa-p256-sha256", "ecdsa-p384-sha384", "hmac-sha256"} {
		r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{params: profileParams(t0.Unix(), t0.Add(30*time.Second).Unix()) + `;alg="` + alg + `"`})
		mustRefuse(t, "an algorithm named by the request: "+alg, edgeVerify(verifier(t, nil), registered(k), r, body))
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	mustRefuse(t, "a registered key that is not P-256", edgeVerify(verifier(t, nil), proposalsig.RegisteredKey{ID: synthKeyID, Public: &p384.PublicKey}, r, body))
}

// The body digest is recomputed over the exact bytes received (RFC 9530; design v4.3 §5.3, Body): the same JSON with other whitespace is refused.
// ING-01, A2068, design v4.3 §5.3 (Body).
func TestProfileTheBodyDigestIsOverTheExactBytes(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	respaced := []byte(strings.Replace(synthBody, ",", ", ", 1))
	mustRefuse(t, "the same JSON respaced", edgeVerify(verifier(t, nil), registered(k), r, respaced))
}
