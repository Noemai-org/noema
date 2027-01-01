package managedcustody_test

// SEC-24 step 7 (A2015; REQ-SEC-005; INV-03, INV-29; SoT §47.4; design note §2.2, §3.1 step 2, D5): the start-up of a managed signer. A key that is not published to the verifiers is never given a signer, and
// is never asked to sign; the public key the service holds must be the one pinned; the probe signature must verify through the public-key directory as the live path would. Any failure refuses to start.
// SYNTHETIC keys, AGENT-25.

import (
	"context"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/signer/managedcustody"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

const (
	ref   = "<provider-key-reference-trust-1>"
	keyID = "trust.ed25519.1"
)

type creds struct{ id, secret string }

func (c creds) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: c.id, SecretAccessKey: c.secret}, nil
}

type rig struct {
	svc  *keyservicetest.Service
	spec managedcustody.Spec
}

func newRig(t *testing.T, published bool) *rig {
	t.Helper()
	svc := keyservicetest.New(t, "custody", ref)
	pub := svc.Public(ref)
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: keyID, Algorithm: sigverify.Ed25519, Public: pub, Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := managed.Config{KeyID: keyID, ProviderKey: ref, Public: pub, Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 300 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
		Creds:    creds{svc.AccessKeyID(), svc.SecretAccessKey()}, Clock: clock.NewManual(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)), HTTP: svc.Client()}
	return &rig{svc: svc, spec: managedcustody.Spec{Config: cfg, New: func(c managed.Config) (*managed.Signer, error) { return managed.NewForTest(c, svc.URL()) },
		Published: func(id string) (ed25519.PublicKey, bool) {
			if published && id == keyID {
				return pub, true
			}
			return nil, false
		}, Registry: reg, ProbeKind: sigverify.GrantV2}}
}

func TestAPublishedKeyOpensAndTheProbeVerifiesThroughTheDirectory(t *testing.T) {
	r := newRig(t, true)
	s, err := managedcustody.Open(context.Background(), r.spec)
	if err != nil {
		t.Fatal(err)
	}
	if s.KeyID() != keyID {
		t.Fatalf("key ID %q", s.KeyID())
	}
	if n := r.svc.Signatures(ref); n != 1 {
		t.Fatalf("the probe made %d signatures, want exactly 1", n)
	}
}

// D5: a key not published to the verifiers is never given a signer and the service is never asked to sign under it.
func TestAnUnpublishedKeyIsNeverGivenASignerAndNeverSigns(t *testing.T) {
	r := newRig(t, false)
	if _, err := managedcustody.Open(context.Background(), r.spec); err == nil {
		t.Fatal("a signer was opened for a key the verifiers do not hold")
	}
	if n := r.svc.Calls(ref); n != 0 {
		t.Fatalf("the service was asked to sign %d times under an unpublished key", n)
	}
}

func TestAnyMismatchOrFailureRefusesToStart(t *testing.T) {
	cases := map[string]func(*rig){
		"the service holds another public key": func(r *rig) { r.svc.SetFault(keyservicetest.FaultOtherPublicKey) },
		"the service is down":                  func(r *rig) { r.svc.SetFault(keyservicetest.FaultDropConnection) },
		"the service signs with another key":   func(r *rig) { r.svc.SetFault(keyservicetest.FaultWrongKey) },
		"the key is disabled":                  func(r *rig) { r.svc.DisableKey(ref) },
		"the pinned key is not the published one": func(r *rig) {
			other := ed25519.NewKeyFromSeed(make([]byte, 32)).Public().(ed25519.PublicKey)
			r.spec.Published = func(string) (ed25519.PublicKey, bool) { return other, true }
		},
		"the directory does not verify what the service signs": func(r *rig) {
			reg, _ := sigverify.NewRegistry([]sigverify.Key{{ID: keyID, Algorithm: sigverify.Ed25519,
				Public: ed25519.NewKeyFromSeed(make([]byte, 32)).Public().(ed25519.PublicKey), Status: sigverify.StatusActive}})
			r.spec.Registry = reg
		},
		"no registry":       func(r *rig) { r.spec.Registry = nil },
		"no published func": func(r *rig) { r.spec.Published = nil },
	}
	for name, mutate := range cases {
		r := newRig(t, true)
		mutate(r)
		if s, err := managedcustody.Open(context.Background(), r.spec); err == nil || s != nil {
			t.Errorf("%s: a signer was opened (%v)", name, err)
		}
	}
}
