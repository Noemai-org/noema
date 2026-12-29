package main

// SEC-24 (A2015, A2132, A2146; REQ-SEC-005; INV-29): the managed signer of an identity is composed from the key service's settings: the newest key the settings name for the identity, the public key the
// verifiers hold for it, the mounted credential file of its own power, and the start-up probe of managedcustody. A key that is not published, or that the service does not hold, gives no signer; the
// composed signer is read by the key custody as managed. Against the key-service double (SYNTHETIC; no account, no key). Written before the code and seen failing.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

type managedRig struct {
	s        awskms.Settings
	deps     awskms.SignerDeps
	pub      ed25519.PublicKey
	registry *sigverify.Registry
}

func newManagedRig(t *testing.T) *managedRig {
	t.Helper()
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	svc := keyservicetest.New(t, "custody-compose", "<ref-trust-1>")
	dir := t.TempDir()
	id, secret := svc.Principal("core-trust", "<ref-trust-1>")
	file, _ := json.Marshal(map[string]string{"access_key_id": id, "secret_access_key": secret, "issued_at": now.Format(time.RFC3339), "expires_at": now.Add(10 * time.Minute).Format(time.RFC3339)})
	if err := os.WriteFile(filepath.Join(dir, "trust.json"), file, 0o600); err != nil {
		t.Fatal(err)
	}
	doc := fmt.Sprintf(`{"schema_version":"1.0","label":"SYNTHETIC","region":"eu-west-1","endpoint":%q,"call_timeout_ms":500,"attempts":2,"backoff_ms":1,"max_message_bytes":4096,"credential_max_age_s":900,
	 "deletion_window_days":7,"rotation_credentials":%q,"identities":{"core-trust":%q},"keys":{"core-trust.ed25519.1":"<ref-trust-1>"}}`, svc.URL(), filepath.Join(dir, "rot.json"), filepath.Join(dir, "trust.json"))
	s, err := awskms.LoadSettings([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	pub := svc.Public("<ref-trust-1>")
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "core-trust.ed25519.1", Algorithm: sigverify.Ed25519, Public: pub, Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	return &managedRig{s: s, deps: awskms.SignerDeps{Clock: clock.NewManual(now), HTTP: svc.Client()}, pub: pub, registry: reg}
}

func (r *managedRig) in(published bool, identity string) managedSignerIn {
	return managedSignerIn{Settings: r.s, Deps: r.deps, Identity: identity, Registry: r.registry, ProbeKind: sigverify.RecordEventV1,
		Published: func(keyID string) (ed25519.PublicKey, bool) {
			return r.pub, published && keyID == "core-trust.ed25519.1"
		}}
}

func TestTheManagedSignerOfAnIdentityIsComposedFromTheKeyServiceSettings(t *testing.T) {
	r := newManagedRig(t)
	s, err := managedSignerOf(context.Background(), r.in(true, "core-trust"))
	if err != nil {
		t.Fatal(err)
	}
	if s.KeyID() != "core-trust.ed25519.1" || keycustody.BackendOf(s) != keycustody.Managed {
		t.Errorf("the composed signer: %s, %s", s.KeyID(), keycustody.BackendOf(s))
	}
	// the custody reads it as managed: the identity passes the managed part of the check
	clk := clock.NewManual(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC))
	f, err := custodyFactsOf(custodyIn{Env: custodyEnv(map[string]string{EnvCustodyIdentities: "core-trust"}), Clock: clk, Signers: custodySignersOf(s)})
	if err != nil || f == nil {
		t.Fatalf("%v %v", f, err)
	}
}

func TestNoManagedSignerIsComposedForWhatTheSettingsOrTheVerifiersDoNotHold(t *testing.T) {
	r := newManagedRig(t)
	if s, err := managedSignerOf(context.Background(), r.in(false, "core-trust")); err == nil || s != nil {
		t.Errorf("a key that is not published to the verifiers was given a signer: %v", err)
	}
	if s, err := managedSignerOf(context.Background(), r.in(true, "core-execution")); err == nil || s != nil {
		t.Errorf("an identity the settings have no key for was given a signer: %v", err)
	}
	other := r.in(true, "core-trust")
	other.Published = func(string) (ed25519.PublicKey, bool) { return ed25519.PublicKey(make([]byte, 32)), true } // not the key the service holds
	if s, err := managedSignerOf(context.Background(), other); err == nil || s != nil {
		t.Errorf("a pinned key the service does not hold was given a signer: %v", err)
	}
	var none signer.Signer
	if _, err := managedSignerOf(context.Background(), managedSignerIn{}); err == nil {
		t.Errorf("a composition with no part was accepted: %v", none)
	}
}
