package rotation_test

// SEC-24 step 7 (A2019; REQ-SEC-005, REQ-SEC-006; SoT §47.4; INV-03; design note §3): the rotation, retirement and revocation of a managed key. One authorised operator with a fresh sign-in may do each;
// nobody else may, and a refusal changes nothing. The order is the safe one: a new key is published to the verifiers before it can sign; a retired key is archived before the service disables it; a
// compromised key is disabled first and archived whatever happens to the disable. SYNTHETIC keys and times, AGENT-25.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/signer/rotation"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func pubOf(label string) ed25519.PublicKey {
	sum := sha256.Sum256([]byte("SYNTHETIC rotation test " + label))
	return ed25519.NewKeyFromSeed(sum[:]).Public().(ed25519.PublicKey)
}

// fakes record the order of calls.
type log struct{ calls []string }

type prov struct {
	l       *log
	failNew error
	failOff error
}

func (p prov) CreateKey(_ context.Context, identity string, version int) (string, ed25519.PublicKey, error) {
	p.l.calls = append(p.l.calls, "create")
	if p.failNew != nil {
		return "", nil, p.failNew
	}
	return "<ref-" + identity + ">", pubOf(identity), nil
}

func (p prov) DisableKey(context.Context, string) error {
	p.l.calls = append(p.l.calls, "disable")
	return p.failOff
}

type pubr struct {
	l       *log
	failPub error
	visible bool
}

func (p pubr) Publish(context.Context, string, ed25519.PublicKey) error {
	p.l.calls = append(p.l.calls, "publish")
	return p.failPub
}

func (p pubr) Visible(context.Context, string, ed25519.PublicKey) (bool, error) {
	p.l.calls = append(p.l.calls, "visible")
	return p.visible, nil
}

type arch struct {
	l       *log
	failRet error
	failRev error
}

func (a arch) Retire(context.Context, string, ed25519.PublicKey, time.Time) error {
	a.l.calls = append(a.l.calls, "retire")
	return a.failRet
}

func (a arch) Revoke(context.Context, string, ed25519.PublicKey, time.Time) error {
	a.l.calls = append(a.l.calls, "revoke")
	return a.failRev
}

func newRotator(l *log, p prov, u pubr, a arch, audit *[]rotation.Entry) *rotation.Rotator {
	r, err := rotation.New(rotation.Config{Provisioner: p, Publisher: u, Archive: a, Clock: fixedClock{now}, Policy: rotation.Policy{FreshSignIn: 5 * time.Minute},
		Audit: func(e rotation.Entry) { *audit = append(*audit, e) }})
	if err != nil {
		panic(err)
	}
	return r
}

var operator = rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: now.Add(-time.Minute)}

func TestTheOrderOfARotationPublishesBeforeAnythingCanSign(t *testing.T) {
	l := &log{}
	var audit []rotation.Entry
	r := newRotator(l, prov{l: l}, pubr{l: l, visible: true}, arch{l: l}, &audit)
	p, err := r.Begin(context.Background(), operator, "core-execution", 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.KeyID != "core-execution.ed25519.2" || p.ProviderRef != "<ref-core-execution>" || len(p.Public) != ed25519.PublicKeySize {
		t.Fatalf("pending %+v", p)
	}
	if got := l.calls; len(got) != 3 || got[0] != "create" || got[1] != "publish" || got[2] != "visible" {
		t.Fatalf("order %v; want create, publish, visible", got)
	}
	if len(audit) != 1 || audit[0].Action != "BEGIN" || audit[0].ActorID != "op_1" || audit[0].KeyID != "core-execution.ed25519.2" {
		t.Fatalf("audit %+v", audit)
	}
}

func TestAKeyNotVisibleToTheVerifiersIsNeverHandedOut(t *testing.T) {
	l := &log{}
	var audit []rotation.Entry
	r := newRotator(l, prov{l: l}, pubr{l: l, visible: false}, arch{l: l}, &audit)
	p, err := r.Begin(context.Background(), operator, "core-execution", 2)
	if !errors.Is(err, rotation.ErrNotPublished) || p.KeyID != "" {
		t.Fatalf("pending=%+v err=%v; want ErrNotPublished and nothing", p, err)
	}
	l2 := &log{}
	r2 := newRotator(l2, prov{l: l2}, pubr{l: l2, failPub: errors.New("disk")}, arch{l: l2}, &audit)
	if p, err := r2.Begin(context.Background(), operator, "core-execution", 2); err == nil || p.KeyID != "" {
		t.Fatalf("a failed publish returned %+v, %v", p, err)
	}
	l3 := &log{}
	r3 := newRotator(l3, prov{l: l3, failNew: errors.New("denied")}, pubr{l: l3, visible: true}, arch{l: l3}, &audit)
	if _, err := r3.Begin(context.Background(), operator, "core-execution", 2); err == nil || len(l3.calls) != 1 {
		t.Fatalf("a failed create went on: %v %v", err, l3.calls)
	}
}

// A2019: who may rotate. Each refusal is before any call to the service, the directory or the archive, and writes no audit entry.
func TestOnlyAnAuthorisedOperatorWithAFreshSignInMayRotate(t *testing.T) {
	fresh := 5 * time.Minute
	cases := map[string]struct {
		a  rotation.Actor
		ok bool
	}{
		"authorised and fresh":           {operator, true},
		"exactly at the freshness limit": {rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: now.Add(-fresh)}, true},
		"one nanosecond too old":         {rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: now.Add(-fresh - time.Nanosecond)}, false},
		"not authorised":                 {rotation.Actor{ID: "op_1", MayRotate: false, SignedInAt: now.Add(-time.Second)}, false},
		"no sign-in time":                {rotation.Actor{ID: "op_1", MayRotate: true}, false},
		"sign-in in the future":          {rotation.Actor{ID: "op_1", MayRotate: true, SignedInAt: now.Add(time.Second)}, false},
		"no actor":                       {rotation.Actor{MayRotate: true, SignedInAt: now.Add(-time.Second)}, false},
	}
	for name, c := range cases {
		for _, act := range []string{"begin", "retire", "revoke"} {
			l := &log{}
			var audit []rotation.Entry
			r := newRotator(l, prov{l: l}, pubr{l: l, visible: true}, arch{l: l}, &audit)
			var err error
			switch act {
			case "begin":
				_, err = r.Begin(context.Background(), c.a, "core-execution", 2)
			case "retire":
				err = r.Retire(context.Background(), c.a, "core-execution.ed25519.1", pubOf("old"), "<ref-old>")
			case "revoke":
				err = r.Revoke(context.Background(), c.a, "core-execution.ed25519.1", pubOf("old"), "<ref-old>", now.Add(-time.Hour))
			}
			if (err == nil) != c.ok {
				t.Errorf("%s/%s: err=%v, want ok=%v", name, act, err, c.ok)
			}
			if !c.ok && (len(l.calls) != 0 || len(audit) != 0) {
				t.Errorf("%s/%s: a refused actor changed something: calls=%v audit=%v", name, act, l.calls, audit)
			}
			if !c.ok && !errors.Is(err, rotation.ErrNotAuthorised) {
				t.Errorf("%s/%s: err=%v is not ErrNotAuthorised", name, act, err)
			}
		}
	}
}

func TestTheFreshnessIsARequiredSetting(t *testing.T) {
	l := &log{}
	_, err := rotation.New(rotation.Config{Provisioner: prov{l: l}, Publisher: pubr{l: l}, Archive: arch{l: l}, Clock: fixedClock{now}})
	if err == nil {
		t.Fatal("a rotator was built with no freshness setting")
	}
}

// Design note §3.1 step 5: retire archives first (verification of old signatures never stops) and then disables the key; if the archive fails the key is not disabled.
func TestRetireArchivesBeforeItDisables(t *testing.T) {
	l := &log{}
	var audit []rotation.Entry
	r := newRotator(l, prov{l: l}, pubr{l: l, visible: true}, arch{l: l}, &audit)
	if err := r.Retire(context.Background(), operator, "core-execution.ed25519.1", pubOf("old"), "<ref-old>"); err != nil {
		t.Fatal(err)
	}
	if got := l.calls; len(got) != 2 || got[0] != "retire" || got[1] != "disable" {
		t.Fatalf("order %v", got)
	}
	l2 := &log{}
	r2 := newRotator(l2, prov{l: l2}, pubr{l: l2, visible: true}, arch{l: l2, failRet: errors.New("disk")}, &audit)
	if err := r2.Retire(context.Background(), operator, "core-execution.ed25519.1", pubOf("old"), "<ref-old>"); err == nil {
		t.Fatal("a failed archive was ignored")
	}
	for _, c := range l2.calls {
		if c == "disable" {
			t.Fatal("the key was disabled although its public half was not archived")
		}
	}
}

// Design note §3.2: a compromised key is disabled at once and archived as revoked whatever the disable did.
func TestRevokeDisablesFirstAndArchivesEvenIfTheDisableFails(t *testing.T) {
	l := &log{}
	var audit []rotation.Entry
	r := newRotator(l, prov{l: l, failOff: errors.New("down")}, pubr{l: l, visible: true}, arch{l: l}, &audit)
	err := r.Revoke(context.Background(), operator, "core-execution.ed25519.1", pubOf("old"), "<ref-old>", now.Add(-time.Hour))
	if err == nil {
		t.Fatal("a failed disable was not reported")
	}
	if got := l.calls; len(got) != 2 || got[0] != "disable" || got[1] != "revoke" {
		t.Fatalf("order %v; want disable then revoke even though the disable failed", got)
	}
	if len(audit) != 1 || audit[0].Action != "REVOKE" {
		t.Fatalf("audit %+v", audit)
	}
	if err := r.Revoke(context.Background(), operator, "core-execution.ed25519.1", pubOf("old"), "<ref-old>", now.Add(time.Second)); err == nil {
		t.Fatal("a compromise time in the future was accepted")
	}
}

// The directory publisher against the real public-key directory loader (keydir): a published key is visible, a retired key stays verifiable in replay and authorises nothing, a revoked key is untrusted from
// its compromise time, and a key ID is never overwritten with another key.
func TestTheDirectoryPublisherAgainstTheRealKeyDirectory(t *testing.T) {
	dir := t.TempDir()
	const id1, id2 = "core-execution.ed25519.1", "core-execution.ed25519.2"
	d, err := rotation.NewDirPublisher("core-execution", dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p1, p2 := pubOf("one"), pubOf("two")
	if ok, _ := d.Visible(ctx, id1, p1); ok {
		t.Fatal("a key that was never published is visible")
	}
	if err := d.Publish(ctx, id1, p1); err != nil {
		t.Fatal(err)
	}
	if ok, err := d.Visible(ctx, id1, p1); !ok || err != nil {
		t.Fatalf("a published key is not visible: %v %v", ok, err)
	}
	if err := d.Publish(ctx, id1, p2); err == nil {
		t.Fatal("a key ID was overwritten with another key")
	}
	if err := d.Publish(ctx, id1, p1); err != nil {
		t.Fatalf("publishing the same key again must be harmless: %v", err)
	}
	if ok, _ := d.Visible(ctx, id1, p2); ok {
		t.Fatal("a key is visible under a public key it does not have")
	}
	if err := d.Publish(ctx, id2, p2); err != nil {
		t.Fatal(err)
	}
	reg, err := keydir.Load("core-execution", dir, keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatalf("the directory is not loadable by the verifier: %v", err)
	}
	_ = reg
	// retire 1
	if err := d.Retire(ctx, id1, p1, now); err != nil {
		t.Fatal(err)
	}
	reg, err = keydir.Load("core-execution", dir, keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatalf("after the retirement: %v", err)
	}
	canon := []byte(`{"tenant_id":"ten_aa"}`)
	msg, _ := sigverify.SigningMessage(sigverify.ReceiptV1, canon)
	sum := sha256.Sum256([]byte("SYNTHETIC rotation test one"))
	sig := hexSig(ed25519.Sign(ed25519.NewKeyFromSeed(sum[:]), msg))
	s := sigverify.Signed{Kind: sigverify.ReceiptV1, Tenant: "ten_aa", KeyID: id1, Value: sig, Canon: canon, At: now.Add(-time.Hour)}
	if err := reg.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Fatalf("an old signature does not verify in replay after retirement: %v", err)
	}
	if err := reg.Verify(sigverify.PurposeAuthorise, s); err == nil {
		t.Fatal("a retired key authorised")
	}
	if err := d.Revoke(ctx, id1, p1, now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	reg, err = keydir.Load("core-execution", dir, keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	before, at, after := s, s, s
	before.At, at.At, after.At = now.Add(-30*time.Minute-time.Millisecond), now.Add(-30*time.Minute), now.Add(-30*time.Minute+time.Millisecond)
	if err := reg.Verify(sigverify.PurposeReplay, before); err != nil {
		t.Errorf("an object signed before compromised_since is refused: %v", err)
	}
	for name, x := range map[string]sigverify.Signed{"at": at, "after": after, "no time": func() sigverify.Signed { z := s; z.At = time.Time{}; return z }()} {
		if err := reg.Verify(sigverify.PurposeReplay, x); err == nil {
			t.Errorf("%s compromised_since: a revoked key's object was accepted", name)
		}
	}
	// no private key and no group-writable file anywhere in the directory
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		info, _ := os.Stat(filepath.Join(dir, e.Name()))
		if info.Mode().Perm()&0o022 != 0 || filepath.Ext(e.Name()) == ".key" {
			t.Errorf("%s: mode %v", e.Name(), info.Mode())
		}
	}
}
