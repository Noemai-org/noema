package main

// TRU-15, A1810, A1774, AGENT-16, INV-12: the approval-evidence gate is composed from settings that have NO default in code. All of them or none: none means no gate, and then no approver
// approval is accepted (the route refuses it); some but not all stops the process. Every value here is SYNTHETIC; none is a lifetime, a skew or a key the product uses.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/approval"
)

const aaPolicyPath = "limits/approval_evidence.json" // SYNTHETIC: a path the test pins; the core names none

var aaKey = func() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}()

// aaToken signs an approval token (ES256, raw r||s, low-S) with the test key. SYNTHETIC: the key lives for one test run.
func aaToken(t *testing.T, iat, exp time.Time, iss string) string {
	t.Helper()
	return aaSign(t, map[string]any{"iss": iss, "aud": approval.Audience, "sub": "prn_apr", "tenant_id": "ten_a", "jti": "jti_1", "iat": iat.Unix(), "exp": exp.Unix(),
		"auth_time": iat.Unix(), "amr": []string{"hwk"}, "binding_hash": "sha256:b", "decision_id": "dec_1", "packet_hash": "sha256:p"})
}

// aaSign signs any claims with the test key.
func aaSign(t *testing.T, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	h, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": "kid_synth"})
	c, _ := json.Marshal(claims)
	signing := enc(h) + "." + enc(c)
	sum := sha256.Sum256([]byte(signing))
	for {
		r, s, err := ecdsa.Sign(rand.Reader, aaKey, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		if s.Cmp(new(big.Int).Rsh(elliptic.P256().Params().N, 1)) > 0 {
			continue
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		return signing + "." + enc(sig)
	}
}

func aaKeyPEM(t *testing.T) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&aaKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func aaPolicyDoc(pack string) []byte {
	return []byte(`{"schema_version":"1.0","pack_id":"` + pack + `","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test value","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"],"channel":"synthetic_channel"}`)
}

func aaEnv(t *testing.T, over map[string]string) Env {
	t.Helper()
	m := envMap{EnvApprovalIssuer: "iss.synthetic", EnvApprovalKid: "kid_synth", EnvApprovalKeyFile: "/k.pem", EnvApprovalMaxLifetimeMS: "60000", EnvApprovalSkewMS: "5000", EnvApprovalEvidencePath: aaPolicyPath}
	for k, v := range over {
		if v == "<unset>" {
			delete(m, k)
			continue
		}
		m[k] = v
	}
	key := aaKeyPEM(t)
	return Env{Getenv: m.get, ReadFile: func(p string) ([]byte, error) { return key, nil }}
}

func aaPack(pack string) packload.Pack {
	return packload.Pack{Pack: []byte(`{"pack_id":"` + pack + `","capabilities":[{"capability_id":"cap.change"}]}`), Limits: map[string][]byte{aaPolicyPath: aaPolicyDoc(pack)}}
}

func TestWithNoApprovalSettingThereIsNoGate(t *testing.T) { // A1810: unset means no approver approval is accepted
	ev, err := buildApprovalEvidence(Env{Getenv: envMap{}.get}, clock.NewManual(apiEpoch), aaPack("syn"), nil)
	if err != nil || ev != nil {
		t.Fatalf("got %v, %v; want no gate and no error", ev, err)
	}
}

func TestAnApprovalSettingGivenWithoutTheOthersStopsTheProcess(t *testing.T) { // AGENT-16: all or none
	for _, name := range []string{EnvApprovalIssuer, EnvApprovalKid, EnvApprovalKeyFile, EnvApprovalMaxLifetimeMS, EnvApprovalSkewMS, EnvApprovalEvidencePath} {
		ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{name: "<unset>"}), clock.NewManual(apiEpoch), aaPack("syn"), nil)
		if err == nil || ev != nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s unset: got %v, %v; want an error that names it and no gate", name, ev, err)
		}
	}
}

func TestAnInvalidApprovalSettingStopsTheProcessAndNeverEchoesItsValue(t *testing.T) {
	for name, bad := range map[string]string{EnvApprovalMaxLifetimeMS: "0", EnvApprovalSkewMS: "-1", EnvApprovalIssuer: " "} {
		ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{name: bad}), clock.NewManual(apiEpoch), aaPack("syn"), nil)
		if err == nil || ev != nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "'"+bad+"'") {
			t.Errorf("%s=%q: got %v, %v", name, bad, ev, err)
		}
	}
	if ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{EnvApprovalSkewMS: "60000"}), clock.NewManual(apiEpoch), aaPack("syn"), nil); err == nil || ev != nil { // skew must be below the lifetime
		t.Errorf("a skew equal to the lifetime: got %v, %v", ev, err)
	}
	notAKey := Env{Getenv: aaEnv(t, nil).Getenv, ReadFile: func(string) ([]byte, error) { return []byte("not a key"), nil }}
	if ev, err := buildApprovalEvidence(notAKey, clock.NewManual(apiEpoch), aaPack("syn"), nil); err == nil || ev != nil || strings.Contains(err.Error(), "not a key") {
		t.Errorf("a key file that is not a key: got %v, %v", ev, err)
	}
}

func TestAllTheApprovalSettingsComposeAGateWithThePacksPolicy(t *testing.T) {
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), aaPack("syn"), nil)
	if err != nil || ev == nil || ev.Verify == nil {
		t.Fatalf("got %v, %v", ev, err)
	}
	if pol := ev.policyFor("ten_a", "cap.change"); pol.MaxAge != 300*time.Second || len(pol.AllowedAMR) != 1 || pol.AllowedAMR[0] != "hwk" {
		t.Errorf("the policy is not the pack's: %+v", pol)
	}
	if pol := ev.policyFor("ten_a", "cap.unknown"); pol.MaxAge != 0 { // a capability the one pack does not declare is no pack's: it has no policy
		t.Errorf("a capability the pack does not declare has a policy: %+v", pol)
	}
	if _, err := ev.Verify("not.a.token"); err == nil {
		t.Error("the verifier accepted a token it did not issue")
	}
}

// The settings reach the verifier: the issuer, the key, the lifetime and the skew are the ones given (SYNTHETIC: 60 s lifetime, 5 s skew).
func TestTheSettingsReachTheVerifier(t *testing.T) {
	now := apiEpoch
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(now), aaPack("syn"), nil)
	if err != nil || ev == nil {
		t.Fatalf("got %v, %v", ev, err)
	}
	for name, c := range map[string]struct {
		tok  string
		want bool
	}{
		"a good token":             {aaToken(t, now.Add(-time.Second), now.Add(30*time.Second), "iss.synthetic"), true},
		"issued inside the skew":   {aaToken(t, now.Add(4*time.Second), now.Add(30*time.Second), "iss.synthetic"), true},
		"issued beyond the skew":   {aaToken(t, now.Add(6*time.Second), now.Add(30*time.Second), "iss.synthetic"), false},
		"longer than the lifetime": {aaToken(t, now.Add(-time.Second), now.Add(60*time.Second), "iss.synthetic"), false},
		"another issuer":           {aaToken(t, now.Add(-time.Second), now.Add(30*time.Second), "iss.other"), false},
		"expired beyond the skew":  {aaToken(t, now.Add(-30*time.Second), now.Add(-6*time.Second), "iss.synthetic"), false},
		"expired inside the skew":  {aaToken(t, now.Add(-30*time.Second), now.Add(-4*time.Second), "iss.synthetic"), true},
	} {
		if _, err := ev.Verify(c.tok); (err == nil) != c.want {
			t.Errorf("%s: accepted=%v, want %v (%v)", name, err == nil, c.want, err)
		}
	}
}

func TestTheKeyIsHeldUnderTheKidTheSettingNames(t *testing.T) {
	ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{EnvApprovalKid: "kid_other"}), clock.NewManual(apiEpoch), aaPack("syn"), nil)
	if err != nil || ev == nil {
		t.Fatalf("got %v, %v", ev, err)
	}
	if _, err := ev.Verify(aaToken(t, apiEpoch.Add(-time.Second), apiEpoch.Add(30*time.Second), "iss.synthetic")); err == nil {
		t.Error("a token that names another key id was accepted")
	}
}

func TestAZeroSkewIsAllowedAndANegativeOneIsNot(t *testing.T) {
	if ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{EnvApprovalSkewMS: "0"}), clock.NewManual(apiEpoch), aaPack("syn"), nil); err != nil || ev == nil {
		t.Fatalf("a skew of zero: %v, %v", ev, err)
	}
}

func TestAPackWithNoPolicyDocumentComposesAGateThatRefusesEveryApproval(t *testing.T) { // A1774: with no policy every approval is refused
	p := aaPack("syn")
	p.Limits = nil
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p, nil)
	if err != nil || ev == nil || ev.policyFor("ten_a", "cap.change").MaxAge != 0 {
		t.Fatalf("got %+v, %v; want a gate with an empty policy", ev, err)
	}
}

// The Record keeps the channel of every approval (TRU-15), so a pack that declares none has every approval refused, before any answer is stored.
func TestAPackThatDeclaresNoChannelComposesAGateThatRefusesEveryApproval(t *testing.T) {
	p := aaPack("syn")
	p.Limits[aaPolicyPath] = []byte(strings.Replace(string(aaPolicyDoc("syn")), `,"channel":"synthetic_channel"`, "", 1))
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p, nil)
	if err != nil || ev == nil || ev.policyFor("ten_a", "cap.change").MaxAge != 0 {
		t.Fatalf("got %+v, %v; want a gate with an empty policy", ev, err)
	}
}

// The pack has two homes for how fresh an approver's login must be: the approval-evidence document and the limits of governed writes. Both hold, so the stricter one judges whichever it is.
func TestTheStricterOfThePacksTwoFreshnessLimitsJudgesAnApproval(t *testing.T) {
	limits, err := os.ReadFile("testdata/approval_step_up_limits.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		stepUpMS string
		want     time.Duration
	}{"the governed limit is stricter": {"60000", time.Minute}, "the evidence document is stricter": {"900000", 300 * time.Second}} {
		p := aaPack("syn")
		p.Limits["limits/governed.json"] = []byte(strings.Replace(string(limits), `"approver_step_up_max_age_ms": 1000`, `"approver_step_up_max_age_ms": `+c.stepUpMS, 1))
		ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p, nil)
		if err != nil || ev == nil || ev.policyFor("ten_a", "cap.change").MaxAge != c.want {
			t.Errorf("%s: got %+v, %v; want a login of at most %s", name, ev, err, c.want)
		}
	}
	p := aaPack("syn")
	p.Limits["limits/governed.json"] = limits
	delete(p.Limits, aaPolicyPath)
	if ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p, nil); err != nil || ev == nil || ev.policyFor("ten_a", "cap.change").MaxAge != 0 {
		t.Errorf("no evidence document: got %+v, %v; the governed limit alone is no policy", ev, err)
	}
}

func TestAPolicyDocumentOfAnotherPackStopsTheProcess(t *testing.T) { // the core must not start with a half-read policy
	p := aaPack("syn")
	p.Limits[aaPolicyPath] = aaPolicyDoc("other")
	if ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p, nil); err == nil || ev != nil {
		t.Fatalf("got %v, %v", ev, err)
	}
}
