package managed

// SEC-24 steps 3 to 5 (A2015, A2018; REQ-SEC-005, REQ-AUD-006; INV-03, INV-07, INV-29; SoT §47.4; design note §4): the managed signer against the in-process test double of a key service (SYNTHETIC keys, no
// network beyond loopback, deterministic faults). Every failure gives no signature and a typed error; nothing is signed under another key; the bytes sent are the bytes given; a message over the limit is
// refused before it is sent.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

var epoch = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

const (
	testKeyID  = "core-execution.ed25519.1"
	testRef    = "<provider-key-reference-1>"
	testRegion = "eu-west-1"
)

type obs struct {
	mu     sync.Mutex
	signed int
	failed []signer.Failure
}

func (o *obs) Signed(string) { o.mu.Lock(); o.signed++; o.mu.Unlock() }
func (o *obs) Failed(_ string, k signer.Failure) {
	o.mu.Lock()
	o.failed = append(o.failed, k)
	o.mu.Unlock()
}
func (o *obs) kinds() []signer.Failure {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]signer.Failure(nil), o.failed...)
}

type staticCreds struct{ c Credentials }

func (s staticCreds) Credentials(context.Context) (Credentials, error) { return s.c, nil }

func settings() Settings {
	return Settings{CallTimeout: 60 * time.Millisecond, Attempts: 3, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: 15 * time.Minute}
}

type rig struct {
	svc *keyservicetest.Service
	s   *Signer
	o   *obs
}

func newRig(t *testing.T, mutate func(*Config, *keyservicetest.Service)) *rig {
	t.Helper()
	svc := keyservicetest.New(t, "managed", testRef)
	o := &obs{}
	cfg := Config{KeyID: testKeyID, ProviderKey: testRef, Public: svc.Public(testRef), Region: testRegion, Settings: settings(),
		Creds: staticCreds{Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(epoch), HTTP: svc.Client(), Observer: o,
		Sleep: func(context.Context, time.Duration) error { return nil }}
	if mutate != nil {
		mutate(&cfg, svc)
	}
	s, err := newAt(cfg, svc.URL())
	if err != nil {
		t.Fatalf("newAt: %v", err)
	}
	return &rig{svc: svc, s: s, o: o}
}

func ctx5(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return c
}

// REQ-SEC-005: a signature from the service verifies with the public key the core pinned, and the service holds the only copy of the private half.
func TestAGoodAnswerIsASignatureThatVerifiesUnderThePinnedKey(t *testing.T) {
	r := newRig(t, nil)
	msg := []byte("noema/receipt/v1\n{\"tenant_id\":\"ten_aa\"}")
	sig, err := r.s.Sign(ctx5(t), msg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(sig)
	if err != nil || len(raw) != ed25519.SignatureSize || sig != strings.ToLower(sig) {
		t.Fatalf("the signature is not 64 bytes of lower-case hex: %q (%v)", sig, err)
	}
	if !ed25519.Verify(r.svc.Public(testRef), msg, raw) {
		t.Fatal("the signature does not verify under the service's public key")
	}
	if r.s.KeyID() != testKeyID || r.s.Algorithm() != "ed25519" {
		t.Fatalf("identity %q %q", r.s.KeyID(), r.s.Algorithm())
	}
	if got := r.svc.Calls(testRef); got != 1 {
		t.Fatalf("the service was called %d times for one signature", got)
	}
	if r.o.signed != 1 {
		t.Fatal("the observer was not told")
	}
}

// INV-03, design note §4.2: every failure of the service gives no signature, the right typed failure, and every one of them is errors.Is ErrUnavailable. Nothing is signed under a fallback.
func TestEveryFailureOfTheServiceGivesNoSignature(t *testing.T) {
	cases := []struct {
		name  string
		fault keyservicetest.Fault
		want  signer.Failure
	}{
		{"slow", keyservicetest.FaultSlow, signer.FailureTimeout},
		{"down", keyservicetest.FaultDropConnection, signer.FailureUnavailable},
		{"throttled", keyservicetest.FaultThrottled, signer.FailureThrottled},
		{"internal error", keyservicetest.FaultInternal, signer.FailureUnavailable},
		{"denied", keyservicetest.FaultDenied, signer.FailureDenied},
		{"key disabled", keyservicetest.FaultDisabled, signer.FailureKeyDisabled},
		{"short signature", keyservicetest.FaultShortSignature, signer.FailureBadSignature},
		{"not base64", keyservicetest.FaultNotBase64, signer.FailureBadSignature},
		{"not json", keyservicetest.FaultNotJSON, signer.FailureBadSignature},
		{"another key's signature", keyservicetest.FaultWrongKey, signer.FailureBadSignature},
		{"signature of another message", keyservicetest.FaultWrongMessage, signer.FailureBadSignature},
		{"another algorithm named", keyservicetest.FaultWrongAlgorithm, signer.FailureBadSignature},
		{"answer too large", keyservicetest.FaultHugeAnswer, signer.FailureBadSignature},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.svc.SetFault(c.fault)
			sig, err := r.s.Sign(ctx5(t), []byte("message"))
			if err == nil || sig != "" {
				t.Fatalf("a failing service gave sig=%q err=%v", sig, err)
			}
			if !errors.Is(err, signer.ErrUnavailable) || signer.KindOf(err) != c.want {
				t.Fatalf("err=%v kind=%q, want %q wrapping ErrUnavailable", err, signer.KindOf(err), c.want)
			}
			if strings.Contains(err.Error(), "<") || strings.Contains(err.Error(), "Exception") {
				t.Fatalf("a provider's text reached the error: %v", err)
			}
			if k := r.o.kinds(); len(k) != 1 || k[0] != c.want {
				t.Fatalf("the observer saw %v, want exactly one %q", k, c.want)
			}
		})
	}
}

// Design note §4.3: Ed25519 is deterministic, so a retry of the identical bytes within the budget is safe; the retry sends the same message and the same key reference, and a failure that a retry cannot
// fix (denied, disabled, a wrong signature) is not retried.
func TestAThrottledCallIsRetriedWithTheIdenticalBytesWithinTheBudget(t *testing.T) {
	r := newRig(t, nil)
	r.svc.FailTimes(keyservicetest.FaultThrottled, 2)
	msg := []byte("the same bytes")
	if _, err := r.s.Sign(ctx5(t), msg); err != nil {
		t.Fatalf("two throttles then success within 3 attempts: %v", err)
	}
	seen := r.svc.Requests()
	if len(seen) != 3 {
		t.Fatalf("%d requests, want 3", len(seen))
	}
	for _, q := range seen {
		if q.KeyRef != testRef || string(q.Message) != string(msg) {
			t.Fatalf("a retry changed the key reference or the bytes: %+v", q)
		}
	}
}

func TestTheRetryBudgetIsSpentAndThenThereIsNoSignature(t *testing.T) {
	r := newRig(t, nil)
	r.svc.SetFault(keyservicetest.FaultThrottled)
	if _, err := r.s.Sign(ctx5(t), []byte("m")); signer.KindOf(err) != signer.FailureThrottled {
		t.Fatalf("err=%v", err)
	}
	if n := r.svc.Calls(testRef); n != 3 {
		t.Fatalf("%d calls, want exactly the 3 attempts of the setting", n)
	}
}

func TestAFailureARetryCannotFixIsNotRetried(t *testing.T) {
	for _, f := range []keyservicetest.Fault{keyservicetest.FaultDenied, keyservicetest.FaultDisabled, keyservicetest.FaultWrongKey, keyservicetest.FaultShortSignature} {
		r := newRig(t, nil)
		r.svc.SetFault(f)
		_, _ = r.s.Sign(ctx5(t), []byte("m"))
		if n := r.svc.Requests(); len(n) != 1 {
			t.Errorf("fault %v: %d requests, want 1", f, len(n))
		}
	}
}

// Design note §4.2, last row: a message over the configured limit is refused before anything is sent, never split and never hashed.
func TestAMessageOverTheLimitIsRefusedAndNeverSent(t *testing.T) {
	r := newRig(t, nil)
	_, err := r.s.Sign(ctx5(t), make([]byte, 4097))
	if signer.KindOf(err) != signer.FailureOversize || !errors.Is(err, signer.ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
	if n := len(r.svc.Requests()); n != 0 {
		t.Fatalf("%d requests were sent for an oversize message", n)
	}
	if _, err := r.s.Sign(ctx5(t), make([]byte, 4096)); err != nil {
		t.Fatalf("a message at the limit: %v", err)
	}
	if got := r.svc.LargestMessage(); got != 4096 {
		t.Fatalf("the service saw a message of %d bytes", got)
	}
}

// A2013: a cancelled context signs nothing and sends nothing; an expired parent deadline ends a slow call as a timeout of the caller's, not a hang.
func TestACancelledContextSendsNothing(t *testing.T) {
	r := newRig(t, nil)
	c, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.s.Sign(c, []byte("m"))
	if signer.KindOf(err) != signer.FailureCancelled {
		t.Fatalf("err=%v", err)
	}
	if n := len(r.svc.Requests()); n != 0 {
		t.Fatalf("%d requests on a cancelled context", n)
	}
}

func TestASlowServiceEndsAtTheCallDeadlineNotLater(t *testing.T) {
	r := newRig(t, func(c *Config, _ *keyservicetest.Service) { c.Settings.Attempts = 1 })
	r.svc.SetFault(keyservicetest.FaultSlow)
	start := clock.System{}.Now()
	_, err := r.s.Sign(ctx5(t), []byte("m"))
	if signer.KindOf(err) != signer.FailureTimeout {
		t.Fatalf("err=%v", err)
	}
	if d := (clock.System{}).Now().Sub(start); d > 2*time.Second {
		t.Fatalf("a slow service held the call for %v", d)
	}
}

// A2015: one provider key per key version. The signer sends its own key reference and nothing else, whatever the caller does, and the pinned public key must be the service's for that reference.
func TestTheSignerPinsThePublicKeyOfItsOneProviderKey(t *testing.T) {
	r := newRig(t, nil)
	if err := r.s.Pin(ctx5(t)); err != nil {
		t.Fatalf("pin: %v", err)
	}
	r.svc.SetFault(keyservicetest.FaultOtherPublicKey)
	err := r.s.Pin(ctx5(t))
	if !errors.Is(err, ErrPublicKeyMismatch) {
		t.Fatalf("a re-pointed key reference was not caught: %v", err)
	}
}

func TestTheSignerRefusesToBeBuiltWithoutWhatItNeeds(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	good := Config{KeyID: testKeyID, ProviderKey: testRef, Public: svc.Public(testRef), Region: testRegion, Settings: settings(),
		Creds: staticCreds{Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(epoch)}
	for name, mut := range map[string]func(*Config){
		"bad key id":        func(c *Config) { c.KeyID = "trust.hmac.1" },
		"no provider key":   func(c *Config) { c.ProviderKey = "" },
		"no public key":     func(c *Config) { c.Public = nil },
		"bad region":        func(c *Config) { c.Region = "not a region" },
		"no credentials":    func(c *Config) { c.Creds = nil },
		"no clock":          func(c *Config) { c.Clock = nil },
		"zero timeout":      func(c *Config) { c.Settings.CallTimeout = 0 },
		"zero attempts":     func(c *Config) { c.Settings.Attempts = 0 },
		"zero backoff":      func(c *Config) { c.Settings.Backoff = 0 },
		"zero message size": func(c *Config) { c.Settings.MaxMessageBytes = 0 },
		"zero cred age":     func(c *Config) { c.Settings.CredentialMaxAge = 0 },
	} {
		c := good
		mut(&c)
		if _, err := newAt(c, svc.URL()); err == nil {
			t.Errorf("%s: a signer was built", name)
		}
	}
	if _, err := newAt(good, svc.URL()); err != nil {
		t.Fatalf("the good config: %v", err)
	}
}

// A2015: short-lived credentials only for a real tenant. A long-lived key, an expired one, and one valid for longer than the setting allows are refused for a real tenant; a synthetic tenant may use a
// static key.
func TestARealTenantUsesShortLivedCredentialsOnly(t *testing.T) {
	long := Credentials{AccessKeyID: "x", SecretAccessKey: "y"}
	soon := Credentials{AccessKeyID: "x", SecretAccessKey: "y", SessionToken: "t", Expires: epoch.Add(10 * time.Minute)}
	tooLong := soon
	tooLong.Expires = epoch.Add(16 * time.Minute)
	expired := soon
	expired.Expires = epoch.Add(-time.Second)
	for name, tc := range map[string]struct {
		c    Credentials
		real bool
		ok   bool
	}{
		"synthetic long-lived": {long, false, true},
		"real long-lived":      {long, true, false},
		"real short-lived":     {soon, true, true},
		"real too long":        {tooLong, true, false},
		"real expired":         {expired, true, false},
		"synthetic expired":    {expired, false, false},
	} {
		r := newRig(t, func(c *Config, svc *keyservicetest.Service) {
			cr := tc.c
			cr.AccessKeyID, cr.SecretAccessKey = svc.AccessKeyID(), svc.SecretAccessKey()
			c.Creds = staticCreds{cr}
			c.RealTenant = tc.real
			if tc.real {
				c.Settings.Label = "FOUNDER"
			}
		})
		_, err := r.s.Sign(ctx5(t), []byte("m"))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", name, err, tc.ok)
		}
		if !tc.ok && len(r.svc.Requests()) != 0 {
			t.Errorf("%s: a request was sent with refused credentials", name)
		}
	}
}

func TestARealTenantRefusesSettingsLabelledSynthetic(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	s := settings()
	s.Label = "SYNTHETIC"
	_, err := newAt(Config{KeyID: testKeyID, ProviderKey: testRef, Public: svc.Public(testRef), Region: testRegion, Settings: s, RealTenant: true,
		Creds: staticCreds{Credentials{AccessKeyID: "x", SecretAccessKey: "y", SessionToken: "t", Expires: epoch.Add(time.Minute)}}, Clock: clock.NewManual(epoch)}, svc.URL())
	if err == nil {
		t.Fatal("a real tenant ran on bench settings")
	}
}

// INV-29: a credential is never sent to another host. A redirect is not followed.
func TestARedirectIsNeverFollowed(t *testing.T) {
	r := newRig(t, nil)
	r.svc.SetFault(keyservicetest.FaultRedirect)
	_, err := r.s.Sign(ctx5(t), []byte("m"))
	if err == nil || signer.KindOf(err) == "" {
		t.Fatalf("err=%v", err)
	}
	if n := r.svc.RedirectTargetHits(); n != 0 {
		t.Fatalf("the redirect target was reached %d times", n)
	}
}

// Concurrency: many signatures at once, each verifies, the service sees each message once (-race in CI).
func TestConcurrentSigningIsSafe(t *testing.T) {
	r := newRig(t, func(c *Config, _ *keyservicetest.Service) { c.Settings.CallTimeout = 3 * time.Second })
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			msg := []byte{byte(i), 1, 2, 3}
			sig, err := r.s.Sign(ctx5(t), msg)
			if err != nil {
				errs <- err
				return
			}
			raw, _ := hex.DecodeString(sig)
			if !ed25519.Verify(r.svc.Public(testRef), msg, raw) {
				errs <- errors.New("a concurrent signature does not verify")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := r.svc.Calls(testRef); n != 16 {
		t.Fatalf("%d calls for 16 messages", n)
	}
}
