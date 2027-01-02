package recorder_test

// The key service double may be imported by test files only (platform/signer/keyservicetest guards it), so this helper is a test file of each package that needs it.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// managedID is the key ID of the synthetic managed signer.
const managedID = "trust.ed25519.3"

const managedRef = "<provider-key-reference-trust-3>"

type staticCreds struct{ c managed.Credentials }

func (s staticCreds) Credentials(context.Context) (managed.Credentials, error) { return s.c, nil }

// managedKeys is Trust's managed signer against the in-process double of a key service (SYNTHETIC, AGENT-25: the key is derived from the label and means nothing anywhere else), and the verifier of its
// public key. The double refuses a message over keyservicetest.MessageLimit, as the managed signer does itself (A2016).
type managedKeys struct {
	Signer   grants.Signer
	V        *grants.Verifier
	Service  *keyservicetest.Service
	Registry *sigverify.Registry
}

// newManaged starts the double and builds the managed signer of Trust over it. Settings are the test double's: no real provider, account or credential.
func newManaged(t *testing.T, label string) *managedKeys {
	t.Helper()
	svc := keyservicetest.New(t, "granttest "+label, managedRef)
	st := managed.Settings{Label: "SYNTHETIC", CallTimeout: 5 * time.Second, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: keyservicetest.MessageLimit, CredentialMaxAge: time.Minute}
	ms, err := managed.NewForTest(managed.Config{KeyID: managedID, ProviderKey: managedRef, Public: svc.Public(managedRef), Region: "eu-west-1", Settings: st,
		Creds: staticCreds{managed.Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)),
		HTTP: svc.Client(), Sleep: func(context.Context, time.Duration) error { return nil }}, svc.URL())
	if err != nil {
		t.Fatalf("granttest: the managed signer: %v", err)
	}
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: managedID, Algorithm: sigverify.Ed25519, Public: svc.Public(managedRef), Status: sigverify.StatusActive}})
	if err != nil {
		t.Fatalf("granttest: the registry: %v", err)
	}
	v, err := grants.NewVerifier(reg)
	if err != nil {
		t.Fatalf("granttest: %v", err)
	}
	return &managedKeys{Signer: ms, V: v, Service: svc, Registry: reg}
}
