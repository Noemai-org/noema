package awskms_test

// SEC-24 (A2146, A2019, A2016, A2132; REQ-SEC-005, REQ-AUD-006, REQ-SEC-006; INV-03, INV-29; SoT §47.4; design note §3.3): the rotation drill D1 to D7 and the measurements, as one procedure that runs against
// a service behind the Admin and the settings-built signer. It runs in every build against the in-process double (backend "synthetic-double"), and under the build tag realprovider against a real AWS KMS
// account the Founder provides (realprovider_test.go). It prints and writes an evidence record with counts, noema key IDs and times only: no key, no signature value, no credential, no provider reference
// and no ARN. A check the procedure cannot make against a backend is listed as NOT CHECKED, never counted as passed.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/awskms"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/signer/managedcustody"
	"github.com/Noemai-org/noema/services/core/platform/signer/rotation"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

const drillTenant = "ten_drill"

// Evidence is what a run records. It carries no secret by construction: every member is a count, a time, a noema key ID, a label or a result.
type Evidence struct {
	Schema        string            `json:"schema"`
	Backend       string            `json:"backend"` // "synthetic-double" or "aws-kms"
	Label         string            `json:"label"`
	RunAt         time.Time         `json:"run_at"`
	Region        string            `json:"region,omitempty"`
	Identity      string            `json:"identity"`
	From          string            `json:"from"`
	To            string            `json:"to"`
	RotationDays  int               `json:"rotation_interval_days"`
	D             map[string]string `json:"checks"`
	ValidVerified int               `json:"valid_verified"`
	ValidRejected int               `json:"valid_rejected"`
	Forgeries     int               `json:"forgeries_tried"`
	ForgedAccept  int               `json:"forged_accepted"`
	Latency       Latency           `json:"sign_latency"`
	Sizes         Sizes             `json:"sizes"`
	NotChecked    []string          `json:"not_checked"`
	Result        string            `json:"result"`
	FirstFailing  string            `json:"first_failing_check,omitempty"`
}

// Latency is the percentiles of the signing calls, in milliseconds, nearest rank.
type Latency struct {
	Samples int     `json:"samples"`
	P50     float64 `json:"p50_ms"`
	P95     float64 `json:"p95_ms"`
	P99     float64 `json:"p99_ms"`
	Max     float64 `json:"max_ms"`
}

// Sizes records what was signed: the largest synthetic object in the digest form, the message at the signer's limit, and one byte over it.
type Sizes struct {
	LargeObjectBytes    int    `json:"large_object_canonical_bytes"`
	DigestMessageBytes  int    `json:"digest_message_bytes"`
	LimitMessageBytes   int    `json:"limit_message_bytes"`
	OneOverRefusedLocal bool   `json:"one_over_refused_before_send"`
	DigestVerifiedBy    string `json:"digest_verified_by"`
}

// drillEnv is what the drill needs of a backend.
type drillEnv struct {
	t        *testing.T
	backend  string
	label    string
	region   string
	identity string
	version  int // the first key version; the second is version+1
	admin    *awskms.Admin
	cfg      func(keyID, ref string, pub ed25519.PublicKey) managed.Config
	build    func(managed.Config) (*managed.Signer, error)
	policy   awskms.RotationPolicy
	samples  int
	large    int
	maxMsg   int
	// optional capabilities of a backend; nil or false means the check is NOT CHECKED against it.
	serviceSignatures func(ref string) int
	injectFault       func(f keyservicetest.Fault)
	otherPrincipal    func(keyID, ref string, pub ed25519.PublicKey) (signer.Signer, error)
}

func kindsFor(identity string) (kind, digest sigverify.Kind) {
	switch identity {
	case "trust":
		return sigverify.GrantV2, sigverify.GrantV2Digest
	case "core-execution":
		return sigverify.ReceiptV1, sigverify.ReceiptV1Digest
	case "core-outcome":
		return sigverify.OutcomeVerdictV1, sigverify.OutcomeVerdictV1Digest
	}
	return sigverify.RecordEventV1, ""
}

func percentile(sorted []time.Duration, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p*float64(len(sorted))+0.999999999) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return float64(sorted[rank].Microseconds()) / 1000
}

type drill struct {
	env   *drillEnv
	ev    *Evidence
	kind  sigverify.Kind
	clk   *clock.Manual
	dir   string
	pubr  *rotation.DirPublisher
	rot   *rotation.Rotator
	count map[string]int
}

func (d *drill) fail(check, format string, args ...any) {
	d.env.t.Helper()
	d.env.t.Errorf("%s: "+format, append([]any{check}, args...)...)
	d.ev.D[check] = "FAIL"
	if d.ev.FirstFailing == "" {
		d.ev.FirstFailing = check
	}
}

func (d *drill) canon(n int, tag string) []byte {
	return []byte(fmt.Sprintf(`{"id":%q,"n":%d,"phase":%q,"tenant_id":%q}`, d.env.identity, n, tag, drillTenant))
}

func (d *drill) registry(maxActive int) *sigverify.Registry {
	reg, err := keydir.Load(d.env.identity, d.dir, keydir.Options{MaxActive: maxActive})
	if err != nil {
		d.env.t.Fatalf("the public-key directory does not load: %v", err)
	}
	return reg
}

func (d *drill) open(ctx context.Context, version int, ref string, pub ed25519.PublicKey, published func(string) (ed25519.PublicKey, bool)) (signer.Signer, error) {
	keyID := fmt.Sprintf("%s.ed25519.%d", d.env.identity, version)
	return managedcustody.Open(ctx, managedcustody.Spec{Config: d.env.cfg(keyID, ref, pub), New: d.env.build, Published: published, Registry: d.registry(2), ProbeKind: d.kind})
}

func (d *drill) sign(ctx context.Context, s signer.Signer, ref string, n int, tag string) sigverify.Signed {
	canon := d.canon(n, tag)
	msg, err := sigverify.SigningMessage(d.kind, canon)
	if err != nil {
		d.env.t.Fatal(err)
	}
	sig, err := s.Sign(ctx, msg)
	if err != nil {
		d.env.t.Fatalf("signing %s #%d: %v", tag, n, err)
	}
	d.count[ref]++
	return sigverify.Signed{Kind: d.kind, Tenant: drillTenant, KeyID: s.KeyID(), Value: sig, Canon: canon, At: d.clk.Now()}
}

func (d *drill) valid(reg *sigverify.Registry, p sigverify.Purpose, s sigverify.Signed, what string) {
	if err := reg.Verify(p, s); err != nil {
		d.ev.ValidRejected++
		d.fail("D1", "a valid object was rejected (%s): %v", what, err)
		return
	}
	d.ev.ValidVerified++
}

func (d *drill) forged(reg *sigverify.Registry, p sigverify.Purpose, s sigverify.Signed, what string) {
	d.ev.Forgeries++
	if err := reg.Verify(p, s); err == nil {
		d.ev.ForgedAccept++
		d.fail("D2", "a forged object was accepted (%s)", what)
	}
}

// runDrill is the whole procedure. Every key it makes is disabled and scheduled for deletion when it returns, whatever happened.
func runDrill(env *drillEnv) Evidence {
	t := env.t
	t.Helper()
	kind, digestKind := kindsFor(env.identity)
	ev := &Evidence{Schema: "noema.kms-drill.v1", Backend: env.backend, Label: env.label, RunAt: clock.System{}.Now().UTC(), Region: env.region, Identity: env.identity,
		From: fmt.Sprintf("%s.ed25519.%d", env.identity, env.version), To: fmt.Sprintf("%s.ed25519.%d", env.identity, env.version+1), RotationDays: int(env.policy.Interval / (24 * time.Hour)),
		D: map[string]string{"D1": "PASS", "D2": "PASS", "D3": "PASS", "D4": "PASS", "D5": "PASS", "D6": "PASS", "D7": "PASS"}, Result: "PASS", NotChecked: []string{}}
	d := &drill{env: env, ev: ev, kind: kind, clk: clock.NewManual(time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)), dir: t.TempDir(), count: map[string]int{}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var err error
	if d.pubr, err = rotation.NewDirPublisher(env.identity, d.dir, 2); err != nil {
		t.Fatal(err)
	}
	if d.rot, err = rotation.New(rotation.Config{Provisioner: env.admin, Publisher: d.pubr, Archive: d.pubr, Clock: d.clk, Policy: rotation.Policy{FreshSignIn: 5 * time.Minute}}); err != nil {
		t.Fatal(err)
	}
	op := func() rotation.Actor {
		return rotation.Actor{ID: "op_drill", MayRotate: true, SignedInAt: d.clk.Now().Add(-time.Minute)}
	}
	var refs []string
	// every key made is disabled and scheduled for deletion at the end, in any outcome (a disabled key is the only kind scheduled).
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer ccancel()
		for _, ref := range refs {
			if err := env.admin.DisableKey(cctx, ref); err != nil {
				t.Errorf("cleanup: a drill key could not be disabled: %v", err)
				continue
			}
			if err := env.admin.ScheduleDeletion(cctx, ref); err != nil {
				t.Errorf("cleanup: the deletion of a drill key could not be scheduled: %v", err)
			}
		}
	})
	pub := func(id string) (ed25519.PublicKey, bool) { p, err := d.pubr.PublicKey(id); return p, err == nil }

	p1, err := d.rot.Begin(ctx, op(), env.identity, env.version)
	if err != nil {
		t.Fatalf("first key: %v", err)
	}
	refs = append(refs, p1.ProviderRef)
	s1, err := d.open(ctx, env.version, p1.ProviderRef, p1.Public, pub)
	if err != nil {
		t.Fatalf("opening the first key: %v", err)
	}
	d.count[p1.ProviderRef]++ // the probe
	var oldObjs []sigverify.Signed
	for i := 0; i < 5; i++ {
		o := d.sign(ctx, s1, p1.ProviderRef, i, "before")
		oldObjs = append(oldObjs, o)
		d.valid(d.registry(2), sigverify.PurposeAuthorise, o, "before the rotation")
	}
	d.clk.Advance(time.Hour)
	p2, err := d.rot.Begin(ctx, op(), env.identity, env.version+1)
	if err != nil {
		t.Fatalf("begin rotation: %v", err)
	}
	refs = append(refs, p2.ProviderRef)
	s2, err := d.open(ctx, env.version+1, p2.ProviderRef, p2.Public, pub)
	if err != nil {
		t.Fatalf("opening the second key: %v", err)
	}
	d.count[p2.ProviderRef]++
	for i := 0; i < 5; i++ {
		o1, o2 := d.sign(ctx, s1, p1.ProviderRef, 100+i, "overlap-old"), d.sign(ctx, s2, p2.ProviderRef, 200+i, "overlap-new")
		oldObjs = append(oldObjs, o1)
		d.valid(d.registry(2), sigverify.PurposeAuthorise, o1, "overlap, key 1")
		d.valid(d.registry(2), sigverify.PurposeAuthorise, o2, "overlap, key 2")
	}

	// the rotation schedule on the service's own creation date: in force now, overdue one second past the interval.
	created, cerr := env.admin.Describe(ctx, p2.ProviderRef)
	if cerr != nil {
		t.Fatalf("describe: %v", cerr)
	}
	ev.D["SCHEDULE"] = "PASS"
	if awskms.RotationOverdue(created.Created, created.Created, env.policy.Interval) || !awskms.RotationOverdue(created.Created, created.Created.Add(env.policy.Interval+time.Second), env.policy.Interval) {
		d.fail("SCHEDULE", "the rotation-overdue rule is wrong at the creation date the service gave")
	}

	// D5: a key that is not published has no signer: Open refuses before any signing call.
	before := 0
	if env.serviceSignatures != nil {
		before = env.serviceSignatures(p2.ProviderRef)
	}
	_, unpubErr := d.open(ctx, env.version+1, p2.ProviderRef, p2.Public, func(string) (ed25519.PublicKey, bool) { return nil, false })
	if unpubErr == nil || !errors.Is(unpubErr, managedcustody.ErrCustody) {
		d.fail("D5", "an unpublished key was given a signer: %v", unpubErr)
	}
	if env.serviceSignatures != nil && env.serviceSignatures(p2.ProviderRef) != before {
		d.fail("D5", "a signature was made under an unpublished key")
	}

	// D6: under each failure nothing is signed under another key and nothing unsigned is accepted. A real service cannot be made to fail, so this is NOT CHECKED there.
	if env.injectFault != nil {
		fallback := 0
		for _, f := range []keyservicetest.Fault{keyservicetest.FaultSlow, keyservicetest.FaultDropConnection, keyservicetest.FaultThrottled, keyservicetest.FaultInternal, keyservicetest.FaultShortSignature,
			keyservicetest.FaultWrongKey, keyservicetest.FaultDisabled} {
			b := env.serviceSignatures(p1.ProviderRef) + env.serviceSignatures(p2.ProviderRef)
			env.injectFault(f)
			msg, _ := sigverify.SigningMessage(kind, d.canon(999, "fault"))
			for _, s := range []signer.Signer{s1, s2} {
				if sig, err := s.Sign(ctx, msg); err == nil || sig != "" {
					fallback++
				}
			}
			env.injectFault(keyservicetest.FaultNone)
			if env.serviceSignatures(p1.ProviderRef)+env.serviceSignatures(p2.ProviderRef) != b {
				fallback++
			}
		}
		if fallback != 0 {
			d.fail("D6", "fallback_signed=%d", fallback)
		}
		if err := d.registry(2).Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: kind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: "", Canon: d.canon(999, "fault")}); err == nil {
			d.fail("D6", "an unsigned object was accepted")
		}
	} else {
		ev.D["D6"] = "NOT CHECKED"
		ev.NotChecked = append(ev.NotChecked, "D6: a real service cannot be made to fail; the failures are run against the double")
	}

	// the measurements, on the key in force: latency of the signing call, the largest synthetic object in the digest form, the message at the limit and one byte over.
	var lat []time.Duration
	for i := 0; i < env.samples; i++ {
		msg, _ := sigverify.SigningMessage(kind, d.canon(10000+i, "latency"))
		started := clock.System{}.Now()
		if _, err := s2.Sign(ctx, msg); err != nil {
			d.fail("MEASURE", "a latency sample failed: %v", err)
			break
		}
		lat = append(lat, clock.System{}.Now().Sub(started))
		d.count[p2.ProviderRef]++
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	ev.Latency = Latency{Samples: len(lat), P50: percentile(lat, 0.50), P95: percentile(lat, 0.95), P99: percentile(lat, 0.99), Max: percentile(lat, 1)}
	big := append([]byte(`{"tenant_id":"`+drillTenant+`","pad":"`), bytes.Repeat([]byte("a"), env.large)...)
	big = append(big, []byte(`"}`)...)
	label := string(kind)
	dmsg := crypto.DigestSigningMessage(label, big)
	dsig, derr := s2.Sign(ctx, dmsg)
	if derr != nil {
		d.fail("SIZES", "the digest form of the large object was not signed: %v", derr)
	} else {
		d.count[p2.ProviderRef]++
		raw, _ := hex.DecodeString(dsig)
		sum := sha256.Sum256(big)
		if !ed25519.Verify(p2.Public, dmsg, raw) || !bytes.Equal(dmsg[len(dmsg)-32:], sum[:]) {
			d.fail("SIZES", "the digest signature does not verify under the pinned public key")
		}
		ev.Sizes.DigestVerifiedBy = "pinned public key"
		if digestKind != "" {
			if err := d.registry(2).Verify(sigverify.PurposeAuthorise, sigverify.Signed{Kind: digestKind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: dsig, Canon: big, At: d.clk.Now()}); err != nil {
				d.fail("SIZES", "the digest form does not verify through the verifier: %v", err)
			} else {
				ev.Sizes.DigestVerifiedBy = "pinned public key and the " + string(digestKind) + " verifier"
			}
		}
	}
	ev.Sizes.LargeObjectBytes, ev.Sizes.DigestMessageBytes = len(big), len(dmsg)
	limitMsg := bytes.Repeat([]byte("L"), env.maxMsg)
	if lsig, err := s2.Sign(ctx, limitMsg); err != nil {
		d.fail("SIZES", "a message at the limit was not signed: %v", err)
	} else {
		raw, _ := hex.DecodeString(lsig)
		d.count[p2.ProviderRef]++
		if !ed25519.Verify(p2.Public, limitMsg, raw) {
			d.fail("SIZES", "the signature of the message at the limit does not verify")
		}
		ev.Sizes.LimitMessageBytes = len(limitMsg)
	}
	_, over := s2.Sign(ctx, append(limitMsg, 'x'))
	ev.Sizes.OneOverRefusedLocal = signer.KindOf(over) == signer.FailureOversize
	if !ev.Sizes.OneOverRefusedLocal {
		d.fail("SIZES", "a message one byte over the limit was not refused before it was sent")
	}

	// retire key 1: archived, then disabled in the service. Old objects verify in replay; the retired key authorises nothing new and the service no longer signs with it (D3).
	d.clk.Advance(time.Hour)
	if err := d.rot.Retire(ctx, op(), s1.KeyID(), p1.Public, p1.ProviderRef); err != nil {
		t.Fatalf("retire: %v", err)
	}
	reg := d.registry(1)
	for _, o := range oldObjs {
		if err := reg.Verify(sigverify.PurposeReplay, o); err != nil {
			ev.ValidRejected++
			d.fail("D3", "an old-key object does not verify in replay: %v", err)
		} else {
			ev.ValidVerified++
		}
	}
	if err := reg.Verify(sigverify.PurposeAuthorise, oldObjs[0]); err == nil {
		d.fail("D3", "a retired key authorised an object")
	}
	if _, err := s1.Sign(ctx, []byte("after retirement")); signer.KindOf(err) != signer.FailureKeyDisabled {
		d.fail("D3", "the service still signed with the retired key, or gave another failure: %v", err)
	}
	d.valid(reg, sigverify.PurposeAuthorise, d.sign(ctx, s2, p2.ProviderRef, 300, "after"), "after the retirement, key 2")

	// D2: forgeries.
	canon := d.canon(500, "forge")
	msg, _ := sigverify.SigningMessage(kind, canon)
	_, randPriv, _ := ed25519.GenerateKey(rand.Reader)
	other := hex.EncodeToString(ed25519.Sign(randPriv, msg))
	d.forged(reg, sigverify.PurposeAuthorise, sigverify.Signed{Kind: kind, Tenant: drillTenant, KeyID: s2.KeyID(), Value: other, Canon: canon}, "a) a random key")
	d.forged(reg, sigverify.PurposeAuthorise, oldObjs[1], "b) a retired key's signature for authorisation")
	if env.otherPrincipal != nil {
		if os, err := env.otherPrincipal(s2.KeyID(), p2.ProviderRef, p2.Public); err == nil {
			if _, err := os.Sign(ctx, msg); signer.KindOf(err) != signer.FailureDenied {
				d.fail("D2", "another power's principal signed under this identity's key (err=%v)", err)
			}
		}
	} else {
		ev.NotChecked = append(ev.NotChecked, "D2c: no second principal was provided")
	}
	d.forged(reg, sigverify.PurposeAuthorise, sigverify.Signed{Kind: kind, Tenant: drillTenant, KeyID: env.identity + ".ed25519.999", Value: other, Canon: canon}, "d) a key ID the verifier does not hold")
	good := d.sign(ctx, s2, p2.ProviderRef, 501, "tamper")
	tampered := good
	tampered.Canon = d.canon(502, "tamper")
	d.forged(reg, sigverify.PurposeAuthorise, tampered, "e) a tampered body")
	wrongTenant := good
	wrongTenant.Tenant = "ten_other"
	d.forged(reg, sigverify.PurposeAuthorise, wrongTenant, "f) another tenant's expectation")

	// D4: revoke key 1 with compromised_since; the boundary.
	since := d.clk.Now().Add(-30 * time.Minute)
	if err := d.rot.Revoke(ctx, op(), s1.KeyID(), p1.Public, p1.ProviderRef, since); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	reg = d.registry(1)
	b, at, af, nt := oldObjs[0], oldObjs[0], oldObjs[0], oldObjs[0]
	b.At, at.At, af.At, nt.At = since.Add(-time.Millisecond), since, since.Add(time.Millisecond), time.Time{}
	if err := reg.Verify(sigverify.PurposeReplay, b); err != nil {
		ev.ValidRejected++
		d.fail("D4", "an object before compromised_since was refused: %v", err)
	} else {
		ev.ValidVerified++
	}
	for name, o := range map[string]sigverify.Signed{"at": at, "after": af, "no_time": nt} {
		ev.Forgeries++
		if err := reg.Verify(sigverify.PurposeReplay, o); err == nil {
			ev.ForgedAccept++
			d.fail("D4", "%s compromised_since a revoked key's object was accepted", name)
		}
	}

	// D7: the service's count of signatures per key equals what the drill signed per key. A real service's count is its log, which this procedure does not read.
	if env.serviceSignatures != nil {
		for _, ref := range []string{p1.ProviderRef, p2.ProviderRef} {
			if got, want := env.serviceSignatures(ref), d.count[ref]; got != want {
				d.fail("D7", "the service signed %d under a key, the drill recorded %d", got, want)
			}
		}
	} else {
		ev.D["D7"] = "NOT CHECKED"
		ev.NotChecked = append(ev.NotChecked, fmt.Sprintf("D7: the drill made %d signing calls (%d under the first key, %d under the second); the service's own log (CloudTrail) is not read by this procedure and must be compared by the operator",
			d.count[p1.ProviderRef]+d.count[p2.ProviderRef], d.count[p1.ProviderRef], d.count[p2.ProviderRef]))
	}
	if ev.ValidRejected != 0 || ev.ForgedAccept != 0 {
		d.fail("D1", "valid_rejected=%d forged_accepted=%d", ev.ValidRejected, ev.ForgedAccept)
	}
	for _, v := range ev.D {
		if v == "FAIL" {
			ev.Result = "FAIL"
		}
	}
	sort.Strings(ev.NotChecked)
	return *ev
}

// writeEvidence writes the evidence record and returns its text, after checking that it holds none of the secrets given.
func writeEvidence(t *testing.T, path string, ev Evidence, secrets ...string) []byte {
	t.Helper()
	b, err := json.MarshalIndent(ev, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := EvidenceIsClean(b, secrets...); err != nil {
		t.Fatalf("the evidence was not written: %v", err)
	}
	if path != "" {
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// EvidenceIsClean refuses an evidence record that holds a given secret, an ARN, an access key ID shape, a session token member or a long hex string (a key, a signature or a seed).
func EvidenceIsClean(b []byte, secrets ...string) error {
	s := string(b)
	for _, sec := range secrets {
		if sec != "" && strings.Contains(s, sec) {
			return errors.New("it holds a secret")
		}
	}
	for _, bad := range []string{"arn:", "AKIA", "ASIA", "session_token", "secret_access_key", "access_key_id", "BEGIN "} {
		if strings.Contains(s, bad) {
			return errors.New("it holds " + bad)
		}
	}
	run := 0
	for _, c := range s {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') {
			run++
			if run >= 40 {
				return errors.New("it holds a long hex string")
			}
		} else {
			run = 0
		}
	}
	return nil
}

// doubleEnv runs the drill against the in-process double.
func doubleEnv(t *testing.T) (*drillEnv, *keyservicetest.Service) {
	t.Helper()
	svc := keyservicetest.New(t, "drill")
	rid, rsecret := svc.RotationPrincipal("rotation")
	clk := clock.System{}
	ms := managed.Settings{Label: "SYNTHETIC", CallTimeout: 200 * time.Millisecond, Attempts: 2, Backoff: time.Millisecond, MaxMessageBytes: keyservicetest.MessageLimit, CredentialMaxAge: time.Hour}
	adm, err := awskms.NewAdmin(awskms.AdminConfig{Region: "eu-west-1", Endpoint: svc.URL(), Managed: ms, DeletionWindowDays: 7, Creds: creds{id: rid, secret: rsecret}, Clock: clk, HTTP: svc.Client()})
	if err != nil {
		t.Fatal(err)
	}
	sid, ssecret := svc.AccessKeyID(), svc.SecretAccessKey() // the default principal may sign every key; the cross-principal check below uses a restricted one
	env := &drillEnv{t: t, backend: "synthetic-double", label: "SYNTHETIC", region: "eu-west-1", identity: "trust", version: 1, admin: adm, samples: 20, large: 1 << 20, maxMsg: keyservicetest.MessageLimit,
		policy: awskms.RotationPolicy{Label: "SYNTHETIC", Interval: 45 * 24 * time.Hour, Source: "test value"}}
	env.cfg = func(keyID, ref string, pub ed25519.PublicKey) managed.Config {
		return managed.Config{KeyID: keyID, ProviderKey: ref, Public: pub, Region: "eu-west-1", Settings: ms, Creds: creds{id: sid, secret: ssecret}, Clock: clk, HTTP: svc.Client()}
	}
	env.build = func(c managed.Config) (*managed.Signer, error) { return managed.NewForTest(c, svc.URL()) }
	env.serviceSignatures = svc.Signatures
	env.injectFault = svc.SetFault
	oid, osecret := svc.Principal("other", "<no-key>")
	env.otherPrincipal = func(keyID, ref string, pub ed25519.PublicKey) (signer.Signer, error) {
		c := env.cfg(keyID, ref, pub)
		c.Creds = creds{id: oid, secret: osecret}
		return managed.NewForTest(c, svc.URL())
	}
	return env, svc
}

// The drill against the double. It is NOT a real provider's: the evidence says backend synthetic-double.
func TestTheKMSDrillAgainstTheDouble(t *testing.T) {
	env, svc := doubleEnv(t)
	t.Cleanup(func() { // registered first, so it runs after the drill's own cleanup
		for _, ref := range svc.KeyRefs() {
			if svc.KeyState(ref) != "PendingDeletion" {
				t.Errorf("a drill key was left in state %s", svc.KeyState(ref))
			}
		}
	})
	ev := runDrill(env)
	out := writeEvidence(t, "", ev, svc.SecretAccessKey())
	t.Logf("KMS DRILL backend=%s provider=NOT RUN (no real provider was called)\n%s", ev.Backend, out)
	if ev.Result != "PASS" || ev.D["D6"] != "PASS" || ev.D["D7"] != "PASS" || ev.Latency.Samples != env.samples || ev.Forgeries == 0 || ev.ValidVerified == 0 {
		t.Fatalf("the drill: %+v", ev)
	}
	if ev.Sizes.DigestMessageBytes >= keyservicetest.MessageLimit || ev.Sizes.LargeObjectBytes <= keyservicetest.MessageLimit || !ev.Sizes.OneOverRefusedLocal {
		t.Fatalf("sizes %+v", ev.Sizes)
	}
}

// An evidence record with a secret, an ARN or a long hex string is refused.
func TestEvidenceWithASecretIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"the secret":       `{"x":"S3CRET-VALUE"}`,
		"an arn":           `{"x":"arn:aws:kms:eu-west-1:SYNTHETIC-ACCOUNT:key/abc"}`,
		"an access key id": `{"x":"ASIAEXAMPLE"}`,
		"a token member":   `{"session_token":"x"}`,
		"a long hex":       `{"x":"` + strings.Repeat("ab", 20) + `"}`,
	} {
		if err := EvidenceIsClean([]byte(doc), "S3CRET-VALUE"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := EvidenceIsClean([]byte(`{"backend":"aws-kms","identity":"trust","from":"trust.ed25519.7","p50_ms":12.5}`), "S3CRET-VALUE"); err != nil {
		t.Errorf("clean evidence refused: %v", err)
	}
}

func TestPercentilesAreNearestRank(t *testing.T) {
	var d []time.Duration
	for i := 1; i <= 100; i++ {
		d = append(d, time.Duration(i)*time.Millisecond)
	}
	if percentile(d, 0.50) != 50 || percentile(d, 0.95) != 95 || percentile(d, 0.99) != 99 || percentile(d, 1) != 100 || percentile(nil, 0.5) != 0 {
		t.Fatalf("p50=%v p95=%v p99=%v max=%v", percentile(d, 0.50), percentile(d, 0.95), percentile(d, 0.99), percentile(d, 1))
	}
}
