package main

// TRU-15, A1810, A1774, AGENT-16, INV-12: the approval-evidence gate is composed from settings that have NO default in code. All of them or none: none means no gate, and then no approver
// approval is accepted (the route refuses it); some but not all stops the process. Every value here is SYNTHETIC; none is a lifetime, a skew or a key the product uses.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const aaPolicyPath = "limits/approval_evidence.json" // SYNTHETIC: a path the test pins; the core names none

func aaKeyPEM(t *testing.T) []byte {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func aaPolicyDoc(pack string) []byte {
	return []byte(`{"schema_version":"1.0","pack_id":"` + pack + `","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test value","max_age_seconds":300,"allowed_amr":["hwk"],"possession_amr":["hwk"]}`)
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
	return packload.Pack{Pack: []byte(`{"pack_id":"` + pack + `"}`), Limits: map[string][]byte{aaPolicyPath: aaPolicyDoc(pack)}}
}

func TestWithNoApprovalSettingThereIsNoGate(t *testing.T) { // A1810: unset means no approver approval is accepted
	ev, err := buildApprovalEvidence(Env{Getenv: envMap{}.get}, clock.NewManual(apiEpoch), aaPack("syn"))
	if err != nil || ev != nil {
		t.Fatalf("got %v, %v; want no gate and no error", ev, err)
	}
}

func TestAnApprovalSettingGivenWithoutTheOthersStopsTheProcess(t *testing.T) { // AGENT-16: all or none
	for _, name := range []string{EnvApprovalIssuer, EnvApprovalKid, EnvApprovalKeyFile, EnvApprovalMaxLifetimeMS, EnvApprovalSkewMS, EnvApprovalEvidencePath} {
		ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{name: "<unset>"}), clock.NewManual(apiEpoch), aaPack("syn"))
		if err == nil || ev != nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s unset: got %v, %v; want an error that names it and no gate", name, ev, err)
		}
	}
}

func TestAnInvalidApprovalSettingStopsTheProcessAndNeverEchoesItsValue(t *testing.T) {
	for name, bad := range map[string]string{EnvApprovalMaxLifetimeMS: "0", EnvApprovalSkewMS: "-1", EnvApprovalIssuer: " "} {
		ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{name: bad}), clock.NewManual(apiEpoch), aaPack("syn"))
		if err == nil || ev != nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "'"+bad+"'") {
			t.Errorf("%s=%q: got %v, %v", name, bad, ev, err)
		}
	}
	if ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{EnvApprovalSkewMS: "60000"}), clock.NewManual(apiEpoch), aaPack("syn")); err == nil || ev != nil { // skew must be below the lifetime
		t.Errorf("a skew equal to the lifetime: got %v, %v", ev, err)
	}
	notAKey := Env{Getenv: aaEnv(t, nil).Getenv, ReadFile: func(string) ([]byte, error) { return []byte("not a key"), nil }}
	if ev, err := buildApprovalEvidence(notAKey, clock.NewManual(apiEpoch), aaPack("syn")); err == nil || ev != nil || strings.Contains(err.Error(), "not a key") {
		t.Errorf("a key file that is not a key: got %v, %v", ev, err)
	}
}

func TestAllTheApprovalSettingsComposeAGateWithThePacksPolicy(t *testing.T) {
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), aaPack("syn"))
	if err != nil || ev == nil || ev.Verify == nil {
		t.Fatalf("got %v, %v", ev, err)
	}
	if ev.Policy.MaxAge != 300*time.Second || len(ev.Policy.AllowedAMR) != 1 || ev.Policy.AllowedAMR[0] != "hwk" {
		t.Errorf("the policy is not the pack's: %+v", ev.Policy)
	}
	if _, err := ev.Verify("not.a.token"); err == nil {
		t.Error("the verifier accepted a token it did not issue")
	}
}

func TestAPackWithNoPolicyDocumentComposesAGateThatRefusesEveryApproval(t *testing.T) { // A1774: with no policy every approval is refused
	p := aaPack("syn")
	p.Limits = nil
	ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p)
	if err != nil || ev == nil || ev.Policy.MaxAge != 0 {
		t.Fatalf("got %+v, %v; want a gate with an empty policy", ev, err)
	}
}

func TestAPolicyDocumentOfAnotherPackStopsTheProcess(t *testing.T) { // the core must not start with a half-read policy
	p := aaPack("syn")
	p.Limits[aaPolicyPath] = aaPolicyDoc("other")
	if ev, err := buildApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), p); err == nil || ev != nil {
		t.Fatalf("got %v, %v", ev, err)
	}
}
