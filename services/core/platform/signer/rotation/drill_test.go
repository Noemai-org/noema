package rotation_test

// SEC-24 step 7 (A2019; REQ-SEC-005, REQ-AUD-006; INV-03, INV-25; SoT §47.4; design note §3.3, D1 to D7): the rotation drill for every signing identity, against the in-process key-service double.
//
// For each of the nine signing identities the drill runs a whole life of a key: key 1 signs; the operator begins a rotation (key 2 is created in the service, published to the public-key directory, and
// visible to the verifier before it is given a signer); both keys sign through the overlap; key 1 is retired (archived, then disabled in the service); key 1 is revoked with a compromised_since; and at every
// step valid objects are verified and forgeries are presented. The verifier is the real one (sigverify over the real public-key directory loader, keydir), the signer is the real managed signer over real
// HTTPS to the double, and the clock is SYNTHETIC. It prints the evidence block of the design note (§3.3) for each identity and a total. It is the drill against the double, NOT against a real provider, which
// is NOT RUN.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/signer/managedcustody"
	"github.com/Noemai-org/noema/services/core/platform/signer/rotation"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

// the nine signing identities of the design note §1.1, and the kind each signs.
var drillIdentities = []struct {
	id   string
	kind sigverify.Kind
}{
	{"trust", sigverify.GrantV2}, {"core-trust", sigverify.RecordEventV1}, {"core-execution", sigverify.ReceiptV1}, {"core-outcome", sigverify.OutcomeVerdictV1},
	{"core-workflows", sigverify.RecordEventV1}, {"core-edge", sigverify.RecordEventV1}, {"core-evidence", sigverify.RecordEventV1}, {"core-explainer", sigverify.RecordEventV1},
	{"admin", sigverify.RecordEventV1},
}

const drillTenant = "ten_drill"

type stats struct {
	validVerified, validRejected   int
	forgeriesTried, forgedAccepted int
	signedPerRef                   map[string]int
}

type driller struct {
	t      *testing.T
	id     string
	kind   sigverify.Kind
	svc    *keyservicetest.Service
	dir    string
	pubr   *rotation.DirPublisher
	rot    *rotation.Rotator
	clk    *clock.Manual
	st     stats
	period time.Time
}

func (d *driller) canon(n int, tag string) []byte {
	return []byte(fmt.Sprintf(`{"id":%q,"n":%d,"phase":%q,"tenant_id":%q}`, d.id, n, tag, drillTenant))
}

func (d *driller) registry(maxActive int) *sigverify.Registry {
	reg, err := keydir.Load(d.id, d.dir, keydir.Options{MaxActive: maxActive})
	if err != nil {
		d.t.Fatalf("%s: the public-key directory does not load: %v", d.id, err)
	}
	return reg
}

type staticCreds struct{ id, secret string }

func (s staticCreds) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: s.id, SecretAccessKey: s.secret}, nil
}

func (d *driller) open(version int, ref string, pub ed25519.PublicKey, access, secret string) signer.Signer {
	keyID := fmt.Sprintf("%s.ed25519.%d", d.id, version)
	reg := d.registry(2)
	s, err := managedcustody.Open(context.Background(), managedcustody.Spec{
		Config: managed.Config{KeyID: keyID, ProviderKey: ref, Public: pub, Region: "eu-west-1", Creds: staticCreds{access, secret}, Clock: d.clk, HTTP: d.svc.Client(),
			Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
			Sleep:    func(context.Context, time.Duration) error { return nil }},
		New:       func(c managed.Config) (*managed.Signer, error) { return managed.NewForTest(c, d.svc.URL()) },
		Published: func(id string) (ed25519.PublicKey, bool) { p, err := d.pubr.PublicKey(id); return p, err == nil },
		Registry:  reg, ProbeKind: d.kind})
	if err != nil {
		d.t.Fatalf("%s: opening %s: %v", d.id, keyID, err)
	}
	d.st.signedPerRef[ref]++ // the probe is one signature the double counts
	return s
}

// sign makes one object under s and returns it as the verifier is given it.
func (d *driller) sign(s signer.Signer, ref string, n int, tag string) sigverify.Signed {
	canon := d.canon(n, tag)
	msg, err := sigverify.SigningMessage(d.kind, canon)
	if err != nil {
		d.t.Fatal(err)
	}
	sig, err := s.Sign(context.Background(), msg)
	if err != nil {
		d.t.Fatalf("%s: signing %s #%d: %v", d.id, tag, n, err)
	}
	d.st.signedPerRef[ref]++
	return sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: s.KeyID(), Value: sig, Canon: canon, At: d.clk.Now()}
}

func (d *driller) expectValid(reg *sigverify.Registry, p sigverify.Purpose, s sigverify.Signed, what string) {
	if err := reg.Verify(p, s); err != nil {
		d.st.validRejected++
		d.t.Errorf("%s: D1: a valid object was rejected (%s): %v", d.id, what, err)
		return
	}
	d.st.validVerified++
}

func (d *driller) expectForged(reg *sigverify.Registry, p sigverify.Purpose, s sigverify.Signed, what string) {
	d.st.forgeriesTried++
	if err := reg.Verify(p, s); err == nil {
		d.st.forgedAccepted++
		d.t.Errorf("%s: D2: a forged object was accepted (%s)", d.id, what)
	}
}

func TestTheRotationDrillForEveryIdentity(t *testing.T) {
	var total stats
	total.signedPerRef = map[string]int{}
	var results []string
	for _, ident := range drillIdentities {
		d := runIdentityDrill(t, ident.id, ident.kind)
		total.validVerified += d.st.validVerified
		total.validRejected += d.st.validRejected
		total.forgeriesTried += d.st.forgeriesTried
		total.forgedAccepted += d.st.forgedAccepted
		results = append(results, d.evidence)
	}
	t.Logf("ROTATION DRILL %s clock=SYNTHETIC backend=synthetic-double provider=NOT RUN (no real provider was called)\n%s\nTOTAL valid_verified=%d valid_rejected=%d forgeries=%d forged_accepted=%d",
		clock.System{}.Now().UTC().Format("2006-01-02"), strings.Join(results, "\n"), total.validVerified, total.validRejected, total.forgeriesTried, total.forgedAccepted)
	if total.validRejected != 0 || total.forgedAccepted != 0 {
		t.Fatalf("D1/D2 failed: valid_rejected=%d forged_accepted=%d", total.validRejected, total.forgedAccepted)
	}
}

type drilled struct {
	st       stats
	evidence string
}

func runIdentityDrill(t *testing.T, id string, kind sigverify.Kind) drilled {
	t.Helper()
	d := &driller{t: t, id: id, kind: kind, svc: keyservicetest.New(t, "drill-"+id), clk: clock.NewManual(time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)), dir: t.TempDir()}
	d.st.signedPerRef = map[string]int{}
	var err error
	if d.pubr, err = rotation.NewDirPublisher(id, d.dir, 2); err != nil {
		t.Fatal(err)
	}
	ref1, ref2 := "<ref-"+id+"-1>", "<ref-"+id+"-2>"
	access, secret := d.svc.Principal(id, ref1, ref2) // this identity's principal may use this identity's keys only (A2015)
	otherAccess, otherSecret := d.svc.Principal("other", "<ref-other-1>")
	d.svc.AddKey("<ref-other-1>")
	prov := &doublePro{svc: d.svc, identity: id}
	d.rot, err = rotation.New(rotation.Config{Provisioner: prov, Publisher: d.pubr, Archive: d.pubr, Clock: d.clk, Policy: rotation.Policy{FreshSignIn: 5 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	operator := func() rotation.Actor {
		return rotation.Actor{ID: "op_drill", MayRotate: true, SignedInAt: d.clk.Now().Add(-time.Minute)}
	}
	ctx := context.Background()

	// key 1 exists from the start: created and published the way a rotation does it.
	prov.refs = map[int]string{1: ref1, 2: ref2}
	p1, err := d.rot.Begin(ctx, operator(), id, 1)
	if err != nil {
		t.Fatalf("%s: first key: %v", id, err)
	}
	s1 := d.open(1, ref1, p1.Public, access, secret)
	var oldObjs []sigverify.Signed
	for i := 0; i < 5; i++ {
		o := d.sign(s1, ref1, i, "before")
		oldObjs = append(oldObjs, o)
		d.expectValid(d.registry(2), sigverify.PurposeAuthorise, o, "before the rotation")
	}

	// rotation begins: key 2 is created, published, visible; both verify; a key that is not published has no signer (D5).
	d.clk.Advance(time.Hour)
	p2, err := d.rot.Begin(ctx, operator(), id, 2)
	if err != nil {
		t.Fatalf("%s: begin rotation: %v", id, err)
	}
	s2 := d.open(2, ref2, p2.Public, access, secret)
	for i := 0; i < 5; i++ {
		o1, o2 := d.sign(s1, ref1, 100+i, "overlap-old"), d.sign(s2, ref2, 200+i, "overlap-new")
		oldObjs = append(oldObjs, o1)
		d.expectValid(d.registry(2), sigverify.PurposeAuthorise, o1, "overlap, key 1")
		d.expectValid(d.registry(2), sigverify.PurposeAuthorise, o2, "overlap, key 2")
	}
	d.svc.AddKey("<ref-" + id + "-3>") // a key that exists in the service but was never published
	unpub := d.id + ".ed25519.3"
	d.svc.AddKey("<ref-" + id + "-3>")
	callsBefore := d.svc.Calls("<ref-" + id + "-3>")
	_, errUnpub := managedcustody.Open(ctx, managedcustody.Spec{
		Config: managed.Config{KeyID: unpub, ProviderKey: "<ref-" + id + "-3>", Public: d.svc.Public("<ref-" + id + "-3>"), Region: "eu-west-1", Creds: staticCreds{access, secret}, Clock: d.clk, HTTP: d.svc.Client(),
			Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute}},
		New:       func(c managed.Config) (*managed.Signer, error) { return managed.NewForTest(c, d.svc.URL()) },
		Published: func(k string) (ed25519.PublicKey, bool) { p, err := d.pubr.PublicKey(k); return p, err == nil },
		Registry:  d.registry(2), ProbeKind: d.kind})
	unpublishedSigns := d.svc.Calls("<ref-"+id+"-3>") - callsBefore
	if errUnpub == nil || unpublishedSigns != 0 {
		t.Errorf("%s: D5: an unpublished key was given a signer (err=%v) or asked to sign (%d)", id, errUnpub, unpublishedSigns)
	}

	// D6: under every failure of the service nothing is signed, under any key, and nothing unsigned is accepted.
	fallback, unsignedAccepted := 0, 0
	faultNames := []string{}
	for name, f := range map[string]keyservicetest.Fault{"slow": keyservicetest.FaultSlow, "down": keyservicetest.FaultDropConnection, "throttled": keyservicetest.FaultThrottled,
		"error": keyservicetest.FaultInternal, "malformed": keyservicetest.FaultShortSignature, "wrong_key": keyservicetest.FaultWrongKey, "disabled": keyservicetest.FaultDisabled} {
		faultNames = append(faultNames, name)
		before := d.svc.Signatures(ref1) + d.svc.Signatures(ref2)
		d.svc.SetFault(f)
		msg, _ := sigverify.SigningMessage(d.kind, d.canon(999, "fault"))
		for _, s := range []signer.Signer{s1, s2} {
			sig, err := s.Sign(ctx, msg)
			if err == nil || sig != "" {
				fallback++
			}
		}
		d.svc.SetFault(keyservicetest.FaultNone)
		if d.svc.Signatures(ref1)+d.svc.Signatures(ref2) != before {
			fallback++
		}
		if err := d.registry(2).Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: "", Canon: d.canon(999, "fault")}); err == nil {
			unsignedAccepted++
		}
	}

	// retire key 1: archived, then disabled in the service. Its old objects verify in replay and authorise nothing new (D3).
	d.clk.Advance(time.Hour)
	if err := d.rot.Retire(ctx, operator(), s1.KeyID(), p1.Public, ref1); err != nil {
		t.Fatalf("%s: retire: %v", id, err)
	}
	reg := d.registry(1)
	replayOK := true
	for _, o := range oldObjs {
		if err := reg.Verify(sigverify.PurposeReplay, o); err != nil {
			replayOK = false
			d.st.validRejected++
			t.Errorf("%s: D3: an old-key object does not verify in replay after retirement: %v", id, err)
		} else {
			d.st.validVerified++
		}
	}
	authoriseOld := "refused"
	if err := reg.Verify(sigverify.PurposeAuthorise, oldObjs[0]); err == nil {
		authoriseOld = "ACCEPTED"
		d.st.forgedAccepted++
		t.Errorf("%s: D3: a retired key authorised an object", id)
	}
	// the retired key can no longer sign in the service (disabled), and nothing falls back to another key.
	if _, err := s1.Sign(ctx, []byte("after retirement")); err == nil {
		t.Errorf("%s: a retired key still signed", id)
	}
	d.expectValid(reg, sigverify.PurposeAuthorise, d.sign(s2, ref2, 300, "after"), "after the retirement, key 2")

	// D2: forgeries.
	canon := d.canon(500, "forge")
	msg, _ := sigverify.SigningMessage(d.kind, canon)
	_, randPriv, _ := ed25519.GenerateKey(rand.Reader)
	other := hex.EncodeToString(ed25519.Sign(randPriv, msg))
	d.expectForged(reg, sigverify.PurposeAuthorise, sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: other, Canon: canon}, "a) a random key")
	d.expectForged(reg, sigverify.PurposeAuthorise, oldObjs[1], "b) a retired key's signature for authorisation")
	// c) another identity's key: the service refuses the other principal to sign with this identity's key, and an object signed under another identity's key is refused under this identity's key ID.
	otherSigner, oerr := managed.NewForTest(managed.Config{KeyID: "other.ed25519.1", ProviderKey: "<ref-other-1>", Public: d.svc.Public("<ref-other-1>"), Region: "eu-west-1", Creds: staticCreds{otherAccess, otherSecret}, Clock: d.clk, HTTP: d.svc.Client(),
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute}}, d.svc.URL())
	if oerr != nil {
		t.Fatal(oerr)
	}
	osig, err := otherSigner.Sign(ctx, msg)
	if err != nil {
		t.Fatal(err)
	}
	d.expectForged(reg, sigverify.PurposeAuthorise, sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: osig, Canon: canon}, "c) another identity's signature under this key ID")
	crossPrincipal, cerr := managed.NewForTest(managed.Config{KeyID: s2.KeyID(), ProviderKey: ref2, Public: p2.Public, Region: "eu-west-1", Creds: staticCreds{otherAccess, otherSecret}, Clock: d.clk, HTTP: d.svc.Client(),
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute}}, d.svc.URL())
	if cerr != nil {
		t.Fatal(cerr)
	}
	if _, err := crossPrincipal.Sign(ctx, msg); signer.KindOf(err) != signer.FailureDenied {
		t.Errorf("%s: D2c: another power's principal signed under this identity's key (err=%v)", id, err)
	}
	d.st.forgeriesTried++
	d.expectForged(reg, sigverify.PurposeAuthorise, sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: d.id + ".ed25519.9", Value: other, Canon: canon}, "d) a key ID the verifier does not hold")
	good := d.sign(s2, ref2, 501, "tamper")
	tampered := good
	tampered.Canon = d.canon(502, "tamper")
	d.expectForged(reg, sigverify.PurposeAuthorise, tampered, "e) a tampered body")
	wrongTenant := good
	wrongTenant.Tenant = "ten_other"
	d.expectForged(reg, sigverify.PurposeAuthorise, wrongTenant, "f) another tenant's expectation")

	// D4: revoke key 1 with compromised_since; boundary.
	since := d.clk.Now().Add(-30 * time.Minute)
	if err := d.rot.Revoke(ctx, operator(), s1.KeyID(), p1.Public, ref1, since); err != nil {
		t.Fatalf("%s: revoke: %v", id, err)
	}
	reg = d.registry(1)
	b, at, af := oldObjs[0], oldObjs[0], oldObjs[0]
	b.At, at.At, af.At = since.Add(-time.Millisecond), since, since.Add(time.Millisecond)
	nt := oldObjs[0]
	nt.At = time.Time{}
	d4 := map[string]string{"before": "ok", "at": "refused", "after": "refused", "no_time": "refused"}
	if err := reg.Verify(sigverify.PurposeReplay, b); err != nil {
		d4["before"] = "REFUSED"
		d.st.validRejected++
		t.Errorf("%s: D4: an object before compromised_since was refused: %v", id, err)
	} else {
		d.st.validVerified++
	}
	for name, o := range map[string]sigverify.Signed{"at": at, "after": af, "no_time": nt} {
		d.st.forgeriesTried++
		if err := reg.Verify(sigverify.PurposeReplay, o); err == nil {
			d4[name] = "ACCEPTED"
			d.st.forgedAccepted++
			t.Errorf("%s: D4: %s compromised_since a revoked key's object was accepted", id, name)
		}
	}

	// D7: the service's count of valid signatures per key equals what the drill signed per key.
	diff := 0
	for _, ref := range []string{ref1, ref2} {
		if got, want := d.svc.Signatures(ref), d.st.signedPerRef[ref]; got != want {
			diff += got - want
			t.Errorf("%s: D7: the service signed %d under %s, the drill recorded %d", id, got, ref, want)
		}
	}
	n := d.st.validVerified
	ev := fmt.Sprintf("identity=%s from=%s.ed25519.1 to=%s.ed25519.2\nD1 valid_rejected=%d of %d   D2 forged_accepted=%d of %d (a..f)   D3 replay_old=%v authorise_old=%s\nD4 revoked: before=%s at=%s after=%s no_time=%s   D5 unpublished_key_signs=%d\nD6 fallback_signed=%d unsigned_accepted=%d (faults: %s)\nD7 service_calls=%d record_objects=%d diff=%d\nresult=%s",
		id, id, id, d.st.validRejected, n+d.st.validRejected, d.st.forgedAccepted, d.st.forgeriesTried, okWord(replayOK), authoriseOld, d4["before"], d4["at"], d4["after"], d4["no_time"], unpublishedSigns,
		fallback, unsignedAccepted, strings.Join(sortStrings(faultNames), ", "), d.svc.Signatures(ref1)+d.svc.Signatures(ref2), d.st.signedPerRef[ref1]+d.st.signedPerRef[ref2], diff,
		verdict(d.st.validRejected == 0 && d.st.forgedAccepted == 0 && fallback == 0 && unsignedAccepted == 0 && unpublishedSigns == 0 && diff == 0 && replayOK))
	if fallback != 0 || unsignedAccepted != 0 {
		t.Errorf("%s: D6: fallback_signed=%d unsigned_accepted=%d", id, fallback, unsignedAccepted)
	}
	return drilled{st: d.st, evidence: ev}
}

func okWord(b bool) string {
	if b {
		return "ok"
	}
	return "FAILED"
}

func verdict(b bool) string {
	if b {
		return "PASS"
	}
	return "FAIL"
}

func sortStrings(s []string) []string {
	out := append([]string(nil), s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// doublePro is the control-plane port over the double: it creates and disables keys, and never signs.
type doublePro struct {
	svc      *keyservicetest.Service
	identity string
	refs     map[int]string
}

func (p *doublePro) CreateKey(_ context.Context, identity string, version int) (string, ed25519.PublicKey, error) {
	ref, ok := p.refs[version]
	if !ok {
		return "", nil, errors.New("no reference for this version")
	}
	p.svc.AddKey(ref)
	return ref, p.svc.Public(ref), nil
}

func (p *doublePro) DisableKey(_ context.Context, ref string) error {
	p.svc.DisableKey(ref)
	return nil
}
