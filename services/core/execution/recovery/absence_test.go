package recovery_test

// RCV-05: recovery on authoritative absence. REQ-VER-008 (a write is retried only after find_effect answered ABSENT_AUTHORITATIVE and
// Trust decides afresh; NOT_YET_KNOWN is never absent; silence is OUTCOME_UNKNOWN). INV-37, INV-07, AGENT-07, AGENT-08; rulings A887,
// A888. Everything is SYNTHETIC.

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
)

var dispatched = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func seconds(n int64) *int64 { return &n }

// absence is a recorded find_effect answer of ABSENT_AUTHORITATIVE read after the latest dispatch.
func absence() recovery.Finding {
	return recovery.Finding{Ref: "ref_synthetic_1", Answer: recovery.AbsentAuthoritative, AsOf: dispatched.Add(time.Minute), LastDispatchAt: dispatched, InFlightHorizonSeconds: seconds(30), Capability: "src.cap.reverse"}
}

type read struct {
	f     recovery.Finding
	err   error
	panic bool
}

// findings answers each call with the next read, repeating the last one.
type findings struct {
	reads []read
	calls int
	seen  recovery.Request
}

func (s *findings) Latest(_ context.Context, r recovery.Request) (recovery.Finding, error) {
	i := min(s.calls, len(s.reads)-1)
	s.calls++
	s.seen = r
	if s.reads[i].panic {
		panic("the read blew up")
	}
	return s.reads[i].f, s.reads[i].err
}

func always(f recovery.Finding) *findings { return &findings{reads: []read{{f: f}}} }

func allow() *trust { return &trust{dec: recovery.Decision{DecisionID: "dec_9", Outcome: "ALLOW"}} }

// refused asserts that Trust's ALLOW did not become a retry: ESCALATE, no decision to build a grant on, and an ops alert.
func refused(t interface{ Fatalf(string, ...any) }, name string, res recovery.Result, err error, al *alerts) {
	if err != nil || res.Action != recovery.Escalate || res.DecisionID != "" || len(al.got) != 1 || al.got[0].Cause != "ABSENCE_NOT_PROVEN" {
		t.Fatalf("%s: result = %+v, err = %v, alerts = %+v; want ESCALATE, no decision, ABSENCE_NOT_PROVEN", name, res, err, al.got)
	}
}

// REQ-VER-008: with a recorded authoritative absence and Trust's ALLOW, a retry is authorised; the read is about this request.
func TestAnAuthoritativeAbsenceAndAnAllowAuthoriseARetry(t *testing.T) {
	fs, al := always(absence()), &alerts{}
	res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: fs, RetrySafety: allowsRetry()}).Handle(ctx(t), req())
	if err != nil || res.Action != recovery.RetryAuthorised || res.DecisionID != "dec_9" || len(al.got) != 0 {
		t.Fatalf("result = %+v, err = %v, alerts = %+v", res, err, al.got)
	}
	if fs.seen.RecoveryRequestID != "rcv_01" || fs.seen.TenantID != "ten_aa" {
		t.Fatalf("the finding was read for %+v", fs.seen)
	}
}

// INV-37, INV-07, AGENT-07: nothing but a usable ABSENT_AUTHORITATIVE gives a retry, whatever Trust says. NOT_YET_KNOWN, FOUND, a
// transport error, a timeout, a panic, an empty answer and an answer from before the latest dispatch are all not absence.
func TestEverythingButAnAuthoritativeAbsenceIsRefused(t *testing.T) {
	with := func(mut func(*recovery.Finding)) read {
		f := absence()
		mut(&f)
		return read{f: f}
	}
	cases := map[string]read{
		"NOT_YET_KNOWN":                  with(func(f *recovery.Finding) { f.Answer = "NOT_YET_KNOWN" }),
		"FOUND":                          with(func(f *recovery.Finding) { f.Answer = "FOUND" }),
		"an unknown answer":              with(func(f *recovery.Finding) { f.Answer = "ABSENT" }),
		"a lower-case answer":            with(func(f *recovery.Finding) { f.Answer = "absent_authoritative" }),
		"silence: no finding recorded":   {},
		"a transport error":              {f: absence(), err: errors.New("connection reset")},
		"a timeout":                      {f: absence(), err: context.DeadlineExceeded},
		"a 5xx":                          {f: absence(), err: errors.New("503")},
		"a panic":                        {panic: true},
		"no reference to the record":     with(func(f *recovery.Finding) { f.Ref = "" }),
		"no instant":                     with(func(f *recovery.Finding) { f.AsOf = time.Time{} }),
		"no known dispatch":              with(func(f *recovery.Finding) { f.LastDispatchAt = time.Time{} }),
		"from before the latest attempt": with(func(f *recovery.Finding) { f.AsOf = dispatched.Add(-time.Second) }),
		"of the instant of the dispatch": with(func(f *recovery.Finding) { f.AsOf = dispatched }),
	}
	for name, r := range cases {
		al := &alerts{}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: &findings{reads: []read{r}}}).Handle(ctx(t), req())
		refused(t, name, res, err, al)
	}
}

// A handler with no way to read findings never authorises a retry.
func TestNoFindingsPortNeverRetries(t *testing.T) {
	al := &alerts{}
	res, err := (recovery.Handler{Trust: allow(), Alerts: al}).Handle(ctx(t), req())
	refused(t, "no port", res, err, al)
}

type silent struct{ late bool }

// Latest answers nothing until the deadline has passed; when late it then hands back an absence as if it were in time.
func (s silent) Latest(c context.Context, _ recovery.Request) (recovery.Finding, error) {
	<-c.Done()
	if s.late {
		return absence(), nil
	}
	return recovery.Finding{}, c.Err()
}

// AGENT-07: silence until the deadline is not absence, and neither is an answer that arrives after it.
func TestSilenceAndALateAnswerNeverRetry(t *testing.T) {
	for _, late := range []bool{false, true} {
		c, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		al := &alerts{}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: silent{late: late}}).Handle(c, req())
		cancel()
		refused(t, "silent", res, err, al)
	}
}

type order struct{ log []string }

func (o *order) Latest(context.Context, recovery.Request) (recovery.Finding, error) {
	o.log = append(o.log, "finding")
	return absence(), nil
}

func (o *order) Evaluate(context.Context, recovery.Request) (recovery.Decision, error) {
	o.log = append(o.log, "trust")
	return recovery.Decision{DecisionID: "dec_9", Outcome: "ALLOW"}, nil
}

// A888: the Trust decision is newer than the finding (the finding is on record before Trust is asked), and the finding is read again
// after the ALLOW so that a later answer supersedes it.
func TestTheFindingIsOnRecordBeforeTrustIsAskedAndStillStandsAfter(t *testing.T) {
	o := &order{}
	if _, err := (recovery.Handler{Trust: o, Alerts: &alerts{}, Findings: o}).Handle(ctx(t), req()); err != nil {
		t.Fatal(err)
	}
	if len(o.log) != 3 || o.log[0] != "finding" || o.log[1] != "trust" || o.log[2] != "finding" {
		t.Fatalf("order = %v", o.log)
	}
}

// INV-37: a late success (or any change of the latest finding) while Trust decides ends the retry.
func TestAFindingThatChangesWhileTrustDecidesIsRefused(t *testing.T) {
	found, other := absence(), absence()
	found.Answer, found.Ref = "FOUND", "ref_synthetic_2"
	other.Ref = "ref_synthetic_3"
	cases := map[string]read{"a late success": {f: found}, "another absence": {f: other}, "the second read fails": {err: errors.New("reset")}}
	for name, second := range cases {
		al := &alerts{}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: &findings{reads: []read{{f: absence()}, second}}}).Handle(ctx(t), req())
		refused(t, name, res, err, al)
	}
	// and an absence that first appears after Trust decided is older than no decision
	al := &alerts{}
	res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: &findings{reads: []read{{}, {f: absence()}}}}).Handle(ctx(t), req())
	refused(t, "recorded only after Trust", res, err, al)
}

// INV-37, AGENT-08 property: over every pair of reads and every Trust answer, RETRY_AUTHORISED holds exactly when Trust said ALLOW with
// a decision and both reads are the same usable ABSENT_AUTHORITATIVE finding.
func TestPropertyARetryNeedsAnAuthoritativeAbsenceAndAnAllow(t *testing.T) {
	genRead := rapid.Custom(func(t *rapid.T) read {
		r := read{f: recovery.Finding{
			Ref:        rapid.SampledFrom([]string{"ref_a", "ref_a", "ref_b", ""}).Draw(t, "ref"),
			Capability: "src.cap.reverse",
			Answer:     rapid.SampledFrom([]string{"ABSENT_AUTHORITATIVE", "ABSENT_AUTHORITATIVE", "FOUND", "NOT_YET_KNOWN", "", "ABSENT"}).Draw(t, "answer"),
		}}
		if rapid.IntRange(0, 4).Draw(t, "dispatched") > 0 {
			r.f.LastDispatchAt = dispatched
		}
		if rapid.IntRange(0, 4).Draw(t, "declared") > 0 {
			r.f.InFlightHorizonSeconds = seconds(rapid.SampledFrom([]int64{-1, 0, 1, 3, math.MaxInt64}).Draw(t, "horizon"))
		}
		if rapid.IntRange(0, 4).Draw(t, "dated") > 0 {
			r.f.AsOf = dispatched.Add(time.Duration(rapid.IntRange(-2, 4).Draw(t, "offset")) * time.Second)
		}
		switch rapid.IntRange(0, 7).Draw(t, "failure") {
		case 0:
			r.err = context.DeadlineExceeded
		case 1:
			r.panic = true
		}
		return r
	})
	usable := func(r read) bool {
		return r.err == nil && !r.panic && r.f.Answer == "ABSENT_AUTHORITATIVE" && r.f.Ref != "" && !r.f.LastDispatchAt.IsZero() &&
			r.f.InFlightHorizonSeconds != nil && *r.f.InFlightHorizonSeconds >= 0 && *r.f.InFlightHorizonSeconds < math.MaxInt64 &&
			r.f.AsOf.After(r.f.LastDispatchAt.Add(time.Duration(*r.f.InFlightHorizonSeconds)*time.Second))
	}
	rapid.Check(t, func(rt *rapid.T) {
		a := genRead.Draw(rt, "before")
		b := a
		if rapid.Bool().Draw(rt, "changes") {
			b = genRead.Draw(rt, "after")
		}
		out := rapid.SampledFrom([]string{"ALLOW", "ALLOW", "CONFIRM", "CLARIFY", "WAIT", "REJECT", "ESCALATE", "UNKNOWN", "MAYBE"}).Draw(rt, "outcome")
		res, err := (recovery.Handler{Trust: &trust{dec: recovery.Decision{DecisionID: "dec_9", Outcome: out}}, Alerts: &alerts{},
			Findings: &findings{reads: []read{a, b}}, RetrySafety: allowsRetry()}).Handle(ctx(t), req())
		if err != nil {
			rt.Fatalf("err = %v", err)
		}
		want := out == "ALLOW" && usable(a) && usable(b) && a.f.Ref == b.f.Ref
		if got := res.Action == recovery.RetryAuthorised; got != want {
			rt.Fatalf("outcome %s, before %+v, after %+v: result = %+v, want retry = %v", out, a, b, res, want)
		}
	})
}

// A923, A945: the finding is read strictly after the dispatch plus the connector's in-flight horizon, or the original may still land.
func TestAReadInsideTheInFlightHorizonEscalates(t *testing.T) {
	at := func(offset time.Duration, horizon *int64) recovery.Finding {
		f := absence()
		f.AsOf, f.InFlightHorizonSeconds = dispatched.Add(offset), horizon
		return f
	}
	for name, f := range map[string]recovery.Finding{
		"one second after the dispatch":      at(time.Second, seconds(30)),
		"at the end of the horizon":          at(30*time.Second, seconds(30)),
		"no horizon declared":                at(time.Hour, nil),
		"a negative horizon":                 at(time.Hour, seconds(-1)),
		"a horizon too large to have passed": at(time.Hour*24*400, seconds(math.MaxInt64)),
	} {
		al := &alerts{}
		res, err := (recovery.Handler{Trust: allow(), Alerts: al, Findings: always(f)}).Handle(ctx(t), req())
		refused(t, name, res, err, al)
	}
	res, err := (recovery.Handler{Trust: allow(), Alerts: &alerts{}, Findings: always(at(31*time.Second, seconds(30))), RetrySafety: allowsRetry()}).Handle(ctx(t), req())
	if err != nil || res.Action != recovery.RetryAuthorised {
		t.Fatalf("a read after the horizon: %+v %v", res, err)
	}
}
