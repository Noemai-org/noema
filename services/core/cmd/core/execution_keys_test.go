package main

// The public keys the write path verifies grants with, and the one count of what it refuses. REQ-EXE-006, SEC-09, SEC-20; INV-03, AGENT-16. Every value is SYNTHETIC.

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// workerRing is the synthetic ring whose public half the worker's directory holds.
func workerRing() *sigtest.Ring { return sigtest.Synthetic("worker", "trust.ed25519.1") }

// putPublicKey writes the public key of trust.ed25519.<n> of the worker ring as the public directory holds it (SEC-20): 64 hex characters, mode 0444. The worker is given no private key.
func putPublicKey(t *testing.T, dir string) {
	t.Helper()
	putPublicKeyOf(t, dir, "trust.ed25519.1")
}

// putPublicKeyOf writes the public half of one synthetic key; every key ID has its own key.
func putPublicKeyOf(t *testing.T, dir, id string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, id+".pub"), []byte(hex.EncodeToString(sigtest.Synthetic("worker", id).Public(id))+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
}

func keyEnv(dir, maxActive string) Env {
	set := map[string]string{"NOEMA_GRANT_PUBLIC_KEY_DIR": dir, "NOEMA_GRANT_KEY_MAX_ACTIVE": maxActive}
	return workerEnv(set)
}

// SEC-09, SEC-20, AGENT-16: Trust's public keys come from NOEMA_GRANT_PUBLIC_KEY_DIR and NOEMA_GRANT_KEY_MAX_ACTIVE, both required, no default.
func TestGrantKeysComeFromTheKeyDirWithNoDefaults(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	load := func(env Env) (controller.KeyVerifier, error) {
		return writePathKeys(writePathIn{Env: env, Verifier: loadGrantVerifier})
	} // the write path's own load, whose Controllers the worker runs on
	if k, err := load(keyEnv(dir, "2")); err != nil || k == nil {
		t.Fatalf("keys %v, err %v", k, err)
	}
	for name, env := range map[string]Env{"no dir": keyEnv("", "2"), "no max": keyEnv(dir, "")} { // an absent setting is no ring: the Execution side names it a gap and builds no Controller
		if k, err := load(env); err != nil || k != nil {
			t.Errorf("%s: keys %v, err %v; want no ring and no default", name, k, err)
		}
	}
	threeKeys := t.TempDir()
	for i := 1; i <= 3; i++ {
		putPublicKeyOf(t, threeKeys, fmt.Sprintf("trust.ed25519.%d", i))
	}
	for name, env := range map[string]Env{
		"max zero":    keyEnv(dir, "0"),
		"max text":    keyEnv(dir, "two"),
		"max too big": keyEnv(dir, "3"),
		"three keys":  keyEnv(threeKeys, "3"), // a ring holds one key, or two during a rotation
		"missing dir": keyEnv(filepath.Join(dir, "nope"), "2"),
		"empty dir":   keyEnv(t.TempDir(), "2"),
	} {
		k, err := load(env)
		if err == nil || k != nil {
			t.Errorf("%s: keys %v, err %v; want a refusal", name, k, err)
		}
	}
	if _, err := load(keyEnv(t.TempDir(), "2")); err == nil || !strings.Contains(err.Error(), "NOEMA_GRANT_PUBLIC_KEY_DIR") {
		t.Errorf("a refused dir must name the setting, got %v", err)
	}
}

// REQ-EXE-006, INV-03: the write path verifies a grant under the loaded ring only: a signature of another key, or one that names a key the ring does not hold, is refused.
func TestTheWritePathsKeysAcceptOnlyASignatureOfTheLoadedKey(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	keys, err := writePathKeys(writePathIn{Env: keyEnv(dir, "2"), Verifier: loadGrantVerifier})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(`{"synthetic":"grant","tenant_id":"ten_aa"}`)
	msg := crypto.GrantSigningMessage(canon)
	good, _ := workerRing().Sign(context.Background(), msg)
	other, _ := sigtest.Synthetic("another", "trust.ed25519.1").Sign(context.Background(), msg)
	verify := func(keyID, sig string) error {
		return keys.Authorise(sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_aa", KeyID: keyID, Value: sig, Canon: canon})
	}
	if err := verify("trust.ed25519.1", good); err != nil {
		t.Fatalf("a signature under the loaded key was refused: %v", err)
	}
	if verify("trust.ed25519.1", other) == nil {
		t.Fatal("a signature under another key was accepted")
	}
	if verify("trust.ed25519.9", good) == nil {
		t.Fatal("a signature under an unknown key id was accepted")
	}
}

// A1734, A2053 (SR condition 1 on noema#1584): every tenant's Controller counts into the one Metrics the Execution side holds, where a spend refused for an INVALID agent key list can be read.
func TestEveryControllerOfTheExecutionSideCountsIntoItsOneMetrics(t *testing.T) {
	d, parts := sideParts(t, "ten_aa", "ten_bb")
	side, err := buildExecutionSide(sideEnv(d, nil), parts, sideSeams())
	if err != nil || side == nil || side.Metrics == nil || len(side.Controllers) != 2 {
		t.Fatalf("side %+v, err %v", side, err)
	}
	for tenant, ctl := range side.Controllers {
		if ctl == nil || ctl.Metrics != side.Metrics {
			t.Errorf("%s: its Controller does not count into the side's Metrics", tenant)
		}
	}
}
