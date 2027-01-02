package awskms_test

// SEC-24 (A2146, A1894, A2017, A2019; REQ-SEC-005, REQ-SEC-006; SoT §47.4; INV-03): the rotation schedule is enforced. The creation date of the key in force of each identity is read from the service; a key
// older than the interval in force is overdue, and the GOVERNED check (trust/keycustody) refuses on a real tenant while any identity is overdue, so the capability is treated as ASSISTED until a new key
// version is in force. The rotation procedure is the existing one (platform/signer/rotation: Begin, Retire, Revoke) with the AWS KMS backend as its provisioner. SYNTHETIC values; the interval is a test
// value, never the Founder's.

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/signer/rotation"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

const testInterval = 45 * 24 * time.Hour // a test value, not a proposal

func TestRotationDueIsExactAtTheBoundary(t *testing.T) {
	now := t0
	for name, tc := range map[string]struct {
		created time.Time
		overdue bool
	}{
		"one second inside":     {now.Add(-testInterval + time.Second), false},
		"exactly the interval":  {now.Add(-testInterval), false},
		"one second over":       {now.Add(-testInterval - time.Second), true},
		"created now":           {now, false},
		"created in the future": {now.Add(time.Second), true},
		"no creation time":      {time.Time{}, true},
	} {
		if got := awskms.RotationOverdue(tc.created, now, testInterval); got != tc.overdue {
			t.Errorf("%s: overdue=%v, want %v", name, got, tc.overdue)
		}
	}
	for _, interval := range []time.Duration{0, -time.Hour} {
		if !awskms.RotationOverdue(now, now, interval) {
			t.Errorf("an interval of %v was treated as in force", interval)
		}
	}
}

type custodyRig struct {
	adm  *adminRig
	s    awskms.Settings
	refs map[string]string // key ID -> provider key
	pubs map[string]ed25519.PublicKey
}

// custodyRig makes the first key version of two identities in the service and the settings that name them.
func newCustodyRig(t *testing.T) *custodyRig {
	t.Helper()
	r := newAdmin(t, nil)
	c := &custodyRig{adm: r, refs: map[string]string{}, pubs: map[string]ed25519.PublicKey{}}
	for _, id := range []string{"trust", "core-execution"} {
		c.addVersion(t, id, 1)
	}
	return c
}

func (c *custodyRig) addVersion(t *testing.T, identity string, version int) {
	t.Helper()
	ref, pub, err := c.adm.a.CreateKey(ctx5(t), identity, version)
	if err != nil {
		t.Fatal(err)
	}
	keyID := fmt.Sprintf("%s.ed25519.%d", identity, version)
	c.refs[keyID], c.pubs[keyID] = ref, pub
	c.adm.svc.SetKeyCreated(ref, c.adm.clk.Now())
}

func (c *custodyRig) settings(t *testing.T) awskms.Settings {
	t.Helper()
	keys := ""
	for id, ref := range c.refs {
		keys += fmt.Sprintf("%q:%q,", id, ref)
	}
	doc := fmt.Sprintf(`{"schema_version":"1.0","label":"SYNTHETIC","region":"eu-west-1","endpoint":%q,"call_timeout_ms":500,"attempts":2,"backoff_ms":1,"max_message_bytes":4096,"credential_max_age_s":900,
	 "deletion_window_days":7,"rotation_credentials":"/run/synthetic/rot.json","identities":{"trust":"/run/synthetic/trust.json","core-execution":"/run/synthetic/exec.json"},"keys":{%s}}`,
		c.adm.svc.URL(), keys[:len(keys)-1])
	s, err := awskms.LoadSettings([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (c *custodyRig) inputs(t *testing.T, s awskms.Settings, now time.Time, interval time.Duration) keycustody.Inputs {
	t.Helper()
	created, err := c.adm.a.ActiveKeyCreated(ctx5(t), s)
	if err != nil {
		t.Fatal(err)
	}
	signers := map[string]signer.Signer{}
	for _, id := range []string{"trust", "core-execution"} {
		signers[id] = backendSigner{keyID: id + ".ed25519.1"}
	}
	return keycustody.Inputs{Now: now, Identities: []string{"trust", "core-execution"}, Signers: signers, ActiveKeyCreated: created, RotationInterval: interval,
		NewestAnchor: now, AnchorFound: true, AnchorInterval: time.Hour, AnchorTolerance: time.Minute}
}

// backendSigner stands for a composed managed signer: it says it is managed by its type, as managed.Signer does.
type backendSigner struct{ keyID string }

func (b backendSigner) KeyID() string     { return b.keyID }
func (b backendSigner) Algorithm() string { return "ed25519" }
func (b backendSigner) Sign(context.Context, []byte) (string, error) {
	return "", errors.New("not used")
}
func (b backendSigner) Backend() string { return "managed" }

// The active key of each identity is the highest version in the settings; its creation date comes from the service; a key that is not Enabled, or that cannot be read, is not in force.
func TestTheActiveKeyCreationComesFromTheService(t *testing.T) {
	c := newCustodyRig(t)
	c.adm.svc.SetKeyCreated(c.refs["trust.ed25519.1"], t0.Add(-10*24*time.Hour))
	c.adm.svc.SetKeyCreated(c.refs["core-execution.ed25519.1"], t0.Add(-3*24*time.Hour))
	got, err := c.adm.a.ActiveKeyCreated(ctx5(t), c.settings(t))
	if err != nil {
		t.Fatal(err)
	}
	if !got["trust"].Equal(t0.Add(-10*24*time.Hour)) || !got["core-execution"].Equal(t0.Add(-3*24*time.Hour)) || len(got) != 2 {
		t.Fatalf("created %v", got)
	}
	c.addVersion(t, "trust", 2)
	c.adm.svc.SetKeyCreated(c.refs["trust.ed25519.2"], t0.Add(-time.Hour))
	got, _ = c.adm.a.ActiveKeyCreated(ctx5(t), c.settings(t))
	if !got["trust"].Equal(t0.Add(-time.Hour)) {
		t.Fatalf("the newest version is not the one in force: %v", got["trust"])
	}
	// a disabled newest key is not in force: the identity has none.
	if err := c.adm.a.DisableKey(ctx5(t), c.refs["trust.ed25519.2"]); err != nil {
		t.Fatal(err)
	}
	got, _ = c.adm.a.ActiveKeyCreated(ctx5(t), c.settings(t))
	if _, ok := got["trust"]; ok {
		t.Fatal("a disabled key was reported as the key in force")
	}
	// an unreadable service gives no creation date and an error, never an invented one.
	c.adm.svc.FailTarget("TrentService.DescribeKey", keyservicetest.FaultInternal, 100)
	got, err = c.adm.a.ActiveKeyCreated(ctx5(t), c.settings(t))
	if err == nil || len(got) != 0 {
		t.Fatalf("an unreadable service gave %v, err=%v", got, err)
	}
}

// A2146/A2017: the GOVERNED check refuses a real tenant when any identity's key is older than the interval, names the missing part, and lets it through again once a new key version is in force.
func TestAnOverdueRotationMakesGovernedRefuseAndANewVersionRestoresIt(t *testing.T) {
	c := newCustodyRig(t)
	s := c.settings(t)
	c.adm.svc.SetKeyCreated(c.refs["trust.ed25519.1"], t0.Add(-testInterval))
	c.adm.svc.SetKeyCreated(c.refs["core-execution.ed25519.1"], t0.Add(-time.Hour))
	if err := keycustody.Refusal(false, c.inputs(t, s, t0, testInterval)); err != nil {
		t.Fatalf("keys exactly at the interval are in force: %v", err)
	}
	if err := keycustody.Refusal(false, c.inputs(t, s, t0.Add(time.Second), testInterval)); !errors.Is(err, keycustody.ErrNoRotation) {
		t.Fatalf("one second over the interval: %v", err)
	}
	if err := keycustody.Refusal(true, c.inputs(t, s, t0.Add(time.Second), testInterval)); err != nil {
		t.Fatalf("a synthetic tenant is not touched: %v", err)
	}
	over := awskms.OverdueIdentities(mustCreated(t, c, s), []string{"trust", "core-execution"}, t0.Add(time.Second), testInterval)
	if len(over) != 1 || over[0] != "trust" {
		t.Fatalf("overdue identities %v", over)
	}
	// the rotation: a new key version of trust is created and is in force from its creation.
	c.adm.clk.Advance(time.Second)
	c.addVersion(t, "trust", 2)
	s = c.settings(t)
	if err := keycustody.Refusal(false, c.inputs(t, s, t0.Add(time.Second), testInterval)); err != nil {
		t.Fatalf("after the rotation: %v", err)
	}
	if over := awskms.OverdueIdentities(mustCreated(t, c, s), []string{"trust", "core-execution"}, t0.Add(time.Second), testInterval); len(over) != 0 {
		t.Fatalf("overdue after the rotation: %v", over)
	}
}

func mustCreated(t *testing.T, c *custodyRig, s awskms.Settings) map[string]time.Time {
	t.Helper()
	m, err := c.adm.a.ActiveKeyCreated(ctx5(t), s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A clock that jumps back (a key created "in the future") is not a fresh key, and a service that cannot be read is not a rotation in force.
func TestAClockJumpOrAnUnreadableServiceIsNotARotationInForce(t *testing.T) {
	c := newCustodyRig(t)
	s := c.settings(t)
	if err := keycustody.Refusal(false, c.inputs(t, s, t0.Add(-time.Hour), testInterval)); !errors.Is(err, keycustody.ErrNoRotation) {
		t.Fatalf("keys created after now: %v", err)
	}
	c.adm.svc.FailTarget("TrentService.DescribeKey", keyservicetest.FaultInternal, 100)
	created, err := c.adm.a.ActiveKeyCreated(ctx5(t), s)
	in := keycustody.Inputs{Now: t0, Identities: []string{"trust", "core-execution"}, Signers: map[string]signer.Signer{"trust": backendSigner{}, "core-execution": backendSigner{}}, ActiveKeyCreated: created,
		RotationInterval: testInterval, NewestAnchor: t0, AnchorFound: true, AnchorInterval: time.Hour, AnchorTolerance: time.Minute}
	if err == nil || !errors.Is(keycustody.Refusal(false, in), keycustody.ErrNoRotation) {
		t.Fatalf("an unreadable service: err=%v refusal=%v", err, keycustody.Refusal(false, in))
	}
}

// The rotation procedure with the AWS KMS backend: Begin creates and publishes, Retire archives then disables, Revoke disables first and archives as revoked; none of it signs; a refused actor sends nothing.
type memDir struct {
	mu        sync.Mutex
	published map[string]ed25519.PublicKey
	archive   []string
}

func (m *memDir) Publish(_ context.Context, id string, pub ed25519.PublicKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.published[id]; ok && !p.Equal(pub) {
		return errors.New("another key under this ID")
	}
	m.published[id] = pub
	return nil
}
func (m *memDir) Visible(_ context.Context, id string, pub ed25519.PublicKey) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.published[id]
	return ok && p.Equal(pub), nil
}
func (m *memDir) Retire(_ context.Context, id string, _ ed25519.PublicKey, _ time.Time) error {
	m.mu.Lock()
	m.archive = append(m.archive, "RETIRED "+id)
	m.mu.Unlock()
	return nil
}
func (m *memDir) Revoke(_ context.Context, id string, _ ed25519.PublicKey, _ time.Time) error {
	m.mu.Lock()
	m.archive = append(m.archive, "REVOKED "+id)
	m.mu.Unlock()
	return nil
}

func TestTheRotationProcedureRunsOnTheAWSKMSBackend(t *testing.T) {
	r := newAdmin(t, nil)
	dir := &memDir{published: map[string]ed25519.PublicKey{}}
	rot, err := rotation.New(rotation.Config{Provisioner: r.a, Publisher: dir, Archive: dir, Clock: r.clk, Policy: rotation.Policy{FreshSignIn: 5 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	op := func() rotation.Actor {
		return rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: r.clk.Now().Add(-time.Minute)}
	}
	p1, err := rot.Begin(ctx5(t), op(), "trust", 1)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := rot.Begin(ctx5(t), op(), "trust", 2)
	if err != nil {
		t.Fatal(err)
	}
	if p1.ProviderRef == p2.ProviderRef || p1.Public.Equal(p2.Public) {
		t.Fatal("two key versions share a provider key")
	}
	if err := rot.Retire(ctx5(t), op(), p1.KeyID, p1.Public, p1.ProviderRef); err != nil {
		t.Fatal(err)
	}
	if r.svc.KeyState(p1.ProviderRef) != "Disabled" || r.svc.KeyState(p2.ProviderRef) != "Enabled" {
		t.Fatalf("states %s %s", r.svc.KeyState(p1.ProviderRef), r.svc.KeyState(p2.ProviderRef))
	}
	if err := rot.Revoke(ctx5(t), op(), p2.KeyID, p2.Public, p2.ProviderRef, r.clk.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if r.svc.KeyState(p2.ProviderRef) != "Disabled" || len(dir.archive) != 2 || dir.archive[0] != "RETIRED trust.ed25519.1" || dir.archive[1] != "REVOKED trust.ed25519.2" {
		t.Fatalf("state %s archive %v", r.svc.KeyState(p2.ProviderRef), dir.archive)
	}
	if r.svc.TargetCalls("TrentService.Sign") != 0 || r.svc.TargetCalls("TrentService.UpdateAlias") != 0 {
		t.Fatal("the rotation signed or re-pointed an alias")
	}
	// a refused actor sends nothing.
	n := r.svc.TargetCalls("TrentService.CreateKey")
	if _, err := rot.Begin(ctx5(t), rotation.Actor{ID: "op", MayRotate: false, SignedInAt: r.clk.Now()}, "trust", 3); !errors.Is(err, rotation.ErrNotAuthorised) || r.svc.TargetCalls("TrentService.CreateKey") != n {
		t.Fatalf("a refused actor: %v", err)
	}
}

// The revocation does not wait for the service: if the service cannot be reached, the key is still archived as revoked (the existing rule), and the error says the disable failed.
func TestRevocationHoldsWhenTheServiceIsDown(t *testing.T) {
	r := newAdmin(t, nil)
	dir := &memDir{published: map[string]ed25519.PublicKey{}}
	rot, _ := rotation.New(rotation.Config{Provisioner: r.a, Publisher: dir, Archive: dir, Clock: r.clk, Policy: rotation.Policy{FreshSignIn: 5 * time.Minute}})
	op := rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: r.clk.Now().Add(-time.Minute)}
	p, err := rot.Begin(ctx5(t), op, "trust", 1)
	if err != nil {
		t.Fatal(err)
	}
	r.svc.FailTarget("TrentService.DisableKey", keyservicetest.FaultDropConnection, 100)
	err = rot.Revoke(ctx5(t), op, p.KeyID, p.Public, p.ProviderRef, r.clk.Now().Add(-time.Minute))
	if err == nil || len(dir.archive) != 1 || dir.archive[0] != "REVOKED trust.ed25519.1" {
		t.Fatalf("err=%v archive=%v", err, dir.archive)
	}
	_ = managed.ErrPublicKeyMismatch
	_ = clock.System{}
}
