package anchorcorrect_test

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; REQ-SEC-001, REQ-SEC-004; INV-11, INV-12): the operator's backend action that appends a correction anchor. The tenant is the operator's, never the
// request's; a step-up session and the permission are required; the wrong anchor must exist; the correction is signed with the Record key, RECORDED FIRST, then stored; nothing is deleted. The
// console, the token verifier and the Record event's adapter are not built (the event type awaits a ruling): the seams are test doubles. Every value is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
)

const (
	tenant   = "ten_Aaaa1111"
	wrongVer = "3sL4kTh-Abcd.EfGh"
	reason   = "The head was written for another run by mistake."
)

var wrongKey = anchor.TenantPrefix(tenant) + "00000000000000000042-SCHEDULED.json"

func tctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

// ring is a SYNTHETIC core-record ring on disk, as the deploy step writes it.
func ring(t *testing.T) *signing.Ring {
	t.Helper()
	dir := t.TempDir()
	sum := sha256.Sum256([]byte("SYNTHETIC anchorcorrect core-record " + t.Name()))
	if err := os.WriteFile(filepath.Join(dir, "core-record.ed25519.1.key"), []byte(hex.EncodeToString(sum[:])+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	r, err := signing.LoadRing("core-record", dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type log struct{ steps []string }

type fakeRecorder struct {
	log   *log
	err   error
	calls []anchorcorrect.Actor
	docs  []anchor.Correction
}

func (f *fakeRecorder) RecordCorrection(_ context.Context, a anchorcorrect.Actor, c anchor.Correction) error {
	f.log.steps = append(f.log.steps, "record")
	f.calls = append(f.calls, a)
	f.docs = append(f.docs, c)
	return f.err
}

type fakeStore struct {
	log     *log
	putErr  error
	objects map[string][]byte
	puts    []string
}

func (f *fakeStore) Put(_ context.Context, key string, body []byte) (anchor.Receipt, error) {
	f.log.steps = append(f.log.steps, "put")
	f.puts = append(f.puts, key)
	if f.putErr != nil {
		return anchor.Receipt{}, f.putErr
	}
	f.objects[key] = append([]byte(nil), body...)
	return anchor.Receipt{VersionID: "cv1"}, nil
}

func (f *fakeStore) List(context.Context, string) ([]anchor.Version, error) { return nil, nil }

func (f *fakeStore) Get(_ context.Context, key, version string) ([]byte, error) {
	if key == wrongKey && version == wrongVer {
		return []byte("the wrong anchor"), nil
	}
	return nil, errors.New("no such version")
}

type rig struct {
	c   anchorcorrect.Corrector
	rec *fakeRecorder
	st  *fakeStore
	lg  *log
	r   *signing.Ring
}

func newRig(t *testing.T) *rig {
	t.Helper()
	lg := &log{}
	r := &rig{lg: lg, rec: &fakeRecorder{log: lg}, st: &fakeStore{log: lg, objects: map[string][]byte{}}, r: ring(t)}
	r.c = anchorcorrect.Corrector{Signer: r.r, Recorder: r.rec, Reader: r.st, Store: r.st, Clock: clock.NewManual(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))}
	return r
}

func operator() anchorcorrect.Actor {
	return anchorcorrect.Actor{PrincipalID: "usr_op1", TenantID: tenant, Permissions: []string{anchorcorrect.PermissionCorrect}, Assurance: anchorcorrect.AssuranceStepUp}
}

func request() anchorcorrect.Request {
	return anchorcorrect.Request{WrongKey: wrongKey, WrongVersionID: wrongVer, Reason: reason}
}

// The whole action: the document is the one the verifier will accept: it names the wrong anchor, carries the reason and the time, is signed with the Record key under its own tag, is recorded
// before it is stored, and is stored under its own key in the tenant's prefix.
func TestACorrectionIsSignedWithTheRecordKeyRecordedFirstAndThenStored(t *testing.T) {
	r := newRig(t)
	res, err := r.c.Correct(tctx(t), operator(), request())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.lg.steps, ",") != "record,put" {
		t.Fatalf("steps %v: the Record comes first", r.lg.steps)
	}
	d := res.Document
	if d.TenantID != tenant || d.WrongKey != wrongKey || d.WrongVersionID != wrongVer || d.Reason != reason || d.CorrectedAt != "2026-12-26T10:00:00Z" || d.KeyID != "core-record.ed25519.1" {
		t.Fatalf("document %+v", d)
	}
	if res.Key != d.Key() || res.VersionID != "cv1" || len(r.st.puts) != 1 || r.st.puts[0] != d.Key() {
		t.Fatalf("result %+v, puts %v", res, r.st.puts)
	}
	stored, err := anchor.ParseCorrection(r.st.objects[d.Key()])
	if err != nil || stored != d {
		t.Fatalf("stored %v (%v), want the returned document in its canonical form", stored, err)
	}
	sb, err := d.SigningBytes()
	if err != nil || !signing.Verify(r.r.PublicKeys()[d.KeyID], signing.AnchorCorrectionTag, sb, d.Sig) {
		t.Fatalf("the signature does not verify under the correction tag with the Record key (%v)", err)
	}
	for _, other := range []signing.Tag{signing.RecordEventTag, signing.RecordEventV6Tag, signing.ReceiptTag, signing.OutcomeVerdictTag} {
		if signing.Verify(r.r.PublicKeys()[d.KeyID], other, sb, d.Sig) {
			t.Fatalf("the signature verifies under %q: no domain separation", other)
		}
	}
	if len(r.rec.docs) != 1 || r.rec.docs[0] != d || r.rec.calls[0].PrincipalID != "usr_op1" {
		t.Fatalf("recorded %+v by %+v", r.rec.docs, r.rec.calls)
	}
}

// REQ-SEC-001: the permission and a fresh step-up are both required; neither alone is enough; nothing is recorded or stored on a refusal.
func TestWithoutThePermissionOrTheStepUpNothingHappens(t *testing.T) {
	cases := map[string]struct {
		mutate func(*anchorcorrect.Actor)
		want   error
	}{
		"no permission":              {func(a *anchorcorrect.Actor) { a.Permissions = nil }, anchorcorrect.ErrNotAuthorised},
		"another permission":         {func(a *anchorcorrect.Actor) { a.Permissions = []string{"mode.change"} }, anchorcorrect.ErrNotAuthorised},
		"a near permission":          {func(a *anchorcorrect.Actor) { a.Permissions = []string{"anchor.correct.x", "anchor.corre"} }, anchorcorrect.ErrNotAuthorised},
		"a session-strength login":   {func(a *anchorcorrect.Actor) { a.Assurance = "SESSION" }, anchorcorrect.ErrNotStepUp},
		"no assurance":               {func(a *anchorcorrect.Actor) { a.Assurance = "" }, anchorcorrect.ErrNotStepUp},
		"a lower-case step-up":       {func(a *anchorcorrect.Actor) { a.Assurance = "step_up" }, anchorcorrect.ErrNotStepUp},
		"no principal":               {func(a *anchorcorrect.Actor) { a.PrincipalID = "" }, anchorcorrect.ErrNotAuthorised},
		"no tenant":                  {func(a *anchorcorrect.Actor) { a.TenantID = "" }, anchorcorrect.ErrNotAuthorised},
		"a tenant that is not an ID": {func(a *anchorcorrect.Actor) { a.TenantID = "tenant" }, anchorcorrect.ErrNotAuthorised},
	}
	for name, c := range cases {
		r := newRig(t)
		a := operator()
		c.mutate(&a)
		if _, err := r.c.Correct(tctx(t), a, request()); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", name, err, c.want)
		}
		if len(r.lg.steps) != 0 {
			t.Errorf("%s: steps %v after a refusal", name, r.lg.steps)
		}
	}
}

// INV-12: the tenant is the operator's. A request cannot name another tenant's anchor: a key under another tenant's prefix is refused, and the correction is written under the actor's own prefix.
func TestTheTenantIsTheOperatorsAndAnotherTenantsAnchorIsRefused(t *testing.T) {
	r := newRig(t)
	req := request()
	req.WrongKey = anchor.TenantPrefix("ten_Bbbb2222") + "00000000000000000042-SCHEDULED.json"
	if _, err := r.c.Correct(tctx(t), operator(), req); !errors.Is(err, anchorcorrect.ErrRequest) || len(r.lg.steps) != 0 {
		t.Fatalf("err %v, steps %v", err, r.lg.steps)
	}
	if _, err := r.c.Correct(tctx(t), operator(), request()); err != nil || !strings.HasPrefix(r.st.puts[0], anchor.TenantPrefix(tenant)) {
		t.Fatalf("err %v puts %v", err, r.st.puts)
	}
}

// A request that is not valid is refused before anything is recorded: a reason with a long digit run (the Record's digit-run rule), an empty or over-long reason, a bad version id, a key that
// climbs out of the prefix.
func TestARequestThatIsNotValidIsRefusedBeforeAnythingIsRecorded(t *testing.T) {
	cases := map[string]func(*anchorcorrect.Request){
		"a digit run in the reason": func(q *anchorcorrect.Request) { q.Reason = "Account 4111111111111111 was in the head." },
		"no reason":                 func(q *anchorcorrect.Request) { q.Reason = "" },
		"a reason too long":         func(q *anchorcorrect.Request) { q.Reason = strings.Repeat("a", 501) },
		"a control character":       func(q *anchorcorrect.Request) { q.Reason = "one\x07two" },
		"no version id":             func(q *anchorcorrect.Request) { q.WrongVersionID = "" },
		"a version id with a slash": func(q *anchorcorrect.Request) { q.WrongVersionID = "a/b" },
		"a key that climbs":         func(q *anchorcorrect.Request) { q.WrongKey = anchor.TenantPrefix(tenant) + "../x.json" },
		"a key outside anchors":     func(q *anchorcorrect.Request) { q.WrongKey = "other/" + q.WrongKey },
	}
	for name, mutate := range cases {
		r := newRig(t)
		q := request()
		mutate(&q)
		if _, err := r.c.Correct(tctx(t), operator(), q); !errors.Is(err, anchorcorrect.ErrRequest) || len(r.lg.steps) != 0 {
			t.Errorf("%s: err %v, steps %v", name, err, r.lg.steps)
		}
	}
	r := newRig(t)
	q := request()
	q.Reason = "Four digits 1234 are fine."
	if _, err := r.c.Correct(tctx(t), operator(), q); err != nil {
		t.Fatalf("a short digit run in the reason was refused: %v", err)
	}
}

// A typo is not a correction: the wrong anchor must be in the store, by key and version id.
func TestACorrectionOfAnAnchorThatIsNotInTheStoreIsRefused(t *testing.T) {
	r := newRig(t)
	q := request()
	q.WrongVersionID = "no-such-version"
	if _, err := r.c.Correct(tctx(t), operator(), q); !errors.Is(err, anchorcorrect.ErrNoSuchAnchor) || len(r.lg.steps) != 0 {
		t.Fatalf("err %v, steps %v", err, r.lg.steps)
	}
}

// PERD 32.4: if the Record cannot take the event nothing is stored.
func TestWhenTheRecordRefusesTheEventNothingIsStored(t *testing.T) {
	r := newRig(t)
	r.rec.err = errors.New("the Record is not available")
	_, err := r.c.Correct(tctx(t), operator(), request())
	if !errors.Is(err, anchorcorrect.ErrNotRecorded) || len(r.st.puts) != 0 || len(r.st.objects) != 0 {
		t.Fatalf("err %v, puts %v", err, r.st.puts)
	}
}

// A store that fails after the Record took the event: the error says so, and a second call is safe (the same key, a new version; nothing is overwritten or deleted).
func TestWhenTheStoreFailsAfterTheRecordTheErrorSaysSoAndARetryIsSafe(t *testing.T) {
	r := newRig(t)
	r.st.putErr = errors.New("store down")
	if _, err := r.c.Correct(tctx(t), operator(), request()); !errors.Is(err, anchorcorrect.ErrNotStored) || len(r.rec.docs) != 1 {
		t.Fatalf("err %v, recorded %d", err, len(r.rec.docs))
	}
	if strings.Contains(r.lg.steps[len(r.lg.steps)-1], "delete") || len(r.st.objects) != 0 {
		t.Fatalf("steps %v objects %d", r.lg.steps, len(r.st.objects))
	}
	r.st.putErr = nil
	res, err := r.c.Correct(tctx(t), operator(), request())
	if err != nil || res.Key != r.rec.docs[0].Key() || len(r.rec.docs) != 2 {
		t.Fatalf("the retry: %+v, %v, recorded %d", res, err, len(r.rec.docs))
	}
}

// A signer that fails (no key, or a key that is not the Record key) stores and records nothing.
func TestAFailingSignerRecordsAndStoresNothing(t *testing.T) {
	r := newRig(t)
	r.c.Signer = failingSigner{r.r}
	if _, err := r.c.Correct(tctx(t), operator(), request()); err == nil || len(r.lg.steps) != 0 {
		t.Fatalf("err %v, steps %v", err, r.lg.steps)
	}
	r2 := newRig(t)
	r2.c.Signer = wrongIdentity{r2.r}
	if _, err := r2.c.Correct(tctx(t), operator(), request()); err == nil || len(r2.lg.steps) != 0 {
		t.Fatalf("a key of another identity signed a correction: err %v, steps %v", err, r2.lg.steps)
	}
}

// failingSigner names the Record key and then fails to sign.
type failingSigner struct{ *signing.Ring }

func (failingSigner) SignJCS(context.Context, signing.Tag, []byte) (signing.Signed, error) {
	return signing.Signed{}, errors.New("no key")
}

// wrongIdentity answers with a key ID of another identity.
type wrongIdentity struct{ *signing.Ring }

func (w wrongIdentity) SignJCS(ctx context.Context, tag signing.Tag, jcs []byte) (signing.Signed, error) {
	s, err := w.Ring.SignJCS(ctx, tag, jcs)
	s.KeyID = strings.Replace(s.KeyID, "core-record", "core-trust", 1)
	return s, err
}
