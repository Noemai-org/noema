//go:build realprovider

package awskms_test

// SEC-24 (A2146, A2132; REQ-SEC-005, REQ-AUD-006; SoT §47.4): the real-provider test and drill. It runs only under the build tag realprovider, which no default build, no CI job and no workflow sets, and
// only with the account settings the Founder provides, mounted as files. Without them it refuses and reports NOT RUN: it never skips and never passes. It creates labelled non-production keys, signs the
// largest synthetic object in the digest form, verifies with the pinned public key and the verifiers, runs the rotation drill D1 to D7 against the real service, measures latency, and disables and
// schedules the deletion of every key it made. It writes an evidence record with no secret.
//
// Run it with services/core/platform/signer/awskms/run_realprovider.sh, which documents every input.

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

// nonProductionLabel is the label the settings of the account must carry: the Founder marks the account as a non-production test account by writing it. Any other label is refused.
const nonProductionLabel = "NONPRODUCTION-TEST"

func need(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("NOT RUN: %s is not set; this program refuses to run without the account settings (it does not skip and it does not pass)", name)
	}
	return v
}

func needInt(t *testing.T, name string) int {
	t.Helper()
	n, err := strconv.Atoi(need(t, name))
	if err != nil || n < 1 {
		t.Fatalf("NOT RUN: %s is not a whole number above zero", name)
	}
	return n
}

func TestRealProviderDrill(t *testing.T) {
	settingsPath, policyPath := need(t, "NOEMA_KMS_SETTINGS"), need(t, "NOEMA_KMS_ROTATION_POLICY")
	identity, evidencePath := need(t, "NOEMA_KMS_DRILL_IDENTITY"), need(t, "NOEMA_KMS_EVIDENCE")
	version, samples, large := needInt(t, "NOEMA_KMS_FIRST_VERSION"), needInt(t, "NOEMA_KMS_SAMPLES"), needInt(t, "NOEMA_KMS_LARGE_OBJECT_BYTES")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("NOT RUN: the settings file cannot be read")
	}
	s, err := awskms.LoadSettings(raw)
	if err != nil {
		t.Fatalf("NOT RUN: the settings are not valid: %v", err)
	}
	if s.Label != nonProductionLabel {
		t.Fatalf("NOT RUN: the settings are not labelled %s: this program makes and schedules the deletion of keys and runs only in a non-production test account", nonProductionLabel)
	}
	pb, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatalf("NOT RUN: the rotation policy file cannot be read")
	}
	policy, err := awskms.LoadRotationPolicy(pb)
	if err != nil {
		t.Fatalf("NOT RUN: the rotation policy is not valid: %v", err)
	}
	file, ok := s.Identities[identity]
	if !ok {
		t.Fatalf("NOT RUN: the identity of the drill is not in the settings")
	}
	clk := clock.System{}
	rot := managed.NewFileCredentials(s.RotationCredentials)
	admin, err := awskms.NewAdmin(awskms.AdminConfig{Region: s.Region, Endpoint: s.Endpoint, Managed: s.Managed, DeletionWindowDays: s.DeletionWindowDays, Creds: rot, RealTenant: true, Clock: clk})
	if err != nil {
		t.Fatalf("NOT RUN: the key-management client cannot be built: %v", err)
	}
	cfg := func(keyID, ref string, pub ed25519.PublicKey) managed.Config {
		return managed.Config{KeyID: keyID, ProviderKey: ref, Public: pub, Region: s.Region, Settings: s.Managed, Creds: managed.NewFileCredentials(file), RealTenant: true, Clock: clk}
	}
	env := &drillEnv{t: t, backend: "aws-kms", label: s.Label, region: s.Region, identity: identity, version: version, admin: admin, cfg: cfg, build: s.Build, policy: policy,
		samples: samples, large: large, maxMsg: s.Managed.MaxMessageBytes}
	for other, ofile := range s.Identities {
		if other == identity {
			continue
		}
		ofile := ofile
		env.otherPrincipal = func(keyID, ref string, pub ed25519.PublicKey) (signer.Signer, error) {
			c := cfg(keyID, ref, pub)
			c.Creds = managed.NewFileCredentials(ofile)
			return s.Build(c)
		}
		break
	}
	ev := runDrill(env)
	var secrets []string
	for _, p := range []string{s.RotationCredentials, file} {
		var c struct {
			ID     string `json:"access_key_id"`
			Secret string `json:"secret_access_key"`
			Token  string `json:"session_token"`
		}
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &c) == nil {
			secrets = append(secrets, c.ID, c.Secret, c.Token)
		}
	}
	out := writeEvidence(t, evidencePath, ev, secrets...)
	t.Logf("KMS DRILL backend=%s\n%s", ev.Backend, out)
	if ev.Result != "PASS" {
		t.Fatalf("the real-provider drill FAILED at %s", ev.FirstFailing)
	}
}
