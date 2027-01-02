package managed

// SEC-24 (A2015; design note §2.2; REQ-SEC-005): one key ID is one immutable provider key, never an alias that can be re-pointed. A Signer is not built for an alias name or an alias ARN, and a
// re-pointed alias changes nothing a Signer sends: it sends the key's own reference, and pins the key's public half.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

func TestASignerIsNotBuiltForAnAlias(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	for _, ref := range []string{"alias/noema-trust", "arn:aws:kms:eu-west-1:SYNTHETIC-ACCOUNT:alias/noema-trust"} {
		_, err := newAt(Config{KeyID: testKeyID, ProviderKey: ref, Public: svc.Public(testRef), Region: testRegion, Settings: settings(), HTTP: svc.Client(), Clock: clock.NewManual(epoch),
			Creds: staticCreds{Credentials{AccessKeyID: "x", SecretAccessKey: "y"}}}, svc.URL())
		if err == nil {
			t.Errorf("a signer was built for the alias %q", ref)
		}
	}
}

func TestAReRepointedAliasChangesNothingTheSignerSends(t *testing.T) {
	r := newRig(t, nil)
	r.svc.AddKey("<other-key>")
	r.svc.AliasCreate("alias/noema-core-execution-ed25519-1", testRef)
	if _, err := r.s.Sign(ctx5(t), []byte("one")); err != nil {
		t.Fatal(err)
	}
	r.svc.RepointAlias("alias/noema-core-execution-ed25519-1", "<other-key>")
	if _, err := r.s.Sign(ctx5(t), []byte("two")); err != nil {
		t.Fatalf("a re-pointed alias broke a signer that names its key: %v", err)
	}
	if r.svc.Calls("<other-key>") != 0 || r.svc.Calls(testRef) != 2 {
		t.Fatalf("calls: the other key %d, the key %d", r.svc.Calls("<other-key>"), r.svc.Calls(testRef))
	}
	_ = signer.FailureDenied
}
