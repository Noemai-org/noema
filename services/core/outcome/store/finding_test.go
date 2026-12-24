package store_test

// OUT-06 slice 2 (A1091; REQ-VER-006, REQ-VER-008, REQ-AUD-001; INV-04, INV-07, INV-37, INV-38, INV-11, EC-E16, PERD 32.4): the finding of one find_effect read on a real Record chain and a real effect
// slot. The event is a VERIFICATION_READ of record-event.v4 minor 4.2 written as core-outcome, on the tenant's own Outcome login; the slot finding is written in the same transaction, after the append, so
// if the append fails nothing else happens. Real PostgreSQL, real signed chain. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	fCapability = "ex.cap.write_record"
	fTarget     = "ex.record:rec_synth1"
	fCommand    = "ex.cmd.write_record"
	fSlot       = "ex.record|rec_synth1"
	fRead       = "evr_synth01"
	fKey        = "idk_v1_0000000000000000000000000000000000000000000000000000000000000001"
	fGrant      = "grt_slot1"
)

func i64(n int64) *int64 { return &n }

// findingRig is a world with a slot and a Writer over the real FindingStore.
type findingRig struct {
	*world
	exec   *pgxpool.Pool
	store  *store.FindingStore
	writer *effectfinding.Writer
	rd     *answerReader
	ids    chain.IDSource
}

// answerReader answers find_effect with what its function says at the moment of the read.
type answerReader struct {
	answer func() effectfinding.Answer
	err    error
	calls  int
}

func (r *answerReader) FindEffect(context.Context, effectfinding.Query) (effectfinding.Answer, error) {
	r.calls++
	if r.err != nil {
		return effectfinding.Answer{}, r.err
	}
	return r.answer(), nil
}

func absentNow() effectfinding.Answer {
	return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: clock.System{}.Now().UTC()}
}

func newFindingRig(t *testing.T, slotState string, failAppend int32) *findingRig {
	t.Helper()
	w := newWorld(t)
	exec := testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", tenant)
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", tenant)
	gen := ids.New(clock.System{}, nil)
	var recIDs chain.IDSource = gen
	if failAppend > 0 {
		recIDs = &failingIDs{inner: gen, n: failAppend}
	}
	fs := &store.FindingStore{Pool: w.outcome(t), Reader: reader, Rec: &chain.Appender{Clock: clock.System{}, IDs: recIDs, Signers: recordsig.For(t, w.admin, "finding", nil, "core-outcome")}, RollbackTimeout: 5 * time.Second}
	rd := &answerReader{answer: absentNow}
	wr, err := effectfinding.New(effectfinding.Config{Clock: clock.System{}, Reader: rd, Store: fs})
	if err != nil {
		t.Fatal(err)
	}
	r := &findingRig{world: w, exec: exec, store: fs, writer: wr, rd: rd, ids: gen}
	r.makeSlot(t, slotState)
	return r
}

func (r *findingRig) request() effectfinding.Request {
	return effectfinding.Request{TenantID: tenant, CorrelationID: corr, ReadID: fRead, Capability: fCapability, TargetRef: fTarget, SubjectRef: fTarget, IdempotencyKey: fKey,
		ExpectedCommand: fCommand, SlotKey: fSlot, SlotEpoch: 1, DispatchedAt: clock.System{}.Now().UTC().Add(-10 * time.Minute), SettleWindowSeconds: i64(30), InFlightHorizonSeconds: i64(60),
		WatchDeadline: clock.System{}.Now().UTC().Add(time.Hour)}
}

func (r *findingRig) run(t *testing.T, req effectfinding.Request) (effectfinding.Result, error) {
	t.Helper()
	return r.writer.Record(ctx(t), req)
}

// events lists the VERIFICATION_READ events of the tenant: id, emitter, actor, schema version (column and signed body), object_ref, correlation and the stored payload.
type recEvent struct {
	ID, WrittenBy, Actor, Column, Signed, ObjectRef, Correlation, PayloadHash string
	Payload                                                                   map[string]any
}

func (r *findingRig) events(t *testing.T) []recEvent {
	t.Helper()
	rows, err := r.admin.Query(ctx(t), `SELECT event_id, written_by, actor, schema_version, body->>'schema_version', object_ref, correlation_id, payload_hash, payload::text
		FROM record_event WHERE tenant_id = $1 AND event_type = 'VERIFICATION_READ' ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []recEvent
	for rows.Next() {
		var e recEvent
		var payload *string
		if err := rows.Scan(&e.ID, &e.WrittenBy, &e.Actor, &e.Column, &e.Signed, &e.ObjectRef, &e.Correlation, &e.PayloadHash, &payload); err != nil {
			t.Fatal(err)
		}
		if payload != nil {
			dec := json.NewDecoder(strings.NewReader(*payload))
			dec.UseNumber() // an integer stays an integer: the canonical form refuses a float
			if err := dec.Decode(&e.Payload); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, e)
	}
	return out
}

type slotFinding struct {
	ID, Key, State, ReadRef string
	Epoch                   int
	AsOf                    time.Time
}

func (r *findingRig) slotFindings(t *testing.T) []slotFinding {
	t.Helper()
	rows, err := r.admin.Query(ctx(t), `SELECT finding_id, slot_key, slot_epoch, effect_state, read_ref, as_of FROM effect_slot_finding WHERE tenant_id = $1 ORDER BY recorded_at`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []slotFinding
	for rows.Next() {
		var f slotFinding
		if err := rows.Scan(&f.ID, &f.Key, &f.Epoch, &f.State, &f.ReadRef, &f.AsOf); err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func (r *findingRig) slotState(t *testing.T) string {
	t.Helper()
	var s string
	if err := r.admin.QueryRow(ctx(t), `SELECT state FROM effect_slot WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch = 1`, tenant, fSlot).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (r *findingRig) mustVerifyChain(t *testing.T) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), r.admin, tenant); err != nil {
		t.Fatalf("the Record chain does not verify: %v", err)
	}
}

// A finding of an absence: one VERIFICATION_READ of schema_version 4.2 written as core-outcome, whose payload is exactly the contract's members (the five of 4.2 and the predicate result of 4.5, A1192); the slot finding is EFFECT_ABSENT_CONFIRMED and names
// the event as its read reference; the chain verifies. REQ-VER-008, INV-37, A1047, A888.
func TestAnAbsenceIsOnTheRecordAsTheContractsFindingAndOnTheSlot(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	asOf := clock.System{}.Now().UTC()
	r.rd.answer = func() effectfinding.Answer {
		return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: asOf}
	}
	res, err := r.run(t, r.request())
	if err != nil || res.Verdict != verifier.NotAchieved || !res.AbsenceProven || res.Answer != effectverify.AbsentAuthoritative || res.EventID == "" {
		t.Fatalf("result %+v err %v, want a proven absence with the event it is on", res, err)
	}
	evs := r.events(t)
	if len(evs) != 1 {
		t.Fatalf("%d VERIFICATION_READ events, want one", len(evs))
	}
	e := evs[0]
	if e.ID != res.EventID || e.WrittenBy != "core-outcome" || e.Actor != "core-outcome" || e.Column != "4.5" || e.Signed != "4.5" || e.ObjectRef != fRead || e.Correlation != corr {
		t.Errorf("event %+v, want core-outcome, schema_version 4.5 in the column and in the signed body, object_ref %s, correlation %s, id %s", e, fRead, corr, res.EventID)
	}
	want := map[string]any{"finding_answer": "ABSENT_AUTHORITATIVE", "capability": fCapability, "target_ref": fTarget, "as_of": asOf.Format(verifier.TimestampLayout), "in_flight_horizon_seconds": json.Number("60"), "predicate_result": "NOT_ACHIEVED"}
	if len(e.Payload) != len(want) {
		t.Errorf("payload %v, want exactly the six members %v", e.Payload, want)
	}
	for k, v := range want {
		if e.Payload[k] != v {
			t.Errorf("payload %s = %v, want %v", k, e.Payload[k], v)
		}
	}
	typed := map[string]any{}
	for k, v := range e.Payload { // the canonical form takes an integer as an integer
		if n, ok := v.(json.Number); ok {
			i, err := n.Int64()
			if err != nil {
				t.Fatal(err)
			}
			v = i
		}
		typed[k] = v
	}
	if h, _, err := chain.PayloadHash(typed); err != nil || h != e.PayloadHash {
		t.Errorf("payload_hash %s, want the hash of the stored payload %s (%v)", e.PayloadHash, h, err)
	}
	fs := r.slotFindings(t)
	if len(fs) != 1 || fs[0].ID != fRead || fs[0].Key != fSlot || fs[0].Epoch != 1 || fs[0].State != "EFFECT_ABSENT_CONFIRMED" || fs[0].ReadRef != e.ID || !fs[0].AsOf.Equal(asOf.Truncate(time.Microsecond)) {
		t.Errorf("slot findings %+v, want one EFFECT_ABSENT_CONFIRMED of %s epoch 1, as of %v, read_ref %s", fs, fSlot, asOf, e.ID)
	}
	if st := r.slotState(t); st != "UNKNOWN" {
		t.Errorf("slot %s: a finding moves nothing (a release is a new decision elsewhere), want UNKNOWN", st)
	}
	r.mustVerifyChain(t)
}

// FOUND is EFFECT_CONFIRMED on the slot and FOUND on the Record. The slot is not settled here: its move to APPLIED has an event whose payload record-event.v4 does not define (A983).
func TestAFoundEffectIsOnTheRecordAndConfirmsTheSlotWithoutMovingIt(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.rd.answer = func() effectfinding.Answer {
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: fCommand, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}}
	}
	res, err := r.run(t, r.request())
	if err != nil || res.Verdict != verifier.Achieved || res.Answer != effectverify.Found {
		t.Fatalf("result %+v err %v, want ACHIEVED and a FOUND finding", res, err)
	}
	evs := r.events(t)
	if len(evs) != 1 || evs[0].Payload["finding_answer"] != "FOUND" || evs[0].Column != "4.5" || evs[0].Payload["predicate_result"] != "ACHIEVED" {
		t.Fatalf("events %+v, want one 4.5 finding that says FOUND and holds the predicate result ACHIEVED", evs)
	}
	if fs := r.slotFindings(t); len(fs) != 1 || fs[0].State != "EFFECT_CONFIRMED" || fs[0].ReadRef != evs[0].ID {
		t.Errorf("slot findings %+v, want one EFFECT_CONFIRMED naming the event", fs)
	}
	if st := r.slotState(t); st != "UNKNOWN" {
		t.Errorf("slot %s, want UNKNOWN: this writer does not settle a slot", st)
	}
	r.mustVerifyChain(t)
}

// NOT_YET_KNOWN is on the Record and nowhere else: no slot reads it, so no slot finding exists, and it is never an absence (INV-37).
func TestNotYetKnownIsOnTheRecordAndOnNoSlot(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.rd.answer = func() effectfinding.Answer { return effectfinding.Answer{Kind: effectverify.NotYetKnown} }
	res, err := r.run(t, r.request())
	if err != nil || res.Verdict != verifier.PendingExternal || res.Answer != effectverify.NotYetKnown || res.AbsenceProven {
		t.Fatalf("result %+v err %v, want PENDING_EXTERNAL and a NOT_YET_KNOWN finding", res, err)
	}
	if evs := r.events(t); len(evs) != 1 || evs[0].Payload["finding_answer"] != "NOT_YET_KNOWN" {
		t.Errorf("events %+v, want one NOT_YET_KNOWN finding", evs)
	}
	if fs := r.slotFindings(t); len(fs) != 0 {
		t.Errorf("slot findings %+v, want none", fs)
	}
	r.mustVerifyChain(t)
}

// EC-E16, PERD 32.4: the Record comes first. If the append fails nothing else happens: no event and no slot finding.
func TestIfTheAppendFailsNoSlotFindingIsWritten(t *testing.T) {
	controlStoresAFinding(t)
	r := newFindingRig(t, "UNKNOWN", 1)
	if res, err := r.run(t, r.request()); err == nil {
		t.Fatalf("a refused append returned a result: %+v", res)
	}
	if n := len(r.events(t)); n != 0 {
		t.Errorf("%d findings on the Record after a refused append", n)
	}
	if fs := r.slotFindings(t); len(fs) != 0 {
		t.Errorf("slot findings %+v after a refused append, want none", fs)
	}
}

// The slot finding is part of the same transaction: when the database refuses it (the slot was never dispatched, so it has no outcome to read) the event goes with it. A finding is on the Record only
// when the slot holds it too, and the caller gets an error, never a result it could act on.
func TestAnEventWhoseSlotFindingIsRefusedIsNotOnTheRecord(t *testing.T) {
	controlStoresAFinding(t)
	r := newFindingRig(t, "RESERVED", 0)
	if res, err := r.run(t, r.request()); err == nil {
		t.Fatalf("a finding for a slot that was never dispatched returned a result: %+v", res)
	}
	if n := len(r.events(t)); n != 0 {
		t.Errorf("%d findings on the Record after the slot refused its finding", n)
	}
	if fs := r.slotFindings(t); len(fs) != 0 {
		t.Errorf("slot findings %+v, want none", fs)
	}
	r.mustVerifyChain(t)
}

// A slot that has already left the states a finding may be written for (APPLIED) refuses the finding, and so the event.
func TestAFindingForASlotThatIsAlreadyAppliedIsRefused(t *testing.T) {
	controlStoresAFinding(t)
	r := newFindingRig(t, "APPLIED", 0)
	if res, err := r.run(t, r.request()); err == nil {
		t.Fatalf("a finding for an APPLIED slot returned a result: %+v", res)
	}
	if n := len(r.events(t)); n != 0 {
		t.Errorf("%d findings on the Record after the refusal", n)
	}
}

// A redelivery of the same read finds its finding: the connector is not asked again, no second event is appended and no second slot finding exists (the outbox is at least once).
func TestADuplicateDeliveryAppendsNothingTwice(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	first, err := r.run(t, r.request())
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.run(t, r.request())
	if err != nil || !second.Replayed || second.EventID != first.EventID || second.Answer != first.Answer {
		t.Fatalf("second delivery %+v err %v, want the first delivery's finding, replayed", second, err)
	}
	if r.rd.calls != 1 {
		t.Errorf("the connector was asked %d times, want once", r.rd.calls)
	}
	if len(r.events(t)) != 1 || len(r.slotFindings(t)) != 1 {
		t.Errorf("%d events and %d slot findings, want one of each", len(r.events(t)), len(r.slotFindings(t)))
	}
	r.mustVerifyChain(t)
}

// A duplicate that raced past the lookup is refused by the database: the slot finding's id is unique, the transaction rolls back, and the store says so. Nothing is appended.
func TestADuplicateThatRacedPastTheLookupIsRefusedByTheDatabase(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	w := effectfinding.Write{TenantID: tenant, CorrelationID: corr, ReadID: fRead, Finding: effectfinding.Finding{Answer: effectverify.AbsentAuthoritative, Capability: fCapability, TargetRef: fTarget, AsOf: clock.System{}.Now().UTC(), InFlightHorizonSeconds: 60},
		Slot: &effectfinding.SlotFinding{Key: fSlot, Epoch: 1, State: effectfinding.SlotEffectAbsentConfirmed, AsOf: clock.System{}.Now().UTC()}}
	time.Sleep(20 * time.Millisecond)
	w.Finding.AsOf, w.Slot.AsOf = clock.System{}.Now().UTC(), clock.System{}.Now().UTC()
	if _, err := r.store.Record(ctx(t), w); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.Record(ctx(t), w); !errors.Is(err, effectfinding.ErrAlreadyRecorded) {
		t.Fatalf("the same read recorded twice: err %v, want ErrAlreadyRecorded", err)
	}
	if len(r.events(t)) != 1 || len(r.slotFindings(t)) != 1 {
		t.Errorf("%d events and %d slot findings, want one of each", len(r.events(t)), len(r.slotFindings(t)))
	}
	r.mustVerifyChain(t)
}

// A NOT_YET_KNOWN answer has no slot finding to be unique, so a redelivery finds it on the Record instead; the lookup is keyed by tenant, correlation and read, and a read id used under another
// correlation is an error, never "found".
func TestADuplicateNotYetKnownIsFoundOnTheRecord(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.rd.answer = func() effectfinding.Answer { return effectfinding.Answer{Kind: effectverify.NotYetKnown} }
	first, err := r.run(t, r.request())
	if err != nil {
		t.Fatal(err)
	}
	rec, ok, err := r.store.Find(ctx(t), tenant, corr, fRead)
	if err != nil || !ok || rec.EventID != first.EventID || rec.Answer != effectverify.NotYetKnown {
		t.Fatalf("find %+v %v %v, want the NOT_YET_KNOWN finding of the first delivery", rec, ok, err)
	}
	if _, ok, err := r.store.Find(ctx(t), tenant, corr, "evr_synth02"); err != nil || ok {
		t.Errorf("find of a read never made: %v %v, want not found", ok, err)
	}
	if _, ok, err := r.store.Find(ctx(t), tenant, "corr_other1", fRead); err == nil || ok {
		t.Errorf("find of a read id under another correlation: found %v, err %v, want an error", ok, err)
	}
	second, err := r.run(t, r.request())
	if err != nil || !second.Replayed || second.EventID != first.EventID {
		t.Fatalf("second delivery %+v err %v, want replayed", second, err)
	}
	if len(r.events(t)) != 1 {
		t.Errorf("%d events, want one", len(r.events(t)))
	}
}

// REQ-SEC-004, DEBT-04: the tenant comes from the login. A write that names another tenant, or that is made on a login that is not an Outcome login, stores nothing.
func TestAFindingOnTheWrongTenantOrTheWrongLoginStoresNothing(t *testing.T) {
	controlStoresAFinding(t)
	r := newFindingRig(t, "UNKNOWN", 0)
	req := r.request()
	req.TenantID = other
	if res, err := r.run(t, req); err == nil {
		t.Fatalf("a finding naming another tenant than the login's was stored: %+v", res)
	}
	exec := *r.store
	exec.Pool = r.exec
	exec.Rec = &chain.Appender{Clock: clock.System{}, IDs: r.ids, Signers: recordsig.For(t, r.admin, "finding", nil, "core-outcome")}
	wr, err := effectfinding.New(effectfinding.Config{Clock: clock.System{}, Reader: r.rd, Store: &exec})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := wr.Record(ctx(t), r.request()); err == nil {
		t.Fatalf("a finding on an Execution login was stored: %+v", res)
	}
	for _, id := range []string{tenant, other} {
		var n int
		if err := r.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'VERIFICATION_READ'`, id).Scan(&n); err != nil || n != 0 {
			t.Errorf("tenant %s holds %d findings (%v), want none", id, n, err)
		}
	}
	if fs := r.slotFindings(t); len(fs) != 0 {
		t.Errorf("slot findings %+v, want none", fs)
	}
}

// A store with no rollback limit refuses to write rather than roll back without one (the same rule as the verdict store; AGENT-16).
func TestAFindingStoreWithNoRollbackLimitWritesNothing(t *testing.T) {
	controlStoresAFinding(t)
	r := newFindingRig(t, "UNKNOWN", 0)
	r.store.RollbackTimeout = 0
	if res, err := r.run(t, r.request()); err == nil {
		t.Fatalf("a store with no rollback timeout wrote: %+v", res)
	}
	if len(r.events(t)) != 0 || len(r.slotFindings(t)) != 0 {
		t.Error("something was stored with no rollback limit")
	}
}

// makeSlot reserves the effect slot as Execution does, in the transaction that spends a grant whose slot key is the slot's, and moves it along its arrows to the given state. The grant and its decision are
// Trust's; the admin login stands in for it, as the database tests do. The slot's own timestamps are the database's.
func (r *findingRig) makeSlot(t *testing.T, state string) {
	t.Helper()
	if _, err := r.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text, 'capability_id', $4::text, 'target_ref', $5::text, 'correlation_id', $6::text, 'slot_key', $7::text) || `+testpg.GrantBoundSQL+`,
		'pol_1', '1', now() + interval '1 hour', 'k1', 'aa' FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3`,
		fGrant, tenant, "dec_"+grantID, fCapability, fTarget, corr, fSlot); err != nil {
		t.Fatalf("grant of the slot: %v", err)
	}
	tx, err := r.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, fGrant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT * FROM effect_slot_reserve($1, $2, $3, $4, $5)`, fSlot, fCapability, "lk_synth1", fGrant, "dec_"+grantID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	path := map[string][]string{"RESERVED": nil, "DISPATCHED": {"DISPATCHED"}, "UNKNOWN": {"DISPATCHED", "UNKNOWN"}, "APPLIED": {"DISPATCHED", "APPLIED"}}[state]
	for _, to := range path {
		if _, err := r.exec.Exec(ctx(t), `SELECT effect_slot_advance($1, 1, $2, $3)`, fSlot, to, fGrant); err != nil {
			t.Fatalf("advance to %s: %v", to, err)
		}
	}
	time.Sleep(20 * time.Millisecond) // a finding is read strictly after the slot's last transition (A945)
}

// controlStoresAFinding proves the refusal a test looks for is the refusal of its own condition and not a store that refuses everything: the same store, on a healthy slot, stores the finding.
func controlStoresAFinding(t *testing.T) {
	t.Helper()
	c := newFindingRig(t, "UNKNOWN", 0)
	res, err := c.run(t, c.request())
	if err != nil || res.EventID == "" {
		t.Fatalf("control: a healthy slot's finding was not stored: %+v err %v", res, err)
	}
	if len(c.events(t)) != 1 || len(c.slotFindings(t)) != 1 {
		t.Fatalf("control: want one event and one slot finding, got %d and %d", len(c.events(t)), len(c.slotFindings(t)))
	}
}

// A1192, A1193(d): the finding on the Record holds the verdict the read decided (predicate_result), and Find returns it, so a replay of the read returns the stored verdict from the Record.
func TestFindReturnsThePredicateResultTheFindingStored(t *testing.T) {
	r := newFindingRig(t, "UNKNOWN", 0)
	r.rd.answer = func() effectfinding.Answer {
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: fCommand, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}}
	}
	if _, err := r.run(t, r.request()); err != nil {
		t.Fatal(err)
	}
	rec, ok, err := r.store.Find(ctx(t), tenant, corr, fRead)
	if err != nil || !ok || rec.PredicateResult != string(verifier.Achieved) || rec.Answer != effectverify.Found {
		t.Fatalf("Find = %+v %v %v, want the FOUND finding with the predicate result ACHIEVED", rec, ok, err)
	}
}
