package verify_test

// REC-07 (REQ-AUD-007, REQ-AUD-005; INV-11, INV-21): the verifier proves the live chain matches every anchor, and stores what it found. Every event, tenant and anchor is SYNTHETIC; the
// store is an in-memory double of the write-once object store (record/anchor's own tests drive the real client against an HTTP double). The tampering is done by the administrator past
// the immutability trigger, as in verify_test.go.

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// memStore is a write-once store that keeps every version: a put-only writer and a read-only reader in one double.
type memStore struct {
	mu      sync.Mutex
	objects []memObject
	listErr error
	getErr  error
	hide    int // the listing leaves out the newest n versions (a store that lies by omission)
}

type memObject struct {
	key, version string
	body         []byte
}

func (m *memStore) Put(_ context.Context, key string, body []byte) (anchor.Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := "v" + string(rune('a'+len(m.objects)))
	m.objects = append(m.objects, memObject{key: key, version: v, body: append([]byte(nil), body...)})
	return anchor.Receipt{VersionID: v}, nil
}

func (m *memStore) List(_ context.Context, prefix string) ([]anchor.Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listErr != nil {
		return nil, m.listErr
	}
	var out []anchor.Version
	for _, o := range m.objects {
		if strings.HasPrefix(o.key, prefix) {
			out = append(out, anchor.Version{Key: o.key, VersionID: o.version})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	if m.hide > 0 && len(out) >= m.hide {
		out = out[:len(out)-m.hide]
	}
	return out, nil
}

func (m *memStore) Get(_ context.Context, key, version string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return nil, m.getErr
	}
	for _, o := range m.objects {
		if o.key == key && o.version == version {
			return o.body, nil
		}
	}
	return nil, errors.New("no such version")
}

type oneHead struct {
	seq  int64
	hash string
}

func (h oneHead) Tenants(context.Context) ([]string, error) { return nil, nil }
func (h oneHead) Head(context.Context, string) (anchor.Head, bool, error) {
	return anchor.Head{Seq: h.seq, Hash: h.hash}, true, nil
}

type quietAlerts struct{}

func (quietAlerts) AnchorMissed(context.Context, anchor.Missed) error { return nil }

type quietMetrics struct{}

func (quietMetrics) Anchor(string, string) {}

// anchorHead publishes the tenant's current head to the store at the clock's time, as the publisher command does.
func (w *world) anchorHead(t *testing.T, store *memStore, tenant string) anchor.Published {
	t.Helper()
	var seq int64
	var hash string
	if err := w.admin.QueryRow(ctx(t), `SELECT seq, hash FROM record_chain_head WHERE tenant_id = $1`, tenant).Scan(&seq, &hash); err != nil {
		t.Fatal(err)
	}
	p := &anchor.Publisher{Heads: oneHead{seq, hash}, Store: store, Clock: w.clk, Alerts: quietAlerts{}, Metrics: quietMetrics{},
		Config: anchor.Config{Interval: time.Hour, Attempts: 1, AttemptTimeout: time.Second, Backoff: time.Second, MaxBackoff: time.Second}, Wait: anchor.Sleep}
	got, err := p.Publish(ctx(t), tenant, anchor.KindScheduled, "")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (w *world) withAnchors(store *memStore) {
	w.v.Anchors = anchor.Checker{Reader: store, Clock: w.clk}
	w.v.Results = verify.PGResultStore{DB: w.wr}
}

type storedRow struct {
	chain, anchor        string
	events               int64
	anchors, findings    int
	malformed            int
	newestSeq            *int64
	newestAt, verifiedAt *time.Time
}

func (w *world) rows(t *testing.T, tenant string) []storedRow {
	t.Helper()
	rs, err := w.admin.Query(ctx(t), `SELECT chain_outcome, anchor_outcome, events_checked, anchors_checked, anchor_findings, anchor_malformed, newest_anchor_seq, newest_anchor_at, verified_at
		FROM record_verification_result WHERE tenant_id = $1 ORDER BY id`, tenant)
	if err != nil {
		t.Fatalf("read the stored results: %v", err)
	}
	defer rs.Close()
	var out []storedRow
	for rs.Next() {
		var r storedRow
		if err := rs.Scan(&r.chain, &r.anchor, &r.events, &r.anchors, &r.findings, &r.malformed, &r.newestSeq, &r.newestAt, &r.verifiedAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// REQ-AUD-007: a clean, anchored Record verifies; the result names the newest matching anchor and is stored.
func TestACleanAnchoredRecordVerifiesAndTheResultIsStored(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 4)
	pub := w.anchorHead(t, store, "ten_aa")
	w.clk.Advance(time.Hour)
	rep, err := w.v.Run(ctx(t))
	if err != nil || !rep.Clean() {
		t.Fatalf("Run = %+v, %v", rep, err)
	}
	a := rep.Results[0].Anchor
	if a.Outcome != verify.AnchorOK || a.Anchors != 1 || a.Findings != 0 || a.Newest == nil || a.Newest.Seq != 4 {
		t.Fatalf("anchor report = %+v", a)
	}
	rows := w.rows(t, "ten_aa")
	if len(rows) != 1 || rows[0].chain != "OK" || rows[0].anchor != "OK" || rows[0].events != 4 || rows[0].anchors != 1 || rows[0].findings != 0 {
		t.Fatalf("stored rows = %+v", rows)
	}
	want, _ := time.Parse("2006-01-02T15:04:05Z", pub.Document.AnchoredAt)
	if rows[0].newestSeq == nil || *rows[0].newestSeq != 4 || rows[0].newestAt == nil || !rows[0].newestAt.Equal(want) || !rows[0].verifiedAt.Equal(w.clk.Now()) {
		t.Fatalf("stored newest anchor %v at %v, verified at %v; want seq 4 at %v, verified at %v", rows[0].newestSeq, rows[0].newestAt, rows[0].verifiedAt, want, w.clk.Now())
	}
}

// REQ-AUD-007 done-when: an offline rewrite is detected against the anchors. The rewrite drops the newest events AND moves the head back with them: the chain still links from
// genesis, every signature is genuine and the head is the newest event, so the chain verifier alone passes it. Only the anchor says the Record was once longer.
func TestAnOfflineRewriteThatTheChainAloneCannotSeeIsDetectedAgainstTheAnchorsAlertedAndStopsTheTenant(t *testing.T) {
	rewrite := `DELETE FROM record_event WHERE tenant_id = 'ten_aa' AND seq > 2;
		UPDATE record_chain_head SET seq = 2, hash = (SELECT hash FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 2) WHERE tenant_id = 'ten_aa'`
	w := newWorld(t, "ten_aa", "ten_bb")
	store := &memStore{}
	w.appendN(t, "ten_aa", 4)
	w.appendN(t, "ten_bb", 3)
	w.anchorHead(t, store, "ten_aa")
	w.anchorHead(t, store, "ten_bb")
	w.tamper(t, rewrite)
	// Without the anchors the rewrite is clean: the case is a real one.
	if rep, err := w.v.Run(ctx(t)); err != nil || !rep.Clean() {
		t.Fatalf("the rewrite must pass the chain verifier alone: %+v, %v", rep, err)
	}
	w.withAnchors(store)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	a, b := rep.Results[0], rep.Results[1]
	if rep.Clean() || a.Status != verify.StatusBreak || a.Finding == nil || a.Finding.Kind != verify.BreakAnchorTruncated || a.Finding.Seq != 4 {
		t.Fatalf("ten_aa = %+v, want an ANCHOR_TRUNCATED break at the anchored sequence 4", a)
	}
	if a.Anchor.Outcome != verify.AnchorFindings || a.Anchor.Findings != 1 || a.Anchor.Newest != nil {
		t.Fatalf("ten_aa anchor report = %+v", a.Anchor)
	}
	if b.Status != verify.StatusOK || b.Anchor.Outcome != verify.AnchorOK {
		t.Fatalf("ten_bb = %+v, want clean and unaffected by ten_aa's anchors", b)
	}
	if len(w.alert.findings) != 1 || w.alert.findings[0].TenantID != "ten_aa" || len(w.met.kinds) != 1 || w.met.kinds[0] != "ANCHOR_TRUNCATED" {
		t.Fatalf("alerts %v metrics %v, want one alert and one count for ten_aa/ANCHOR_TRUNCATED", w.alert.findings, w.met.kinds)
	}
	if !w.killed(t, "ten_aa") || w.killed(t, "ten_bb") {
		t.Fatal("the kill switch must be on for ten_aa only")
	}
	if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].chain != "OK" || got[0].anchor != "FINDINGS" || got[0].findings != 1 || got[0].newestSeq != nil {
		t.Fatalf("stored rows for ten_aa = %+v", got)
	}
}

// REQ-AUD-007: an anchor that is not what the publisher writes (a stray object under the tenant's prefix) is alerted and counted but does NOT stop the tenant: a locked store cannot have
// the object removed, so halting on it would stop the tenant for ever. The result still says FINDINGS, so the status is never current.
func TestAMalformedAnchorIsAlertedAndStoredButDoesNotStopTheTenant(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	if _, err := store.Put(ctx(t), anchor.TenantPrefix("ten_aa")+"00000000000000000009-SCHEDULED.json", []byte("not an anchor")); err != nil {
		t.Fatal(err)
	}
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	r := rep.Results[0]
	if rep.Clean() || r.Finding == nil || r.Finding.Kind != verify.BreakAnchorMalformed || r.Anchor.Outcome != verify.AnchorFindings {
		t.Fatalf("result = %+v", r)
	}
	if w.killed(t, "ten_aa") {
		t.Fatal("a malformed object in the store stopped the tenant")
	}
	if len(w.alert.findings) != 1 || len(w.met.kinds) != 1 || w.met.kinds[0] != "ANCHOR_MALFORMED" {
		t.Fatalf("alerts %v metrics %v", w.alert.findings, w.met.kinds)
	}
}

// INV-11: a store that answers with an anchor the chain does not hold (a mismatch) stops the tenant like a chain break.
func TestAnAnchorThatDisagreesWithTheChainIsAMismatchBreak(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 3)
	d := anchor.Document{Version: anchor.DocumentVersion, TenantID: "ten_aa", Seq: 2, HeadHash: "sha256:" + strings.Repeat("a", 64), Kind: anchor.KindScheduled, AnchoredAt: "2026-11-03T01:00:00Z"}
	canon, err := d.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(ctx(t), d.Key(), canon); err != nil {
		t.Fatal(err)
	}
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if r := rep.Results[0]; r.Status != verify.StatusBreak || r.Finding == nil || r.Finding.Kind != verify.BreakAnchorMismatch || r.Finding.Seq != 2 || !w.killed(t, "ten_aa") {
		t.Fatalf("result = %+v (killed %v), want an ANCHOR_MISMATCH break at 2 that stops the tenant", r, w.killed(t, "ten_aa"))
	}
}

// Unknown is never a pass: a store that cannot be read makes the tenant ERROR, with no alert on a guess and no stop, and the stored result says ERROR.
func TestAnUnreadableStoreIsAnErrorNotAPassAndNotABreak(t *testing.T) {
	for name, set := range map[string]func(*memStore){
		"the listing fails": func(m *memStore) { m.listErr = errors.New("store down") },
		"a read fails":      func(m *memStore) { m.getErr = errors.New("store down") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withAnchors(store)
			w.appendN(t, "ten_aa", 2)
			w.anchorHead(t, store, "ten_aa")
			set(store)
			rep, err := w.v.Run(ctx(t))
			if err == nil || rep.Clean() {
				t.Fatalf("Run = %+v, %v: an unreadable store passed", rep, err)
			}
			r := rep.Results[0]
			if r.Status != verify.StatusError || r.Anchor.Outcome != verify.AnchorError || r.Err == nil {
				t.Fatalf("result = %+v", r)
			}
			if len(w.alert.findings)+len(w.met.kinds) != 0 || w.killed(t, "ten_aa") {
				t.Fatal("an unreadable store was alerted or stopped on a guess")
			}
			if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].chain != "OK" || got[0].anchor != "ERROR" || got[0].newestAt != nil {
				t.Fatalf("stored rows = %+v", got)
			}
		})
	}
}

// A tenant with a Record and no anchor is verified, and the result says there is none; another tenant's anchors never count for it (wrong tenant).
func TestATenantWithNoAnchorIsSaidToHaveNoneAndAnotherTenantsAnchorDoesNotCount(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.appendN(t, "ten_bb", 2)
	w.anchorHead(t, store, "ten_bb")
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if a := rep.Results[0]; a.Status != verify.StatusOK || a.Anchor.Outcome != verify.AnchorNone || a.Anchor.Anchors != 0 || a.Anchor.Newest != nil {
		t.Fatalf("ten_aa = %+v", a)
	}
	if b := rep.Results[1]; b.Anchor.Outcome != verify.AnchorOK || b.Anchor.Anchors != 1 {
		t.Fatalf("ten_bb = %+v", b)
	}
}

// The store that hides its newest anchor (lies by omission) cannot make the tenant look current: the newest named is the newest it showed, so it only ever looks older.
func TestAStoreThatHidesItsNewestAnchorShowsAnOlderNewestNeverANewerOne(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	w.clk.Advance(time.Hour)
	w.appendN(t, "ten_aa", 2) // events 3 and 4 are appended after the first anchor
	w.anchorHead(t, store, "ten_aa")
	store.hide = 1
	rep, err := w.v.Run(ctx(t))
	if err != nil || !rep.Clean() || rep.Results[0].Anchor.Anchors != 1 || rep.Results[0].Anchor.Newest == nil || rep.Results[0].Anchor.Newest.Seq != 2 {
		t.Fatalf("Run = %+v, %v; want the anchor at sequence 2 as the newest it was shown", rep, err)
	}
}

// Without anchors configured the verifier behaves as before and stores nothing; with a store but no checker the result says the anchors were not checked.
func TestWithoutAnAnchorCheckerTheResultSaysNotCheckedAndNothingIsStoredWithoutAStore(t *testing.T) {
	w := newWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	rep, err := w.v.Run(ctx(t))
	if err != nil || !rep.Clean() || rep.Results[0].Anchor.Outcome != verify.AnchorNotChecked {
		t.Fatalf("Run = %+v, %v", rep, err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_verification_result`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d results stored (err %v) with no store configured", n, err)
	}
	w.v.Results = verify.PGResultStore{DB: w.ver}
	if _, err := w.v.Run(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].anchor != "NOT_CHECKED" || got[0].anchors != 0 {
		t.Fatalf("stored rows = %+v", got)
	}
}

// jumpClock is a clock a test can set to any instant, back as well as forward (clock.Manual refuses to run backwards).
type jumpClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *jumpClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *jumpClock) After(time.Duration) <-chan time.Time { return nil }
func (c *jumpClock) set(t time.Time)                      { c.mu.Lock(); c.t = t; c.mu.Unlock() }

// Replay: every run appends its own row (the table is append-only); the newest is the latest by order, and the clock stored is the verifier's, also when it jumps back. An anchor stamped after a
// clock that jumped back is not named as the newest.
func TestEveryRunAppendsItsOwnRowAndAClockThatJumpsBackIsStoredAsItWas(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	start := w.clk.Now()
	jc := &jumpClock{t: start}
	w.v.Clock = jc
	w.v.Anchors = anchor.Checker{Reader: store, Clock: jc}
	for _, at := range []time.Time{start, start.Add(time.Hour), start.Add(-48 * time.Hour)} {
		jc.set(at)
		if _, err := w.v.Run(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
	rows := w.rows(t, "ten_aa")
	if len(rows) != 3 || !rows[0].verifiedAt.Equal(start) || !rows[1].verifiedAt.Equal(start.Add(time.Hour)) || !rows[2].verifiedAt.Equal(start.Add(-48*time.Hour)) {
		t.Fatalf("rows = %+v, want three appended rows in run order with the clock as it was", rows)
	}
	if rows[0].newestAt == nil || rows[1].newestAt == nil || rows[2].newestAt != nil || rows[2].anchor != "OK" || rows[2].anchors != 1 {
		t.Fatalf("rows = %+v: the anchor stamped after the jumped-back clock must not be the newest", rows)
	}
}

// A result that cannot be stored is an error, never swallowed, and does not stop the other tenants being verified and stored.
type failingStore struct {
	inner verify.ResultStore
	fail  string
}

func (f failingStore) Store(ctx context.Context, r verify.StoredResult) error {
	if r.TenantID == f.fail {
		return errors.New("disk full")
	}
	return f.inner.Store(ctx, r)
}

func TestAResultThatCannotBeStoredIsAnErrorAndTheOtherTenantsAreStillStored(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	store := &memStore{}
	w.withAnchors(store)
	w.v.Results = failingStore{inner: verify.PGResultStore{DB: w.ver}, fail: "ten_aa"}
	w.appendN(t, "ten_aa", 2)
	w.appendN(t, "ten_bb", 2)
	w.anchorHead(t, store, "ten_aa")
	w.anchorHead(t, store, "ten_bb")
	rep, err := w.v.Run(ctx(t))
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Run = %v, want the store failure", err)
	}
	if len(rep.Results) != 2 || rep.Clean() {
		t.Fatalf("report = %+v: a result that was not stored must not read as a clean run", rep)
	}
	if len(w.rows(t, "ten_aa")) != 0 || len(w.rows(t, "ten_bb")) != 1 {
		t.Fatal("ten_bb must still be stored")
	}
}

// The checker is given the tenant's chain from the same snapshot, and a tenant whose chain is already broken is not compared with anchors (the break is the finding).
type countingChecker struct{ calls int }

func (c *countingChecker) List(context.Context, string) ([]anchor.Version, error) { return nil, nil }

func (c *countingChecker) CheckListed(context.Context, string, []anchor.Version, []chain.Row) (anchor.Result, error) {
	c.calls++
	return anchor.Result{}, nil
}

func TestABrokenChainIsReportedAsItsOwnBreakAndNotComparedWithAnchors(t *testing.T) {
	w := newWorld(t, "ten_aa")
	cc := &countingChecker{}
	w.v.Anchors = cc
	w.v.Results = verify.PGResultStore{DB: w.ver}
	w.appendN(t, "ten_aa", 3)
	w.tamper(t, `UPDATE record_event SET hash = 'sha256:`+strings.Repeat("0", 64)+`' WHERE tenant_id = 'ten_aa' AND seq = 2`)
	rep, err := w.v.Run(ctx(t))
	if err != nil || rep.Results[0].Finding == nil || rep.Results[0].Finding.Kind != "HASH" || cc.calls != 0 {
		t.Fatalf("Run = %+v, %v; anchor checks %d", rep, err, cc.calls)
	}
	if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].chain != "BREAK" || got[0].anchor != "NOT_CHECKED" {
		t.Fatalf("stored rows = %+v", got)
	}
}

var _ = clock.System{}

// racingStore publishes one more anchor, with the events it anchors, during its first listing: the publisher running while the verifier works (REC-07, REQ-AUD-007).
type racingStore struct {
	*memStore
	once sync.Once
	race func()
}

func (r *racingStore) List(ctx context.Context, prefix string) ([]anchor.Version, error) {
	r.once.Do(r.race)
	return r.memStore.List(ctx, prefix)
}

// A2220 (SR and EL, noema#1793): an anchor published while the verifier is working must not read as truncation. The verifier lists the stored anchors before it opens its snapshot, so every anchor
// it was told about is at or before the chain it then reads; a head the publisher anchors after that is simply newer than this check. A false ANCHOR_TRUNCATED would halt a healthy tenant's writes.
func TestAnAnchorPublishedWhileTheVerifierWorksIsNotATruncationAndDoesNotHaltTheTenant(t *testing.T) {
	w := newWorld(t, "ten_aa")
	inner := &memStore{}
	w.appendN(t, "ten_aa", 4)
	w.anchorHead(t, inner, "ten_aa")
	racing := &racingStore{memStore: inner}
	racing.race = func() {
		w.appendN(t, "ten_aa", 2)
		w.anchorHead(t, inner, "ten_aa")
	}
	w.v.Anchors = anchor.Checker{Reader: racing, Clock: w.clk}
	w.v.Results = verify.PGResultStore{DB: w.ver}
	w.clk.Advance(time.Hour)
	rep, err := w.v.Run(ctx(t))
	if err != nil || !rep.Clean() || rep.Results[0].Status != verify.StatusOK || rep.Results[0].Finding != nil {
		t.Fatalf("Run = %+v, %v; a healthy tenant must not be halted by an anchor published during the check", rep, err)
	}
	if a := rep.Results[0].Anchor; a.Outcome == verify.AnchorFindings || a.Findings != 0 {
		t.Fatalf("anchor report = %+v; want no finding", a)
	}
	var killed bool
	if err := w.admin.QueryRow(ctx(t), `SELECT kill_switch FROM tenant WHERE tenant_id = 'ten_aa'`).Scan(&killed); err != nil || killed {
		t.Fatalf("kill switch = %v, %v; the tenant must not be stopped", killed, err)
	}
}

// A2240 (REQ-AUD-007, REQ-AUD-005; INV-11): a malformed anchor is stored as malformed, so the status can tell it from a mismatch. The tenant is not stopped, the operator is alerted once, and
// every read still works: a second run, and the chain check itself, go on.
func TestAMalformedAnchorIsStoredAsMalformedAndReadsContinue(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	if _, err := store.Put(ctx(t), anchor.TenantPrefix("ten_aa")+"00000000000000000009-SCHEDULED.json", []byte("not an anchor")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		rep, err := w.v.Run(ctx(t))
		if err != nil || len(rep.Results) != 1 || rep.Results[0].Checked != 2 || rep.Results[0].Anchor.Malformed != 1 || rep.Results[0].Anchor.Findings != 1 {
			t.Fatalf("run %d: %+v, %v: the chain must still be checked and the malformed object counted", i, rep, err)
		}
	}
	rows := w.rows(t, "ten_aa")
	if len(rows) != 2 || rows[1].anchor != "FINDINGS" || rows[1].findings != 1 || rows[1].malformed != 1 || rows[1].chain != "OK" {
		t.Fatalf("stored rows = %+v, want FINDINGS with one finding, malformed", rows)
	}
	if w.killed(t, "ten_aa") {
		t.Fatal("a malformed anchor stopped the tenant")
	}
	if len(w.alert.findings) != 2 || w.alert.findings[0].Kind != verify.BreakAnchorMalformed {
		t.Fatalf("operator alerts = %+v, want one ANCHOR_MALFORMED alert per run", w.alert.findings)
	}
}

// A2240: a true truncation still stops the tenant, and a malformed object next to it does not hide it: the stored row counts both, and the malformed count is less than the findings, so the
// status cannot read it as malformed-only.
func TestATruncationNextToAMalformedAnchorStillStopsTheTenantAndIsNotStoredAsMalformedOnly(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 4)
	w.anchorHead(t, store, "ten_aa")
	if _, err := store.Put(ctx(t), anchor.TenantPrefix("ten_aa")+"00000000000000000009-SCHEDULED.json", []byte("not an anchor")); err != nil {
		t.Fatal(err)
	}
	w.tamper(t, `DELETE FROM record_event WHERE tenant_id = 'ten_aa' AND seq > 2;
		UPDATE record_chain_head SET seq = 2, hash = (SELECT hash FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 2) WHERE tenant_id = 'ten_aa'`)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if r := rep.Results[0]; r.Status != verify.StatusBreak || r.Finding == nil || r.Finding.Kind != verify.BreakAnchorTruncated || !w.killed(t, "ten_aa") {
		t.Fatalf("result = %+v (killed %v), want ANCHOR_TRUNCATED to stop the tenant", r, w.killed(t, "ten_aa"))
	}
	if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].findings != 2 || got[0].malformed != 1 {
		t.Fatalf("stored rows = %+v, want 2 findings of which 1 malformed", got)
	}
}

// A2240: the result rows are written through the writer's connection. The verifier's own connection (record_verify) can no longer insert one: a run that is handed it stores nothing and does
// not report the tenant clean.
func TestTheVerifiersOwnConnectionCannotStoreAResultAndTheWritersCan(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withAnchors(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	w.v.Results = verify.PGResultStore{DB: w.ver}
	rep, err := w.v.Run(ctx(t))
	if err == nil || rep.Clean() || rep.Results[0].Status == verify.StatusOK {
		t.Fatalf("Run = %+v, %v: a result the verifier could not store must not read as clean", rep, err)
	}
	if got := w.rows(t, "ten_aa"); len(got) != 0 {
		t.Fatalf("the verifier's connection stored %+v", got)
	}
	w.v.Results = verify.PGResultStore{DB: w.wr}
	if rep, err := w.v.Run(ctx(t)); err != nil || !rep.Clean() {
		t.Fatalf("with the writer's connection: %+v, %v", rep, err)
	}
	if got := w.rows(t, "ten_aa"); len(got) != 1 || got[0].anchor != "OK" {
		t.Fatalf("stored rows = %+v", got)
	}
}
