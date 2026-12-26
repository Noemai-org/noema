package agentkeys_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// BEN-39 P4 (OD-P-228 points 1 to 8; A1490 D13; A1507; A1509 as amended; A1556; SYNTHETIC): the synchronous reload. Every case drives the real file through
// the operator's update path (write a temporary file in the same directory, rename it over the live name), never a fake source. Acceptance tests (a), (c) and
// (e) at the source; (b) and (d) need the running stack and the hostility proxy (P10), and the E8 side of (b) is in the spend's tests under execution.

type changes struct {
	mu   sync.Mutex
	got  []agentkeys.Change
	fail bool
}

func (c *changes) RecordKeyListChange(_ context.Context, ch agentkeys.Change) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail {
		return errors.New("the Record is unavailable (SYNTHETIC)")
	}
	c.got = append(c.got, ch)
	return nil
}

func (c *changes) all() []agentkeys.Change {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]agentkeys.Change(nil), c.got...)
}

func (c *changes) setFail(f bool) {
	c.mu.Lock()
	c.fail = f
	c.mu.Unlock()
}

// install is the operator's update path (point 6): a temporary file in the same directory, synced, renamed over the live name.
func install(t testing.TB, dir string, raw []byte) {
	t.Helper()
	tmp, err := os.CreateTemp(dir, ".list-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tmp.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := tmp.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, tenant+".json")); err != nil {
		t.Fatal(err)
	}
}

func reloader(t testing.TB, d doc) (*agentkeys.Reloader, *changes, string) {
	t.Helper()
	dir := t.TempDir()
	if d != nil {
		install(t, dir, bytesOf(t, d))
	}
	rec := &changes{}
	r, err := agentkeys.NewReloader(dir, []string{tenant}, bounds, rec)
	if err != nil {
		t.Fatal(err)
	}
	return r, rec, dir
}

func current(t testing.TB, r *agentkeys.Reloader) (*agentkeys.List, error) {
	t.Helper()
	return r.Current(context.Background(), tenant)
}

func reasonOf(err error) agentkeys.Reason {
	var ie *agentkeys.InvalidError
	if errors.As(err, &ie) {
		return ie.Reason
	}
	return ""
}

// Point 5, Record first: the first state is recorded before the list is used, and bytes that do not change are neither parsed again nor recorded again.
func TestTheFirstLoadIsRecordedAndUnchangedBytesAreNot(t *testing.T) {
	r, rec, _ := reloader(t, good(t))
	for i := 0; i < 5; i++ {
		l, err := current(t, r)
		if err != nil || l.Generation() != 3 {
			t.Fatalf("check %d: %v %v", i, l, err)
		}
	}
	got := rec.all()
	if len(got) != 1 || got[0].From != "" || got[0].To != agentkeys.StateValid || got[0].Generation != 3 || !strings.HasPrefix(got[0].Digest, "sha256:") || got[0].Reason != "" || got[0].Tenant != tenant {
		t.Fatalf("events %+v", got)
	}
	if r.Metrics().Transitions("", agentkeys.StateValid, "") != 1 || r.States()[agentkeys.StateValid] != 1 {
		t.Fatalf("metrics %v", r.States())
	}
}

// Acceptance (a): a kid removed between two proposals by atomic rename is refused at the next check, with one VALID to VALID event and a new digest. No
// restart, no timer.
func TestARemovedKidIsRefusedAtTheNextCheck(t *testing.T) {
	r, rec, dir := reloader(t, good(t))
	first, err := current(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := first.Key("agk_SYNTH02"); !ok {
		t.Fatal("the key is not there to remove")
	}
	d := good(t)
	d["generation"] = 4
	d["keys"] = d["keys"].([]any)[:1]
	install(t, dir, bytesOf(t, d))
	l, err := current(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Key("agk_SYNTH02"); ok {
		t.Fatal("a removed kid is still served")
	}
	got := rec.all()
	if len(got) != 2 || got[1].From != agentkeys.StateValid || got[1].To != agentkeys.StateValid || got[1].Digest == got[0].Digest || got[1].Generation != 4 {
		t.Fatalf("events %+v", got)
	}
}

// Point 1: a same-second replacement of the same size is seen (no mtime or size test).
func TestASameSecondReplacementOfEqualSizeIsSeen(t *testing.T) {
	d := good(t)
	r, _, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, tenant+".json")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	keyAt(d, 1)["kid"] = "agk_SYNTH03"
	d["generation"] = 4
	raw := bytesOf(t, d)
	if int64(len(raw)) != before.Size() {
		t.Fatalf("the replacement is not the same size: %d, %d", len(raw), before.Size())
	}
	install(t, dir, raw)
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	l, err := current(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Key("agk_SYNTH02"); ok {
		t.Fatal("the old kid is served after a same-size, same-mtime replacement")
	}
	if _, ok := l.Key("agk_SYNTH03"); !ok {
		t.Fatal("the new kid is not served")
	}
}

// Acceptance (c): a corrupt, truncated, deleted, unreadable or oversized file makes the list INVALID with its reason, one event per change, and nothing of the
// earlier list is served (no stale fallback).
func TestEveryBrokenFileIsInvalidWithNoStaleFallback(t *testing.T) {
	cases := map[string]struct {
		breakIt func(t *testing.T, dir string, raw []byte)
		reason  agentkeys.Reason
	}{
		"corrupt":   {func(t *testing.T, dir string, raw []byte) { install(t, dir, append([]byte("x"), raw...)) }, agentkeys.ReasonUnparsable},
		"truncated": {func(t *testing.T, dir string, raw []byte) { install(t, dir, raw[:len(raw)/2]) }, agentkeys.ReasonUnparsable},
		"deleted": {func(t *testing.T, dir string, _ []byte) {
			if err := os.Remove(filepath.Join(dir, tenant+".json")); err != nil {
				t.Fatal(err)
			}
		}, agentkeys.ReasonMissing},
		// chmod 000 does not stop root, which runs these tests in CI and here; a directory at the live name is a read failure for every user.
		"unreadable": {func(t *testing.T, dir string, _ []byte) {
			path := filepath.Join(dir, tenant+".json")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}, agentkeys.ReasonUnreadable},
		"oversized": {func(t *testing.T, dir string, _ []byte) {
			install(t, dir, []byte(strings.Repeat(" ", int(bounds.FileSizeCap)+1)))
		}, agentkeys.ReasonTooLarge},
		"an older generation": {func(t *testing.T, dir string, _ []byte) {
			d := good(t)
			d["generation"] = 2
			install(t, dir, bytesOf(t, d))
		}, agentkeys.ReasonGenerationNotHigher},
		"another tenant's list": {func(t *testing.T, dir string, _ []byte) {
			d := good(t)
			d["generation"], d["tenant_id"] = 4, "ten_SYNTH02"
			install(t, dir, bytesOf(t, d))
		}, agentkeys.ReasonTenantMismatch},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := good(t)
			r, rec, dir := reloader(t, d)
			if _, err := current(t, r); err != nil {
				t.Fatal(err)
			}
			tc.breakIt(t, dir, bytesOf(t, d))
			for i := 0; i < 3; i++ {
				l, err := current(t, r)
				if l != nil || reasonOf(err) != tc.reason {
					t.Fatalf("check %d: list %v, err %v; want no list and %s", i, l, err, tc.reason)
				}
			}
			got := rec.all()
			if len(got) != 2 || got[1].From != agentkeys.StateValid || got[1].To != agentkeys.StateInvalid || got[1].Reason != tc.reason || got[1].Digest != "" || got[1].Generation != 0 {
				t.Fatalf("events %+v", got)
			}
			if r.States()[agentkeys.StateInvalid] != 1 || r.Metrics().Transitions(agentkeys.StateValid, agentkeys.StateInvalid, tc.reason) != 1 {
				t.Fatalf("metrics %v", r.States())
			}
			if valid, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", "usr_SYNTH01", "work.item.move", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)); valid || ok {
				t.Fatal("an INVALID list authorised a spend")
			}
		})
	}
}

// Acceptance (e): a restored list without the revoked key works for the kept key and never for the revoked one; the very bytes of the last VALID list restored
// after a fault are accepted at their generation; an older list is never.
func TestARestoredListKeepsTheRevocation(t *testing.T) {
	d := good(t)
	r, rec, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	revoked := good(t)
	revoked["generation"] = 4
	revoked["keys"] = []any{keyAt(d, 0)}
	install(t, dir, bytesOf(t, revoked))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	install(t, dir, []byte("{")) // a fault
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonUnparsable {
		t.Fatal(err)
	}
	install(t, dir, bytesOf(t, revoked)) // the same bytes as the last VALID list
	l, err := current(t, r)
	if err != nil {
		t.Fatalf("the last VALID list restored: %v", err)
	}
	if _, ok := l.Key("agk_SYNTH01"); !ok {
		t.Fatal("the kept key is refused")
	}
	if _, ok := l.Key("agk_SYNTH02"); ok {
		t.Fatal("the revoked key is back")
	}
	install(t, dir, bytesOf(t, d)) // the list before the revocation: generation 3
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("an older list with the revoked key was accepted: %v", err)
	}
	var to []string
	for _, c := range rec.all() {
		to = append(to, string(c.From)+">"+string(c.To)+":"+string(c.Reason))
	}
	want := []string{">VALID:", "VALID>VALID:", "VALID>INVALID:UNPARSABLE", "INVALID>VALID:", "VALID>INVALID:GENERATION_NOT_HIGHER"}
	if strings.Join(to, ",") != strings.Join(want, ",") {
		t.Fatalf("events %v, want %v", to, want)
	}
}

// Point 5, Record first: a list whose VALID event cannot be appended is not used, and neither is the earlier list; it becomes VALID once the event is in.
// An INVALID transition stands even when its event cannot be appended, and the failure is counted.
func TestAListIsUsedOnlyAfterItsEventIsRecorded(t *testing.T) {
	r, rec, dir := reloader(t, good(t))
	rec.setFail(true)
	if l, err := current(t, r); l != nil || !errors.Is(err, agentkeys.ErrRecordFirst) {
		t.Fatalf("the first list used before its event: %v %v", l, err)
	}
	rec.setFail(false)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	d := good(t)
	d["generation"] = 4
	d["keys"] = d["keys"].([]any)[:1]
	install(t, dir, bytesOf(t, d))
	rec.setFail(true)
	if l, err := current(t, r); l != nil || !errors.Is(err, agentkeys.ErrRecordFirst) {
		t.Fatalf("a revocation unrecorded left the earlier list in use: %v %v", l, err)
	}
	rec.setFail(false)
	if l, err := current(t, r); err != nil || l.Generation() != 4 {
		t.Fatalf("%v %v", l, err)
	}
	got := rec.all()
	if len(got) != 2 || got[0].From != "" || got[1].From != agentkeys.StateValid || got[1].Generation != 4 {
		t.Fatalf("events %+v: the held-back transition names the Record's last state", got)
	}
	rec.setFail(true)
	install(t, dir, []byte("{"))
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonUnparsable {
		t.Fatalf("an INVALID transition must stand without its event: %v", err)
	}
	if r.Metrics().RecordFailures() != 3 {
		t.Fatalf("record failures %d", r.Metrics().RecordFailures())
	}
}

// Point 2: one transition, one event, whatever the number of concurrent checks; every check sees a whole state.
func TestConcurrentChecksMakeOneEvent(t *testing.T) {
	r, rec, dir := reloader(t, good(t))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	d := good(t)
	d["generation"] = 4
	d["keys"] = d["keys"].([]any)[:1]
	install(t, dir, bytesOf(t, d))
	var wg sync.WaitGroup
	gens := make([]int64, 32)
	for i := range gens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l, err := r.Current(context.Background(), tenant)
			if err == nil {
				gens[i] = l.Generation()
			}
		}(i)
	}
	wg.Wait()
	for i, g := range gens {
		if g != 4 {
			t.Fatalf("check %d saw generation %d", i, g)
		}
	}
	if got := rec.all(); len(got) != 2 {
		t.Fatalf("events %+v", got)
	}
}

// The spend check (S4): a VALID list authorises a delegation that is present, unexpired, in scope and whose key is present; anything else is a revocation.
func TestTheSpendCheckAppliesTheDelegationRule(t *testing.T) {
	d := good(t)
	before := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		edit       func(d doc)
		dlg, cap   string
		now        time.Time
		authorized bool
	}{
		"present and in scope":         {nil, "dlg_SYNTH01", "work.item.move", before, true},
		"another capability":           {nil, "dlg_SYNTH01", "work.item.close", before, false},
		"an unknown delegation":        {nil, "dlg_SYNTH09", "work.item.move", before, false},
		"expired at the instant":       {nil, "dlg_SYNTH01", "work.item.move", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), false},
		"its key moved to another kid": {func(d doc) { dlgAt(d, 0)["kid"] = "agk_SYNTH02"; d["keys"] = []any{keyAt(d, 1)} }, "dlg_SYNTH01", "work.item.move", before, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := good(t)
			if tc.edit != nil {
				tc.edit(d)
			}
			r, _, _ := reloader(t, d)
			if _, err := current(t, r); err != nil { // admission loads and records the list; the spend's check reads the recorded one (A1674, SR B1)
				t.Fatal(err)
			}
			valid, ok := r.DelegationStatus(context.Background(), tenant, tc.dlg, "usr_SYNTH01", tc.cap, tc.now)
			if !valid || ok != tc.authorized {
				t.Fatalf("valid %v authorized %v, want true %v", valid, ok, tc.authorized)
			}
		})
	}
	_ = d
}

// A1556: the generation stays monotonic across a restart when the composition seeds it from the Record.
func TestASeededGenerationRefusesAnOlderList(t *testing.T) {
	r, rec, _ := reloader(t, good(t))
	if err := r.Seed(tenant, agentkeys.Recorded{Generation: 5, Digest: otherDigest}); err != nil {
		t.Fatal(err)
	}
	if err := r.Seed(tenant, agentkeys.Recorded{Generation: 1, Digest: otherDigest}); err != nil {
		t.Fatal(err)
	}
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("a list below the seeded generation: %v", err)
	}
	if got := rec.all(); len(got) != 1 || got[0].From != "" || got[0].To != agentkeys.StateInvalid {
		t.Fatalf("events %+v", got)
	}
	if err := r.Seed("ten_SYNTH09", agentkeys.Recorded{Generation: 1, Digest: otherDigest}); !errors.Is(err, agentkeys.ErrUnknownTenant) {
		t.Fatal(err)
	}
}

func TestTheReloaderHasNoDefault(t *testing.T) {
	rec := &changes{}
	for name, f := range map[string]func() error{
		"no directory": func() error { _, err := agentkeys.NewReloader("", []string{tenant}, bounds, rec); return err },
		"no tenants":   func() error { _, err := agentkeys.NewReloader(t.TempDir(), nil, bounds, rec); return err },
		"no recorder":  func() error { _, err := agentkeys.NewReloader(t.TempDir(), []string{tenant}, bounds, nil); return err },
		"unset bounds": func() error {
			_, err := agentkeys.NewReloader(t.TempDir(), []string{tenant}, agentkeys.Bounds{}, rec)
			return err
		},
		"a bad tenant": func() error { _, err := agentkeys.NewReloader(t.TempDir(), []string{"../x"}, bounds, rec); return err },
		"a tenant twice": func() error {
			_, err := agentkeys.NewReloader(t.TempDir(), []string{tenant, tenant}, bounds, rec)
			return err
		},
	} {
		if f() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	r, _, _ := reloader(t, good(t))
	if _, err := r.Current(context.Background(), "ten_SYNTH09"); !errors.Is(err, agentkeys.ErrUnknownTenant) {
		t.Fatal(err)
	}
}

// Acceptance (f), PERD 47: the cost of one unchanged check (open, a read through the cap, SHA-256, a compare) on this file, as percentiles. The admission read
// has no PERD 47 row and is published with no budget; the E8 read is a span inside "Safe write and receipt". The numbers are logged, not asserted.
func TestMeasureTheUnchangedCheck(t *testing.T) {
	r, _, _ := reloader(t, good(t))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	const n = 2000
	wall := clock.System{} // a measurement reads the wall clock through the clock interface
	took := make([]time.Duration, n)
	for i := range took {
		start := wall.Now()
		if _, err := r.Current(context.Background(), tenant); err != nil {
			t.Fatal(err)
		}
		took[i] = wall.Now().Sub(start)
	}
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	t.Logf("unchanged check, %d runs, file %d bytes: P50 %v, P95 %v, P99 %v", n, len(bytesOf(t, good(t))), took[n/2], took[n*95/100], took[n*99/100])
}

// A1556 (monotonic): different bytes at the generation already held are refused like an older list; one generation names one list.
func TestDifferentBytesAtTheSameGenerationAreRefused(t *testing.T) {
	d := good(t)
	r, _, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	same := good(t)
	same["keys"] = []any{keyAt(d, 0)} // generation 3, as held
	install(t, dir, bytesOf(t, same))
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("other bytes at the held generation: %v", err)
	}
}

// Point 5, one event per change: refused bytes that change while the reason stays the same make no second event, and the state stays INVALID.
func TestAnInvalidListThatStaysInvalidForTheSameReasonMakesOneEvent(t *testing.T) {
	r, rec, dir := reloader(t, good(t))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	for _, junk := range []string{"{", "{{", "[x"} {
		install(t, dir, []byte(junk))
		if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonUnparsable {
			t.Fatalf("%q: %v", junk, err)
		}
	}
	if got := rec.all(); len(got) != 2 {
		t.Fatalf("events %+v, want the first VALID and one INVALID", got)
	}
	if n := r.Metrics().Transitions(agentkeys.StateValid, agentkeys.StateInvalid, agentkeys.ReasonUnparsable); n != 1 {
		t.Fatalf("%d transitions counted", n)
	}
}

// A1674 (restart; A1556; OD-P-228 point 8; SYNTHETIC): a brand-new process is seeded from what the Record holds, never from a live Reloader. recorded turns the
// changes a process appended into the rows the Record stores (record_read_chain_t's projection: the emitter, the type, the object and the payload as JSON).
func recorded(t testing.TB, changes []agentkeys.Change) []chain.Row {
	t.Helper()
	var rows []chain.Row
	for i, c := range changes {
		p, err := agentkeys.Payload(c)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		rows = append(rows, chain.Row{Seq: int64(i + 1), WrittenBy: "core-edge", Actor: "core-edge", EventType: "AGENT_KEY_LIST_STATE_CHANGED", ObjectRef: c.Tenant, Payload: &s})
	}
	return rows
}

// restart builds a brand-new Reloader on the same directory and seeds it from the Record's rows, as the composition does at start.
func restart(t testing.TB, dir string, rows []chain.Row) (*agentkeys.Reloader, *changes) {
	t.Helper()
	rec := &changes{}
	r, err := agentkeys.NewReloader(dir, []string{tenant}, bounds, rec)
	if err != nil {
		t.Fatal(err)
	}
	seedFromRows(t, r, rows)
	return r, rec
}

// A1674, SR B2 (A1556): the file the Record last holds VALID, unchanged across a restart, is accepted by the new process at its generation: the seed restores
// the digest as well as the generation.
func TestAFreshReloaderSeededFromTheRecordAcceptsTheRecordedFile(t *testing.T) {
	r, rec, dir := reloader(t, good(t))
	first, err := current(t, r)
	if err != nil {
		t.Fatal(err)
	}
	fresh, freshRec := restart(t, dir, recorded(t, rec.all()))
	l, err := current(t, fresh)
	if err != nil {
		t.Fatalf("the recorded VALID file refused after a restart: %v", err)
	}
	if l.Generation() != 3 || l.Digest() != first.Digest() {
		t.Fatalf("generation %d digest %s", l.Generation(), l.Digest())
	}
	if got := freshRec.all(); len(got) != 1 || got[0].To != agentkeys.StateValid || got[0].Generation != 3 {
		t.Fatalf("events %+v", got)
	}
}

// A1674, A1556 (P1b's obligation on P2/P4): monotonicity holds in the new process: other bytes at the recorded generation and a lower generation are refused;
// only the recorded bytes are accepted at that generation.
func TestAFreshReloaderRefusesAnEqualGenerationWithOtherBytesAndAnOlderOne(t *testing.T) {
	d := good(t)
	r, rec, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	g4 := good(t)
	g4["generation"] = 4
	g4["keys"] = []any{keyAt(d, 0)}
	install(t, dir, bytesOf(t, g4))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	fresh, _ := restart(t, dir, recorded(t, rec.all()))
	other := good(t)
	other["generation"] = 4 // the recorded generation, other bytes
	install(t, dir, bytesOf(t, other))
	if _, err := current(t, fresh); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("an equal generation with another digest after a restart: %v", err)
	}
	install(t, dir, bytesOf(t, d)) // generation 3
	if _, err := current(t, fresh); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("a lower generation after a restart: %v", err)
	}
	install(t, dir, bytesOf(t, g4))
	if l, err := current(t, fresh); err != nil || l.Generation() != 4 {
		t.Fatalf("the recorded bytes refused after a restart: %v %v", l, err)
	}
}

// A1674 ("a revoked key cannot return"; A1556; OD-P-228 point 8): a key removed at generation 4 stays removed in a new process seeded from the Record, even when
// the Record's last event is a fault (INVALID): the list before the revocation is refused, the recorded generation with the key put back is refused, and the
// recorded list, when it comes back, does not hold the key.
func TestARevokedKeyCannotReturnAfterARestart(t *testing.T) {
	d := good(t)
	r, rec, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	revoked := good(t)
	revoked["generation"] = 4
	revoked["keys"] = []any{keyAt(d, 0)}
	install(t, dir, bytesOf(t, revoked))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	install(t, dir, []byte("{")) // a fault: the Record's last event is INVALID
	if _, err := current(t, r); reasonOf(err) != agentkeys.ReasonUnparsable {
		t.Fatal(err)
	}
	fresh, _ := restart(t, dir, recorded(t, rec.all()))
	install(t, dir, bytesOf(t, d)) // the list before the revocation, generation 3, with agk_SYNTH02
	if _, err := current(t, fresh); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("the list before the revocation was accepted after a restart: %v", err)
	}
	back := good(t)
	back["generation"] = 4
	back["keys"] = []any{keyAt(d, 0), keyAt(d, 1)} // the recorded generation with the revoked key put back
	install(t, dir, bytesOf(t, back))
	if _, err := current(t, fresh); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("the revoked key was put back at the recorded generation: %v", err)
	}
	install(t, dir, bytesOf(t, revoked))
	l, err := current(t, fresh)
	if err != nil {
		t.Fatalf("the recorded list refused after a restart: %v", err)
	}
	if _, ok := l.Key("agk_SYNTH02"); ok {
		t.Fatal("the revoked key is back")
	}
}

// seedFromRows seeds r as the composition does: the Record's last VALID AGENT_KEY_LIST_STATE_CHANGED of the tenant, generation and digest.
func seedFromRows(t testing.TB, r *agentkeys.Reloader, rows []chain.Row) {
	t.Helper()
	if err := r.SeedFromRows(tenant, rows); err != nil {
		t.Fatal(err)
	}
}

// otherDigest is a SYNTHETIC digest of no list here.
var otherDigest = "sha256:" + strings.Repeat("ab", 32)

// A1674, A1556: a seed is the Record's state and comes before the first check. It names a positive generation and a digest; a second, different digest at the
// seeded generation is refused (one generation names one list); and once the process holds a state, a seed is refused (the held state is the floor).
func TestTheSeedIsTheRecordsAndComesBeforeTheFirstCheck(t *testing.T) {
	r, _, _ := reloader(t, good(t))
	for name, rec := range map[string]agentkeys.Recorded{
		"no generation":  {Digest: otherDigest},
		"no digest":      {Generation: 3},
		"not a digest":   {Generation: 3, Digest: "sha256:zz"},
		"upper-case hex": {Generation: 3, Digest: strings.ToUpper(otherDigest)},
	} {
		if err := r.Seed(tenant, rec); err == nil {
			t.Errorf("%s: seeded", name)
		}
	}
	if err := r.Seed(tenant, agentkeys.Recorded{Generation: 2, Digest: otherDigest}); err != nil {
		t.Fatal(err)
	}
	if err := r.Seed(tenant, agentkeys.Recorded{Generation: 2, Digest: "sha256:" + strings.Repeat("cd", 32)}); err == nil {
		t.Error("a second digest at the seeded generation was accepted")
	}
	if err := r.Seed(tenant, agentkeys.Recorded{Digest: otherDigest}); err == nil {
		t.Error("a seed with no generation was accepted after a seed")
	}
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	if err := r.Seed(tenant, agentkeys.Recorded{Generation: 9, Digest: otherDigest}); err == nil {
		t.Error("a seed after the first check was accepted")
	}
	if l, err := current(t, r); err != nil || l.Generation() != 3 {
		t.Fatalf("the held list after a late seed: %v %v", l, err)
	}
}

// A1674, SR B1 (A1513, S4; OD-P-228 points 4 and 5): the check at the E8 spend runs inside the spend transaction, which holds the Record's chain head, so it
// appends nothing: it answers from the recorded VALID list and the file as it is now, and the transition is left to the next check outside the transaction.
// A revocation in the file is seen (authorized false); a file that is broken or not higher is INVALID; an unrecorded list never authorises on its own.
func TestTheSpendCheckAppendsNothing(t *testing.T) {
	before := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	d := good(t)
	r, rec, dir := reloader(t, d)
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	revoked := good(t)
	revoked["generation"] = 4
	revoked["delegations"] = []any{}
	kept := good(t)
	kept["generation"] = 4
	kept["keys"] = []any{keyAt(d, 0)}
	older := good(t)
	older["generation"] = 2
	same := good(t) // the held generation, other bytes
	same["keys"] = []any{keyAt(d, 0)}
	added := good(t) // higher, with a delegation the held list does not have
	added["generation"] = 4
	added["delegations"] = []any{dlgAt(d, 0), map[string]any{"delegation_id": "dlg_SYNTH02", "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01",
		"capabilities": []any{"work.item.move"}, "expires_at": "2026-12-31T00:00:00Z"}}
	for _, tc := range []struct {
		name              string
		raw               []byte // nil: the file is deleted
		ref               string
		valid, authorized bool
	}{
		{"unchanged", bytesOf(t, d), "dlg_SYNTH01", true, true},
		{"the delegation revoked", bytesOf(t, revoked), "dlg_SYNTH01", true, false},
		{"a higher list that still delegates", bytesOf(t, kept), "dlg_SYNTH01", true, true},
		{"a broken file", []byte("{"), "dlg_SYNTH01", false, false},
		{"an older generation", bytesOf(t, older), "dlg_SYNTH01", false, false},
		{"the held generation, other bytes", bytesOf(t, same), "dlg_SYNTH01", false, false},
		{"an unrecorded list never authorises alone", bytesOf(t, added), "dlg_SYNTH02", true, false},
		{"the file deleted", nil, "dlg_SYNTH01", false, false},
	} {
		if tc.raw == nil {
			if err := os.Remove(filepath.Join(dir, tenant+".json")); err != nil {
				t.Fatal(err)
			}
		} else {
			install(t, dir, tc.raw)
		}
		valid, ok := r.DelegationStatus(context.Background(), tenant, tc.ref, "usr_SYNTH01", "work.item.move", before)
		if valid != tc.valid || ok != tc.authorized {
			t.Errorf("%s: valid %v authorized %v, want %v %v", tc.name, valid, ok, tc.valid, tc.authorized)
		}
		if got := rec.all(); len(got) != 1 {
			t.Fatalf("%s: the spend check appended: %+v", tc.name, got)
		}
	}
	install(t, dir, bytesOf(t, revoked))
	r.Settle(context.Background(), tenant) // after the transaction: the transition is recorded
	if got := rec.all(); len(got) != 2 || got[1].Generation != 4 {
		t.Fatalf("events %+v", got)
	}
}

// A1674, SR B1: with no recorded VALID list held (never loaded, or held back because its event could not be appended), the spend check is INVALID and appends
// nothing.
func TestTheSpendCheckWithNoRecordedListIsInvalidAndAppendsNothing(t *testing.T) {
	before := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	r, rec, _ := reloader(t, good(t))
	if valid, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", "usr_SYNTH01", "work.item.move", before); valid || ok {
		t.Fatalf("never loaded: valid %v authorized %v", valid, ok)
	}
	if got := rec.all(); len(got) != 0 {
		t.Fatalf("the spend check appended: %+v", got)
	}
	rec.setFail(true)
	if _, err := current(t, r); !errors.Is(err, agentkeys.ErrRecordFirst) {
		t.Fatal(err)
	}
	rec.setFail(false)
	if valid, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", "usr_SYNTH01", "work.item.move", before); valid || ok {
		t.Fatalf("held back: valid %v authorized %v", valid, ok)
	}
	if got := rec.all(); len(got) != 0 {
		t.Fatalf("the spend check appended: %+v", got)
	}
}

// blockingRecorder, once blocking, holds every append until released: the Record's chain head held by a spend transaction.
type blockingRecorder struct {
	block   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (b *blockingRecorder) RecordKeyListChange(context.Context, agentkeys.Change) error {
	if !b.block.Load() {
		return nil
	}
	b.entered <- struct{}{}
	<-b.release
	return nil
}

// A1674, SR B1: the deadlock's shape. A check outside the spend is appending a transition (it holds the tenant's transition lock and waits on the Record); the
// spend's check must still answer at once, without that lock and without appending.
func TestTheSpendCheckDoesNotWaitOnATransitionBeingRecorded(t *testing.T) {
	dir := t.TempDir()
	install(t, dir, bytesOf(t, good(t)))
	b := &blockingRecorder{entered: make(chan struct{}, 4), release: make(chan struct{})}
	r, err := agentkeys.NewReloader(dir, []string{tenant}, bounds, b)
	if err != nil {
		t.Fatal(err)
	}
	defer close(b.release)
	if _, err := r.Current(context.Background(), tenant); err != nil { // the first load goes in
		t.Fatal(err)
	}
	b.block.Store(true)
	d := good(t)
	d["generation"] = 4
	d["delegations"] = []any{}
	install(t, dir, bytesOf(t, d))
	go func() { _, _ = r.Current(context.Background(), tenant) }()
	<-b.entered // a transition is being appended, under the tenant's lock
	answered := make(chan [2]bool, 1)
	go func() {
		v, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", "usr_SYNTH01", "work.item.move", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
		answered <- [2]bool{v, ok}
	}()
	select {
	case got := <-answered:
		if got != [2]bool{true, false} {
			t.Fatalf("valid %v authorized %v, want the revocation seen", got[0], got[1])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the spend check waited on a transition being recorded")
	}
}

// A1674: the seed is read only from what core-edge recorded about this tenant: the last VALID state, past any later INVALID one; another emitter's or another
// tenant's event is not the list's; a VALID event that names no generation or digest is an error; a Record with none seeds nothing.
func TestTheSeedIsReadFromTheTenantsOwnRecordedChanges(t *testing.T) {
	d4 := "sha256:" + strings.Repeat("44", 32)
	valid := func(gen int64, digest string) agentkeys.Change {
		return agentkeys.Change{Tenant: tenant, To: agentkeys.StateValid, Generation: gen, Digest: digest}
	}
	rows := recorded(t, []agentkeys.Change{valid(3, otherDigest), valid(4, d4), {Tenant: tenant, From: agentkeys.StateValid, To: agentkeys.StateInvalid, Reason: agentkeys.ReasonMissing}})
	foreign := recorded(t, []agentkeys.Change{valid(9, otherDigest)})
	foreign[0].WrittenBy = "core-trust"
	other := recorded(t, []agentkeys.Change{{Tenant: "ten_SYNTH09", To: agentkeys.StateValid, Generation: 9, Digest: otherDigest}})
	got, found, err := agentkeys.LastRecorded(tenant, append(append(rows, foreign...), other...))
	if err != nil || !found || got != (agentkeys.Recorded{Generation: 4, Digest: d4}) {
		t.Fatalf("%+v %v %v", got, found, err)
	}
	if _, found, err := agentkeys.LastRecorded(tenant, nil); found || err != nil {
		t.Fatalf("an empty Record: %v %v", found, err)
	}
	for name, payload := range map[string]string{
		"no generation": `{"to_state":"VALID","digest":"` + d4 + `"}`,
		"no digest":     `{"to_state":"VALID","generation":4}`,
		"not JSON":      `{`,
	} {
		bad := recorded(t, []agentkeys.Change{valid(4, d4)})
		bad[0].Payload = &payload
		if _, _, err := agentkeys.LastRecorded(tenant, bad); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	bad := recorded(t, []agentkeys.Change{valid(4, d4)})
	bad[0].Payload = nil
	if _, _, err := agentkeys.LastRecorded(tenant, bad); err == nil {
		t.Error("no payload: read")
	}
	r, rec, _ := reloader(t, good(t))
	if err := r.SeedFromRows(tenant, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := current(t, r); err != nil || len(rec.all()) != 1 {
		t.Fatalf("a first start with an empty Record: %v", err)
	}
}

// A1674 ("check the file matches them"): at the seeded generation only the file whose digest and generation both match the seed is accepted. A seed whose
// digest is the file's but whose generation is higher (a Record the file does not match) refuses the file.
func TestAFileMustMatchBothTheSeededDigestAndGeneration(t *testing.T) {
	probe, _, dir := reloader(t, good(t)) // the live file, at generation 3
	l, err := current(t, probe)
	if err != nil {
		t.Fatal(err)
	}
	fresh, _ := restart(t, dir, recorded(t, []agentkeys.Change{{Tenant: tenant, To: agentkeys.StateValid, Generation: 5, Digest: l.Digest()}}))
	if _, err := current(t, fresh); reasonOf(err) != agentkeys.ReasonGenerationNotHigher {
		t.Fatalf("the file at generation 3 accepted against a seed of generation 5 with its digest: %v", err)
	}
}

// A1831 (Codex P1 on noema#1584; INV-12, INV-03): a grant spends on a delegation only when the delegation is its own principal's. The list's dlg_SYNTH01 is
// usr_SYNTH01's; a grant of usr_SYNTH02, or of no principal, on that delegation is refused at the spend even though the delegation is present and in scope.
func TestA1831TheSpendCheckRefusesADelegationOfAnotherPrincipal(t *testing.T) {
	before := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	r, _, _ := reloader(t, good(t))
	if _, err := current(t, r); err != nil {
		t.Fatal(err)
	}
	for _, principal := range []string{"usr_SYNTH02", ""} {
		if valid, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", principal, "work.item.move", before); !valid || ok {
			t.Fatalf("principal %q: valid %v authorized %v; want true false (the delegation is usr_SYNTH01's)", principal, valid, ok)
		}
	}
	if valid, ok := r.DelegationStatus(context.Background(), tenant, "dlg_SYNTH01", "usr_SYNTH01", "work.item.move", before); !valid || !ok {
		t.Fatalf("its own principal: valid %v authorized %v; want true true", valid, ok)
	}
}

// SR condition (2) on noema#1584: the seed is the highest recorded VALID generation, not the last one in chain order, so a chain that is not monotonic can never
// lower the floor (A1556). Two VALID events of one generation that name different digests are an inconsistent Record: the composition does not start on it.
func TestTheSeedIsTheHighestRecordedGenerationNotTheLast(t *testing.T) {
	d4, d5 := "sha256:"+strings.Repeat("44", 32), "sha256:"+strings.Repeat("55", 32)
	valid := func(gen int64, digest string) agentkeys.Change {
		return agentkeys.Change{Tenant: tenant, To: agentkeys.StateValid, Generation: gen, Digest: digest}
	}
	got, found, err := agentkeys.LastRecorded(tenant, recorded(t, []agentkeys.Change{valid(5, d5), valid(4, d4)}))
	if err != nil || !found || got != (agentkeys.Recorded{Generation: 5, Digest: d5}) {
		t.Fatalf("%+v %v %v; want generation 5", got, found, err)
	}
	if got, _, err := agentkeys.LastRecorded(tenant, recorded(t, []agentkeys.Change{valid(5, d5), valid(5, d5)})); err != nil || got.Generation != 5 {
		t.Fatalf("the same state twice: %+v %v", got, err)
	}
	if _, _, err := agentkeys.LastRecorded(tenant, recorded(t, []agentkeys.Change{valid(5, d5), valid(5, d4)})); err == nil {
		t.Fatal("two digests for one generation were read")
	}
}
