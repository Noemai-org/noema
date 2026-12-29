package anchorstatus_test

// REC-07 (REQ-AUD-007; A1894, A2020; INV-11, INV-21): the anchoring status of a tenant. CURRENT needs a verified chain, anchors that match it, a newest anchor and a verification both
// within a REQUIRED tolerance that has no default. With nothing configured or nothing stored the state is UNKNOWN, never CURRENT; a finding, a stale anchor or a missing anchor is
// STALE or UNKNOWN, never CURRENT. Every time, tenant and value is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

const tolerance = 3 * time.Hour // SYNTHETIC test value: the real one is the Founder's, and the code holds none

type fakeSource struct {
	rec   anchorstatus.Record
	has   bool
	err   error
	asked []string
}

func (f *fakeSource) Latest(_ context.Context, tenantID string) (anchorstatus.Record, bool, error) {
	f.asked = append(f.asked, tenantID)
	return f.rec, f.has, f.err
}

func seq(n int64) *int64            { return &n }
func at(d time.Duration) *time.Time { t := now.Add(d); return &t }

func good() anchorstatus.Record {
	return anchorstatus.Record{VerifiedAt: now.Add(-10 * time.Minute), ChainOutcome: "OK", AnchorOutcome: "OK", Anchors: 5, NewestSeq: seq(40), NewestAt: at(-30 * time.Minute)}
}

func read(t *testing.T, src *fakeSource, tol time.Duration) anchorstatus.Status {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	st, err := anchorstatus.Reader{Source: src, Clock: clock.NewManual(now), Tolerance: tol}.Read(c, "ten_aa")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return st
}

func TestAVerifiedChainWithAFreshMatchingAnchorIsCurrentAndCarriesTheTimes(t *testing.T) {
	st := read(t, &fakeSource{rec: good(), has: true}, tolerance)
	if st.State != anchorstatus.Current || st.Reason != "" || st.LastResult != anchorstatus.ResultOK || st.TenantID != "ten_aa" {
		t.Fatalf("status = %+v", st)
	}
	if st.LastAnchorAt == nil || !st.LastAnchorAt.Equal(*at(-30 * time.Minute)) || st.LastAnchorSeq == nil || *st.LastAnchorSeq != 40 || st.LastVerifiedAt == nil || !st.LastVerifiedAt.Equal(now.Add(-10*time.Minute)) {
		t.Fatalf("times = %+v", st)
	}
}

// A1894: nothing stored, or nothing configured, is UNKNOWN. The tolerance has no default.
func TestWithNothingStoredTheStateIsUnknownWithNoTimes(t *testing.T) {
	st := read(t, &fakeSource{}, tolerance)
	if st.State != anchorstatus.Unknown || st.Reason != anchorstatus.ReasonNoResult || st.LastResult != anchorstatus.ResultNone || st.LastAnchorAt != nil || st.LastVerifiedAt != nil || st.LastAnchorSeq != nil {
		t.Fatalf("status = %+v: no data must read as no data, never a zero time", st)
	}
}

func TestWithNoToleranceConfiguredTheStateIsUnknownEvenForAPerfectRecord(t *testing.T) {
	for _, tol := range []time.Duration{0, -time.Hour} {
		st := read(t, &fakeSource{rec: good(), has: true}, tol)
		if st.State != anchorstatus.Unknown || st.Reason != anchorstatus.ReasonToleranceNotSet {
			t.Fatalf("tolerance %v: status = %+v, want UNKNOWN TOLERANCE_NOT_SET", tol, st)
		}
		if st.LastAnchorAt == nil {
			t.Fatal("the known times are still returned")
		}
	}
}

func TestASourceThatFailsIsUnknownAndTheErrorIsReturned(t *testing.T) {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	st, err := anchorstatus.Reader{Source: &fakeSource{err: errors.New("db down")}, Clock: clock.NewManual(now), Tolerance: tolerance}.Read(c, "ten_aa")
	if err == nil || st.State != anchorstatus.Unknown || st.Reason != anchorstatus.ReasonSourceError {
		t.Fatalf("status = %+v, err %v", st, err)
	}
}

func TestAReaderWithoutASourceOrAClockOrWithABadTenantIDRefuses(t *testing.T) {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for name, r := range map[string]anchorstatus.Reader{
		"no source": {Clock: clock.NewManual(now), Tolerance: tolerance},
		"no clock":  {Source: &fakeSource{rec: good(), has: true}, Tolerance: tolerance},
	} {
		if st, err := r.Read(c, "ten_aa"); err == nil || st.State == anchorstatus.Current {
			t.Errorf("%s: %+v, %v", name, st, err)
		}
	}
	src := &fakeSource{rec: good(), has: true}
	for _, id := range []string{"", "TEN_AA", "ten_aa'; --", "ten_aa/../x"} {
		if st, err := (anchorstatus.Reader{Source: src, Clock: clock.NewManual(now), Tolerance: tolerance}).Read(c, id); err == nil || st.State == anchorstatus.Current {
			t.Errorf("tenant %q: %+v, %v", id, st, err)
		}
	}
	if len(src.asked) != 0 {
		t.Fatalf("the source was asked for %v: a bad tenant ID must stop before the read", src.asked)
	}
	if _, err := (anchorstatus.Reader{Source: src, Clock: clock.NewManual(now), Tolerance: tolerance}).Read(context.Background(), "ten_aa"); err == nil {
		t.Fatal("a read without a deadline succeeded")
	}
}

func TestTheStateFollowsTheLastResultAndTheAges(t *testing.T) {
	mut := func(f func(*anchorstatus.Record)) anchorstatus.Record { r := good(); f(&r); return r }
	cases := []struct {
		name   string
		rec    anchorstatus.Record
		state  anchorstatus.State
		reason anchorstatus.Reason
		result anchorstatus.LastResult
	}{
		{"the newest anchor is exactly at the tolerance", mut(func(r *anchorstatus.Record) { r.NewestAt = at(-tolerance) }), anchorstatus.Current, "", anchorstatus.ResultOK},
		{"the newest anchor is a second past the tolerance", mut(func(r *anchorstatus.Record) { r.NewestAt = at(-tolerance - time.Second) }), anchorstatus.Stale, anchorstatus.ReasonAnchorTooOld, anchorstatus.ResultOK},
		{"the verification is a second past the tolerance", mut(func(r *anchorstatus.Record) {
			r.VerifiedAt = now.Add(-tolerance - time.Second)
			r.NewestAt = at(-tolerance - time.Second - time.Minute)
		}), anchorstatus.Stale, anchorstatus.ReasonVerificationTooOld, anchorstatus.ResultOK},
		{"a fresh anchor seen by a stale verification", mut(func(r *anchorstatus.Record) { r.VerifiedAt = now.Add(-tolerance - time.Second) }), anchorstatus.Stale, anchorstatus.ReasonVerificationTooOld, anchorstatus.ResultOK},
		{"a chain break", mut(func(r *anchorstatus.Record) {
			r.ChainOutcome = "BREAK"
			r.AnchorOutcome = "NOT_CHECKED"
			r.Anchors = 0
			r.NewestSeq, r.NewestAt = nil, nil
		}), anchorstatus.Stale, anchorstatus.ReasonChainBreak, anchorstatus.ResultChainBreak},
		{"a chain that could not be read", mut(func(r *anchorstatus.Record) {
			r.ChainOutcome = "ERROR"
			r.AnchorOutcome = "NOT_CHECKED"
			r.Anchors = 0
			r.NewestSeq, r.NewestAt = nil, nil
		}), anchorstatus.Unknown, anchorstatus.ReasonChainError, anchorstatus.ResultChainError},
		{"anchor findings", mut(func(r *anchorstatus.Record) { r.AnchorOutcome = "FINDINGS"; r.Findings = 1 }), anchorstatus.Stale, anchorstatus.ReasonAnchorFindings, anchorstatus.ResultAnchorFinding},
		{"a store that could not be read", mut(func(r *anchorstatus.Record) {
			r.AnchorOutcome = "ERROR"
			r.Anchors = 0
			r.NewestSeq, r.NewestAt = nil, nil
		}), anchorstatus.Unknown, anchorstatus.ReasonAnchorError, anchorstatus.ResultAnchorError},
		{"anchors never checked", mut(func(r *anchorstatus.Record) {
			r.AnchorOutcome = "NOT_CHECKED"
			r.Anchors = 0
			r.NewestSeq, r.NewestAt = nil, nil
		}), anchorstatus.Unknown, anchorstatus.ReasonAnchorNotChecked, anchorstatus.ResultNotChecked},
		{"a tenant with no anchor", mut(func(r *anchorstatus.Record) {
			r.AnchorOutcome = "NO_ANCHORS"
			r.Anchors = 0
			r.NewestSeq, r.NewestAt = nil, nil
		}), anchorstatus.Stale, anchorstatus.ReasonNoAnchors, anchorstatus.ResultNoAnchors},
		{"matching anchors but no newest stamp", mut(func(r *anchorstatus.Record) { r.NewestSeq, r.NewestAt = nil, nil }), anchorstatus.Unknown, anchorstatus.ReasonNoNewestAnchor, anchorstatus.ResultOK},
		{"an outcome this reader does not know", mut(func(r *anchorstatus.Record) { r.AnchorOutcome = "FINE" }), anchorstatus.Unknown, anchorstatus.ReasonAnchorNotChecked, anchorstatus.ResultNotChecked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := read(t, &fakeSource{rec: c.rec, has: true}, tolerance)
			if st.State != c.state || st.Reason != c.reason || st.LastResult != c.result {
				t.Fatalf("status = %+v, want %s %s %s", st, c.state, c.reason, c.result)
			}
		})
	}
}

// EC clock jump: a result or an anchor stamped after the reader's clock is never current.
func TestAStampFromTheFutureIsNeverCurrent(t *testing.T) {
	for name, rec := range map[string]anchorstatus.Record{
		"a verification from the future": func() anchorstatus.Record { r := good(); r.VerifiedAt = now.Add(time.Second); return r }(),
		"an anchor from the future":      func() anchorstatus.Record { r := good(); r.NewestAt = at(time.Second); return r }(),
	} {
		st := read(t, &fakeSource{rec: rec, has: true}, tolerance)
		if st.State != anchorstatus.Unknown || st.Reason != anchorstatus.ReasonClockAhead {
			t.Errorf("%s: status = %+v", name, st)
		}
	}
}

func TestTheToleranceIsRequiredWithNoDefault(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == anchorstatus.EnvTolerance {
				return v
			}
			return ""
		}
	}
	got, err := anchorstatus.ToleranceFromEnv(env("10800"))
	if err != nil || got != 3*time.Hour {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", " ", "0", "-5", "3h", "1.5", "abc", "99999999999999999999", "315360001"} {
		if got, err := anchorstatus.ToleranceFromEnv(env(bad)); err == nil || got != 0 {
			t.Errorf("%q: got %v, %v: want a refusal and no value", bad, got, err)
		}
	}
}

// A2240 (REQ-AUD-007; design A2090): a malformed anchor is an ERROR. The tenant is not CURRENT, and the status says why in its own reason, so it is not read as a mismatch.
func TestAMalformedOnlyFindingIsNotCurrentAndSaysMalformed(t *testing.T) {
	rec := good()
	rec.AnchorOutcome, rec.Findings, rec.Malformed = "FINDINGS", 1, 1
	st := read(t, &fakeSource{rec: rec, has: true}, tolerance)
	if st.State != anchorstatus.Unknown || st.Reason != anchorstatus.ReasonAnchorMalformed || st.LastResult != anchorstatus.ResultAnchorMalformed {
		t.Fatalf("status = %+v, want UNKNOWN ANCHOR_MALFORMED", st)
	}
}

// A2240: a malformed object next to a mismatch or a truncation is a finding that stops the tenant: it keeps the findings reading, STALE.
func TestAMalformedAnchorNextToAnotherFindingStaysAFinding(t *testing.T) {
	rec := good()
	rec.AnchorOutcome, rec.Findings, rec.Malformed = "FINDINGS", 2, 1
	st := read(t, &fakeSource{rec: rec, has: true}, tolerance)
	if st.State != anchorstatus.Stale || st.Reason != anchorstatus.ReasonAnchorFindings || st.LastResult != anchorstatus.ResultAnchorFinding {
		t.Fatalf("status = %+v, want STALE ANCHOR_FINDINGS", st)
	}
	rec.Malformed = 0
	rec.Findings = 1
	if st := read(t, &fakeSource{rec: rec, has: true}, tolerance); st.Reason != anchorstatus.ReasonAnchorFindings {
		t.Fatalf("a finding that is not malformed: %+v", st)
	}
}

// A2240: a malformed count that is not a part of the findings is not believed (the table refuses it, and the reader does not take it for malformed-only).
func TestAMalformedCountLargerThanTheFindingsIsNotTakenForMalformedOnly(t *testing.T) {
	rec := good()
	rec.AnchorOutcome, rec.Findings, rec.Malformed = "FINDINGS", 1, 2
	if st := read(t, &fakeSource{rec: rec, has: true}, tolerance); st.Reason != anchorstatus.ReasonAnchorFindings {
		t.Fatalf("status = %+v, want the plain findings reading", st)
	}
}

// A2240 (design A2090: outside checkpoints are required before acting alone): only CURRENT allows acting alone. Every other state, the malformed one included, stops acting alone and needs
// confirmation for every consequential write, and reads go on in every state.
func TestOnlyCurrentAllowsActingAloneAndEveryOtherStateNeedsConfirmationAndKeepsReads(t *testing.T) {
	malformed := good()
	malformed.AnchorOutcome, malformed.Findings, malformed.Malformed = "FINDINGS", 1, 1
	broken := good()
	broken.ChainOutcome = "BREAK"
	cases := map[string]struct {
		src   *fakeSource
		alone bool
	}{
		"current":       {&fakeSource{rec: good(), has: true}, true},
		"malformed":     {&fakeSource{rec: malformed, has: true}, false},
		"chain break":   {&fakeSource{rec: broken, has: true}, false},
		"no result":     {&fakeSource{}, false},
		"stale anchor":  {&fakeSource{rec: func() anchorstatus.Record { r := good(); r.NewestAt = at(-5 * time.Hour); return r }(), has: true}, false},
		"source failed": {&fakeSource{err: errors.New("down")}, false},
	}
	for name, c := range cases {
		st, _ := anchorstatus.Reader{Source: c.src, Clock: clock.NewManual(now), Tolerance: tolerance}.Read(ctxT(t), "ten_aa")
		p := anchorstatus.PostureOf(st)
		if p.ActAlone != c.alone || p.ConsequentialWriteNeedsConfirmation == c.alone || !p.ReadsContinue {
			t.Errorf("%s: status %+v gives posture %+v, want ActAlone %v, confirmation %v, reads continue", name, st, p, c.alone, !c.alone)
		}
	}
	if p := anchorstatus.PostureOf(anchorstatus.Status{State: anchorstatus.State("SOMETHING_NEW")}); p.ActAlone || !p.ConsequentialWriteNeedsConfirmation {
		t.Fatalf("an unknown state allowed acting alone: %+v", p)
	}
	if p := anchorstatus.PostureOf(anchorstatus.Status{}); p.ActAlone {
		t.Fatalf("the zero status allowed acting alone: %+v", p)
	}
}

func ctxT(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

// REC-07 (Founder ruling of 28 Dec 2026): a voided count is shown as the stored count. A result that does not carry one, and no result at all, show no data (nil), never zero.
func TestTheVoidedCountIsCarriedAndNeverInventedAsZero(t *testing.T) {
	n := 2
	rec := good()
	rec.Voided = &n
	if st := read(t, &fakeSource{rec: rec, has: true}, tolerance); st.Voided == nil || *st.Voided != 2 {
		t.Fatalf("voided = %v, want 2", st.Voided)
	}
	zero := 0
	rec.Voided = &zero
	if st := read(t, &fakeSource{rec: rec, has: true}, tolerance); st.Voided == nil || *st.Voided != 0 {
		t.Fatalf("a stored zero must read as zero, got %v", st.Voided)
	}
	if st := read(t, &fakeSource{rec: good(), has: true}, tolerance); st.Voided != nil {
		t.Fatalf("a result with no voided count shows %d, want no data", *st.Voided)
	}
	if st := read(t, &fakeSource{}, tolerance); st.Voided != nil {
		t.Fatalf("no result at all shows %d, want no data", *st.Voided)
	}
}

// A voided finding does not change the state: it is a marker, not a finding.
func TestAVoidedCountDoesNotChangeTheState(t *testing.T) {
	n := 3
	rec := good()
	rec.Voided = &n
	if st := read(t, &fakeSource{rec: rec, has: true}, tolerance); st.State != anchorstatus.Current {
		t.Fatalf("state = %v, want CURRENT", st.State)
	}
}
