package proposalsig_test

// ING-01, A2068, design v4.3 §5.3: attack tests of the current proposal signature (BEN-39 P2) against the RFC 9421 profile of design v4.3 §5.3.
//
// There is no edge composition on this branch: no route calls proposalsig (the composition is BEN-39 P6). edgeScope below is therefore the one composition
// the package allows. It builds a Scope from the request the way the package documentation says the edge must ("the edge builds it from the request it
// received and the signature header's parameters"), filling every member Scope has. An item of the profile that Scope has no member for cannot be bound
// by any composition of this verifier, so a test that changes that item after signing and expects a refusal fails here for a real reason, not for a
// shortcut of the test.
//
// Tests marked RED fail on this branch: each is a gap the RFC 9421 profile must close. Tests marked REGRESSION already pass: each pins a rule of the
// profile that the current verifier already holds, so the move to RFC 9421 does not lose it.
//
// Every key, token, body, address and nonce here is SYNTHETIC (AGENT-25). The keys are generated in the test.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// SYNTHETIC values. publicAddress stands for Noema's configured public address (design v4.3 §5.3, "Address"); the current verifier has no setting for it.
const (
	synthAudience    = "noema-core"
	synthTenant      = "ten_SYNTH01"
	synthToken       = "synthetic.agent.token"
	synthNonce       = "bm9uY2Utc3ludGgtOTQyMQ"
	synthBody        = `{"synthetic":true,"ask":"SYNTHETIC"}`
	publicAddress    = "https://noema.synthetic.example/v1/proposals"
	synthContentType = "application/json"
	// attestationPassHeader is a SYNTHETIC placeholder name. No contract names the attestation pass header yet (design v4.3 §5.2); the profile must
	// cover the pass whatever its name, and the current verifier covers no header at all.
	attestationPassHeader = "Noema-Attestation-Pass"
	synthPass             = "SYNTHETIC-attestation-pass-01"
)

// edgeScope is the edge's side as the package documentation prescribes: every member of Scope, from the request received and the header's parameters.
// The body digest is computed over the exact bytes received, before any parsing.
func edgeScope(r *http.Request, body []byte, p proposalsig.Params) proposalsig.Scope {
	// The token as session.AgentMiddleware reads it (edge/session/http.go bearerToken): the scheme is matched without regard to case.
	token := ""
	if scheme, cred, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		token = cred
	}
	return proposalsig.Scope{Audience: synthAudience, Tenant: synthTenant, Method: r.Method, Path: r.URL.Path,
		BodySHA256: crypto.Hash(body), TokenSHA256: crypto.Hash([]byte(token)),
		Kid: p.Kid, Created: p.Created, Expires: p.Expires, Nonce: p.Nonce}
}

// edgeVerify runs the whole check of one received request: the header, the scope and the signature with its freshness.
func edgeVerify(ch *proposalsig.Checker, pub *ecdsa.PublicKey, r *http.Request, body []byte) error {
	p, err := proposalsig.ParseHeader(r.Header.Values(proposalsig.Header))
	if err != nil {
		return err
	}
	return ch.Verify(pub, edgeScope(r, body, p), p.Signature)
}

// signedRequest is the agent's side: a POST to the public address, with a JSON body, a content type, a bearer token and an attestation pass, signed over
// every member Scope has.
func signedRequest(t testing.TB, k *ecdsa.PrivateKey, method, target string, body []byte) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(string(body)))
	r.Header.Set("Content-Type", synthContentType)
	r.Header.Set("Authorization", "Bearer "+synthToken)
	r.Header.Set(attestationPassHeader, synthPass)
	s := proposalsig.Scope{Audience: synthAudience, Tenant: synthTenant, Method: method, Path: r.URL.Path,
		BodySHA256: crypto.Hash(body), TokenSHA256: crypto.Hash([]byte(synthToken)),
		Kid: "agk_SYNTH01", Created: t0.Unix(), Expires: t0.Add(30 * time.Second).Unix(), Nonce: synthNonce}
	r.Header.Set(proposalsig.Header, header(s, sign(t, k, s)))
	return r
}

func mustRefuse(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, proposalsig.ErrInvalid) {
		t.Errorf("%s: accepted (err %v); design v4.3 §5.3 requires a refusal", what, err)
	}
}

// The baseline the attack tests start from: the untouched signed request verifies. If this fails, every RED below proves nothing.
// ING-01, A2068, design v4.3 §5.3.
func TestProfileBaselineASignedRequestVerifies(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	if err := edgeVerify(checker(t, clock.NewManual(t0)), &k.PublicKey, r, body); err != nil {
		t.Fatalf("baseline: %v", err)
	}
}

// RED. "Two copies of any covered header ... are refused." Content-Type is a covered header; a second copy added after signing must be refused. The
// verifier takes no header but its own, so a second Content-Type is never seen.
// ING-01, A2068, design v4.3 §5.3 (Repeated headers).
func TestProfileTwoCopiesOfACoveredHeaderAreRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	ch := checker(t, clock.NewManual(t0))

	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Add("Content-Type", "text/plain")
	mustRefuse(t, "a second Content-Type after the signed one", edgeVerify(ch, &k.PublicKey, r, body))

	r = signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Add(attestationPassHeader, "SYNTHETIC-attestation-pass-02")
	mustRefuse(t, "a second attestation pass after the signed one", edgeVerify(ch, &k.PublicKey, r, body))
}

// REGRESSION (passes today). "Two copies ... of the signature header are refused." ParseHeader refuses any number of signature headers but one.
// Two copies of Authorization are refused by session.AgentMiddleware (TestTheAgentRoleNeverReachesAHumanRoute, edge/session/agent_test.go), not here.
// ING-01, A2068, design v4.3 §5.3 (Repeated headers).
func TestProfileTwoSignatureHeadersAreRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	ch := checker(t, clock.NewManual(t0))

	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Add(proposalsig.Header, r.Header.Get(proposalsig.Header))
	mustRefuse(t, "the same signature header twice", edgeVerify(ch, &k.PublicKey, r, body))

	other := signedRequest(t, key(t), http.MethodPost, publicAddress, body)
	r = signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Add(proposalsig.Header, other.Header.Get(proposalsig.Header))
	mustRefuse(t, "a second signature header from another key", edgeVerify(ch, &k.PublicKey, r, body))
}

// RED. "A missing or uncovered item is a refusal." The content type must be covered, so a request without one must be refused.
// ING-01, A2068, design v4.3 §5.3 (Must be covered; Extra signatures).
func TestProfileAMissingCoveredHeaderIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Del("Content-Type")
	mustRefuse(t, "no Content-Type", edgeVerify(checker(t, clock.NewManual(t0)), &k.PublicKey, r, body))
}

// RED. Each item the profile says must be covered, changed after signing, must be refused. The current scope has no member for the content type, the
// scheme, host or query of the target address, the Authorization header's value (only the token's bytes) or the attestation pass.
// ING-01, A2068, design v4.3 §5.3 (Must be covered; Address).
func TestProfileEveryCoveredItemChangedAfterSigningIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	ch := checker(t, clock.NewManual(t0))
	changes := map[string]func(*http.Request){
		"content type": func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		// The full target address, checked against the configured public address, never what the request claims.
		"host":   func(r *http.Request) { r.Host = "attacker.synthetic.example"; r.URL.Host = r.Host },
		"scheme": func(r *http.Request) { r.URL.Scheme = "http" },
		"query":  func(r *http.Request) { r.URL.RawQuery = "tenant_id=ten_SYNTH02" },
		// Partial today: token_sha256 covers the token's bytes, not the header's value.
		"authorization header value": func(r *http.Request) { r.Header.Set("Authorization", "bearer "+synthToken) },
		"attestation pass":           func(r *http.Request) { r.Header.Set(attestationPassHeader, "SYNTHETIC-attestation-pass-other") },
	}
	for name, change := range changes {
		r := signedRequest(t, k, http.MethodPost, publicAddress, body)
		change(r)
		mustRefuse(t, name+" changed after signing", edgeVerify(ch, &k.PublicKey, r, body))
	}
}

// RED. "Every verb is a POST with a JSON body." A bodiless GET, correctly signed under the current format, must be refused.
// ING-01, A2068, design v4.3 §5.3 (Body).
func TestProfileEveryVerbIsAPostWithABody(t *testing.T) {
	k := key(t)
	r := signedRequest(t, k, http.MethodGet, publicAddress, nil)
	r.Header.Del("Content-Type")
	mustRefuse(t, "a signed GET with no body", edgeVerify(checker(t, clock.NewManual(t0)), &k.PublicKey, r, nil))
}

// RED. "Each nonce works once per key." The same signed request presented twice, inside its freshness window, must be refused the second time. The
// checker holds no state; the replay lookup is not built (status/BEN-39.md, P2 "Not done": P6).
// ING-01, A2068, design v4.3 §5.3 (Replay).
func TestProfileANonceWorksOncePerKey(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	ch := checker(t, clock.NewManual(t0))
	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	if err := edgeVerify(ch, &k.PublicKey, r, body); err != nil {
		t.Fatalf("first arrival: %v", err)
	}
	mustRefuse(t, "the same nonce and key a second time", edgeVerify(ch, &k.PublicKey, r, body))
}

// RED. "Must be present: ... a tag naming Noema's profile." The current header has no tag parameter, so a signature that names no profile is accepted.
// ING-01, A2068, design v4.3 §5.3 (Must be present).
func TestProfileASignatureWithoutAProfileTagIsRefused(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	if strings.Contains(r.Header.Get(proposalsig.Header), "tag=") {
		t.Fatal("the fixture already carries a tag")
	}
	mustRefuse(t, "no profile tag", edgeVerify(checker(t, clock.NewManual(t0)), &k.PublicKey, r, body))
}

// REGRESSION (passes today). "One algorithm, taken from the registered key, never from the request." The header admits no algorithm parameter and the
// checker refuses a key that is not P-256.
// ING-01, A2068, design v4.3 §5.3 (Algorithm).
func TestProfileTheAlgorithmNeverComesFromTheRequest(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	ch := checker(t, clock.NewManual(t0))

	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	r.Header.Set(proposalsig.Header, r.Header.Get(proposalsig.Header)+", alg=ecdsa-p384-sha384")
	mustRefuse(t, "an algorithm named by the request", edgeVerify(ch, &k.PublicKey, r, body))

	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r = signedRequest(t, k, http.MethodPost, publicAddress, body)
	mustRefuse(t, "a registered key that is not P-256", edgeVerify(ch, &p384.PublicKey, r, body))
}

// REGRESSION (passes today, given a composition that hashes the bytes received). The body digest is over the exact bytes: the same JSON with other
// whitespace is refused.
// ING-01, A2068, design v4.3 §5.3 (Body).
func TestProfileTheBodyDigestIsOverTheExactBytes(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	r := signedRequest(t, k, http.MethodPost, publicAddress, body)
	respaced := []byte(strings.Replace(synthBody, ",", ", ", 1))
	mustRefuse(t, "the same JSON respaced", edgeVerify(checker(t, clock.NewManual(t0)), &k.PublicKey, r, respaced))
}
