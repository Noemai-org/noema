package proposalsig_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SYNTHETIC test values (AGENT-25); not the Founders' values of A1518.
const (
	window = 40 * time.Second
	skew   = 10 * time.Second
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func key(t testing.TB) *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func scope() proposalsig.Scope {
	return proposalsig.Scope{Audience: "noema-core", Tenant: "ten_SYNTH01", Method: "POST", Path: "/v1/proposals",
		BodySHA256: "sha256:" + strings.Repeat("ab", 32), TokenSHA256: "sha256:" + strings.Repeat("cd", 32),
		Kid: "agk_SYNTH01", Created: t0.Unix(), Expires: t0.Add(30 * time.Second).Unix(), Nonce: "bm9uY2Utc3ludGgtMDEyMzQ1Njc"}
}

// sign is the agent's side: ES256 over SHA-256 of the message, r||s, low-S, base64url.
func sign(t testing.TB, k *ecdsa.PrivateKey, s proposalsig.Scope) string {
	t.Helper()
	msg, err := proposalsig.Message(s)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(msg)
	r, ss, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	ss = session.LowS(ss)
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	ss.FillBytes(out[32:])
	return base64.RawURLEncoding.EncodeToString(out)
}

func header(s proposalsig.Scope, sig string) string {
	return fmt.Sprintf("kid=%s, created=%d, expires=%d, nonce=%s, sig=%s", s.Kid, s.Created, s.Expires, s.Nonce, sig)
}

func checker(t testing.TB, c clock.Clock) *proposalsig.Checker {
	t.Helper()
	ch, err := proposalsig.NewChecker(proposalsig.Config{FreshnessWindow: window, Skew: skew, Clock: c})
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// verify is the edge's side, from the header line to the decision.
func verify(t testing.TB, ch *proposalsig.Checker, pub *ecdsa.PublicKey, want proposalsig.Scope, lines []string) error {
	p, err := proposalsig.ParseHeader(lines)
	if err != nil {
		return err
	}
	got := want
	got.Kid, got.Created, got.Expires, got.Nonce = p.Kid, p.Created, p.Expires, p.Nonce
	return ch.Verify(pub, got, p.Signature)
}

// A1490 D3 step 6, D15; A1518: a signature over the exact scope verifies.
func TestASignatureOverTheScopeVerifies(t *testing.T) {
	k := key(t)
	s := scope()
	ch := checker(t, clock.NewManual(t0))
	if err := verify(t, ch, &k.PublicKey, s, []string{header(s, sign(t, k, s))}); err != nil {
		t.Fatal(err)
	}
}

// D15, case 5: the signature covers the audience, the tenant, the route, the body, the token, the key id and the freshness values; a change
// to any one of them is refused.
func TestEveryMemberOfTheScopeIsSigned(t *testing.T) {
	k := key(t)
	s := scope()
	sig := sign(t, k, s)
	ch := checker(t, clock.NewManual(t0))
	changes := map[string]func(*proposalsig.Scope){
		"audience": func(x *proposalsig.Scope) { x.Audience = "noema-other" },
		"tenant":   func(x *proposalsig.Scope) { x.Tenant = "ten_SYNTH02" },
		"method":   func(x *proposalsig.Scope) { x.Method = "GET" },
		"path":     func(x *proposalsig.Scope) { x.Path = "/v1/proposals/prp_SYNTH01" },
		"body":     func(x *proposalsig.Scope) { x.BodySHA256 = "sha256:" + strings.Repeat("ef", 32) },
		"token":    func(x *proposalsig.Scope) { x.TokenSHA256 = "sha256:" + strings.Repeat("01", 32) },
		"kid":      func(x *proposalsig.Scope) { x.Kid = "agk_SYNTH02" },
		"created":  func(x *proposalsig.Scope) { x.Created-- },
		"expires":  func(x *proposalsig.Scope) { x.Expires-- },
		"nonce":    func(x *proposalsig.Scope) { x.Nonce = "bm9uY2Utc3ludGgtMDIyMzQ1Njc" },
	}
	for name, change := range changes {
		got := s
		change(&got)
		if err := ch.Verify(&k.PublicKey, got, mustDecode(t, sig)); !errors.Is(err, proposalsig.ErrInvalid) {
			t.Errorf("%s changed: err %v", name, err)
		}
	}
	if err := ch.Verify(&key(t).PublicKey, s, mustDecode(t, sig)); !errors.Is(err, proposalsig.ErrInvalid) {
		t.Errorf("another key: err %v", err)
	}
}

func mustDecode(t testing.TB, s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// One spelling of a signature: the high-S form of a valid signature is refused (as session.Verify does), and so is any length but 64.
func TestOnlyTheLowSFormIsAccepted(t *testing.T) {
	k := key(t)
	s := scope()
	b := mustDecode(t, sign(t, k, s))
	r, ss := new(big.Int).SetBytes(b[:32]), new(big.Int).SetBytes(b[32:])
	high := new(big.Int).Sub(elliptic.P256().Params().N, ss)
	hb := make([]byte, 64)
	r.FillBytes(hb[:32])
	high.FillBytes(hb[32:])
	ch := checker(t, clock.NewManual(t0))
	if err := ch.Verify(&k.PublicKey, s, hb); !errors.Is(err, proposalsig.ErrInvalid) {
		t.Fatalf("high S: %v", err)
	}
	if err := ch.Verify(&k.PublicKey, s, b[:63]); !errors.Is(err, proposalsig.ErrInvalid) {
		t.Fatalf("63 bytes: %v", err)
	}
	if err := ch.Verify(nil, s, b); !errors.Is(err, proposalsig.ErrInvalid) {
		t.Fatalf("no key: %v", err)
	}
}

// A1518: expires after created; expires minus created at most the window; created at most now plus skew; now at most expires plus skew.
// Freshness never substitutes for the signature: a fresh scope with a bad signature is refused, a good signature on a stale scope is refused.
func TestFreshnessFollowsA1518(t *testing.T) {
	k := key(t)
	type c struct {
		name             string
		created, expires time.Duration // from t0
		now              time.Duration // from t0
		ok               bool
	}
	cases := []c{
		{"inside", 0, 30 * time.Second, 5 * time.Second, true},
		{"expires equal to created", 0, 0, 0, false},
		{"expires before created", 10 * time.Second, 0, 0, false},
		{"exactly the window", 0, window, 0, true},
		{"one second over the window", 0, window + time.Second, 0, false},
		{"created exactly now plus skew", skew, skew + 20*time.Second, 0, true},
		{"created one second beyond now plus skew", skew + time.Second, skew + 20*time.Second, 0, false},
		{"now exactly expires plus skew", 0, 20 * time.Second, 20*time.Second + skew, true},
		{"now one second beyond expires plus skew", 0, 20 * time.Second, 20*time.Second + skew + time.Second, false},
	}
	for _, x := range cases {
		s := scope()
		s.Created, s.Expires = t0.Add(x.created).Unix(), t0.Add(x.expires).Unix()
		ch := checker(t, clock.NewManual(t0.Add(x.now)))
		err := verify(t, ch, &k.PublicKey, s, []string{header(s, sign(t, k, s))})
		if x.ok != (err == nil) {
			t.Errorf("%s: err %v, want ok %v", x.name, err, x.ok)
		}
		if err != nil && !errors.Is(err, proposalsig.ErrInvalid) {
			t.Errorf("%s: err %v is not ErrInvalid", x.name, err)
		}
	}
}

// A1518 (c): the acceptance span of one signed proposal is the window plus 2 times the skew. Every instant at which a signature is accepted lies within
// that span of its first acceptance, so a replay retention greater than it covers every second arrival. Checked over every second.
func TestTheAcceptanceSpanIsTheWindowPlusTwoSkews(t *testing.T) {
	k := key(t)
	s := scope()
	s.Created, s.Expires = t0.Unix(), t0.Add(window).Unix()
	sig := mustDecode(t, sign(t, k, s))
	var first, last time.Time
	for d := -3 * window; d <= 3*window; d += time.Second {
		now := t0.Add(d)
		if checker(t, clock.NewManual(now)).Verify(&k.PublicKey, s, sig) == nil {
			if first.IsZero() {
				first = now
			}
			last = now
		}
	}
	if first.IsZero() {
		t.Fatal("never accepted")
	}
	if span := last.Sub(first); span != proposalsig.AcceptanceSpan(window, skew) || span != window+2*skew {
		t.Fatalf("span %v, AcceptanceSpan %v", span, proposalsig.AcceptanceSpan(window, skew))
	}
}

// The checker refuses to start on a missing or out-of-order setting (A1518 (a), (b)); there is no default.
func TestTheCheckerHasNoDefault(t *testing.T) {
	for name, cfg := range map[string]proposalsig.Config{
		"no clock":              {FreshnessWindow: window, Skew: skew},
		"no window":             {Skew: skew, Clock: clock.NewManual(t0)},
		"no skew":               {FreshnessWindow: window, Clock: clock.NewManual(t0)},
		"skew equal to window":  {FreshnessWindow: window, Skew: window, Clock: clock.NewManual(t0)},
		"skew above the window": {FreshnessWindow: window, Skew: window + time.Second, Clock: clock.NewManual(t0)},
	} {
		if _, err := proposalsig.NewChecker(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// D3 step 3: exactly one signature header; each parameter exactly once; no parameter the edge does not know; strict values.
func TestTheHeaderIsParsedStrictly(t *testing.T) {
	k := key(t)
	s := scope()
	sig := sign(t, k, s)
	line := header(s, sig)
	if p, err := proposalsig.ParseHeader([]string{line}); err != nil || p.Kid != s.Kid || p.Created != s.Created || p.Expires != s.Expires || p.Nonce != s.Nonce || len(p.Signature) != 64 {
		t.Fatalf("good header: %+v %v", p, err)
	}
	bad := map[string][]string{
		"no header":                   nil,
		"two headers":                 {line, line},
		"an empty header":             {""},
		"a repeated parameter":        {line + ", kid=agk_SYNTH02"},
		"an unknown parameter":        {line + ", alg=none"},
		"a missing parameter":         {strings.Replace(line, ", nonce="+s.Nonce, "", 1)},
		"a kid of another shape":      {strings.Replace(line, "kid=agk_SYNTH01", "kid=agt_SYNTH01", 1)},
		"a signed created":            {strings.Replace(line, fmt.Sprintf("created=%d", s.Created), fmt.Sprintf("created=+%d", s.Created), 1)},
		"a leading zero":              {strings.Replace(line, fmt.Sprintf("created=%d", s.Created), fmt.Sprintf("created=0%d", s.Created), 1)},
		"a padded signature":          {strings.Replace(line, "sig="+sig, "sig="+sig+"==", 1)},
		"a short signature":           {strings.Replace(line, "sig="+sig, "sig="+sig[:80], 1)},
		"a nonce too short":           {strings.Replace(line, "nonce="+s.Nonce, "nonce=abc", 1)},
		"a nonce of other characters": {strings.Replace(line, "nonce="+s.Nonce, "nonce=bm9uY2U/c3ludGgtMDEyMzQ1Njc", 1)},
		"a quoted value":              {strings.Replace(line, "kid=agk_SYNTH01", `kid="agk_SYNTH01"`, 1)},
		"no separator space":          {strings.Replace(line, ", ", ",", -1)},
	}
	for name, lines := range bad {
		if _, err := proposalsig.ParseHeader(lines); !errors.Is(err, proposalsig.ErrInvalid) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// The message is the domain label, a 0x00 byte, then the RFC 8785 form of the scope (crypto.SigningMessage), so no other object's signature is a
// proposal signature.
func TestTheMessageIsDomainSeparated(t *testing.T) {
	m, err := proposalsig.Message(scope())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(m), proposalsig.Label+"\x00{") || proposalsig.Label != "noema/agent-proposal/v1" {
		t.Fatalf("message %q", m[:40])
	}
	want := `{"aud":"noema-core","body_sha256":"sha256:` + strings.Repeat("ab", 32) + `","created":` + fmt.Sprint(t0.Unix()) + `,"expires":` + fmt.Sprint(t0.Add(30*time.Second).Unix()) +
		`,"kid":"agk_SYNTH01","method":"POST","nonce":"bm9uY2Utc3ludGgtMDEyMzQ1Njc","path":"/v1/proposals","tenant_id":"ten_SYNTH01","token_sha256":"sha256:` + strings.Repeat("cd", 32) + `"}`
	if got := strings.TrimPrefix(string(m), proposalsig.Label+"\x00"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
