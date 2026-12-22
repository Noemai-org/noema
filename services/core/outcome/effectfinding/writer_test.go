package effectfinding_test

// OUT-06 slice 2 (A1091; REQ-VER-006, REQ-VER-008; INV-04, INV-07, INV-19, INV-37, INV-38; faults lying_ack, status_lag, timeouts): after a write with an uncertain outcome, Outcome reads find_effect
// through a read port, decides what the answer means (effectverify.Decide) and keeps the finding it believes on the Record, with the slot finding in the same transaction. These tests use a reader and
// a store that are doubles; the Record itself is exercised against a real chain in outcome/store and in adapters/outcome_e2e. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	tenant     = "ten_aa"
	corr       = "corr_abc123"
	readID     = "evr_synth01"
	capability = "ex.cap.write_record"
	targetRef  = "ex.record:rec_synth1"
	command    = "ex.cmd.write_record"
	slotKey    = "ex.record|rec_synth1"
	idemKey    = "idk_v1_0000000000000000000000000000000000000000000000000000000000000001"
)

var (
	dispatched = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) // SYNTHETIC
	settleAt   = dispatched.Add(30 * time.Second)              // the settle window of the request below is 30 seconds
	horizonAt  = dispatched.Add(120 * time.Second)             // and the connector's in-flight horizon is 120 seconds
	readAt     = dispatched.Add(5 * time.Minute)               // the clock of the writer: after both
	deadline   = dispatched.Add(time.Hour)
)

func ptr[T any](v T) *T { return &v }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

// reader answers find_effect with a fixed answer or error and keeps what it was asked.
type reader struct {
	answer effectfinding.Answer
	err    error
	asked  []effectfinding.Query
}

func (r *reader) FindEffect(_ context.Context, q effectfinding.Query) (effectfinding.Answer, error) {
	r.asked = append(r.asked, q)
	return r.answer, r.err
}

// store is a double of the Record: it keeps what it is asked to write.
type store struct {
	writes     []effectfinding.Write
	finds      int
	known      map[string]effectfinding.Recorded
	findErr    error
	recordErr  error
	raceFound  *effectfinding.Recorded // set: Record loses a race with another delivery and returns ErrAlreadyRecorded, after which Find answers with this
	nextEvent  int
	losesRaces bool
}

func (s *store) Find(_ context.Context, tenantID, correlationID, id string) (effectfinding.Recorded, bool, error) {
	s.finds++
	if s.findErr != nil {
		return effectfinding.Recorded{}, false, s.findErr
	}
	if s.raceFound != nil && s.losesRaces {
		return *s.raceFound, true, nil
	}
	r, ok := s.known[tenantID+"|"+correlationID+"|"+id]
	return r, ok, nil
}

func (s *store) Record(_ context.Context, w effectfinding.Write) (effectfinding.Recorded, error) {
	if s.recordErr != nil {
		return effectfinding.Recorded{}, s.recordErr
	}
	if s.raceFound != nil {
		s.losesRaces = true
		return effectfinding.Recorded{}, effectfinding.ErrAlreadyRecorded
	}
	s.writes = append(s.writes, w)
	s.nextEvent++
	return effectfinding.Recorded{EventID: fmt.Sprintf("recev_synth%d", s.nextEvent), Answer: w.Finding.Answer}, nil
}

type rig struct {
	w   *effectfinding.Writer
	rd  *reader
	st  *store
	clk *clock.Manual
}

func newRig(t testing.TB, a effectfinding.Answer, readErr error) *rig {
	t.Helper()
	r := &rig{rd: &reader{answer: a, err: readErr}, st: &store{}, clk: clock.NewManual(readAt)}
	w, err := effectfinding.New(effectfinding.Config{Clock: r.clk, Reader: r.rd, Store: r.st})
	if err != nil {
		t.Fatal(err)
	}
	r.w = w
	return r
}

func request() effectfinding.Request {
	return effectfinding.Request{TenantID: tenant, CorrelationID: corr, ReadID: readID, Capability: capability, TargetRef: targetRef, SubjectRef: targetRef, IdempotencyKey: idemKey,
		ExpectedCommand: command, SlotKey: slotKey, SlotEpoch: 1, DispatchedAt: dispatched, SettleWindowSeconds: ptr(int64(30)), InFlightHorizonSeconds: ptr(int64(120)), WatchDeadline: deadline}
}

func found(cmd string) effectfinding.Answer {
	return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: cmd, EffectRef: "eff_synth1", AppliedAt: dispatched.Add(time.Second)}}
}

func absent(asOf time.Time) effectfinding.Answer {
	return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: asOf}
}

func (r *rig) run(t testing.TB, req effectfinding.Request) (effectfinding.Result, error) {
	t.Helper()
	return r.w.Record(ctx(t), req)
}

func (r *rig) nothingWritten(t testing.TB, what string) {
	t.Helper()
	if len(r.st.writes) != 0 {
		t.Errorf("%s: %d writes, want none: %+v", what, len(r.st.writes), r.st.writes)
	}
}

func (r *rig) oneWrite(t testing.TB, what string) effectfinding.Write {
	t.Helper()
	if len(r.st.writes) != 1 {
		t.Fatalf("%s: %d writes, want exactly one", what, len(r.st.writes))
	}
	return r.st.writes[0]
}

// REQ-VER-006: FOUND with an effect of the command the write carried is ACHIEVED. The finding on the Record names the write as its dispatch does, says FOUND, carries the connector's horizon and the instant
// of the read, and the slot reads EFFECT_CONFIRMED.
func TestAFoundEffectOfTheExpectedCommandIsAchievedAndRecordedAsFound(t *testing.T) {
	r := newRig(t, found(command), nil)
	res, err := r.run(t, request())
	if err != nil || res.Verdict != verifier.Achieved || res.Reason != verifier.ReasonPredicateTrue || res.Answer != effectverify.Found || res.AbsenceProven || res.Replayed || res.EventID == "" {
		t.Fatalf("result %+v err %v, want ACHIEVED/PREDICATE_TRUE with a FOUND finding", res, err)
	}
	w := r.oneWrite(t, "a found effect")
	want := effectfinding.Finding{Answer: effectverify.Found, Capability: capability, TargetRef: targetRef, AsOf: readAt, InFlightHorizonSeconds: 120, PredicateResult: string(verifier.Achieved)}
	if w.TenantID != tenant || w.CorrelationID != corr || w.ReadID != readID || w.Finding != want {
		t.Errorf("write %+v, want tenant %s, correlation %s, read %s and the finding %+v", w, tenant, corr, readID, want)
	}
	if w.Slot == nil || *w.Slot != (effectfinding.SlotFinding{Key: slotKey, Epoch: 1, State: effectfinding.SlotEffectConfirmed, AsOf: readAt}) {
		t.Errorf("slot finding %+v, want EFFECT_CONFIRMED of %s epoch 1 as of the read", w.Slot, slotKey)
	}
	if len(r.rd.asked) != 1 || r.rd.asked[0] != (effectfinding.Query{TenantID: tenant, SubjectRef: targetRef, IdempotencyKey: idemKey}) {
		t.Errorf("find_effect asked %+v, want one request for the grant's subject and key, for the request's tenant", r.rd.asked)
	}
}

// A found effect of another command is FOUND (the key's effect exists and nothing may be retried over it) but does not match. Without an expected command the match cannot be evaluated: UNKNOWN, and
// still FOUND on the Record (A1026: any confirmation refuses a release).
func TestAFoundEffectIsConfirmedWhateverItsPredicateSays(t *testing.T) {
	for _, c := range []struct {
		name    string
		cmd     string
		want    string
		verdict verifier.Verdict
		reason  verifier.Reason
	}{
		{"another command", "ex.cmd.other", command, verifier.NotAchieved, verifier.ReasonPredicateFalse},
		{"no expected command", command, "", verifier.Unknown, verifier.ReasonPredicateUnknown},
	} {
		r := newRig(t, found(c.cmd), nil)
		req := request()
		req.ExpectedCommand = c.want
		res, err := r.run(t, req)
		if err != nil || res.Verdict != c.verdict || res.Reason != c.reason || res.Answer != effectverify.Found {
			t.Errorf("%s: result %+v err %v, want %s/%s and a FOUND finding", c.name, res, err, c.verdict, c.reason)
		}
		if w := r.oneWrite(t, c.name); w.Slot == nil || w.Slot.State != effectfinding.SlotEffectConfirmed {
			t.Errorf("%s: slot finding %+v, want EFFECT_CONFIRMED", c.name, w.Slot)
		}
	}
}

// Fault lying_ack (REQ-VER-006): the write said APPLIED and nothing changed. The read says the effect is absent, after the horizon: NOT_ACHIEVED, a proven absence, ABSENT_AUTHORITATIVE on the Record at the
// connector's instant, and the slot reads EFFECT_ABSENT_CONFIRMED. The request has no field the write's answer could travel in.
func TestALyingAckIsAnAbsenceAndNotASuccess(t *testing.T) {
	asOf := horizonAt.Add(time.Second)
	r := newRig(t, absent(asOf), nil)
	res, err := r.run(t, request())
	if err != nil || res.Verdict != verifier.NotAchieved || res.Reason != verifier.ReasonVerifiedAbsent || !res.AbsenceProven || res.Answer != effectverify.AbsentAuthoritative {
		t.Fatalf("result %+v err %v, want NOT_ACHIEVED/VERIFIED_ABSENT with a proven absence", res, err)
	}
	w := r.oneWrite(t, "an absence")
	if w.Finding.Answer != effectverify.AbsentAuthoritative || !w.Finding.AsOf.Equal(asOf) || w.Finding.InFlightHorizonSeconds != 120 {
		t.Errorf("finding %+v, want ABSENT_AUTHORITATIVE as of %v with the horizon 120", w.Finding, asOf)
	}
	if w.Slot == nil || w.Slot.State != effectfinding.SlotEffectAbsentConfirmed || !w.Slot.AsOf.Equal(asOf) || w.Slot.Key != slotKey || w.Slot.Epoch != 1 {
		t.Errorf("slot finding %+v, want EFFECT_ABSENT_CONFIRMED of %s epoch 1 as of %v", w.Slot, slotKey, asOf)
	}
	for _, typ := range []reflect.Type{reflect.TypeOf(effectfinding.Request{}), reflect.TypeOf(effectfinding.Query{}), reflect.TypeOf(effectfinding.Answer{}), reflect.TypeOf(effectfinding.Effect{})} {
		for i := 0; i < typ.NumField(); i++ {
			n := strings.ToLower(typ.Field(i).Name)
			for _, banned := range []string{"receipt", "ack", "response", "credential", "status", "token"} {
				if strings.Contains(n, banned) {
					t.Errorf("%s.%s: a finding reads no write response or credential (%q), INV-04, INV-38", typ.Name(), typ.Field(i).Name, banned)
				}
			}
		}
	}
}

// Fault status_lag (REQ-VER-008; INV-37, A945): an ABSENT_AUTHORITATIVE answer read before or at the in-flight horizon, or before the settle window ended, is not an absence. The Record says NOT_YET_KNOWN, no
// slot finding is written (a slot reads no such state), and the verdict is PENDING_EXTERNAL until the watch deadline.
func TestAnAbsenceReadBeforeTheHorizonIsRecordedAsNotYetKnown(t *testing.T) {
	for _, c := range []struct {
		name string
		asOf time.Time
	}{
		{"read before the horizon", horizonAt.Add(-time.Second)},
		{"read at the horizon", horizonAt},
		{"read before the settle window ended", settleAt.Add(-time.Second)},
	} {
		r := newRig(t, absent(c.asOf), nil)
		res, err := r.run(t, request())
		if err != nil || res.Verdict != verifier.PendingExternal || res.Reason != verifier.ReasonPendingCondition || res.AbsenceProven || res.Answer != effectverify.NotYetKnown {
			t.Errorf("%s: result %+v err %v, want PENDING_EXTERNAL and a NOT_YET_KNOWN finding", c.name, res, err)
			continue
		}
		if w := r.oneWrite(t, c.name); w.Finding.Answer != effectverify.NotYetKnown || w.Slot != nil {
			t.Errorf("%s: write %+v, want NOT_YET_KNOWN and no slot finding", c.name, w)
		}
	}
	r := newRig(t, absent(horizonAt.Add(time.Nanosecond)), nil)
	if res, err := r.run(t, request()); err != nil || !res.AbsenceProven || res.Answer != effectverify.AbsentAuthoritative {
		t.Errorf("a read one nanosecond after the horizon: %+v %v, want a proven absence", res, err)
	}
}

// A FOUND answer whose own instant is from before the settle window ended could not have seen the settled write: Outcome records NOT_YET_KNOWN for it (effectverify, A888).
func TestAFoundAnswerFromBeforeTheSettleWindowIsRecordedAsNotYetKnown(t *testing.T) {
	a := found(command)
	a.AsOf = settleAt.Add(-time.Second)
	r := newRig(t, a, nil)
	res, err := r.run(t, request())
	if err != nil || res.Verdict != verifier.PendingExternal || res.Answer != effectverify.NotYetKnown {
		t.Fatalf("result %+v err %v, want PENDING_EXTERNAL and NOT_YET_KNOWN", res, err)
	}
	if w := r.oneWrite(t, "a stale found answer"); w.Slot != nil {
		t.Errorf("slot finding %+v, want none", w.Slot)
	}
}

// INV-28: NOT_YET_KNOWN waits as PENDING_EXTERNAL until the watch deadline and is UNKNOWN from then on, or at once when the watch has no usable deadline. It is never NOT_ACHIEVED and never an absence.
func TestNotYetKnownWaitsUntilTheWatchDeadlineThenIsUnknown(t *testing.T) {
	for _, c := range []struct {
		name     string
		now      time.Time
		deadline time.Time
		verdict  verifier.Verdict
		reason   verifier.Reason
	}{
		{"before the deadline", readAt, deadline, verifier.PendingExternal, verifier.ReasonPendingCondition},
		{"at the deadline", deadline, deadline, verifier.Unknown, verifier.ReasonIncompleteRead},
		{"no usable deadline", readAt, time.Time{}, verifier.Unknown, verifier.ReasonWatchUnusable},
	} {
		r := newRig(t, effectfinding.Answer{Kind: effectverify.NotYetKnown}, nil)
		r.clk.Advance(c.now.Sub(readAt))
		req := request()
		req.WatchDeadline = c.deadline
		res, err := r.run(t, req)
		if err != nil || res.Verdict != c.verdict || res.Reason != c.reason || res.AbsenceProven || res.Answer != effectverify.NotYetKnown {
			t.Errorf("%s: result %+v err %v, want %s/%s and a NOT_YET_KNOWN finding", c.name, res, err, c.verdict, c.reason)
		}
		if w := r.oneWrite(t, c.name); w.Slot != nil || w.Finding.Answer != effectverify.NotYetKnown || !w.Finding.AsOf.Equal(r.clk.Now()) {
			t.Errorf("%s: write %+v, want NOT_YET_KNOWN as of the read and no slot finding", c.name, w)
		}
	}
}

// INV-37 property, over every answer, instant and clock: an ABSENT_AUTHORITATIVE finding and an EFFECT_ABSENT_CONFIRMED slot finding are written only for an absence the connector answered, read strictly
// after the horizon and after the settle window; NOT_YET_KNOWN never produces either; every other write is FOUND or NOT_YET_KNOWN.
func TestAnAbsenceIsWrittenOnlyForAnAnswerOfAbsenceReadAfterTheHorizon(t *testing.T) {
	kinds := []effectverify.Kind{effectverify.Found, effectverify.AbsentAuthoritative, effectverify.NotYetKnown}
	asOfs := []time.Time{{}, settleAt.Add(-time.Second), settleAt, horizonAt.Add(-time.Nanosecond), horizonAt, horizonAt.Add(time.Nanosecond), readAt}
	for _, k := range kinds {
		for _, asOf := range asOfs {
			a := effectfinding.Answer{Kind: k, AsOf: asOf}
			if k == effectverify.Found {
				a = found(command)
				a.AsOf = asOf
			}
			r := newRig(t, a, nil)
			res, err := r.run(t, request())
			if err != nil {
				t.Fatalf("%s as of %v: %v", k, asOf, err)
			}
			wantAbsent := k == effectverify.AbsentAuthoritative && asOf.After(horizonAt)
			if (res.Answer == effectverify.AbsentAuthoritative) != wantAbsent || res.AbsenceProven != wantAbsent {
				t.Fatalf("%s as of %v: answer %q, proven %v, want an absence only when %v", k, asOf, res.Answer, res.AbsenceProven, wantAbsent)
			}
			for _, w := range r.st.writes {
				isAbsentSlot := w.Slot != nil && w.Slot.State == effectfinding.SlotEffectAbsentConfirmed
				if isAbsentSlot != wantAbsent || (w.Finding.Answer == effectverify.AbsentAuthoritative) != wantAbsent {
					t.Fatalf("%s as of %v: write %+v, want absence on the Record only when proven", k, asOf, w)
				}
				if k == effectverify.NotYetKnown && (w.Slot != nil || w.Finding.Answer != effectverify.NotYetKnown) {
					t.Fatalf("NOT_YET_KNOWN as of %v wrote %+v: it is never an absence and no slot reads it", asOf, w)
				}
			}
		}
	}
}

// REQ-VER-006: nothing is read or written while the settle window is open.
func TestNothingIsReadOrWrittenInsideTheSettleWindow(t *testing.T) {
	r := newRig(t, found(command), nil)
	req := request()
	req.DispatchedAt = readAt.Add(-time.Second) // the clock cannot run backwards, so the dispatch is moved to leave the clock one second into a window of 30
	ready := req.DispatchedAt.Add(30 * time.Second)
	_, err := r.run(t, req)
	var open *verifier.ErrSettleWindowOpen
	if !errors.As(err, &open) || !open.ReadyAt.Equal(ready) {
		t.Fatalf("inside the settle window: err %v, want ErrSettleWindowOpen until %v", err, ready)
	}
	if len(r.rd.asked) != 0 || r.st.finds != 0 {
		t.Errorf("the reader was asked %d times and the store %d: nothing is read inside the window", len(r.rd.asked), r.st.finds)
	}
	r.nothingWritten(t, "inside the settle window")
}

// Fail closed (INV-04, INV-37, AGENT-16): no settle window and no in-flight horizon is a fault, never a default; nothing is read and nothing is written. The horizon is required for every answer because the
// payload carries it for every answer.
func TestAMissingSettleWindowOrHorizonIsAFaultAndNothingIsReadOrWritten(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*effectfinding.Request)
		want error
	}{
		{"no settle window", func(q *effectfinding.Request) { q.SettleWindowSeconds = nil }, effectverify.ErrNoSettleTime},
		{"no in-flight horizon", func(q *effectfinding.Request) { q.InFlightHorizonSeconds = nil }, effectverify.ErrNoInFlightHorizon},
	} {
		for _, a := range []effectfinding.Answer{found(command), absent(horizonAt.Add(time.Hour)), {Kind: effectverify.NotYetKnown}} {
			r := newRig(t, a, nil)
			req := request()
			c.edit(&req)
			res, err := r.run(t, req)
			if !errors.Is(err, c.want) || res != (effectfinding.Result{}) {
				t.Errorf("%s, %s: result %+v err %v, want %v and an empty result", c.name, a.Kind, res, err, c.want)
			}
			if len(r.rd.asked) != 0 {
				t.Errorf("%s: the connector was asked: a missing number is a fault before any read", c.name)
			}
			r.nothingWritten(t, c.name)
		}
	}
}

// REQ-VER-006, INV-07, AGENT-07: a read that fails is UNKNOWN with the cause it was classified with, and states nothing: no finding is written, so recovery finds none and escalates. A timeout of the
// read is the same: it is no answer.
func TestAFailedReadIsUnknownWithItsCauseAndWritesNothing(t *testing.T) {
	for _, c := range []struct {
		name   string
		err    error
		reason verifier.Reason
	}{
		{"unavailable", &verifier.ReadError{Kind: verifier.ReadUnavailable}, verifier.ReasonReadsExhausted},
		{"malformed", &verifier.ReadError{Kind: verifier.ReadMalformed}, verifier.ReasonMalformedRead},
		{"refused", &verifier.ReadError{Kind: verifier.ReadRefused}, verifier.ReasonReadRefused},
		{"timeout", context.DeadlineExceeded, verifier.ReasonReadsExhausted},
		{"unclassified", errors.New("connection reset"), verifier.ReasonReadsExhausted},
	} {
		r := newRig(t, effectfinding.Answer{}, c.err)
		res, err := r.run(t, request())
		if err != nil || res.Verdict != verifier.Unknown || res.Reason != c.reason || res.AbsenceProven || res.Answer != "" || res.EventID != "" {
			t.Errorf("%s: result %+v err %v, want UNKNOWN/%s and no finding", c.name, res, err, c.reason)
		}
		r.nothingWritten(t, c.name)
	}
}

// An answer that is none of the three, an undated one is not an answer either (the connector gives an instant with an absence only), and one from the future or stale states nothing: UNKNOWN, no finding.
func TestAnAnswerThatCannotBeBelievedStatesNothing(t *testing.T) {
	future := absent(readAt.Add(time.Second))
	stale := absent(horizonAt.Add(time.Second))
	for _, c := range []struct {
		name   string
		a      effectfinding.Answer
		maxAge time.Duration
		reason verifier.Reason
	}{
		{"an answer of another kind", effectfinding.Answer{Kind: "MAYBE"}, 0, verifier.ReasonMalformedRead},
		{"an absence from the future", future, 0, verifier.ReasonMalformedRead},
		{"a stale absence", stale, time.Minute, verifier.ReasonIncompleteRead},
	} {
		r := newRig(t, c.a, nil)
		req := request()
		req.MaxAge = c.maxAge
		res, err := r.run(t, req)
		if err != nil || res.Verdict != verifier.Unknown || res.Reason != c.reason || res.Answer != "" || res.AbsenceProven {
			t.Errorf("%s: result %+v err %v, want UNKNOWN/%s and no finding", c.name, res, err, c.reason)
		}
		r.nothingWritten(t, c.name)
	}
}

// A redelivery of the same read finds its finding and writes nothing: the connector is not asked again and nothing is appended (the outbox is at least once).
func TestADuplicateDeliveryOfTheSameReadWritesNothingTwice(t *testing.T) {
	r := newRig(t, absent(horizonAt.Add(time.Second)), nil)
	if _, err := r.run(t, request()); err != nil {
		t.Fatal(err)
	}
	first := r.oneWrite(t, "the first delivery")
	r.st.known = map[string]effectfinding.Recorded{tenant + "|" + corr + "|" + readID: {EventID: "recev_synth1", Answer: first.Finding.Answer, PredicateResult: first.Finding.PredicateResult}}
	asked := len(r.rd.asked)
	res, err := r.run(t, request())
	if err != nil || !res.Replayed || res.EventID != "recev_synth1" || res.Answer != effectverify.AbsentAuthoritative || res.Verdict != verifier.NotAchieved || !res.AbsenceProven {
		t.Fatalf("second delivery: %+v %v, want the stored finding and its stored verdict NOT_ACHIEVED, replayed", res, err)
	}
	if len(r.rd.asked) != asked || len(r.st.writes) != 1 {
		t.Errorf("second delivery asked the connector %d more times and wrote %d: it does neither", len(r.rd.asked)-asked, len(r.st.writes)-1)
	}
}

// A redelivery that loses the race (the other delivery stored its finding between the lookup and the insert) gets that finding and appends nothing.
func TestADeliveryThatLosesTheRaceReturnsTheFindingTheOtherStored(t *testing.T) {
	r := newRig(t, absent(horizonAt.Add(time.Second)), nil)
	r.st.raceFound = &effectfinding.Recorded{EventID: "recev_other", Answer: effectverify.AbsentAuthoritative, PredicateResult: string(verifier.NotAchieved)}
	res, err := r.run(t, request())
	if err != nil || !res.Replayed || res.EventID != "recev_other" || res.Answer != effectverify.AbsentAuthoritative || res.Verdict != verifier.NotAchieved {
		t.Fatalf("result %+v err %v, want the other delivery's finding, replayed", res, err)
	}
	r.nothingWritten(t, "a lost race")
}

// EC-E16, PERD 32.4: a Record that cannot be written is an error and no result: the caller does not act on a finding that is not on the Record. A store that cannot look up is the same.
func TestAFindingThatCannotBeRecordedIsAnErrorAndNoResult(t *testing.T) {
	r := newRig(t, absent(horizonAt.Add(time.Second)), nil)
	r.st.recordErr = errors.New("synthetic: the Record refused the event")
	res, err := r.run(t, request())
	if err == nil || res != (effectfinding.Result{}) {
		t.Errorf("result %+v err %v, want an error and an empty result", res, err)
	}
	r2 := newRig(t, absent(horizonAt.Add(time.Second)), nil)
	r2.st.findErr = errors.New("synthetic: the Record cannot be read")
	if res, err := r2.run(t, request()); err == nil || res != (effectfinding.Result{}) || len(r2.rd.asked) != 0 {
		t.Errorf("a lookup that fails: result %+v err %v, want an error before any read", res, err)
	}
}

// Every request field the finding rests on is checked before anything is read or written (the patterns of common.v1 and record-event.v4); a context with no deadline is refused (AGENTS section 7).
func TestARequestThatIsNotWellFormedIsRefusedBeforeAnyReadOrWrite(t *testing.T) {
	cases := map[string]func(*effectfinding.Request){
		"no tenant":                        func(q *effectfinding.Request) { q.TenantID = "" },
		"a tenant of another shape":        func(q *effectfinding.Request) { q.TenantID = "tenant-1" },
		"a correlation of another shape":   func(q *effectfinding.Request) { q.CorrelationID = "c1" },
		"no read id":                       func(q *effectfinding.Request) { q.ReadID = "" },
		"a read id that is no object ref":  func(q *effectfinding.Request) { q.ReadID = "EVR 1" },
		"a capability that is no pack id":  func(q *effectfinding.Request) { q.Capability = "Write_Record" },
		"a target that is no resource ref": func(q *effectfinding.Request) { q.TargetRef = "rec_synth1" },
		"no subject":                       func(q *effectfinding.Request) { q.SubjectRef = "" },
		"no idempotency key":               func(q *effectfinding.Request) { q.IdempotencyKey = "" },
		"no slot key":                      func(q *effectfinding.Request) { q.SlotKey = "" },
		"slot epoch zero":                  func(q *effectfinding.Request) { q.SlotEpoch = 0 },
		"no dispatch time":                 func(q *effectfinding.Request) { q.DispatchedAt = time.Time{} },
		"a negative settle window":         func(q *effectfinding.Request) { q.SettleWindowSeconds = ptr(int64(-1)) },
		"a negative horizon":               func(q *effectfinding.Request) { q.InFlightHorizonSeconds = ptr(int64(-1)) },
	}
	for name, edit := range cases {
		r := newRig(t, found(command), nil)
		req := request()
		edit(&req)
		if res, err := r.run(t, req); !errors.Is(err, effectfinding.ErrRequest) || res != (effectfinding.Result{}) {
			t.Errorf("%s: result %+v err %v, want ErrRequest and an empty result", name, res, err)
		}
		if len(r.rd.asked) != 0 {
			t.Errorf("%s: the connector was asked", name)
		}
		r.nothingWritten(t, name)
	}
	r := newRig(t, found(command), nil)
	if _, err := r.w.Record(context.Background(), request()); !errors.Is(err, effectfinding.ErrRequest) {
		t.Errorf("a context with no deadline: err %v, want ErrRequest", err)
	}
	if len(r.rd.asked) != 0 {
		t.Error("the connector was asked on a context with no deadline")
	}
}

// A zero settle window and a zero horizon are numbers (a connector that says its horizon is 0), and are valid.
func TestAZeroSettleWindowAndAZeroHorizonAreNumbers(t *testing.T) {
	r := newRig(t, absent(dispatched.Add(time.Nanosecond)), nil)
	req := request()
	req.SettleWindowSeconds, req.InFlightHorizonSeconds = ptr(int64(0)), ptr(int64(0))
	res, err := r.run(t, req)
	if err != nil || !res.AbsenceProven || res.Answer != effectverify.AbsentAuthoritative {
		t.Fatalf("result %+v err %v, want a proven absence", res, err)
	}
	if w := r.oneWrite(t, "a zero horizon"); w.Finding.InFlightHorizonSeconds != 0 {
		t.Errorf("horizon %d, want the 0 the connector declared", w.Finding.InFlightHorizonSeconds)
	}
}

// The finding is exactly the contract's EffectFindingPayload: a closed object of five members, the answer, the write's capability and target, the instant as an RFC 3339 UTC timestamp and an integer horizon.
func TestTheFindingIsExactlyTheContractsPayload(t *testing.T) {
	f := effectfinding.Finding{Answer: effectverify.AbsentAuthoritative, Capability: capability, TargetRef: targetRef, AsOf: time.Date(2026, 12, 9, 10, 5, 0, 500_000_000, time.UTC), InFlightHorizonSeconds: 120}
	p, err := f.Payload()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"finding_answer": "ABSENT_AUTHORITATIVE", "capability": capability, "target_ref": targetRef, "as_of": "2026-12-09T10:05:00.5Z", "in_flight_horizon_seconds": json.Number("120")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("payload %v, want %v", got, want)
	}
	for _, bad := range []effectfinding.Finding{
		{Answer: "MAYBE", Capability: capability, TargetRef: targetRef, AsOf: f.AsOf},
		{Answer: effectverify.Found, Capability: "Bad", TargetRef: targetRef, AsOf: f.AsOf},
		{Answer: effectverify.Found, Capability: capability, TargetRef: "bad", AsOf: f.AsOf},
		{Answer: effectverify.Found, Capability: capability, TargetRef: targetRef},
		{Answer: effectverify.Found, Capability: capability, TargetRef: targetRef, AsOf: f.AsOf, InFlightHorizonSeconds: -1},
	} {
		if _, err := bad.Payload(); err == nil {
			t.Errorf("%+v was accepted as a payload", bad)
		}
	}
	// The patterns the writer checks are the contract's.
	var common struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	data, err := os.ReadFile("../../../../contracts/schemas/common.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &common); err != nil {
		t.Fatal(err)
	}
	pats := effectfinding.Patterns()
	if len(pats) != 3 {
		t.Errorf("the writer checks %d patterns of the contract, want the three of PackId, ResourceRef and Timestamp: %v", len(pats), pats)
	}
	for name, got := range pats {
		if want := common.Defs[name].Pattern; want == "" || got != want {
			t.Errorf("pattern of %s is %q, the contract's is %q", name, got, want)
		}
		if _, err := regexp.Compile(got); err != nil {
			t.Errorf("pattern of %s: %v", name, err)
		}
	}
}

// INV-38, INV-04, SoT 51: the package has no path to a write and imports no power, adapter, provider or database package; its ports are interfaces the composition fills.
func TestThePackageImportsNoPowerNoAdapterAndNoDatabase(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fs := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fs, f, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range af.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			for _, banned := range []string{"/execution", "/trust", "/adapters", "/platform/db", "pgx", "/evidence", "providers", "/model"} {
				if strings.Contains(p, banned) {
					t.Errorf("%s imports %s: a finding reaches no write path, no database and no provider (INV-38, SoT 51)", f, p)
				}
			}
		}
	}
}

// A1192, A1156: every decision that is written stores its verdict as the finding's predicate result, and a replay of the read returns that verdict from the Record: it never answers "no verdict".
func TestEveryWrittenFindingStoresItsVerdictAndAReplayReturnsIt(t *testing.T) {
	for name, c := range map[string]struct {
		answer  effectfinding.Answer
		verdict verifier.Verdict
		proven  bool
	}{
		"found, the expected command": {found(command), verifier.Achieved, false},
		"found, another command":      {found("ex.cmd.other"), verifier.NotAchieved, false},
		"absent, authoritative":       {absent(horizonAt.Add(time.Second)), verifier.NotAchieved, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, c.answer, nil)
			first, err := r.run(t, request())
			if err != nil {
				t.Fatal(err)
			}
			w := r.oneWrite(t, name)
			if w.Finding.PredicateResult != string(c.verdict) {
				t.Fatalf("stored predicate result %q, want %q", w.Finding.PredicateResult, c.verdict)
			}
			r.st.known = map[string]effectfinding.Recorded{tenant + "|" + corr + "|" + readID: {EventID: first.EventID, Answer: w.Finding.Answer, PredicateResult: w.Finding.PredicateResult}}
			again, err := r.run(t, request())
			if err != nil || !again.Replayed || again.Verdict != first.Verdict || again.Verdict != c.verdict || again.AbsenceProven != c.proven || again.Answer != first.Answer || again.EventID != first.EventID {
				t.Fatalf("replay %+v %v, want the first delivery's verdict %s, answer and event, replayed", again, err, c.verdict)
			}
		})
	}
}

// A finding stored before 4.5 holds no predicate result. A replay of it is an error and never a verdict that nothing on the Record supports (INV-04).
func TestAReplayOfAFindingWithNoStoredVerdictIsAnErrorAndNeverAVerdict(t *testing.T) {
	r := newRig(t, absent(horizonAt.Add(time.Second)), nil)
	r.st.known = map[string]effectfinding.Recorded{tenant + "|" + corr + "|" + readID: {EventID: "recev_old", Answer: effectverify.AbsentAuthoritative}}
	res, err := r.run(t, request())
	if !errors.Is(err, effectfinding.ErrNoStoredVerdict) || res.Verdict != "" {
		t.Fatalf("result %+v err %v, want ErrNoStoredVerdict and no verdict", res, err)
	}
	r.nothingWritten(t, "a replay with no stored verdict")
}
