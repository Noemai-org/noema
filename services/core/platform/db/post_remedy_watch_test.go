package db_test

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// OUT-07 (ruling A1115, with SR's three conditions of docs#314; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12, INV-30; AGENT-08): the storage of Outcome's post-remedy watch
// (`post_remedy_watch`) and of the incident a late success opens (`incident`; incident_test.go). The tables have no direct write path: `post_remedy_watch_open`, `post_remedy_watch_close`
// and `incident_open` are the writers, SECURITY DEFINER, for the tenant's Outcome login alone, and a row changes state only together with a Record event of the right type, written by Outcome's
// emitter, that is already in the tenant's chain (the Record comes first, PERD 32.4). The guard trigger on the tables states the same rule, so that no path round the functions closes a watch
// without that event. All data is SYNTHETIC; the unit is a neutral pack unit id, no industry term.

const prwUnit = "syn.unit.items"

var prwBase = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// prwWorld is the slot world (decisions dec_1 to dec_3 of ten_a, dec_b1 of ten_b, the Execution and Outcome logins) with the Outcome login of ten_b, Trust's login of ten_a (it reserves the
// exposure an incident is about) and a SYNTHETIC key for the emitters that write the events.
type prwWorld struct {
	*slotWorld
	dsn     string
	outB    *pgxpool.Pool
	trustA  *pgxpool.Pool
	signers map[string]chain.Signer
	n       int
	// provisioned is true once the exposure envelope of ten_a in prwUnit exists (incident_test.go)
	provisioned bool
	// noDispatch leaves the next remedies' DISPATCH_ATTEMPTED off the Record (A1200: a remedy with no dispatch on the Record has nothing to watch)
	noDispatch bool
}

func newPRWWorld(t *testing.T) *prwWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	return newPRWWorldOn(t, admin, dsn)
}

// newPRWWorldOn seeds the world on a database that is already migrated, by whichever login migrated it.
func newPRWWorldOn(t *testing.T, admin *pgxpool.Pool, dsn string) *prwWorld {
	t.Helper()
	s := newSlotWorldOn(t, admin, dsn)
	return &prwWorld{
		slotWorld: s, dsn: dsn,
		outB:    testpg.TenantLogin(t, admin, dsn, "outcome_rw", "ten_b"),
		trustA:  testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"),
		signers: recordsig.For(t, admin, "prw", nil, "core-outcome", "core-execution"),
	}
}

// event appends one Record event of the given type, written as the emitter, through the login of the tenant (record_insert_t, as the chain writer does; the writer of v3 does not yet know
// the three governed-write types, which the database does not list either). `at` is the event's own instant.
func (w *prwWorld) event(t testing.TB, pool *pgxpool.Pool, tenant, emitter, typ string, at time.Time) string {
	t.Helper()
	return w.eventOf(t, pool, tenant, emitter, typ, at, "slot_prw1")
}

// eventOf is event with the object_ref named: a DISPATCH_ATTEMPTED names the grant it spent (A1200).
func (w *prwWorld) eventOf(t testing.TB, pool *pgxpool.Pool, tenant, emitter, typ string, at time.Time, objectRef string) string {
	t.Helper()
	return w.eventP(t, pool, tenant, emitter, typ, at, objectRef, nil)
}

// eventP is eventOf with a payload: the payload column holds it and the signed body holds its hash, as the appender writes them (A1217 reads the opening event's times from it).
func (w *prwWorld) eventP(t testing.TB, pool *pgxpool.Pool, tenant, emitter, typ string, at time.Time, objectRef string, payload any) string {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	var seq int64
	var prev string
	if err := tx.QueryRow(ctx(t), `SELECT seq, hash FROM record_lock_head_t()`).Scan(&seq, &prev); err != nil {
		t.Fatalf("lock head: %v", err)
	}
	w.n++
	id := fmt.Sprintf("recev_%s_%d", tenant, w.n)
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_prw1", WrittenBy: emitter, Actor: emitter, EventType: typ, ObjectRef: objectRef}
	// main now writes a type that only record-event.v4 has with schema_version 4.0 (REC-16, A1090): the column carries the version that is in the signed bytes
	version := chain.SchemaVersion
	if !slices.Contains(chain.EventTypes(), typ) {
		version = chain.SchemaVersionV4
	}
	payloadHash, canonPayload, err := chain.PayloadHash(payload)
	if err != nil {
		t.Fatal(err)
	}
	at = at.UTC().Truncate(time.Millisecond)
	body := chain.Body(ev, id, seq+1, prev, payloadHash, at)
	hash, err := chain.Hash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	canon, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	keyID, sig, signed, err := w.signers[emitter].SignRecordEvent(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT record_insert_t($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14::jsonb, $15, $16, $17)`,
		id, seq+1, prev, hash, emitter, typ, ev.ObjectRef, payloadHash, ev.CorrelationID, at, version, ev.Actor, string(canon), canonPayload, keyID, sig, signed); err != nil {
		t.Fatalf("append %s: %v", typ, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return id
}

// remedy is a dispatched slot of ten_a held by one decision and one grant (what a remedy leaves behind), the event that opens its watch and the window the watch covers.
type remedy struct {
	watch, decision, slot, grant, opened string
	opens, closes                        time.Time
}

// prwStamp is the layout of a timestamp in a payload, the writer's (millisecond precision, Z).
const prwStamp = "2006-01-02T15:04:05.000Z"

func (w *prwWorld) remedy(t *testing.T, n int) remedy {
	t.Helper()
	return w.remedyClosing(t, n, prwBase.Add(time.Hour))
}

// remedyClosing is a remedy whose opening event names the watch's window in its payload (A1217): opens_at the event's instant, closes_at as given.
func (w *prwWorld) remedyClosing(t *testing.T, n int, closes time.Time) remedy {
	t.Helper()
	return w.remedyWith(t, n, prwBase, closes)
}

// remedyWith names both times of the payload: opens_at need not be the event's instant, which the tests of the refusals use.
func (w *prwWorld) remedyWith(t *testing.T, n int, opensAt, closes time.Time) remedy {
	t.Helper()
	r := remedy{watch: fmt.Sprintf("prw_%d", n), decision: fmt.Sprintf("dec_%d", n), slot: fmt.Sprintf("slot_r%d", n), grant: fmt.Sprintf("grt_r%d", n), opens: prwBase, closes: closes}
	if got, err := w.reserve(t, w.execA, r.slot, "syn.cap.undo", "lk_"+r.slot, r.grant, r.decision); err != nil || got.Result != "RESERVED" {
		t.Fatalf("reserve %s: %+v, %v", r.slot, got, err)
	}
	if err := w.advance(w.execA, t, r.slot, 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	if !w.noDispatch {
		w.eventOf(t, w.execA, "ten_a", "core-execution", "DISPATCH_ATTEMPTED", r.opens.Add(-time.Minute), r.grant) // the remedy's dispatch is on the Record before its watch opens (A1200)
	}
	r.opened = w.eventP(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_OPENED", r.opens, "slot_prw1", map[string]any{
		"post_remedy_watch_id": r.watch, "decision_id": r.decision, "slot_key": r.slot, "grant_id": r.grant, "opens_at": opensAt.UTC().Format(prwStamp), "closes_at": closes.UTC().Format(prwStamp)})
	return r
}

func (w *prwWorld) open(pool *pgxpool.Pool, t testing.TB, r remedy) error {
	_, err := pool.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, $4, $5, $6)`, r.watch, r.decision, r.slot, 1, r.grant, r.opened) // A1217: no window and no instant, the database copies both from the opening event
	return err
}

func (w *prwWorld) mustOpen(t *testing.T, r remedy) {
	t.Helper()
	if err := w.open(w.outA, t, r); err != nil {
		t.Fatalf("open %s: %v", r.watch, err)
	}
}

// prwHash is the verifier's evidence hash of a late success (A1133): sha256: and 64 lower-case hex digits, the shape every hash of the repository has.
const prwHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// hashFor is the evidence hash a close of that result carries: a late success carries one (A1133), a close with no late success carries none.
func hashFor(result string) string {
	if result == "LATE_SUCCESS" {
		return prwHash
	}
	return ""
}

func (w *prwWorld) closeWatch(pool *pgxpool.Pool, t testing.TB, watch, result, incident, event string) error {
	return w.closeWatchH(pool, t, watch, result, incident, hashFor(result), event)
}

// closeWatchH is the close with an explicit evidence hash ("" is NULL): post_remedy_watch_close(watch, result, incident, evidence_hash, closing event).
func (w *prwWorld) closeWatchH(pool *pgxpool.Pool, t testing.TB, watch, result, incident, hash, event string) error {
	_, err := pool.Exec(ctx(t), `SELECT post_remedy_watch_close($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5)`, watch, result, incident, hash, event)
	return err
}

type watchRow struct {
	State, Result, Incident, ClosedEvent, EvidenceHash string
	ClosedAt                                           *time.Time
}

// row reads a watch as the administrator (a superuser, which row security does not bind), so what a login sees is never what the test reads.
func (w *prwWorld) row(t testing.TB, watch string) watchRow {
	t.Helper()
	var r watchRow
	if err := w.admin.QueryRow(ctx(t), `SELECT state, coalesce(result, ''), coalesce(incident_id, ''), coalesce(closed_event_id, ''), coalesce(evidence_hash, ''), closed_at FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, watch).
		Scan(&r.State, &r.Result, &r.Incident, &r.ClosedEvent, &r.EvidenceHash, &r.ClosedAt); err != nil {
		t.Fatalf("read %s: %v", watch, err)
	}
	return r
}

func (w *prwWorld) mustStayOpen(t *testing.T, watch string) {
	t.Helper()
	if r := w.row(t, watch); r.State != "OPEN" || r.Result != "" || r.ClosedAt != nil || r.ClosedEvent != "" || r.Incident != "" || r.EvidenceHash != "" {
		t.Fatalf("watch %s changed: %+v", watch, r)
	}
}

// REQ-VER-007 (the post-remedy watch), REQ-AUD-001: a watch is created OPEN, with the window it covers, and with the Record event that opened it.
func TestAWatchIsCreatedOpenWithItsOpeningEvent(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	w.mustStayOpen(t, r.watch)
	var tenant, decision, slot, grant, opened string
	var epoch int
	var opens, closes time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, opened_event_id FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, r.watch).
		Scan(&tenant, &decision, &slot, &epoch, &grant, &opens, &closes, &opened); err != nil {
		t.Fatal(err)
	}
	if tenant != "ten_a" || decision != r.decision || slot != r.slot || epoch != 1 || grant != r.grant || !opens.Equal(r.opens) || !closes.Equal(r.closes) || opened != r.opened {
		t.Fatalf("stored %s %s %s %d %s %v %v %s", tenant, decision, slot, epoch, grant, opens, closes, opened)
	}
}

// INV-37, REQ-AUD-001: a watch opens only on its own Record event: it must exist in this tenant's chain, be a POST_REMEDY_WATCH_OPENED, and be written by Outcome (A1113). Nothing else opens one.
func TestAWatchOpensOnlyOnItsOpeningRecordEvent(t *testing.T) {
	w := newPRWWorld(t)
	good := w.remedy(t, 1)
	bad := map[string]string{
		"no such event":               "recev_not_in_the_chain",
		"an event of another type":    w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", prwBase),
		"an event of another emitter": w.event(t, w.execA, "ten_a", "core-execution", "POST_REMEDY_WATCH_OPENED", prwBase),
		"an event of another tenant":  w.event(t, w.outB, "ten_b", "core-outcome", "POST_REMEDY_WATCH_OPENED", prwBase),
	}
	for name, ev := range bad {
		r := good
		r.opened = ev
		wantState(t, w.open(w.outA, t, r), "23")
		if n := countRows(t, w.admin, "post_remedy_watch"); n != 0 {
			t.Fatalf("%s: %d watches stored", name, n)
		}
	}
	w.mustOpen(t, good)
}

// INV-37, AGENT-08: a watch is of a remedy that was dispatched: the slot (key and epoch) must exist in this tenant, have left RESERVED, and be held by the watch's decision and grant.
func TestAWatchNeedsADispatchedSlotHeldByItsDecisionAndGrant(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	for name, mutate := range map[string]func(*remedy, *int){
		"another decision":   func(x *remedy, _ *int) { x.decision = "dec_2" },
		"another grant":      func(x *remedy, _ *int) { x.grant = "grt_other" },
		"another slot":       func(x *remedy, _ *int) { x.slot = "slot_missing" },
		"another epoch":      func(x *remedy, e *int) { *e = 2 },
		"a decision of none": func(x *remedy, _ *int) { x.decision = "dec_nobody" },
	} {
		x, epoch := r, 1
		mutate(&x, &epoch)
		_, err := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, $4, $5, $6)`, x.watch, x.decision, x.slot, epoch, x.grant, x.opened)
		if err == nil {
			t.Fatalf("%s: the watch opened", name)
		}
		wantState(t, err, "23")
	}
	// a slot that was reserved and never dispatched has nothing to watch
	r2 := w.remedy(t, 2)
	if _, err := w.reserve(t, w.execA, "slot_never", "syn.cap.undo", "lk_never", "grt_never", "dec_3"); err != nil {
		t.Fatal(err)
	}
	r3 := remedy{watch: "prw_3", decision: "dec_3", slot: "slot_never", grant: "grt_never", opened: r2.opened, opens: r2.opens, closes: r2.closes}
	wantState(t, w.open(w.outA, t, r3), "23")
	if n := countRows(t, w.admin, "post_remedy_watch"); n != 0 {
		t.Fatalf("%d watches stored after refusals", n)
	}
}

// REQ-VER-007: a remedy has one watch (the exposure it reserved is one entry, REQ-TRU-014): a replay of the open, and a second watch of the same decision, are refused.
func TestAMalformedWatchIdIsRefusedAndOneRemedyHasOneWatch(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	for name, x := range map[string]remedy{
		"a malformed id": {watch: "prw 1", decision: r.decision, slot: r.slot, grant: r.grant, opened: r.opened, opens: r.opens, closes: r.closes},
	} {
		if err := w.open(w.outA, t, x); err == nil {
			t.Fatalf("%s: the watch opened", name)
		}
	}
	w.mustOpen(t, r)
	wantSQLState(t, w.open(w.outA, t, r), "23505") // the replay
	second := r
	second.watch = "prw_second"
	second.opened = w.eventP(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_OPENED", prwBase, "slot_prw1", map[string]any{"post_remedy_watch_id": second.watch, "decision_id": r.decision, "slot_key": r.slot, "grant_id": r.grant,
		"opens_at": prwBase.Format(prwStamp), "closes_at": r.closes.Format(prwStamp)})
	wantSQLState(t, w.open(w.outA, t, second), "23505") // a second watch of the same remedy
	if n := countRows(t, w.admin, "post_remedy_watch"); n != 1 {
		t.Fatalf("%d watches, want 1", n)
	}
}

// REQ-VER-007, REQ-AUD-001, INV-37: a watch closes once, with a Record event of type POST_REMEDY_WATCH_CLOSED that Outcome wrote, and `closed_at` is that event's own instant, never the caller's.
func TestAWatchClosesOnceWithItsClosingRecordEvent(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	at := r.closes.Add(15 * time.Minute)
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", at)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatalf("close: %v", err)
	}
	got := w.row(t, r.watch)
	if got.State != "CLOSED" || got.Result != "NO_LATE_SUCCESS" || got.ClosedEvent != closing || got.Incident != "" || got.ClosedAt == nil || !got.ClosedAt.Equal(at) {
		t.Fatalf("closed watch: %+v, want CLOSED NO_LATE_SUCCESS by %s at %v", got, closing, at)
	}
	// a second close, with a second genuine event, and a replay of the first, change nothing
	again := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", at.Add(time.Minute))
	wantState(t, w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", again), "23")
	wantState(t, w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing), "23")
	if after := w.row(t, r.watch); after.ClosedEvent != closing || !after.ClosedAt.Equal(at) {
		t.Fatalf("a refused second close moved the row: %+v", after)
	}
}

// INV-37, REQ-AUD-001: no close without the right Record event. Each refusal leaves the watch OPEN.
func TestAWatchDoesNotCloseWithoutTheRightRecordEvent(t *testing.T) {
	w := newPRWWorld(t)
	r1, r2 := w.remedy(t, 1), w.remedy(t, 2)
	w.mustOpen(t, r1)
	w.mustOpen(t, r2)
	after := r1.closes.Add(time.Minute)
	foreign := w.event(t, w.outB, "ten_b", "core-outcome", "POST_REMEDY_WATCH_CLOSED", after)
	wrongType := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", after)
	wrongEmitter := w.event(t, w.execA, "ten_a", "core-execution", "POST_REMEDY_WATCH_CLOSED", after)
	for name, ev := range map[string]string{
		"no event named":                    "",
		"an event that is not in the chain": "recev_made_up",
		"an event of another tenant":        foreign,
		"an event of another type":          wrongType,
		"an event of another emitter":       wrongEmitter,
		"the opening event itself":          r1.opened,
	} {
		if err := w.closeWatch(w.outA, t, r1.watch, "NO_LATE_SUCCESS", "", ev); err == nil {
			t.Fatalf("%s: the watch closed", name)
		}
		wantState(t, w.closeWatch(w.outA, t, r1.watch, "NO_LATE_SUCCESS", "", ev), "23")
		w.mustStayOpen(t, r1.watch)
	}
	// the result is one of two names, and a result with no incident (or an incident with no late success) is incoherent
	good := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", after)
	wantState(t, w.closeWatch(w.outA, t, r1.watch, "SOMETHING_ELSE", "", good), "23")
	wantState(t, w.closeWatch(w.outA, t, r1.watch, "LATE_SUCCESS", "", good), "23")
	wantState(t, w.closeWatch(w.outA, t, r1.watch, "NO_LATE_SUCCESS", "inc_1", good), "23")
	w.mustStayOpen(t, r1.watch)
	// one event closes one watch: once r1 is closed by it, r2 cannot use it
	if err := w.closeWatch(w.outA, t, r1.watch, "NO_LATE_SUCCESS", "", good); err != nil {
		t.Fatal(err)
	}
	wantSQLState(t, w.closeWatch(w.outA, t, r2.watch, "NO_LATE_SUCCESS", "", good), "23505")
	w.mustStayOpen(t, r2.watch)
}

// INV-37 (an exposure is released only when the watch has closed with no late success, A893): a watch cannot close with NO_LATE_SUCCESS before its window ends, and a closing event cannot
// precede the event that opened the watch.
func TestAWatchClosesWithNoLateSuccessOnlyAfterItsWindow(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	early := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes.Add(-time.Second))
	wantState(t, w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", early), "23")
	w.mustStayOpen(t, r.watch)
	exactly := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", exactly); err != nil {
		t.Fatalf("a close exactly at the end of the window: %v", err)
	}

	// an event appended before the watch's opening event (a lower position in the chain) cannot close it
	w2 := newPRWWorld(t)
	stale := w2.event(t, w2.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", prwBase.Add(3*time.Hour))
	r2 := w2.remedy(t, 1)
	w2.mustOpen(t, r2)
	wantState(t, w2.closeWatch(w2.outA, t, r2.watch, "NO_LATE_SUCCESS", "", stale), "23")
	w2.mustStayOpen(t, r2.watch)
}

// A1133 (D5), INV-37, REQ-VER-007: the watch records a late success: a close with LATE_SUCCESS carries the verifier's evidence hash (sha256: and 64 lower-case hex digits), a close with no late success
// carries none, and an OPEN watch has none. The reader returns it. The hash is a column of the watch and not a finding row: no function here writes an effect finding against any slot.
func TestAWatchRecordsTheEvidenceHashOfALateSuccessAndNothingElse(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
		t.Fatal(err)
	}
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.opens.Add(11*time.Minute))
	findings := w.countFindings(t)
	for name, hash := range map[string]string{
		"no hash":                  "",
		"a hash with no algorithm": strings.TrimPrefix(prwHash, "sha256:"),
		"upper-case hex":           "sha256:" + strings.Repeat("A", 64),
		"63 digits":                "sha256:" + strings.Repeat("a", 63),
		"65 digits":                "sha256:" + strings.Repeat("a", 65),
		"a non-hex digit":          "sha256:" + strings.Repeat("a", 63) + "g",
		"another algorithm":        "sha512:" + strings.Repeat("a", 64),
		"free text":                "the verifier says so",
	} {
		err := w.closeWatchH(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", hash, closing)
		if err == nil {
			t.Fatalf("%s: the watch closed on a late success", name)
		}
		wantState(t, err, "23")
		w.mustStayOpen(t, r.watch)
	}
	if err := w.closeWatchH(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", prwHash, closing); err != nil {
		t.Fatalf("close on a late success with a well-formed hash: %v", err)
	}
	if got := w.row(t, r.watch); got.State != "CLOSED" || got.Result != "LATE_SUCCESS" || got.EvidenceHash != prwHash || got.Incident != "inc_1" {
		t.Fatalf("watch: %+v", got)
	}
	var fromReader string
	if err := w.outA.QueryRow(ctx(t), `SELECT evidence_hash FROM post_remedy_watch_read($1)`, r.watch).Scan(&fromReader); err != nil || fromReader != prwHash {
		t.Fatalf("post_remedy_watch_read returns the evidence hash %q (%v), want %q", fromReader, err, prwHash)
	}
	if n := w.countFindings(t); n != findings {
		t.Fatalf("%d findings after the close, %d before: a watch closes with no finding row (A1133)", n, findings)
	}

	// a close with no late success carries no hash, however well formed; and the list reader returns the column too
	r2 := w.remedy(t, 2)
	w.mustOpen(t, r2)
	none := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r2.closes)
	wantState(t, w.closeWatchH(w.outA, t, r2.watch, "NO_LATE_SUCCESS", "", prwHash, none), "23")
	w.mustStayOpen(t, r2.watch)
	var listed *string
	if err := w.outA.QueryRow(ctx(t), `SELECT evidence_hash FROM post_remedy_watch_list_open(10)`).Scan(&listed); err != nil || listed != nil {
		t.Fatalf("post_remedy_watch_list_open returns evidence_hash %v (%v) for an open watch, want NULL", listed, err)
	}
	if err := w.closeWatchH(w.outA, t, r2.watch, "NO_LATE_SUCCESS", "", "", none); err != nil {
		t.Fatal(err)
	}
	if got := w.row(t, r2.watch); got.EvidenceHash != "" {
		t.Fatalf("a close with no late success stored the hash %q", got.EvidenceHash)
	}
}

// A1133 (the rule is on the table): a writer that skips the functions cannot store a hash on an OPEN watch, nor close a watch on a late success without a well-formed one.
func TestTheTableRefusesAnEvidenceHashOutOfPlace(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	if _, err := w.admin.Exec(ctx(t), `UPDATE post_remedy_watch SET evidence_hash = $1`, prwHash); err == nil {
		t.Fatal("a hash was stored on an OPEN watch")
	}
	w.mustStayOpen(t, r.watch)
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT string_agg(pg_get_constraintdef(oid), ' ') FROM pg_constraint WHERE conrelid = 'public.post_remedy_watch'::regclass AND contype = 'c'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "evidence_hash") || !strings.Contains(def, "sha256:") {
		t.Fatalf("no check constraint states the shape of evidence_hash: %s", def)
	}
}

// REQ-AUD-001, INV-37 (SR's condition 3): no path changes a watch without the Record event. Even the owner (a superuser here, which row security does not bind) cannot close a watch, change its
// identity, change a closed one, delete it or truncate the table: the guard trigger asks the Record, and the immutability triggers refuse the rest.
func TestNoPathChangesAWatchWithoutARecordEvent(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	for name, stmt := range map[string]string{
		"close with an event id that is not in the chain": `UPDATE post_remedy_watch SET state = 'CLOSED', result = 'NO_LATE_SUCCESS', closed_at = now(), closed_event_id = 'recev_made_up'`,
		"close with no event id":                          `UPDATE post_remedy_watch SET state = 'CLOSED', result = 'NO_LATE_SUCCESS', closed_at = now()`,
		"set a result and leave it OPEN":                  `UPDATE post_remedy_watch SET result = 'NO_LATE_SUCCESS'`,
		"move the window":                                 `UPDATE post_remedy_watch SET closes_at = closes_at - interval '1 hour'`,
		"change the decision":                             `UPDATE post_remedy_watch SET decision_id = 'dec_2'`,
		"change the opening event":                        `UPDATE post_remedy_watch SET opened_event_id = 'recev_other'`,
		"change the tenant":                               `UPDATE post_remedy_watch SET tenant_id = 'ten_b'`,
		"delete":                                          `DELETE FROM post_remedy_watch`,
		"truncate":                                        `TRUNCATE post_remedy_watch`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Fatalf("%s: the statement went through", name)
		}
		w.mustStayOpen(t, r.watch)
	}
	// a watch cannot be inserted already closed, or with a closing event: it is created OPEN
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, result, closed_at, opened_event_id, closed_event_id)
		SELECT 'prw_direct', tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, 'CLOSED', 'NO_LATE_SUCCESS', closes_at, 'recev_x', 'recev_y' FROM post_remedy_watch`); err == nil {
		t.Fatal("a watch was inserted already closed")
	}
	if n := countRows(t, w.admin, "post_remedy_watch"); n != 1 {
		t.Fatalf("%d watches, want 1", n)
	}
	// and a closed watch never changes again, by any path
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"reopen":        `UPDATE post_remedy_watch SET state = 'OPEN', result = NULL, closed_at = NULL, closed_event_id = NULL`,
		"change result": `UPDATE post_remedy_watch SET result = 'LATE_SUCCESS'`,
		"touch nothing": `UPDATE post_remedy_watch SET state = state`,
		"delete":        `DELETE FROM post_remedy_watch`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Fatalf("closed watch, %s: the statement went through", name)
		}
	}
	if got := w.row(t, r.watch); got.State != "CLOSED" || got.ClosedEvent != closing {
		t.Fatalf("closed watch moved: %+v", got)
	}
}

// REQ-AUD-001, INV-37 (SR's condition 3): the rule is on the table, not only in the three functions. A writer that skips them (a future function, a mistake) still meets the guard trigger: here a
// test-only SECURITY DEFINER function of the administrator (a superuser, which row security does not bind) updates the table as a mapped Outcome login's session, and every close that breaks
// the rule is refused while the one that keeps it goes through.
func TestTheGuardRefusesAWriterThatSkipsTheFunctions(t *testing.T) {
	w := newPRWWorld(t)
	r1, r2 := w.remedy(t, 1), w.remedy(t, 2)
	w.mustOpen(t, r1)
	w.mustOpen(t, r2)
	if _, err := w.admin.Exec(ctx(t), `CREATE FUNCTION prw_raw_close(p_watch text, p_result text, p_incident text, p_hash text, p_event text, p_at timestamptz) RETURNS void LANGUAGE sql SECURITY DEFINER AS
		$$ UPDATE post_remedy_watch SET state = 'CLOSED', result = p_result, incident_id = p_incident, evidence_hash = p_hash, closed_event_id = p_event, closed_at = p_at WHERE post_remedy_watch_id = p_watch $$`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = w.admin.Exec(ctx(t), `DROP FUNCTION IF EXISTS prw_raw_close(text, text, text, text, text, timestamptz)`)
	})
	if _, err := w.admin.Exec(ctx(t), `GRANT EXECUTE ON FUNCTION prw_raw_close(text, text, text, text, text, timestamptz) TO outcome_rw`); err != nil {
		t.Fatal(err)
	}
	raw := func(watch, result, incident, event string, at time.Time) error {
		_, err := w.outA.Exec(ctx(t), `SELECT prw_raw_close($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6)`, watch, result, incident, hashFor(result), event, at)
		return err
	}
	after := r1.closes.Add(time.Minute)
	good := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", after)
	wrongType := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", after)
	wrongEmitter := w.event(t, w.execA, "ten_a", "core-execution", "POST_REMEDY_WATCH_CLOSED", after)
	early := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r1.closes.Add(-time.Minute))
	for name, err := range map[string]error{
		"a closing instant that is not the event's":     raw(r1.watch, "NO_LATE_SUCCESS", "", good, after.Add(time.Second)),
		"an event of another type":                      raw(r1.watch, "NO_LATE_SUCCESS", "", wrongType, after),
		"an event of another emitter":                   raw(r1.watch, "NO_LATE_SUCCESS", "", wrongEmitter, after),
		"no late success before the window is over":     raw(r1.watch, "NO_LATE_SUCCESS", "", early, r1.closes.Add(-time.Minute)),
		"an event that is not in the chain":             raw(r1.watch, "NO_LATE_SUCCESS", "", "recev_made_up", after),
		"the opening event":                             raw(r1.watch, "NO_LATE_SUCCESS", "", r1.opened, r1.opens),
		"a late success with no incident":               raw(r1.watch, "LATE_SUCCESS", "", good, after),
		"a late success naming an incident that is not": raw(r1.watch, "LATE_SUCCESS", "inc_none", good, after),
	} {
		if err == nil {
			t.Fatalf("%s: the close went through", name)
		}
		wantState(t, err, "23")
		w.mustStayOpen(t, r1.watch)
	}
	if err := raw(r1.watch, "NO_LATE_SUCCESS", "", good, after); err != nil {
		t.Fatalf("a close that keeps the rule, written by a path that is not the function: %v", err)
	}
	// the same event, a second watch: refused (an event closes one watch)
	wantSQLState(t, raw(r2.watch, "NO_LATE_SUCCESS", "", good, after), "23505")
	w.mustStayOpen(t, r2.watch)
}

// REQ-SEC-004, INV-11, INV-12, AGENT-22 (the four powers stay separate; Outcome never gets trust_rw): only the tenant's Outcome login calls the writers and the readers. Trust's and Execution's
// logins, every other power, an Outcome login that no tenant is mapped to, and a role that holds nothing are refused with 42501, and no row is written.
func TestOnlyTheTenantsOutcomeLoginCallsTheWatchFunctions(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	u, err := url.Parse(w.dsn)
	if err != nil {
		t.Fatal(err)
	}
	unmapped := "prw_unmapped_" + strings.TrimPrefix(u.Path, "/")
	if _, err := w.admin.Exec(ctx(t), `CREATE ROLE "`+unmapped+`" LOGIN IN ROLE outcome_rw`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = w.admin.Exec(ctx(t), `DROP ROLE IF EXISTS "`+unmapped+`"`) })
	logins := map[string]*pgxpool.Pool{"trust": w.trustA, "execution": w.execA, "an unmapped Outcome login": loginAs(t, w.dsn, unmapped)}
	for name, pool := range logins {
		wantSQLState(t, w.open(pool, t, r), denied)
		wantSQLState(t, w.closeWatch(pool, t, r.watch, "NO_LATE_SUCCESS", "", r.opened), denied)
		_, err := pool.Exec(ctx(t), `SELECT * FROM post_remedy_watch_read($1)`, r.watch)
		wantSQLState(t, err, denied)
		_, err = pool.Exec(ctx(t), `SELECT * FROM post_remedy_watch_list_open(10)`)
		wantSQLState(t, err, denied)
		if name == "" {
			t.Fatal("a login with no name")
		}
	}
	if n := countRows(t, w.admin, "post_remedy_watch"); n != 0 {
		t.Fatalf("%d watches stored by logins that may not write", n)
	}
	// the privileges themselves: no function is executable by PUBLIC, by Trust or by Execution, and the helper that reads the Record is the migration role's alone
	rows, err := w.admin.Query(ctx(t), `SELECT p.proname, p.oid::regprocedure::text, r.rolname, has_function_privilege(r.rolname, p.oid, 'EXECUTE'), has_function_privilege('public', p.oid, 'EXECUTE')
		FROM pg_proc p, pg_roles r
		WHERE p.pronamespace = 'public'::regnamespace AND p.proname = ANY($1) AND r.rolname = ANY($2)`,
		[]string{"post_remedy_watch_open", "post_remedy_watch_close", "incident_open", "post_remedy_watch_read", "post_remedy_watch_list_open", "incident_read", "record_event_lookup"}, runtimeRoles)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var name, sig, role string
		var can, public bool
		if err := rows.Scan(&name, &sig, &role, &can, &public); err != nil {
			t.Fatal(err)
		}
		seen[name] = true
		want := role == "outcome_rw"
		if name == "record_event_lookup" {
			want = role == "record_append" // the owner of the helper that reads the Record; no power may call it
		}
		if can != want || public {
			t.Errorf("%s: %s can execute = %v (want %v), PUBLIC can = %v", sig, role, can, want, public)
		}
	}
	for _, name := range []string{"post_remedy_watch_open", "post_remedy_watch_close", "incident_open", "post_remedy_watch_read", "post_remedy_watch_list_open", "incident_read", "record_event_lookup"} {
		if !seen[name] {
			t.Errorf("the function %s does not exist", name)
		}
	}
	// the migration role's definer functions call the helper that reads the Record, and only they do
	var migrator bool
	if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('noema_migrator', 'public.record_event_lookup(text)', 'EXECUTE')`).Scan(&migrator); err != nil || !migrator {
		t.Errorf("noema_migrator cannot execute record_event_lookup (%v)", err)
	}
}

// REQ-SEC-004, INV-11 (SR's condition 3: REVOKE ALL FROM PUBLIC, forced row security): no role holds any privilege on either table, PUBLIC included, and both tables force row-level security
// with policies bound to the login's tenant. No power writes the table except through the functions.
func TestNoRoleHoldsAPrivilegeOnTheWatchOrIncidentTables(t *testing.T) {
	pool := migrated(t)
	for _, table := range []string{"post_remedy_watch", "incident"} {
		var enabled, forced bool
		if err := pool.QueryRow(ctx(t), `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = ('public.' || $1)::regclass`, table).Scan(&enabled, &forced); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if !enabled || !forced {
			t.Errorf("%s: row security enabled=%v forced=%v, want both", table, enabled, forced)
		}
		for _, role := range append([]string{"public"}, runtimeRoles...) {
			for _, verb := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
				var can bool
				if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege($1, $2, $3)`, role, "public."+table, verb).Scan(&can); err != nil {
					t.Fatal(err)
				}
				if can {
					t.Errorf("%s holds %s on %s", role, verb, table)
				}
			}
		}
		var policies int
		if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM pg_policies WHERE schemaname = 'public' AND tablename = $1`, table).Scan(&policies); err != nil || policies == 0 {
			t.Errorf("%s has %d policies (%v)", table, policies, err)
		}
	}
}

// REQ-SEC-004, INV-12: row-level security is FORCEd, so the owner is held to it too. The non-superuser migration login owns the tables it created (as in the deployment), and with no tenant mapped, a statement reads none of a tenant's rows that a mapped login wrote and inserts none, where the superuser (which row security does not bind) reads them.
func TestTheOwnerOfTheWatchAndIncidentTablesIsHeldToRowSecurity(t *testing.T) {
	admin, mig, dsn := exposureNonSuperMigrated(t)
	w := newPRWWorldOn(t, admin, dsn)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	var seen int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch`).Scan(&seen); err != nil || seen != 1 {
		t.Fatalf("the superuser reads %d watches (%v), want 1", seen, err)
	}
	tx, err := mig.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	var hidden int
	if err := tx.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM post_remedy_watch) + (SELECT count(*) FROM incident)`).Scan(&hidden); err != nil || hidden != 0 {
		t.Fatalf("the owner reads %d rows with no tenant mapped (%v), want 0: row security is not forced", hidden, err)
	}
	if tag, err := tx.Exec(ctx(t), `UPDATE post_remedy_watch SET closes_at = closes_at`); err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("the owner updated %d watches (%v), want none", tag.RowsAffected(), err)
	}
	if _, err := tx.Exec(ctx(t), `SAVEPOINT s`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `INSERT INTO post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id)
		VALUES ('prw_owner', 'ten_a', 'dec_1', 'slot_r1', 1, 'grt_r1', now(), now() + interval '1 hour', 'OPEN', 'recev_x')`); err == nil {
		t.Fatal("the owner inserted a watch for a tenant it is not mapped to")
	}
}

// REQ-SEC-004, INV-11, INV-12 (cross-tenant): a login of tenant B sees, opens, closes and lists nothing of tenant A, through the functions that are the only path.
func TestATenantBLoginTouchesNothingOfTenantAsWatches(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	w.mustOpen(t, r)
	closing := w.event(t, w.outB, "ten_b", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes.Add(time.Hour))
	wantState(t, w.closeWatch(w.outB, t, r.watch, "NO_LATE_SUCCESS", "", closing), "23") // no such watch for tenant B
	openedB := w.event(t, w.outB, "ten_b", "core-outcome", "POST_REMEDY_WATCH_OPENED", prwBase)
	wantState(t, w.open(w.outB, t, remedy{watch: "prw_b", decision: r.decision, slot: r.slot, grant: r.grant, opened: openedB, opens: r.opens, closes: r.closes}), "23") // tenant A's slot is no slot of tenant B's
	var n int
	if err := w.outB.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch_read($1)`, r.watch).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tenant B reads %d of tenant A's watch (%v)", n, err)
	}
	if err := w.outB.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch_list_open(100)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tenant B lists %d open watches of tenant A (%v)", n, err)
	}
	if err := w.outA.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch_read($1)`, r.watch).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tenant A reads %d of its own watch (%v)", n, err)
	}
	w.mustStayOpen(t, r.watch)
	// tenant B's own remedy opens a watch of the same id, for itself, and the two never meet
	if _, err := w.reserve(t, w.execB, "slot_b1", "syn.cap.undo", "lk_b", "grt_b1", "dec_b1"); err != nil {
		t.Fatal(err)
	}
	if err := w.advance(w.execB, t, "slot_b1", 1, "DISPATCHED"); err != nil {
		t.Fatal(err)
	}
	w.eventOf(t, w.execB, "ten_b", "core-execution", "DISPATCH_ATTEMPTED", prwBase.Add(-time.Minute), "grt_b1")
	opened := w.eventP(t, w.outB, "ten_b", "core-outcome", "POST_REMEDY_WATCH_OPENED", prwBase, "slot_prw1", map[string]any{"post_remedy_watch_id": r.watch, "decision_id": "dec_b1", "slot_key": "slot_b1", "grant_id": "grt_b1",
		"opens_at": prwBase.Format(prwStamp), "closes_at": r.closes.Format(prwStamp)})
	if _, err := w.outB.Exec(ctx(t), `SELECT post_remedy_watch_open($1, 'dec_b1', 'slot_b1', 1, 'grt_b1', $2)`, r.watch, opened); err != nil {
		t.Fatalf("tenant B's own watch of the same id: %v", err)
	}
	if err := w.outA.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch_list_open(100)`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tenant A lists %d open watches (%v), want its own 1", n, err)
	}
}

// REQ-VER-007: the readers return the watch as stored, and the list is the open watches, the one whose window ends first at the head.
func TestTheWatchReadersReturnTheTenantsOwnWatches(t *testing.T) {
	w := newPRWWorld(t)
	r1 := w.remedy(t, 1)
	r2 := w.remedyClosing(t, 2, r1.closes.Add(-30*time.Minute)) // the window is the opening event's (A1217): r2's ends first
	w.mustOpen(t, r1)
	w.mustOpen(t, r2)
	rows, err := w.outA.Query(ctx(t), `SELECT post_remedy_watch_id FROM post_remedy_watch_list_open(10)`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if strings.Join(ids, ",") != r2.watch+","+r1.watch {
		t.Fatalf("open watches %v, want %s then %s (the window that ends first first)", ids, r2.watch, r1.watch)
	}
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r2.closes)
	if err := w.closeWatch(w.outA, t, r2.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatal(err)
	}
	var state, result string
	if err := w.outA.QueryRow(ctx(t), `SELECT state, coalesce(result, '') FROM post_remedy_watch_read($1)`, r2.watch).Scan(&state, &result); err != nil || state != "CLOSED" || result != "NO_LATE_SUCCESS" {
		t.Fatalf("read %s %s (%v)", state, result, err)
	}
	if _, err := w.outA.Exec(ctx(t), `SELECT * FROM post_remedy_watch_list_open(0)`); err == nil {
		t.Fatal("a list of no rows is a malformed call")
	}
}

// REQ-DATA-001, REQ-VER-007: every query path has a named index, and the guard and immutability triggers are enabled ALWAYS (not switched off by session_replication_role).
func TestTheWatchAndIncidentTablesHaveTheirNamedIndexesAndAlwaysOnTriggers(t *testing.T) {
	pool := migrated(t)
	for table, want := range map[string][]string{
		"post_remedy_watch": {"post_remedy_watch_pkey", "post_remedy_watch_decision_key", "post_remedy_watch_opened_event_key", "post_remedy_watch_closed_event_key", "post_remedy_watch_open_due_idx", "post_remedy_watch_slot_idx", "post_remedy_watch_incident_idx"},
		"incident":          {"incident_pkey", "incident_decision_key", "incident_opened_event_key", "incident_open_idx", "incident_slot_idx"},
	} {
		rows, err := pool.Query(ctx(t), `SELECT indexname FROM pg_indexes WHERE schemaname = 'public' AND tablename = $1`, table)
		if err != nil {
			t.Fatal(err)
		}
		have := map[string]bool{}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			have[n] = true
		}
		rows.Close()
		for _, n := range want {
			if !have[n] {
				t.Errorf("%s has no index named %s (has %v)", table, n, sortedKeys(have))
			}
		}
		for n := range have {
			if !regexp.MustCompile(`^(` + table + `)_[a-z_]+$`).MatchString(n) {
				t.Errorf("%s: the index %s is not named for its table", table, n)
			}
		}
		trg, err := pool.Query(ctx(t), `SELECT tgname, tgenabled::text FROM pg_trigger WHERE tgrelid = ('public.' || $1)::regclass AND NOT tgisinternal`, table)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for trg.Next() {
			var name, enabled string
			if err := trg.Scan(&name, &enabled); err != nil {
				t.Fatal(err)
			}
			n++
			if enabled != "A" {
				t.Errorf("%s: trigger %s is enabled %q, want A (always)", table, name, enabled)
			}
		}
		trg.Close()
		if n == 0 {
			t.Errorf("%s has no trigger", table)
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// No cascade, no float, timestamps in UTC, NOT NULL by default (AGENTS section 7, PLT-06): the columns of the two tables, read from the catalog.
func TestTheWatchAndIncidentColumnsFollowTheDatabaseRules(t *testing.T) {
	pool := migrated(t)
	var cascades int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM pg_constraint c WHERE c.contype = 'f' AND c.confdeltype = 'c' AND c.conrelid IN ('public.post_remedy_watch'::regclass, 'public.incident'::regclass)`).Scan(&cascades); err != nil || cascades != 0 {
		t.Fatalf("%d cascading foreign keys (%v)", cascades, err)
	}
	rows, err := pool.Query(ctx(t), `SELECT table_name, column_name, data_type, is_nullable FROM information_schema.columns WHERE table_schema = 'public' AND table_name IN ('post_remedy_watch', 'incident') ORDER BY 1, ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	nullable := map[string]bool{"post_remedy_watch.result": true, "post_remedy_watch.closed_at": true, "post_remedy_watch.incident_id": true, "post_remedy_watch.evidence_hash": true, "post_remedy_watch.closed_event_id": true}
	cols := 0
	for rows.Next() {
		var table, col, typ, null string
		if err := rows.Scan(&table, &col, &typ, &null); err != nil {
			t.Fatal(err)
		}
		cols++
		if (null == "YES") != nullable[table+"."+col] {
			t.Errorf("%s.%s nullable=%s", table, col, null)
		}
		if strings.Contains(typ, "double") || strings.Contains(typ, "real") || strings.Contains(typ, "numeric") || typ == "timestamp without time zone" {
			t.Errorf("%s.%s is %s", table, col, typ)
		}
	}
	if cols == 0 {
		t.Fatal("no columns found: the tables do not exist")
	}
	for _, col := range []string{"tenant_id"} {
		for _, table := range []string{"post_remedy_watch", "incident"} {
			var n int
			if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2 AND is_nullable = 'NO'`, table, col).Scan(&n); err != nil || n != 1 {
				t.Errorf("%s has no NOT NULL %s", table, col)
			}
		}
	}
}

// Only the three writers change either table (SR's condition 3: no update or delete path that can close a watch or an incident without a Record event). A function body that inserts into or
// updates one of the tables is one of these three; nothing else, and nothing deletes.
func TestOnlyTheThreeWritersChangeTheWatchAndIncidentTables(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `SELECT p.proname FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prokind = 'f'
		AND pg_get_functiondef(p.oid) ~* '(insert\s+into|update|delete\s+from|truncate)\s+(table\s+)?(public\.)?(post_remedy_watch|incident)\M' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
	}
	// A1168: opening an incident also writes the watch row (has_incident), and the guard trigger of the incident table does it for every writer, so that function is the fourth
	if want := "incident_guard,incident_open,post_remedy_watch_close,post_remedy_watch_open"; strings.Join(got, ",") != want {
		t.Fatalf("functions that write the tables: %v, want %s", got, want)
	}
}

// REQ-DATA-001 (forward-only): a database that holds every migration before this one, with its rows, takes this one and keeps them; the tables are new and empty. The file is found by name, so a
// renumbering at merge (A34) does not break the test.
func TestTheWatchMigrationUpgradesADatabaseThatHoldsTheEarlierOnes(t *testing.T) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	number := regexp.MustCompile(`^([0-9]{4})_.*\.sql$`)
	mine := 0
	for _, e := range entries {
		if m := number.FindStringSubmatch(e.Name()); m != nil && strings.HasSuffix(e.Name(), "_post_remedy_watch_and_incident.sql") {
			mine, _ = strconv.Atoi(m[1])
		}
	}
	if mine < 64 {
		t.Fatalf("the migration of the watch and incident tables is %d: it is not numbered 0064 or above (A1115), or is missing", mine)
	}
	before := fstest.MapFS{}
	var later []string
	for _, e := range entries {
		m := number.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n < mine {
			b, err := fs.ReadFile(migrations.FS, e.Name())
			if err != nil {
				t.Fatal(err)
			}
			before[e.Name()] = &fstest.MapFile{Data: b}
		} else {
			later = append(later, e.Name())
		}
	}
	pool, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), pool, before); err != nil {
		t.Fatalf("migrate to the one before: %v", err)
	}
	var have bool
	if err := pool.QueryRow(ctx(t), `SELECT to_regclass('public.post_remedy_watch') IS NOT NULL OR to_regclass('public.incident') IS NOT NULL`).Scan(&have); err != nil || have {
		t.Fatalf("the tables exist before their migration (%v)", err)
	}
	for _, q := range []string{
		`INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`,
		`SELECT provision_exposure_envelope('ten_a', 'syn.unit.items', 100)`,
		`INSERT INTO exposure_entry (tenant_id, decision_id, unit, magnitude) VALUES ('ten_a', 'dec_1', 'syn.unit.items', 7)`,
	} {
		if _, err := pool.Exec(ctx(t), q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	applied, err := db.Migrate(ctx(t), pool, migrations.FS)
	if err != nil || strings.Join(applied, ",") != strings.Join(later, ",") {
		t.Fatalf("the upgrade applied %v (%v), want %v", applied, err, later)
	}
	var n int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM exposure_entry WHERE decision_id = 'dec_1' AND magnitude = 7`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the earlier row is kept: %d (%v)", n, err)
	}
	if err := pool.QueryRow(ctx(t), `SELECT (SELECT count(*) FROM post_remedy_watch) + (SELECT count(*) FROM incident)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the new tables hold %d rows after the upgrade (%v)", n, err)
	}
}

// A1182 (EL finding 1 of #1487; REQ-VER-007, REQ-AUD-001; INV-37, INV-11): the watch opens at the instant of its opening Record event and at no other. A1217: opens_at and closes_at are the event's
// payload's, copied, so whatever window the event names, the watch opens at the event's instant and ends where the event says.
func TestAWatchOpensAtTheInstantOfItsOpeningEvent(t *testing.T) {
	for name, shift := range map[string]time.Duration{"shorter": -30 * time.Minute, "longer": time.Hour, "a millisecond off": time.Millisecond} {
		w := newPRWWorld(t)
		r := w.remedyClosing(t, 1, prwBase.Add(time.Hour+shift))
		w.mustOpen(t, r)
		var opens, closes time.Time
		if err := w.admin.QueryRow(ctx(t), `SELECT opens_at, closes_at FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, r.watch).Scan(&opens, &closes); err != nil || !opens.Equal(r.opens) || !closes.Equal(r.closes) {
			t.Fatalf("%s: opens_at %v closes_at %v (%v), want the event's %v and %v", name, opens, closes, err, r.opens, r.closes)
		}
	}
}
