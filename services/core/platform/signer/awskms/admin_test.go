package awskms_test

// SEC-24 (A2146, A2018, A2019, A2015; REQ-SEC-005, REQ-SEC-006, REQ-AUD-006; INV-03, INV-29): the key-management client of the AWS KMS backend, against the double that speaks the service's wire form.
// It creates a key version (one provider key per key version), reads its public half and checks the key is a signing key of the right spec, labels it with an alias that it never re-points, disables a
// retired key and schedules its deletion only once it is disabled. It never sends a request twice that creates something. SYNTHETIC: no account, no key.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/signer/rotation"
)

var _ rotation.Provisioner = (*awskms.Admin)(nil)

func msettings() managed.Settings {
	return managed.Settings{Label: "SYNTHETIC", CallTimeout: 80 * time.Millisecond, Attempts: 3, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: 15 * time.Minute}
}

type adminRig struct {
	svc *keyservicetest.Service
	a   *awskms.Admin
	clk *clock.Manual
}

func newAdmin(t *testing.T, mutate func(*awskms.AdminConfig)) *adminRig {
	t.Helper()
	svc := keyservicetest.New(t, "admin")
	id, secret := svc.RotationPrincipal("rotation")
	clk := clock.NewManual(t0)
	cfg := awskms.AdminConfig{Region: "eu-west-1", Endpoint: svc.URL(), Managed: msettings(), DeletionWindowDays: 7, Creds: creds{id: id, secret: secret}, Clock: clk, HTTP: svc.Client(),
		Sleep: func(context.Context, time.Duration) error { return nil }}
	if mutate != nil {
		mutate(&cfg)
	}
	a, err := awskms.NewAdmin(cfg)
	if err != nil {
		t.Fatalf("NewAdmin: %v", err)
	}
	return &adminRig{svc: svc, a: a, clk: clk}
}

func TestAdminIsNotBuiltWithoutWhatItNeeds(t *testing.T) {
	r := newAdmin(t, nil)
	good := awskms.AdminConfig{Region: "eu-west-1", Endpoint: r.svc.URL(), Managed: msettings(), DeletionWindowDays: 7, Creds: creds{id: "x", secret: "y"}, Clock: r.clk, HTTP: r.svc.Client()}
	for name, mut := range map[string]func(*awskms.AdminConfig){
		"no region":          func(c *awskms.AdminConfig) { c.Region = "" },
		"http endpoint":      func(c *awskms.AdminConfig) { c.Endpoint = "http://kms.example.invalid" },
		"no endpoint":        func(c *awskms.AdminConfig) { c.Endpoint = "" },
		"no credentials":     func(c *awskms.AdminConfig) { c.Creds = nil },
		"no clock":           func(c *awskms.AdminConfig) { c.Clock = nil },
		"zero deletion days": func(c *awskms.AdminConfig) { c.DeletionWindowDays = 0 },
		"zero attempts":      func(c *awskms.AdminConfig) { c.Managed.Attempts = 0 },
		"real on bench":      func(c *awskms.AdminConfig) { c.RealTenant = true },
	} {
		c := good
		mut(&c)
		if _, err := awskms.NewAdmin(c); err == nil {
			t.Errorf("%s: an admin was built", name)
		}
	}
	if _, err := awskms.NewAdmin(good); err != nil {
		t.Fatal(err)
	}
}

// One provider key per key version: CreateKey makes a key with exactly the members a signing key needs, reads its public half, checks it, labels it with an alias, and returns the key's own ID.
func TestCreateKeyMakesOneSigningKeyAndReturnsItsOwnID(t *testing.T) {
	r := newAdmin(t, nil)
	ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 3)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(ref, "alias/") || strings.Contains(ref, ":") || ref == "" {
		t.Fatalf("the reference %q is not a key's own ID", ref)
	}
	if len(pub) != ed25519.PublicKeySize || !pub.Equal(r.svc.Public(ref)) {
		t.Fatal("the public key is not the service's key")
	}
	if r.svc.KeyCount() != 1 || r.svc.KeyState(ref) != "Enabled" || r.svc.KeyTag(ref, "noema-key-id") != "trust.ed25519.3" {
		t.Fatalf("keys %d state %s tag %q", r.svc.KeyCount(), r.svc.KeyState(ref), r.svc.KeyTag(ref, "noema-key-id"))
	}
	if target, ok := r.svc.AliasTarget("alias/noema-trust-ed25519-3"); !ok || target != ref {
		t.Fatalf("the alias points at %q (%v)", target, ok)
	}
	bodies := r.svc.Bodies("TrentService.CreateKey")
	if len(bodies) != 1 {
		t.Fatalf("%d CreateKey requests", len(bodies))
	}
	var m map[string]any
	if err := json.Unmarshal(bodies[0], &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 4 || m["KeySpec"] != "ECC_NIST_EDWARDS25519" || m["KeyUsage"] != "SIGN_VERIFY" || m["Description"] != "noema signing key trust.ed25519.3" {
		t.Fatalf("the CreateKey request is %s", bodies[0])
	}
	tags, _ := m["Tags"].([]any)
	if len(tags) != 1 || tags[0].(map[string]any)["TagKey"] != "noema-key-id" || tags[0].(map[string]any)["TagValue"] != "trust.ed25519.3" {
		t.Fatalf("tags %v", m["Tags"])
	}
	if r.svc.TargetCalls("TrentService.UpdateAlias") != 0 {
		t.Fatal("UpdateAlias was called: an alias is never re-pointed")
	}
}

func TestCreateKeyRefusesWhatIsNotAKeyVersion(t *testing.T) {
	r := newAdmin(t, nil)
	for _, tc := range []struct {
		id string
		v  int
	}{{"", 1}, {"Trust", 1}, {"trust", 0}, {"trust", -1}, {"tr ust", 1}, {"trust", 1000000}} {
		if _, _, err := r.a.CreateKey(ctx5(t), tc.id, tc.v); err == nil {
			t.Errorf("CreateKey(%q, %d) was accepted", tc.id, tc.v)
		}
	}
	if r.svc.TargetCalls("TrentService.CreateKey") != 0 {
		t.Fatal("a request was sent for something that is not a key version")
	}
}

// A request that creates something is never sent twice: a timeout, a throttle or a server error leaves the question "was a key made?" open, and the answer is an error that says so, not a second key.
func TestCreateKeyIsNeverSentTwice(t *testing.T) {
	for name, f := range map[string]keyservicetest.Fault{"throttled": keyservicetest.FaultThrottled, "internal": keyservicetest.FaultInternal, "dropped": keyservicetest.FaultDropConnection, "slow": keyservicetest.FaultSlow} {
		r := newAdmin(t, nil)
		r.svc.FailTarget("TrentService.CreateKey", f, 1)
		_, _, err := r.a.CreateKey(ctx5(t), "trust", 1)
		if err == nil {
			t.Fatalf("%s: a key was returned", name)
		}
		if n := r.svc.TargetCalls("TrentService.CreateKey"); n != 1 {
			t.Errorf("%s: %d CreateKey requests: a create must not be retried", name, n)
		}
		if name != "throttled" && !errors.Is(err, awskms.ErrCreateUnknown) {
			t.Errorf("%s: the error does not say a key may exist: %v", name, err)
		}
		r.svc.Release()
	}
}

// A failure after the key exists leaves no enabled key behind: it is disabled and the error names no reference.
func TestAFailureAfterTheKeyExistsDisablesIt(t *testing.T) {
	for name, tc := range map[string]struct {
		target string
		fault  keyservicetest.Fault
	}{
		"public key unreadable":  {"TrentService.GetPublicKey", keyservicetest.FaultInternal},
		"alias refused":          {"TrentService.CreateAlias", keyservicetest.FaultDenied},
		"other public key":       {"TrentService.GetPublicKey", keyservicetest.FaultNotJSON},
		"huge public key answer": {"TrentService.GetPublicKey", keyservicetest.FaultHugeAnswer},
	} {
		r := newAdmin(t, nil)
		r.svc.FailTarget(tc.target, tc.fault, 100)
		ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 1)
		if err == nil || ref != "" || pub != nil {
			t.Errorf("%s: ref=%q err=%v", name, ref, err)
		}
		if r.svc.KeyCount() != 1 {
			t.Errorf("%s: %d keys", name, r.svc.KeyCount())
			continue
		}
		for _, k := range r.svc.KeyRefs() {
			if r.svc.KeyState(k) == "Enabled" {
				t.Errorf("%s: an orphan key was left enabled", name)
			}
		}
	}
}

// An alias that already exists means the key version name is being reused: the new key is disabled and nothing is returned. Concurrent rotation of one version has one winner.
func TestTwoRotationsOfOneVersionHaveOneWinner(t *testing.T) {
	r := newAdmin(t, nil)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	refs := make(chan string, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ref, _, err := r.a.CreateKey(ctx5(t), "trust", 1)
			results <- err
			if err == nil {
				refs <- ref
			}
		}()
	}
	wg.Wait()
	close(results)
	close(refs)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("%d winners", wins)
	}
	enabled := 0
	for _, k := range r.svc.KeyRefs() {
		if r.svc.KeyState(k) == "Enabled" {
			enabled++
		}
	}
	if r.svc.KeyCount() != 2 || enabled != 1 {
		t.Fatalf("keys %d, enabled %d: the loser's key must be disabled", r.svc.KeyCount(), enabled)
	}
	winner := <-refs
	if target, _ := r.svc.AliasTarget("alias/noema-trust-ed25519-1"); target != winner {
		t.Fatal("the alias does not point at the winner")
	}
}

// A key that is not a signing key of the Edwards curve is refused even if the service made it.
func TestAKeyOfTheWrongSpecIsRefused(t *testing.T) {
	r := newAdmin(t, nil)
	r.svc.SetCreateSpec("RSA_2048")
	if _, _, err := r.a.CreateKey(ctx5(t), "trust", 1); err == nil {
		t.Fatal("a key of another spec was accepted")
	}
	for _, k := range r.svc.KeyRefs() {
		if r.svc.KeyState(k) == "Enabled" {
			t.Fatal("the refused key was left enabled")
		}
	}
}

func TestDescribeAndPublicKeyReadWhatTheServiceHolds(t *testing.T) {
	r := newAdmin(t, nil)
	ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 1)
	if err != nil {
		t.Fatal(err)
	}
	r.svc.SetKeyCreated(ref, t0.Add(-48*time.Hour).Add(500*time.Millisecond))
	info, err := r.a.Describe(ctx5(t), ref)
	if err != nil || info.State != "Enabled" || info.Created.Sub(t0.Add(-48*time.Hour).Add(500*time.Millisecond)).Abs() > time.Millisecond || info.Ref != ref {
		t.Fatalf("describe: %+v %v", info, err)
	}
	got, err := r.a.PublicKey(ctx5(t), ref)
	if err != nil || !got.Equal(pub) {
		t.Fatalf("public key: %v", err)
	}
	// a read is retried: one throttle in front does not fail it; a read that keeps failing does, after the attempts.
	r.svc.FailTarget("TrentService.DescribeKey", keyservicetest.FaultThrottled, 2)
	if _, err := r.a.Describe(ctx5(t), ref); err != nil {
		t.Fatalf("a throttled read was not retried: %v", err)
	}
	r.svc.FailTarget("TrentService.DescribeKey", keyservicetest.FaultInternal, 100)
	before := r.svc.TargetCalls("TrentService.DescribeKey")
	if _, err := r.a.Describe(ctx5(t), ref); err == nil {
		t.Fatal("a read that always fails succeeded")
	}
	if n := r.svc.TargetCalls("TrentService.DescribeKey") - before; n != 3 {
		t.Fatalf("%d attempts for a setting of 3", n)
	}
}

// Disable is idempotent and keeps the key: a disabled key refuses to sign, never deletes; scheduling its deletion needs it to be disabled first.
func TestRetireDisablesAndDeletionNeedsADisabledKey(t *testing.T) {
	r := newAdmin(t, nil)
	ref, _, err := r.a.CreateKey(ctx5(t), "trust", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.a.DisableKey(ctx5(t), "alias/noema-trust-ed25519-1"); err == nil || r.svc.KeyState(ref) != "Enabled" {
		t.Fatal("an alias was accepted as a key reference, or a key was disabled through it")
	}
	if err := r.a.ScheduleDeletion(ctx5(t), ref); err == nil {
		t.Fatal("the deletion of an enabled key was scheduled")
	}
	if r.svc.TargetCalls("TrentService.ScheduleKeyDeletion") != 0 || r.svc.KeyState(ref) != "Enabled" {
		t.Fatal("an enabled key was touched")
	}
	for i := 0; i < 2; i++ {
		if err := r.a.DisableKey(ctx5(t), ref); err != nil {
			t.Fatalf("disable %d: %v", i, err)
		}
	}
	if r.svc.KeyState(ref) != "Disabled" || r.svc.KeyCount() != 1 {
		t.Fatalf("state %s keys %d", r.svc.KeyState(ref), r.svc.KeyCount())
	}
	if err := r.a.ScheduleDeletion(ctx5(t), ref); err != nil {
		t.Fatal(err)
	}
	if r.svc.KeyState(ref) != "PendingDeletion" || r.svc.DeletionWindow(ref) != 7 {
		t.Fatalf("state %s window %d", r.svc.KeyState(ref), r.svc.DeletionWindow(ref))
	}
	if err := r.a.DisableKey(ctx5(t), ref); err == nil {
		t.Fatal("a key pending deletion was disabled without an error")
	}
	if err := r.a.DisableKey(ctx5(t), "00000000-0000-0000-0000-000000000000"); err == nil {
		t.Fatal("a key that is not there was disabled without an error")
	}
}

// The signer of the same key, over the managed transport: signs while enabled, and gives key_disabled after the retirement; the alias being re-pointed changes nothing.
func TestARetiredKeyNoLongerSigns(t *testing.T) {
	r := newAdmin(t, nil)
	ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 1)
	if err != nil {
		t.Fatal(err)
	}
	sid, ssecret := r.svc.Principal("trust", ref)
	s, err := managed.NewAt(managed.Config{KeyID: "trust.ed25519.1", ProviderKey: ref, Public: pub, Region: "eu-west-1", Settings: msettings(), HTTP: r.svc.Client(), Clock: r.clk,
		Creds: creds{id: sid, secret: ssecret}, Sleep: func(context.Context, time.Duration) error { return nil }}, r.svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), []byte("m")); err != nil {
		t.Fatal(err)
	}
	r.svc.AddKey("<other>")
	r.svc.RepointAlias("alias/noema-trust-ed25519-1", "<other>")
	if _, err := s.Sign(ctx5(t), []byte("m2")); err != nil {
		t.Fatalf("a re-pointed alias broke the signer: %v", err)
	}
	if err := r.a.DisableKey(ctx5(t), ref); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), []byte("m3")); signer.KindOf(err) != signer.FailureKeyDisabled {
		t.Fatalf("after the retirement: %v", err)
	}
	if err := r.a.ScheduleDeletion(ctx5(t), ref); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), []byte("m4")); signer.KindOf(err) != signer.FailureKeyDisabled {
		t.Fatalf("a key pending deletion: %v", err)
	}
}

// A2132 for the control plane too: a real tenant's rotation principal needs a short-lived credential with a session token, and a refused credential sends nothing.
func TestTheRotationPrincipalIsHeldToTheSameCredentialRules(t *testing.T) {
	svc := keyservicetest.New(t, "admin")
	id, secret := svc.RotationPrincipal("rotation")
	clk := clock.NewManual(t0)
	cfg := awskms.AdminConfig{Region: "eu-west-1", Endpoint: svc.URL(), Managed: msettings(), DeletionWindowDays: 7, Clock: clk, HTTP: svc.Client(), RealTenant: true}
	cfg.Managed.Label = "FOUNDER"
	cfg.Creds = fixedCreds{managed.Credentials{AccessKeyID: id, SecretAccessKey: secret, Issued: t0, Expires: t0.Add(10 * time.Minute)}}
	a, err := awskms.NewAdmin(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.CreateKey(ctx5(t), "trust", 1); err == nil || svc.TargetCalls("TrentService.CreateKey") != 0 {
		t.Fatalf("a credential with no session token created a key: %v", err)
	}
	cfg.Creds = fixedCreds{managed.Credentials{AccessKeyID: id, SecretAccessKey: secret, SessionToken: "t", Issued: t0, Expires: t0.Add(10 * time.Minute)}}
	svc.RequireSessionToken(id, "t")
	a, err = awskms.NewAdmin(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.CreateKey(ctx5(t), "trust", 1); err != nil {
		t.Fatal(err)
	}
	clk.Advance(11 * time.Minute) // the clock jumps past the credential's end
	if _, _, err := a.CreateKey(ctx5(t), "trust", 2); err == nil {
		t.Fatal("an expired credential created a key")
	}
	if svc.TargetCalls("TrentService.CreateKey") != 1 {
		t.Fatalf("%d CreateKey requests", svc.TargetCalls("TrentService.CreateKey"))
	}
}

type fixedCreds struct{ c managed.Credentials }

func (f fixedCreds) Credentials(context.Context) (managed.Credentials, error) { return f.c, nil }

// EL on noema#1847 (P2, 25 Dec 2026): when the alias request gets no definite answer (a server error, a dropped connection, a timeout), the alias may exist and point at the key that is then disabled; the
// caller is told a key may exist, as for the key itself, so the operator reconciles by the tag. A definite answer (a refusal, a name already taken) is not that.
func TestAnAliasRequestWithNoDefiniteAnswerSaysAKeyMayExist(t *testing.T) {
	for name, f := range map[string]keyservicetest.Fault{"internal": keyservicetest.FaultInternal, "dropped": keyservicetest.FaultDropConnection} {
		r := newAdmin(t, nil)
		r.svc.FailTarget("TrentService.CreateAlias", f, 100)
		ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 1)
		if err == nil || ref != "" || pub != nil {
			t.Fatalf("%s: ref=%q err=%v", name, ref, err)
		}
		if !errors.Is(err, awskms.ErrCreateUnknown) {
			t.Errorf("%s: the error does not say a key may exist: %v", name, err)
		}
		if n := r.svc.TargetCalls("TrentService.CreateAlias"); n != 1 {
			t.Errorf("%s: %d CreateAlias requests: an alias is not requested twice", name, n)
		}
		for _, k := range r.svc.KeyRefs() {
			if r.svc.KeyState(k) == "Enabled" {
				t.Errorf("%s: an orphan key was left enabled", name)
			}
		}
		r.svc.Release()
	}
	denied := newAdmin(t, nil)
	denied.svc.FailTarget("TrentService.CreateAlias", keyservicetest.FaultDenied, 100)
	if _, _, err := denied.a.CreateKey(ctx5(t), "trust", 1); err == nil || errors.Is(err, awskms.ErrCreateUnknown) {
		t.Errorf("a refusal is a definite answer, not an unknown one: %v", err)
	}
	throttled := newAdmin(t, nil)
	throttled.svc.FailTarget("TrentService.CreateAlias", keyservicetest.FaultThrottled, 100)
	if _, _, err := throttled.a.CreateKey(ctx5(t), "trust", 1); err == nil || errors.Is(err, awskms.ErrCreateUnknown) {
		t.Errorf("a throttle is a definite answer, not an unknown one: %v", err)
	}
	taken := newAdmin(t, nil)
	if _, _, err := taken.a.CreateKey(ctx5(t), "trust", 1); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, _, err := taken.a.CreateKey(ctx5(t), "trust", 1); err == nil || errors.Is(err, awskms.ErrCreateUnknown) {
		t.Errorf("a name already taken is a definite answer, not an unknown one: %v", err)
	}
}

// SR2 on noema#1847 (26 Dec 2026): a key that was meant to be disabled and was not must not pass in silence. When the disable that follows a failed creation fails too, the error says the new key may still
// be enabled, beside the cause that started it.
func TestAFailedDisableOfTheNewKeyIsReportedWithTheCause(t *testing.T) {
	r := newAdmin(t, nil)
	r.svc.FailTarget("TrentService.CreateAlias", keyservicetest.FaultDenied, 100)
	r.svc.FailTarget("TrentService.DisableKey", keyservicetest.FaultInternal, 100)
	ref, pub, err := r.a.CreateKey(ctx5(t), "trust", 1)
	if err == nil || ref != "" || pub != nil {
		t.Fatalf("ref=%q err=%v", ref, err)
	}
	if !errors.Is(err, awskms.ErrNewKeyNotDisabled) {
		t.Errorf("the error does not say the new key may still be enabled: %v", err)
	}
	var ke *awskms.Error
	if !errors.As(err, &ke) || ke.Op != "CreateAlias" || ke.Kind != signer.FailureDenied {
		t.Errorf("the cause of the failure is lost: %v", err)
	}
	enabled := 0
	for _, k := range r.svc.KeyRefs() {
		if r.svc.KeyState(k) == "Enabled" {
			enabled++
		}
	}
	if enabled != 1 {
		t.Fatalf("the test needs the key to stay enabled when its disable fails: %d enabled", enabled)
	}
}
