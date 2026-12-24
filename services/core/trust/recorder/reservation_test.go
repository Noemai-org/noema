package recorder_test

// TRU-17, A1130 (D1; REQ-TRU-014, REQ-TRU-008, REQ-AUD-001; INV-32, INV-03, INV-17, EC-E16): the reservation is made when Trust issues the grant, in the same transaction that writes the Decision Record and
// the grants: EXPOSURE_RESERVED (core-trust) is appended with DECISION_MADE and GRANT_ISSUED, and a meter that refuses (over the envelope, no envelope) fails the whole decision closed with a typed
// error. The recorder holds no unit and no number of its own: the caller builds the reservation from the finality table's `Reserve` and the pack's unit. One reservation per decision, at the first
// step that carries one. Real PostgreSQL, real tenant logins, the real hash chain. SYNTHETIC data only.

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// synthUnit is a SYNTHETIC pack unit id (money.v2 PackUnit).
const synthUnit = "ex.unit.items"

// metered gives the world a meter on Trust's own login and an envelope of `limit` in the unit; the Writer gets the meter as its Reserver.
func (w *world) metered(t *testing.T, limit int64) *exposure.Meter {
	t.Helper()
	if limit > 0 {
		if _, err := w.admin.Exec(ctx(t), `SELECT provision_exposure_envelope($1, $2, $3)`, tenant, synthUnit, limit); err != nil {
			t.Fatal(err)
		}
	}
	m := &exposure.Meter{Pool: w.trust, Rec: w.w.Appender, RollbackTimeout: 5 * time.Second}
	w.w.Reserver = m
	return m
}

func (w *world) used(t *testing.T) int64 {
	t.Helper()
	var used int64
	if err := w.trust.QueryRow(ctx(t), `SELECT used_magnitude FROM exposure_read($1)`, synthUnit).Scan(&used); err != nil {
		t.Fatal(err)
	}
	return used
}

func twoSteps(t *testing.T) (grants.Step, grants.Step) {
	s2 := step(t)
	s2.PlanStep = 2
	return step(t), s2
}

func reserving(magnitude int64) *recorder.Reservation {
	return &recorder.Reservation{Unit: synthUnit, Magnitude: magnitude}
}

// A1130: the reservation is in the decision's transaction: DECISION_MADE, the grant of step 1, EXPOSURE_RESERVED (the first step that carries one is step 2), the grant of step 2. The event is
// core-trust's, the table's schema 4.4 (A1136), with the meter as the function returned it; the meter holds the room and the chain verifies.
func TestAReservingStepWritesExposureReservedInTheDecisionsTransaction(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	b := evaluated(t)
	s1, s2 := twoSteps(t)
	r := request(t, decision(t, decide.Allow, b), b, s1, s2)
	r.StepReservations = []*recorder.Reservation{nil, reserving(300)}
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	dec := string(res.Record.DecisionId)
	got := w.events(t)
	if len(got) != 5 || got[0] != "POLICY_EVALUATED:"+dec || got[1] != "DECISION_MADE:"+dec || got[2][:12] != "GRANT_ISSUED" || got[3] != "EXPOSURE_RESERVED:"+dec || got[4][:12] != "GRANT_ISSUED" {
		t.Fatalf("events %v, want POLICY_EVALUATED, DECISION_MADE, GRANT_ISSUED, EXPOSURE_RESERVED, GRANT_ISSUED", got)
	}
	rows, err := chain.ReadChain(ctx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	e := rows[3]
	if e.WrittenBy != "core-trust" || e.Actor != "core-trust" || e.SchemaVersion != "4.4" || e.CorrelationID != "corr_ABC123" {
		t.Fatalf("the event is %+v", e)
	}
	var p contracts.RecordEventV4ExposureReservedPayload
	if e.Payload == nil {
		t.Fatal("no payload")
	}
	if err := p.UnmarshalJSON([]byte(*e.Payload)); err != nil {
		t.Fatal(err)
	}
	want := contracts.RecordEventV4ExposureReservedPayload{DecisionId: contracts.CommonV1DecisionId(dec), Unit: synthUnit, Magnitude: 300, UsedMagnitude: 300, LimitMagnitude: 1000}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if used := w.used(t); used != 300 {
		t.Fatalf("the meter holds %d, want 300", used)
	}
	if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != 5 {
		t.Fatalf("chain verify: %d %v", n, err)
	}
}

// A decision whose steps carry no reservation reserves nothing and writes no EXPOSURE_RESERVED; the meter is not touched.
func TestADecisionWithNoReservingStepReservesNothing(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	b := evaluated(t)
	s1, s2 := twoSteps(t)
	r := request(t, decision(t, decide.Allow, b), b, s1, s2)
	r.StepReservations = []*recorder.Reservation{nil, nil}
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'EXPOSURE_RESERVED'`); n != 0 {
		t.Fatalf("%d EXPOSURE_RESERVED events written, want none", n)
	}
	if used := w.used(t); used != 0 {
		t.Fatalf("the meter holds %d, want 0", used)
	}
}

// INV-32: a meter that refuses fails the whole decision closed with a typed error: over the envelope, and no envelope in the unit. No decision record, no grant, no event, no room is left.
func TestAMeterThatRefusesFailsTheWholeDecisionClosed(t *testing.T) {
	cases := []struct {
		name  string
		limit int64
		mag   int64
		want  error
	}{
		{"over the envelope", 100, 101, exposure.ErrEnvelopeExceeded},
		{"no envelope", 0, 5, exposure.ErrNoEnvelope},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.metered(t, c.limit)
			b := evaluated(t)
			s1, s2 := twoSteps(t)
			r := request(t, decision(t, decide.Allow, b), b, s1, s2)
			r.StepReservations = []*recorder.Reservation{reserving(c.mag), nil}
			_, err := w.write(t, r, false)
			if !errors.Is(err, recorder.ErrReservation) || !errors.Is(err, c.want) {
				t.Fatalf("got %v, want ErrReservation wrapping %v", err, c.want)
			}
			for _, q := range []string{recordsQ, `SELECT count(*) FROM decision_grant`, `SELECT count(*) FROM record_event`, `SELECT count(*) FROM exposure_entry`} {
				if n := w.count(t, q); n != 0 {
					t.Errorf("%s: %d rows after the refusal", q, n)
				}
			}
		})
	}
}

// The exact limit is admitted and one more is not, and the refusal leaves the earlier reservation as it was.
func TestAReservationExactlyAtTheLimitIsAdmittedAndTheNextIsRefused(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 500)
	b := evaluated(t)
	first := request(t, decision(t, decide.Allow, b), b, step(t))
	first.StepReservations = []*recorder.Reservation{reserving(500)}
	if _, err := w.write(t, first, true); err != nil {
		t.Fatal(err)
	}
	b2 := evaluated(t)
	second := request(t, decision(t, decide.Allow, b2), b2, step(t))
	second.IntentHash, second.DispositionDecisionID = contracts.CommonV1Hash(letters(0)), seededDispositionL // another input tuple, with its own disposition (A542)
	second.StepReservations = []*recorder.Reservation{reserving(1)}
	if _, err := w.write(t, second, false); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("one over the limit: got %v, want ErrEnvelopeExceeded", err)
	}
	if used := w.used(t); used != 500 {
		t.Fatalf("the meter holds %d, want 500", used)
	}
}

// The meter's no-overrun guarantee needs READ COMMITTED, and the transaction is the caller's: a REPEATABLE READ transaction fails the whole write closed with the meter's error. The default
// transaction of Trust's pool, which the callers open, is READ COMMITTED and the same write commits.
func TestTheReservationNeedsAReadCommittedTransaction(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.StepReservations = []*recorder.Reservation{reserving(100)}
	tx, err := w.trust.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	_, werr := w.w.Write(ctx(t), tx, r)
	_ = tx.Rollback(ctx(t))
	if !errors.Is(werr, exposure.ErrNotReadCommitted) {
		t.Fatalf("a REPEATABLE READ transaction: got %v, want ErrNotReadCommitted", werr)
	}
	var iso string
	dtx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := dtx.QueryRow(ctx(t), `SELECT current_setting('transaction_isolation')`).Scan(&iso); err != nil || iso != "read committed" {
		t.Fatalf("the pool's default transaction is %q, %v; want read committed", iso, err)
	}
	_ = dtx.Rollback(ctx(t))
	if _, err := w.write(t, r, true); err != nil {
		t.Fatalf("the default transaction: %v", err)
	}
	if used := w.used(t); used != 100 {
		t.Fatalf("the meter holds %d, want 100", used)
	}
}

// Fail closed: a reservation with no meter wired is refused before anything is written; a request never reads as "no reservation" because the meter is missing.
func TestAReservationWithNoMeterWiredFailsClosed(t *testing.T) {
	w := newWorld(t)
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.StepReservations = []*recorder.Reservation{reserving(100)}
	if _, err := w.write(t, r, false); !errors.Is(err, recorder.ErrReservationNotWired) {
		t.Fatalf("got %v, want ErrReservationNotWired", err)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event`); n != 0 {
		t.Fatalf("%d events written", n)
	}
}

// INV-21, A186: the same input written again returns the stored decision and reserves nothing twice.
func TestAReplayedWriteReservesNothingTwice(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.StepReservations = []*recorder.Reservation{reserving(300)}
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.write(t, r, true); err != nil {
		t.Fatalf("the replay: %v", err)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'EXPOSURE_RESERVED'`); n != 1 {
		t.Fatalf("%d EXPOSURE_RESERVED events, want 1", n)
	}
	if used := w.used(t); used != 300 {
		t.Fatalf("the meter holds %d, want 300", used)
	}
}

// A request whose reservations do not line up with its steps, or that names one on a decision with no step, is refused before anything is written.
func TestAReservationThatDoesNotMatchTheStepsIsRefused(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	b := evaluated(t)
	one := request(t, decision(t, decide.Allow, b), b, step(t))
	one.StepReservations = []*recorder.Reservation{reserving(1), reserving(2)}
	none := request(t, decision(t, decide.Allow, b), b)
	none.StepReservations = []*recorder.Reservation{reserving(1)}
	bad := request(t, decision(t, decide.Allow, b), b, step(t))
	bad.StepReservations = []*recorder.Reservation{{Unit: "not a unit", Magnitude: 5}}
	zero := request(t, decision(t, decide.Allow, b), b, step(t))
	zero.StepReservations = []*recorder.Reservation{reserving(0)}
	t1, t2 := twoSteps(t)
	twice := request(t, decision(t, decide.Allow, b), b, t1, t2)
	twice.StepReservations = []*recorder.Reservation{reserving(1), reserving(2)} // one reservation per decision, at the first reserving step
	for name, r := range map[string]recorder.Request{"more reservations than steps": one, "reservations with no step": none, "a malformed unit": bad, "a zero magnitude": zero, "two reservations": twice} {
		if _, err := w.write(t, r, false); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: got %v, want ErrRequest", name, err)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM record_event`); n != 0 {
		t.Fatalf("%d events written by refused requests", n)
	}
}
