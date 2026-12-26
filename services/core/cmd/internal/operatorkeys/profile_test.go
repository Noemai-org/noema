package operatorkeys_test

// TRU-22 (A2236; REQ-TRU-017, REQ-SEC-001; INV-12, AGENT-16): the benchmark's operator logs in by a factor that no person has, under values the Founder approved for the synthetic stacks only (OD-P-321).
// A process that was not started in the bench or the test profile refuses both. SYNTHETIC.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/internal/operatorkeys"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	issuer   = "x-operator-idp" // SYNTHETIC
	kid      = "k1"
	lifetime = 10 * time.Minute
	skew     = 30 * time.Second
	tenant   = "ten_aa"
	handoff  = "hof_SYNTH0001"
)

var (
	epoch  = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	policy = operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}} // SYNTHETIC
	lower  = contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: "tst.cap.example_write", ExpectedVersion: 1, ReadEnabled: true, WriteMode: "OFF"}
)

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// signed is a token for one action, of a login by the factors given.
func signed(t *testing.T, key *ecdsa.PrivateKey, amr []string, action string) string {
	t.Helper()
	enc := func(v map[string]any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	text := enc(map[string]any{"alg": "ES256", "kid": kid, "typ": "JWT"}) + "." + enc(map[string]any{"iss": issuer, "aud": "operator", "sub": "op_synthetic_1", "tenant_id": tenant, "jti": "jti_0001",
		"iat": epoch.Unix(), "exp": epoch.Add(time.Minute).Unix(), "auth_time": epoch.Add(-time.Minute).Unix(), "amr": amr, "permissions": []string{"mode.change"}, "action_hash": action})
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	if n := elliptic.P256().Params().N; s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s.Sub(n, s)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return text + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// deployable is every profile that is not the benchmark's own, with near misses: none of them is ever read as bench.
var deployable = []string{"", "dev", "ci", "demo", "prod", "production", "Bench", "BENCH", " bench", "bench ", "bench\n", "benches", "test,bench"}

func config(key *ecdsa.PrivateKey, p operator.Policy) operator.Config {
	return operator.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Policy: p, Clock: clock.NewManual(epoch)}
}

func TestADeploymentRefusesAPolicyThatNamesTheSyntheticFactor(t *testing.T) {
	key := newKey(t)
	for name, p := range map[string]operator.Policy{
		"alone":              {MaxAge: time.Minute, AllowedAMR: []string{"synthetic"}, PossessionAMR: []string{"synthetic"}},
		"beside real ones":   {MaxAge: time.Minute, AllowedAMR: []string{"pwd", "hwk", "synthetic"}, PossessionAMR: []string{"hwk"}},
		"as the possession":  {MaxAge: time.Minute, AllowedAMR: []string{"hwk", "synthetic"}, PossessionAMR: []string{"hwk", "synthetic"}},
		"as a second factor": {MaxAge: time.Hour, AllowedAMR: []string{"synthetic", "hwk"}, PossessionAMR: []string{"hwk"}},
	} {
		for _, profile := range deployable {
			if _, err := operatorkeys.NewVerifier(profile, config(key, p)); err == nil {
				t.Errorf("%s, profile %q: built", name, profile)
			}
		}
		for _, profile := range []string{"bench", "test"} {
			if _, err := operatorkeys.NewVerifier(profile, config(key, p)); err != nil {
				t.Errorf("%s, profile %q: %v", name, profile, err)
			}
		}
	}
}

func TestADeploymentRefusesTheBenchmarksValuesEvenWithARealFactor(t *testing.T) {
	key := newKey(t)
	bench := func() operator.Config {
		c := config(key, operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}})
		c.MaxLifetime, c.Skew = 5*time.Minute, time.Minute
		return c
	}
	for _, profile := range deployable {
		if _, err := operatorkeys.NewVerifier(profile, bench()); err == nil {
			t.Errorf("profile %q: built with the synthetic stacks' three values", profile)
		}
	}
	for _, profile := range []string{"bench", "test"} {
		if _, err := operatorkeys.NewVerifier(profile, bench()); err != nil {
			t.Errorf("profile %q: %v", profile, err)
		}
	}
	for name, f := range map[string]func(*operator.Config){ // a deployment's own values are the Founders' to choose: only the benchmark's set, as a whole, is refused
		"another age":      func(c *operator.Config) { c.Policy.MaxAge = 4 * time.Minute },
		"another lifetime": func(c *operator.Config) { c.MaxLifetime = 10 * time.Minute },
		"another leeway":   func(c *operator.Config) { c.Skew = 30 * time.Second },
	} {
		c := bench()
		f(&c)
		if _, err := operatorkeys.NewVerifier("", c); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestADeploymentAcceptsNoTokenOfASyntheticLogin(t *testing.T) { // not even for a lowering, which needs no step-up
	key := newKey(t)
	change, err := operator.ActionHash(tenant, lower)
	if err != nil {
		t.Fatal(err)
	}
	opening, err := operator.OpenActionHash(tenant, handoff)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range deployable {
		v, err := operatorkeys.NewVerifier(profile, config(key, policy))
		if err != nil {
			t.Fatal(err)
		}
		for _, amr := range [][]string{{"synthetic"}, {"hwk", "synthetic"}, {"synthetic", "pwd", "hwk"}} {
			if got, err := v.Verify(signed(t, key, amr, change), tenant, lower); !errors.Is(err, operator.ErrInvalid) || got.Operator.PrincipalID != "" {
				t.Errorf("%v, profile %q: %+v %v", amr, profile, got, err)
			}
			if _, err := v.VerifyOpen(signed(t, key, amr, opening), tenant, handoff); !errors.Is(err, operator.ErrInvalid) {
				t.Errorf("%v, profile %q, opening a handoff: %v", amr, profile, err)
			}
		}
		if _, err := v.Verify(signed(t, key, []string{"pwd", "hwk"}, change), tenant, lower); err != nil {
			t.Errorf("profile %q refuses a real login: %v", profile, err)
		}
	}
	for _, profile := range []string{"bench", "test"} {
		v, err := operatorkeys.NewVerifier(profile, config(key, operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"synthetic"}, PossessionAMR: []string{"synthetic"}}))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := v.Verify(signed(t, key, []string{"synthetic"}, change), tenant, lower); err != nil || got.Operator.Assurance != modes.AssuranceStepUp {
			t.Errorf("profile %q, the synthetic login: %+v %v", profile, got, err)
		}
	}
}
