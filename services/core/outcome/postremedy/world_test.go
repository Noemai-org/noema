package postremedy_test

// OUT-06 slice 3 (A1113 Outcome row, A1115; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12, INV-38; EC-E16, PERD 32.4): the world of the post-remedy writer's tests. A real, migrated
// PostgreSQL, a real signed Record chain, and the tenant's own logins: Outcome's (outcome_rw, which the writer runs on), Execution's and Trust's (which only set the world up, as they do in the
// product) and the Record read login. Nothing of Trust is imported: the exposure reservation is made as Trust makes it, through the database function, with its event appended as core-trust.
// All data is SYNTHETIC (AGENT-25); the unit is a neutral pack unit id.

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA    = "ten_aa"
	tenantB    = "ten_bb"
	unit       = "ex.unit.items"
	corr       = "corr_remedy1"
	capability = "ex.cap.undo_record"
	windowSecs = int64(3600)
)

var base = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return c
}

func i64(n int64) *int64 { return &n }

func ptr[T any](v T) *T { return &v }

// failingIDs makes the Record's event id source fail on the n-th event id: the append then fails, which is the fault of EC-E16.
type failingIDs struct {
	inner chain.IDSource
	n     int32
	count atomic.Int32
}

func (f *failingIDs) ID(prefix string) (string, error) {
	if prefix == "recev" && f.count.Add(1) == f.n {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	admin       *pgxpool.Pool
	dsn         string
	execA       *pgxpool.Pool
	outA, outB  *pgxpool.Pool
	readA       *pgxpool.Pool
	readB       *pgxpool.Pool
	trustA      *pgxpool.Pool
	signers     map[string]chain.Signer
	gen         *ids.Generator
	clk         *clock.Manual
	seed        *chain.Appender // the appender of the world's own seed events (the finding, the reservation), on the same manual clock
	provisioned bool
	// noDispatchEvent leaves the remedy's DISPATCH_ATTEMPTED off the Record (A1200: a remedy with no dispatch on the Record has nothing to watch).
	noDispatchEvent bool
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A'), ($2, 'B')`, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(base)
	gen := ids.New(clk, nil)
	signers := recordsig.For(t, admin, "postremedy", nil, "core-outcome", "core-trust", "core-execution")
	return &world{admin: admin, dsn: dsn, signers: signers, gen: gen, clk: clk,
		execA:  testpg.TenantLogin(t, admin, dsn, "execution_rw", tenantA),
		outA:   testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantA),
		outB:   testpg.TenantLogin(t, admin, dsn, "outcome_rw", tenantB),
		readA:  testpg.TenantLogin(t, admin, dsn, "record_read", tenantA),
		readB:  testpg.TenantLogin(t, admin, dsn, "record_read", tenantB),
		trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", tenantA),
		seed:   &chain.Appender{Clock: clk, IDs: gen, Signers: signers}}
}

// writer is the post-remedy writer of a tenant on its own Outcome and Record read logins; failAppend > 0 makes that numbered append of the writer fail.
func (w *world) writer(pool, reader *pgxpool.Pool, failAppend int32) *postremedy.Writer {
	var src chain.IDSource = w.gen
	if failAppend > 0 {
		src = &failingIDs{inner: w.gen, n: failAppend}
	}
	return &postremedy.Writer{Pool: pool, Reader: reader, Rec: &chain.Appender{Clock: w.clk, IDs: src, Signers: w.signers}, Clock: w.clk, IDs: w.gen, RollbackTimeout: 5 * time.Second}
}

func (w *world) writerA() *postremedy.Writer { return w.writer(w.outA, w.readA, 0) }

// remedy is a remedy as the slot leaves it: the original's slot (epoch 1) was UNKNOWN, an Outcome finding of absence released it, a new decision and a new grant reserved epoch 2 and dispatched it.
type remedy struct {
	n                  int
	slot               string
	origDec, origGrant string
	dec, grant, grant2 string // the remedy's decision, the grant that released epoch 1, the grant that holds epoch 2
	absent             string
}

// openRequest is the request to open the remedy's watch with a first read of the original that found it absent (A1147: the first read is required and has no default).
func (r remedy) openRequest() postremedy.OpenRequest {
	return postremedy.OpenRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: r.dec, SlotKey: r.slot, SlotEpoch: 2, GrantID: r.grant2, WindowMS: i64(windowSecs * 1000),
		FirstRead: absentRead()}
}

// lateOpenRequest is openRequest whose first read found the original: its late success happened before the watch opened (A1147 (a)). The realised magnitude and unit are the caller's.
func (r remedy) lateOpenRequest(opens time.Time, u string, magnitude int64) postremedy.OpenRequest {
	q := r.openRequest()
	q.FirstRead = foundRead(u, magnitude)
	return q
}

const corrOrig = "corr_original1"

// absentRead is a first read of the original that is believed to say ABSENT_AUTHORITATIVE, as of the world's first instant.
func absentRead() *postremedy.FirstRead {
	return &postremedy.FirstRead{CorrelationID: corrOrig, Answer: postremedy.AnswerAbsentAuthoritative, Capability: "ex.cap.write_record", TargetRef: "ex.record:rec_synth1", AsOf: base, InFlightHorizonSeconds: i64(60)}
}

// foundRead is a first read of the original that found it, with the exposure it realised.
func foundRead(u string, magnitude int64) *postremedy.FirstRead {
	f := absentRead()
	f.Answer, f.Unit, f.Magnitude = postremedy.AnswerFound, u, magnitude
	return f
}

func (w *world) exec(t testing.TB, pool *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx(t), q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// decisionAndGrant records an ALLOW decision (citing an Outcome finding when `finding` is not empty) and a grant of it that names the slot (A890, A921, A944), as Trust does; the admin login stands in for Trust.
func (w *world) decisionAndGrant(t testing.TB, decision, grant, slot string, epoch int, finding string) {
	t.Helper()
	w.exec(t, w.admin, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1::text, $3::text, jsonb_build_object('decision_id', $1::text, 'tenant_id', $3::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || jsonb_strip_nulls(jsonb_build_object('evidence_finding_ref', NULLIF($2::text, ''))) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')
		ON CONFLICT DO NOTHING`, decision, finding, tenantA)
	w.newGrant(t, decision, grant, slot, epoch)
}

func (w *world) newGrant(t testing.TB, decision, grant, slot string, epoch int) {
	t.Helper()
	w.exec(t, w.admin, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1::text, $5::text, $2::text, 'n_' || $1::text, jsonb_build_object('decision_id', $2::text, 'tenant_id', $5::text, 'capability_id', $6::text, 'target_ref', 'tgt_' || $1::text, 'correlation_id', 'cor_' || $1::text)
		  || jsonb_strip_nulls(jsonb_build_object('slot_key', NULLIF($3::text, ''), 'slot_epoch', NULLIF($4::int, 0))) || `+testpg.GrantBoundSQL+`, 'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`,
		grant, decision, slot, epoch, tenantA, capability)
}

// spendAndReserve spends the grant and reserves the slot in one transaction, as the spend transaction does (A888); it returns the epoch reserved.
func (w *world) spendAndReserve(t testing.TB, slot, grant, decision, logical string) int {
	t.Helper()
	tx, err := w.execA.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, grant); err != nil {
		t.Fatal(err)
	}
	var epoch int
	if err := tx.QueryRow(ctx(t), `SELECT slot_epoch FROM effect_slot_reserve($1, $2, $3, $4, $5)`, slot, capability, logical, grant, decision).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return epoch
}

// remedy builds the remedy n through the slot's own functions, as the product does: no row of the slot is planted.
func (w *world) remedy(t *testing.T, n int) remedy { return w.remedyTo(t, n, true) }

// remedyTo is remedy that leaves epoch 2 only RESERVED when dispatch is false: a remedy that was never dispatched has nothing to watch.
func (w *world) remedyTo(t *testing.T, n int, dispatch bool) remedy {
	t.Helper()
	r := remedy{n: n, slot: fmt.Sprintf("ex.record|rec_s%d", n), origDec: fmt.Sprintf("dec_o%d", n), origGrant: fmt.Sprintf("grt_o%d", n),
		dec: fmt.Sprintf("dec_r%d", n), grant: fmt.Sprintf("grt_r%d", n), grant2: fmt.Sprintf("grt_x%d", n), absent: fmt.Sprintf("fnd_a%d", n)}
	w.decisionAndGrant(t, r.origDec, r.origGrant, r.slot, 0, "")
	if e := w.spendAndReserve(t, r.slot, r.origGrant, r.origDec, "lk_o"+fmt.Sprint(n)); e != 1 {
		t.Fatalf("epoch %d, want 1", e)
	}
	for _, to := range []string{"DISPATCHED", "UNKNOWN"} {
		w.exec(t, w.execA, `SELECT effect_slot_advance($1, 1, $2, $3)`, r.slot, to, r.origGrant)
	}
	time.Sleep(20 * time.Millisecond) // an absence is read strictly after the slot's last transition (A945)
	w.exec(t, w.outA, `SELECT effect_slot_record_finding($1, $2, 1, now(), 'read_' || $1)`, r.absent, r.slot)
	w.decisionAndGrant(t, r.dec, r.grant, r.slot, 1, r.absent)
	tx, err := w.execA.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, r.grant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `UPDATE decision_grant SET status = 'SPENT' WHERE grant_id = $1`, r.grant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT effect_slot_release($1, 1, $2, $3, $4)`, r.slot, r.grant, r.dec, r.absent); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	w.newGrant(t, r.dec, r.grant2, r.slot, 0)
	if e := w.spendAndReserve(t, r.slot, r.grant2, r.dec, "lk_r"+fmt.Sprint(n)); e != 2 {
		t.Fatalf("epoch %d, want 2", e)
	}
	if dispatch {
		w.exec(t, w.execA, `SELECT effect_slot_advance($1, 2, 'DISPATCHED', $2)`, r.slot, r.grant2)
		if !w.noDispatchEvent {
			w.dispatchEvent(t, r.grant2)
		}
	}
	return r
}

// dispatchEvent puts the remedy's DISPATCH_ATTEMPTED on the Record as Execution writes it: object_ref is the grant it spent, the instant is the world's clock.
func (w *world) dispatchEvent(t testing.TB, grant string) {
	t.Helper()
	tx, err := w.execA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := w.seed.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "core-execution", Actor: "core-execution", EventType: "DISPATCH_ATTEMPTED", ObjectRef: grant}); err != nil {
		t.Fatalf("DISPATCH_ATTEMPTED of %s: %v", grant, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

// reserveExposure reserves `magnitude` of the unit for the remedy's decision as Trust does in its own transaction: the meter function, then EXPOSURE_RESERVED as core-trust.
func (w *world) reserveExposure(t *testing.T, r remedy, u string, magnitude int64) string {
	t.Helper()
	if !w.provisioned {
		w.exec(t, w.admin, `SELECT provision_exposure_envelope($1, $2, 1000)`, tenantA, unit)
		w.provisioned = true
	}
	tx, err := w.trustA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	var used, limit int64
	if err := tx.QueryRow(ctx(t), `SELECT used_magnitude, limit_magnitude FROM exposure_reserve($1, $2, $3)`, u, magnitude, r.dec).Scan(&used, &limit); err != nil {
		t.Fatalf("exposure_reserve: %v", err)
	}
	st, err := w.seed.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: "EXPOSURE_RESERVED", ObjectRef: r.dec,
		Payload: contracts.RecordEventV4ExposureReservedPayload{DecisionId: contracts.CommonV1DecisionId(r.dec), Unit: contracts.RecordEventV4ExposureUnit(u), Magnitude: magnitude, UsedMagnitude: used, LimitMagnitude: limit}})
	if err != nil {
		t.Fatalf("EXPOSURE_RESERVED: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// appendFinding appends a VERIFICATION_READ (4.2) as the emitter on the pool's login, with the finding's id as its object_ref, and returns the event's id. The slot finding is not written here.
func (w *world) appendFinding(t *testing.T, pool *pgxpool.Pool, tenant, emitter, findingID string, answer contracts.RecordEventV4EffectFindingPayloadFindingAnswer) string {
	t.Helper()
	tx, err := pool.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	st, err := w.seed.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: "VERIFICATION_READ", ObjectRef: findingID, SchemaVersion: "4.2",
		Payload: contracts.RecordEventV4EffectFindingPayload{FindingAnswer: answer, Capability: "ex.cap.write_record", TargetRef: "ex.record:rec_synth1", AsOf: contracts.CommonV1Timestamp(w.clk.Now().Format("2006-01-02T15:04:05.000Z")), InFlightHorizonSeconds: 60}})
	if err != nil {
		t.Fatalf("VERIFICATION_READ: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// appendOther appends an event of the emitter that is not a VERIFICATION_READ, with the read's id as its object_ref: an event named as a finding that is none.
func (w *world) appendOther(t *testing.T, pool *pgxpool.Pool, tenant, emitter, objectRef string) string {
	t.Helper()
	tx, err := pool.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	st, err := w.seed.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: "WATCH_CREATED", ObjectRef: objectRef,
		Payload: map[string]any{"watch_id": objectRef}})
	if err != nil {
		t.Fatalf("WATCH_CREATED: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// appendIn appends an event of core-outcome inside the caller's transaction, as a caller that is in the middle of its own work would: the event whose fate the writer's must share.
func (w *world) appendIn(t *testing.T, tx pgx.Tx, objectRef string) string {
	t.Helper()
	st, err := w.seed.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: "WATCH_CREATED", ObjectRef: objectRef,
		Payload: map[string]any{"watch_id": objectRef}})
	if err != nil {
		t.Fatalf("the caller's event: %v", err)
	}
	return st.EventID
}

// releaseExposure gives the remedy's reservation back as Trust does, through the meter function: the room is then free, and a late success realises an effect with no reservation held.
func (w *world) releaseExposure(t *testing.T, r remedy) {
	t.Helper()
	w.exec(t, w.trustA, `SELECT * FROM exposure_release($1, 'REMEDY_UNDONE')`, r.dec)
}

// findingOf appends a find_effect finding as Outcome's writer of findings leaves it on the Record: a VERIFICATION_READ (4.2) of core-outcome with the answer. No slot finding row is written (A1133: no
// finding row is ever written against a released epoch, and none is required). It returns the event's id.
func (w *world) findingOf(t *testing.T, pool *pgxpool.Pool, tenant, findingID string, answer contracts.RecordEventV4EffectFindingPayloadFindingAnswer) string {
	t.Helper()
	return w.appendFinding(t, pool, tenant, "core-outcome", findingID, answer)
}

// plantRow plants a slot finding row through the admin login. The database's own writer refuses a finding for a released epoch (migration 0059); the row is planted only to show that the writer
// still refuses to give back the room when one says the original exists.
func (w *world) plantRow(t *testing.T, tenant, findingID, slot string, epoch int, event, state string) {
	t.Helper()
	w.exec(t, w.admin, `INSERT INTO effect_slot_finding (tenant_id, finding_id, slot_key, slot_epoch, as_of, read_ref, effect_state) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		tenant, findingID, slot, epoch, w.clk.Now(), event, state)
}

// plantedFinding is findingOf with the slot finding row planted beside it, as the writer of findings leaves a finding of a slot that is not yet released.
func (w *world) plantedFinding(t *testing.T, pool *pgxpool.Pool, tenant, findingID, slot string, epoch int, state string, answer contracts.RecordEventV4EffectFindingPayloadFindingAnswer) string {
	t.Helper()
	ev := w.findingOf(t, pool, tenant, findingID, answer)
	w.plantRow(t, tenant, findingID, slot, epoch, ev, state)
	return ev
}

// late is the finding that says the original of remedy r exists: a FOUND read on the Record, taken after the watch opened. The exposure it realised is 5 of the unit.
func (w *world) late(t *testing.T, r remedy) postremedy.LateSuccess {
	t.Helper()
	id := fmt.Sprintf("evr_late%d", r.n)
	ev := w.findingOf(t, w.outA, tenantA, id, contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND)
	return postremedy.LateSuccess{FindingID: id, FindingEventID: ev, Unit: unit, Magnitude: 5}
}

// payloadHash is the payload_hash column of an event's chain row: the SHA-256 of the RFC 8785 form of its payload, the contract's Hash (A1133: the evidence_hash of a late success).
func (w *world) payloadHash(t testing.TB, eventID string) string {
	t.Helper()
	var h string
	if err := w.admin.QueryRow(ctx(t), `SELECT payload_hash FROM record_event WHERE event_id = $1`, eventID).Scan(&h); err != nil {
		t.Fatalf("payload hash of %s: %v", eventID, err)
	}
	return h
}

// slotFindings counts the slot finding rows of the tenant: the writer under test writes none (A1133).
func (w *world) slotFindings(t testing.TB) int {
	t.Helper()
	return w.count(t, `SELECT count(*) FROM effect_slot_finding`)
}

// open opens the watch of the remedy at the manual clock's instant.
func (w *world) open(t *testing.T, r remedy) postremedy.OpenResult {
	t.Helper()
	res, err := w.writerA().OpenWatch(ctx(t), r.openRequest())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return res
}

// event is one stored Record event as the administrator reads it.
type event struct {
	ID, WrittenBy, Actor, Column, Signed, Type, ObjectRef, Correlation, Payload, Xmin string
	Seq                                                                               int64
	At                                                                                time.Time
}

func (w *world) events(t testing.TB, tenant string, types ...string) []event {
	t.Helper()
	rows, err := w.admin.Query(ctx(t), `SELECT event_id, written_by, actor, schema_version, body->>'schema_version', event_type, object_ref, correlation_id, coalesce(payload::text, ''), xmin::text, seq, at
		FROM record_event WHERE tenant_id = $1 AND event_type = ANY($2) ORDER BY seq`, tenant, types)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.ID, &e.WrittenBy, &e.Actor, &e.Column, &e.Signed, &e.Type, &e.ObjectRef, &e.Correlation, &e.Payload, &e.Xmin, &e.Seq, &e.At); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

var allThree = []string{"POST_REMEDY_WATCH_OPENED", "POST_REMEDY_WATCH_CLOSED", "INCIDENT_OPENED"}

func (w *world) count(t testing.TB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// nothingWritten asserts the three Record events and the two tables hold exactly what the counts say.
func (w *world) held(t testing.TB, events, watches, incidents int) {
	t.Helper()
	if n := len(w.events(t, tenantA, allThree...)) + len(w.events(t, tenantB, allThree...)); n != events {
		t.Errorf("%d of the three Record events, want %d", n, events)
	}
	if n := w.count(t, `SELECT count(*) FROM post_remedy_watch`); n != watches {
		t.Errorf("%d watches, want %d", n, watches)
	}
	if n := w.count(t, `SELECT count(*) FROM incident`); n != incidents {
		t.Errorf("%d incidents, want %d", n, incidents)
	}
}

func (w *world) verifies(t testing.TB, tenant string) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), w.admin, tenant); err != nil {
		t.Fatalf("the chain of %s does not verify: %v", tenant, err)
	}
}

type watchRow struct {
	State, Result, Incident, OpenedEvent, ClosedEvent, EvidenceHash string
	Epoch                                                           int
	Opens, Closes                                                   time.Time
	ClosedAt                                                        *time.Time
	Xmin                                                            string
}

func (w *world) watchRow(t testing.TB, id string) watchRow {
	t.Helper()
	var r watchRow
	if err := w.admin.QueryRow(ctx(t), `SELECT state, coalesce(result, ''), coalesce(incident_id, ''), opened_event_id, coalesce(closed_event_id, ''), coalesce(evidence_hash, ''), slot_epoch, opens_at, closes_at, closed_at, xmin::text
		FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, id).Scan(&r.State, &r.Result, &r.Incident, &r.OpenedEvent, &r.ClosedEvent, &r.EvidenceHash, &r.Epoch, &r.Opens, &r.Closes, &r.ClosedAt, &r.Xmin); err != nil {
		t.Fatalf("read watch %s: %v", id, err)
	}
	return r
}
