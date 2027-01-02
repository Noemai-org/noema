package main

// REC-07 (REQ-AUD-007, REQ-SEC-001, REQ-SEC-004; INV-11, INV-12, INV-17, INV-21; A2241, A2301 to A2306; the 27 Dec ruling): a person corrects a wrong anchor end to end behind the route: the real token verifier, the
// real corrector, the real Record writer over a real PostgreSQL with every migration, and a store that only remembers what it was given. The Record comes first, the token is spent in the same transaction as the
// event, and the kill switch is never touched. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const cVer, cReason = "3sL4kTh-Abcd.EfGh", "The head was written for another run by mistake."

var cKey = anchor.TenantPrefix(mTenantA) + "00000000000000000042-SCHEDULED.json"

// cStore remembers the anchors it holds and the corrections it was given. onPut runs before a put is kept: the test asks the database from there, so it sees what the Record held at that moment.
type cStore struct {
	mu     sync.Mutex
	holds  map[string]bool
	puts   map[string][]byte
	onPut  func()
	putErr error
}

func (s *cStore) List(context.Context, string) ([]anchor.Version, error) { return nil, nil }

func (s *cStore) Get(_ context.Context, key, version string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.holds[key+"\x00"+version] {
		return []byte("the wrong anchor"), nil
	}
	return nil, errors.New("no such version")
}

func (s *cStore) Put(_ context.Context, key string, body []byte) (anchor.Receipt, error) {
	if s.onPut != nil {
		s.onPut()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.putErr != nil {
		return anchor.Receipt{}, s.putErr
	}
	s.puts[key] = append([]byte(nil), body...)
	return anchor.Receipt{VersionID: "cv1"}, nil
}

func (s *cStore) stored() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.puts) }

type correctWorld struct {
	*mWorld
	c     *anchorCorrector
	store *cStore
	ids   *failIDs
}

func coreRecordRing(t *testing.T) *signing.Ring {
	t.Helper()
	dir := t.TempDir()
	sum := sha256.Sum256([]byte("SYNTHETIC ops core-record " + t.Name()))
	if err := os.WriteFile(filepath.Join(dir, "core-record.ed25519.1.key"), []byte(hex.EncodeToString(sum[:])+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	r, err := signing.LoadRing("core-record", dir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func newCorrectWorld(t *testing.T, pol operator.Policy) *correctWorld {
	t.Helper()
	m := newModeWorld(t, pol)
	w := &correctWorld{mWorld: m, store: &cStore{holds: map[string]bool{cKey + "\x00" + cVer: true}, puts: map[string][]byte{}}, ids: &failIDs{IDSource: ids.New(m.clk, nil)}}
	gen := ids.New(m.clk, nil)
	writer := anchorcorrect.RecordWriter{Logins: bLogins{m}, Appender: &chain.Appender{Clock: m.clk, IDs: w.ids, Signers: m.changer.store.Appender.Signers},
		CorrelationID: func() (string, error) { return gen.ID("corr") }, Timeout: 5 * time.Second}
	w.c = &anchorCorrector{verifier: m.changer.verifier, corrector: anchorcorrect.Corrector{Signer: coreRecordRing(t), Reader: w.store, Store: w.store, Clock: m.clk},
		recorder: anchorcorrect.PersonRecorder{Writer: writer, Clock: m.clk}, timeout: 10 * time.Second}
	return w
}

// correctToken mints a token to correct the anchor with the reason; mutate changes the claims.
func (w *correctWorld) correctToken(tenant, key, ver, reason string, mutate func(map[string]any)) string {
	w.t.Helper()
	h, err := operator.CorrectActionHash(tenant, key, ver, reason)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.token(tenant, mReq(0, true, "ASSISTED"), func(c map[string]any) {
		c["action_hash"], c["permissions"] = h, []string{"anchor.correct"}
		if mutate != nil {
			mutate(c)
		}
	})
}

func (w *correctWorld) correct(tenant, tok string) (opslistener.AnchorCorrectionResult, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.c.Correct(ctx, tenant, tok, opslistener.AnchorCorrection{WrongKey: cKey, WrongVersionID: cVer, Reason: cReason})
}

// want holds how many corrections are on the Record, how many tokens are spent, how many corrections the store holds and how many KILL_SWITCH_CLEARED events there are.
func (w *correctWorld) want(why string, events, spent, stored int) {
	w.t.Helper()
	const kind = `SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT' AND body->>'kind' = $1`
	got := [4]int{w.count(kind, "ANCHOR_CORRECTED"), w.count(`SELECT count(*) FROM operator_token_spent`), w.store.stored(), w.count(kind, "KILL_SWITCH_CLEARED")}
	if got != [4]int{events, spent, stored, 0} {
		w.t.Errorf("%s: events, spent, stored, kill-switch clears = %v; want %v", why, got, [4]int{events, spent, stored, 0})
	}
}

func TestAnAuthorisedPersonCorrectsAnAnchorAndTheRecordHoldsItBeforeTheStoreDoes(t *testing.T) {
	w := newCorrectWorld(t, mPolicy)
	var atPut [2]int
	w.store.onPut = func() { // the Record first (PERD 32.4): at the moment of the put the event is committed and the token is spent
		atPut = [2]int{w.count(`SELECT count(*) FROM record_event WHERE body->>'kind' = 'ANCHOR_CORRECTED'`), w.count(`SELECT count(*) FROM operator_token_spent`)}
	}
	res, err := w.correct(mTenantA, w.correctToken(mTenantA, cKey, cVer, cReason, nil))
	if err != nil || res.Key == "" || res.VersionID != "cv1" {
		t.Fatalf("%+v %v", res, err)
	}
	if atPut != [2]int{1, 1} {
		t.Fatalf("at the put the Record held %d events and %d spent tokens, want 1 and 1: the store was written before the Record", atPut[0], atPut[1])
	}
	w.want("after the correction", 1, 1, 1)
	var by, actor string
	if err := w.admin.QueryRow(context.Background(), `SELECT written_by, actor FROM record_event WHERE body->>'kind' = 'ANCHOR_CORRECTED'`).Scan(&by, &actor); err != nil || by != "admin" || actor != "admin:op_synthetic_1" {
		t.Fatalf("event written by %q, actor %q (%v): want admin and admin:op_synthetic_1", by, actor, err)
	}
	var spentBy string
	if err := w.admin.QueryRow(context.Background(), `SELECT spent_by FROM operator_token_spent`).Scan(&spentBy); err != nil || spentBy != "operator:op_synthetic_1" {
		t.Fatalf("token spent by %q (%v)", spentBy, err)
	}
	held, err := verify.RecordEvidence{DB: w.admin}.Holds(context.Background(), mTenantA, anchor.FoundCorrection{Key: res.Key})
	if err != nil || !held {
		t.Fatalf("the verifier's evidence for this correction: %v %v, want true: the writer and the reader must agree", held, err)
	}
}

func TestAReplayedTokenCorrectsNothingTwice(t *testing.T) { // INV-17
	w := newCorrectWorld(t, mPolicy)
	tok := w.correctToken(mTenantA, cKey, cVer, cReason, nil)
	if _, err := w.correct(mTenantA, tok); err != nil {
		t.Fatal(err)
	}
	_, err := w.correct(mTenantA, tok)
	refusedWith(t, err, modes.CodeTokenReplayed)
	w.want("after the replay", 1, 1, 1)
}

// Only a person with the permission and a fresh sign-in corrects; a token that is not for this correction is nobody. Nothing is recorded, spent or stored for any of them.
func TestWhoMayNotCorrectChangesNothing(t *testing.T) {
	w := newCorrectWorld(t, mPolicy)
	perms := func(p ...string) func(map[string]any) { return func(c map[string]any) { c["permissions"] = p } }
	for name, c := range map[string]struct {
		tok  string
		is   error
		code modes.Code
	}{
		"no permission":            {w.correctToken(mTenantA, cKey, cVer, cReason, perms()), nil, modes.CodeNotPermitted},
		"another permission":       {w.correctToken(mTenantA, cKey, cVer, cReason, perms("brake.clear", "handoff.open")), nil, modes.CodeNotPermitted},
		"a weak factor":            {w.correctToken(mTenantA, cKey, cVer, cReason, func(c map[string]any) { c["amr"] = []string{"pwd"} }), nil, modes.CodeStepUpRequired},
		"an old sign-in":           {w.correctToken(mTenantA, cKey, cVer, cReason, func(c map[string]any) { c["auth_time"] = mEpoch.Add(-mPolicy.MaxAge - time.Second).Unix() }), nil, modes.CodeStepUpRequired},
		"another reason":           {w.correctToken(mTenantA, cKey, cVer, cReason+" ", nil), operator.ErrNotForThisRequest, ""},
		"another version":          {w.correctToken(mTenantA, cKey, cVer+"x", cReason, nil), operator.ErrNotForThisRequest, ""},
		"another key":              {w.correctToken(mTenantA, cKey+"x", cVer, cReason, nil), operator.ErrNotForThisRequest, ""},
		"another tenant's token":   {w.correctToken(mTenantB, cKey, cVer, cReason, nil), operator.ErrNotForThisRequest, ""},
		"a token to change a mode": {w.token(mTenantA, mReq(0, true, "ASSISTED"), nil), operator.ErrNotForThisRequest, ""},
		"an approver's token":      {w.correctToken(mTenantA, cKey, cVer, cReason, func(c map[string]any) { c["aud"] = "approver" }), operator.ErrInvalid, ""},
		"an expired token": {w.correctToken(mTenantA, cKey, cVer, cReason, func(c map[string]any) {
			c["exp"], c["iat"] = mEpoch.Add(-time.Hour).Unix(), mEpoch.Add(-2*time.Hour).Unix()
		}), operator.ErrInvalid, ""},
		"no token":    {"", operator.ErrInvalid, ""},
		"not a token": {"a.b.c", operator.ErrInvalid, ""},
	} {
		_, err := w.correct(mTenantA, c.tok)
		switch {
		case c.is != nil && !errors.Is(err, c.is):
			t.Errorf("%s: %v, want %v", name, err, c.is)
		case c.code != "":
			refusedWith(t, err, c.code)
		}
		if err == nil {
			t.Errorf("%s: corrected", name)
		}
		w.want(name, 0, 0, 0)
	}
}

func TestWithNoStepUpPolicyNobodyCorrects(t *testing.T) { // AGENT-16: the policy is the Founders' data and has no default
	w := newCorrectWorld(t, operator.Policy{})
	_, err := w.correct(mTenantA, w.correctToken(mTenantA, cKey, cVer, cReason, nil))
	refusedWith(t, err, modes.CodeStepUpRequired)
	w.want("with no policy", 0, 0, 0)
}

func TestACorrectionOfAnAnchorThatIsNotThereOrIsNotTheTenantsSpendsNothing(t *testing.T) {
	w := newCorrectWorld(t, mPolicy)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for name, c := range map[string]struct {
		key, ver string
		is       error
	}{
		"not in the store":        {cKey, "no-such-version-0", opslistener.ErrCorrectionNoAnchor},
		"another tenant's anchor": {anchor.TenantPrefix(mTenantB) + "00000000000000000042-SCHEDULED.json", cVer, opslistener.ErrCorrectionRequest},
		"a key with a traversal":  {anchor.TenantPrefix(mTenantA) + "../" + "00000000000000000042-SCHEDULED.json", cVer, opslistener.ErrCorrectionRequest},
	} {
		tok := w.correctToken(mTenantA, c.key, c.ver, cReason, nil)
		_, err := w.c.Correct(ctx, mTenantA, tok, opslistener.AnchorCorrection{WrongKey: c.key, WrongVersionID: c.ver, Reason: cReason})
		if !errors.Is(err, c.is) {
			t.Errorf("%s: %v, want %v", name, err, c.is)
		}
		w.want(name, 0, 0, 0)
	}
}

func TestACorrectionTheRecordRefusedStoresNothingAndLeavesTheTokenUsable(t *testing.T) { // EC-E16: the Record first
	w := newCorrectWorld(t, mPolicy)
	tok := w.correctToken(mTenantA, cKey, cVer, cReason, nil)
	w.ids.fail = true
	if _, err := w.correct(mTenantA, tok); err == nil {
		t.Fatal("corrected with no event")
	} else if errors.Is(err, opslistener.ErrCorrectionNotStored) {
		t.Fatalf("%v: nothing was recorded, so this is not the recorded-and-not-stored answer", err)
	}
	w.want("after the failure", 0, 0, 0)
	w.ids.fail = false
	if _, err := w.correct(mTenantA, tok); err != nil {
		t.Fatal(err)
	}
	w.want("after the retry", 1, 1, 1)
}

func TestACorrectionTheStoreRefusedAfterTheRecordTookItSaysSoAndKeepsTheEvent(t *testing.T) {
	w := newCorrectWorld(t, mPolicy)
	tok := w.correctToken(mTenantA, cKey, cVer, cReason, nil)
	w.store.putErr = errors.New("synthetic: the store is down")
	if _, err := w.correct(mTenantA, tok); !errors.Is(err, opslistener.ErrCorrectionNotStored) {
		t.Fatalf("%v, want ErrCorrectionNotStored", err)
	}
	w.want("after the failed store", 1, 1, 0)
	refusedWith(t, errOf(w.correct(mTenantA, tok)), modes.CodeTokenReplayed) // the token is spent: a retry needs a new one
	w.store.putErr = nil
	if _, err := w.correct(mTenantA, w.correctToken(mTenantA, cKey, cVer, cReason, nil)); err != nil { // a new token for the same correction: the second call is safe (the same key)
		t.Fatal(err)
	}
	w.want("after the second correction", 2, 2, 1)
}

func errOf(_ opslistener.AnchorCorrectionResult, err error) error { return err }

func TestACorrectionNeverClearsAHaltOrTheKillSwitch(t *testing.T) { // A2165: a release is the clear route's, with its own permission
	w := newCorrectWorld(t, mPolicy)
	w.killSwitch(mTenantA, true)
	if _, err := w.correct(mTenantA, w.correctToken(mTenantA, cKey, cVer, cReason, nil)); err != nil {
		t.Fatal(err)
	}
	if n := w.count(`SELECT count(*) FROM tenant WHERE tenant_id = $1 AND kill_switch`, mTenantA); n != 1 {
		t.Fatalf("the kill switch is %d after a correction, want it still set", n)
	}
	w.want("after the correction", 1, 1, 1)
}

func TestOneTokenUsedTwiceAtOnceCorrectsOnce(t *testing.T) { // INV-17; run with -race
	w := newCorrectWorld(t, mPolicy)
	tok := w.correctToken(mTenantA, cKey, cVer, cReason, nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = w.correct(mTenantA, tok)
		}()
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("%v; want exactly one correction", errs)
	}
	w.want("after the race", 1, 1, 1)
}

func TestACorrectorThatIsNotConfiguredCorrectsNothing(t *testing.T) {
	var none *anchorCorrector
	for _, c := range []*anchorCorrector{none, {}} {
		if _, err := c.Correct(context.Background(), mTenantA, "a.b.c", opslistener.AnchorCorrection{WrongKey: cKey, WrongVersionID: cVer, Reason: cReason}); err == nil {
			t.Error("corrected")
		}
	}
}
