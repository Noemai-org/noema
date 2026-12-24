package effectverify_test

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// OUT-06 slice 1 (REQ-VER-006, REQ-VER-008; INV-04, INV-37, INV-38, INV-19; faults lying_ack and status_lag): the verdict of a governed write is decided from find_effect, read under the read credential after the settle
// window, and from nothing the write returned. FOUND with a true predicate is the only way to ACHIEVED. ABSENT_AUTHORITATIVE is NOT_ACHIEVED and the only answer that proves absence. NOT_YET_KNOWN is never absence:
// it is PENDING_EXTERNAL until the watch deadline and UNKNOWN after it. SYNTHETIC data only.

var (
	t0       = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	settled  = t0.Add(-time.Minute)
	inFlight = settled.Add(-time.Hour) // the dispatch time plus the connector's in-flight horizon: long over for every read of these tests unless one says otherwise
	deadline = t0.Add(time.Hour)
	yes, no  = true, false
)

func in(f effectverify.Finding) effectverify.Input {
	if f.AsOf.IsZero() {
		f.AsOf = t0 // a read carries its instant; a test that wants none removes it after (SR on noema#1186)
	}
	return effectverify.Input{Finding: f, Now: t0, SettleUntil: settled, InFlightUntil: inFlight, WatchDeadline: deadline}
}

func TestFindEffectDecidesTheVerdict(t *testing.T) {
	cases := []struct {
		name   string
		in     effectverify.Input
		verdit verifier.Verdict
		reason verifier.Reason
		absent bool
	}{
		{"FOUND and the predicate is true", in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes}), verifier.Achieved, verifier.ReasonPredicateTrue, false},
		{"FOUND and the predicate is false", in(effectverify.Finding{Kind: effectverify.Found, Matches: &no}), verifier.NotAchieved, verifier.ReasonPredicateFalse, false},
		{"FOUND and the predicate could not be evaluated", in(effectverify.Finding{Kind: effectverify.Found}), verifier.Unknown, verifier.ReasonPredicateUnknown, false},
		{"ABSENT_AUTHORITATIVE (lying_ack: APPLIED was returned, nothing changed)", in(effectverify.Finding{Kind: effectverify.AbsentAuthoritative, AsOf: t0}), verifier.NotAchieved, verifier.ReasonVerifiedAbsent, true},
		{"NOT_YET_KNOWN before the watch deadline (status_lag)", in(effectverify.Finding{Kind: effectverify.NotYetKnown}), verifier.PendingExternal, verifier.ReasonPendingCondition, false},
		{"NOT_YET_KNOWN at the watch deadline", func() effectverify.Input {
			i := in(effectverify.Finding{Kind: effectverify.NotYetKnown})
			i.Now = deadline
			return i
		}(), verifier.Unknown, verifier.ReasonIncompleteRead, false},
		{"NOT_YET_KNOWN with no usable deadline", func() effectverify.Input {
			i := in(effectverify.Finding{Kind: effectverify.NotYetKnown})
			i.WatchDeadline = time.Time{}
			return i
		}(), verifier.Unknown, verifier.ReasonWatchUnusable, false},
		{"a read that failed", effectverify.Input{ReadErr: errors.New("timeout"), Now: t0, SettleUntil: settled, WatchDeadline: deadline}, verifier.Unknown, verifier.ReasonReadsExhausted, false},
		{"an answer that is none of the three", in(effectverify.Finding{Kind: "MAYBE"}), verifier.Unknown, verifier.ReasonMalformedRead, false},
	}
	for _, c := range cases {
		got, err := effectverify.Decide(c.in)
		if err != nil || got.Verdict != c.verdit || got.Reason != c.reason || got.AbsenceProven != c.absent {
			t.Errorf("%s: got %+v err %v, want %s/%s absent=%v", c.name, got, err, c.verdit, c.reason, c.absent)
		}
	}
}

// REQ-VER-006: nothing is read before the settle window has passed.
func TestNothingIsDecidedInsideTheSettleWindow(t *testing.T) {
	i := in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes})
	i.SettleUntil = t0.Add(time.Second)
	_, err := effectverify.Decide(i)
	var open *verifier.ErrSettleWindowOpen
	if !errors.As(err, &open) || !open.ReadyAt.Equal(i.SettleUntil) {
		t.Fatalf("inside the settle window: want ErrSettleWindowOpen until %v, got %v", i.SettleUntil, err)
	}
}

// INV-37 property: over every combination of answer, predicate, error and clock, ACHIEVED needs FOUND with a true predicate and no read error; absence is proven only by ABSENT_AUTHORITATIVE; a NOT_YET_KNOWN is never a NOT_ACHIEVED.
func TestOnlyAFoundEffectWithATruePredicateIsAchieved(t *testing.T) {
	kinds := []effectverify.Kind{effectverify.Found, effectverify.AbsentAuthoritative, effectverify.NotYetKnown, ""}
	preds := []*bool{nil, &yes, &no}
	errs := []error{nil, errors.New("reset")}
	nows := []time.Time{t0, deadline, deadline.Add(time.Hour)}
	for _, k := range kinds {
		for _, p := range preds {
			for _, e := range errs {
				for _, now := range nows {
					i := effectverify.Input{Finding: effectverify.Finding{Kind: k, AsOf: t0, Matches: p}, ReadErr: e, Now: now, SettleUntil: settled, InFlightUntil: inFlight, WatchDeadline: deadline}
					got, err := effectverify.Decide(i)
					if err != nil {
						t.Fatalf("%+v: %v", i, err)
					}
					wantAchieved := e == nil && k == effectverify.Found && p != nil && *p
					if (got.Verdict == verifier.Achieved) != wantAchieved {
						t.Fatalf("%+v: verdict %s, achieved only on a found effect with a true predicate", i, got.Verdict)
					}
					if got.AbsenceProven != (e == nil && k == effectverify.AbsentAuthoritative) {
						t.Fatalf("%+v: absence proven = %v", i, got.AbsenceProven)
					}
					if k == effectverify.NotYetKnown && got.Verdict == verifier.NotAchieved {
						t.Fatalf("%+v: NOT_YET_KNOWN is never read as absent", i)
					}
				}
			}
		}
	}
}

// REQ-VER-006, INV-38: the write response is never an input, and no file of the package reaches a write path or a write credential.
func TestTheWriteResponseAndTheWriteCredentialAreOutOfReach(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeOf(effectverify.Input{}), reflect.TypeOf(effectverify.Finding{})} {
		for i := 0; i < typ.NumField(); i++ {
			n := strings.ToLower(typ.Field(i).Name)
			for _, banned := range []string{"receipt", "ack", "response", "write", "applied", "credential"} {
				if strings.Contains(n, banned) {
					t.Errorf("%s.%s: a verdict reads no write response or credential (%q)", typ.Name(), typ.Field(i).Name, banned)
				}
			}
		}
	}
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
			for _, banned := range []string{"/execution", "/trust", "/adapters", "/platform/db"} {
				if strings.Contains(p, banned) {
					t.Errorf("%s imports %s: Outcome's decision reaches no write path (INV-38)", f, p)
				}
			}
		}
	}
}

// SR finding on noema#1186 (REQ-VER-006, INV-04, INV-38; fault stale_read): Finding.AsOf is read. A read with no instant, from the future or older than the pack's
// freshness limit cannot give ACHIEVED, and cannot prove an absence either (INV-37).
func TestAStaleOrUndatedReadCannotAchieveOrProveAbsence(t *testing.T) {
	type c struct {
		name   string
		mut    func(*effectverify.Input)
		kind   effectverify.Kind
		reason verifier.Reason
	}
	cases := []c{
		{"no instant", func(i *effectverify.Input) { i.Finding.AsOf = time.Time{} }, effectverify.Found, verifier.ReasonMalformedRead},
		{"from the future", func(i *effectverify.Input) { i.Finding.AsOf = t0.Add(time.Second) }, effectverify.Found, verifier.ReasonMalformedRead},
		{"older than the freshness limit", func(i *effectverify.Input) { i.MaxAge = time.Minute; i.Finding.AsOf = t0.Add(-2 * time.Minute) }, effectverify.Found, verifier.ReasonIncompleteRead},
		{"an absence with no instant", func(i *effectverify.Input) { i.Finding.AsOf = time.Time{} }, effectverify.AbsentAuthoritative, verifier.ReasonMalformedRead},
	}
	for _, k := range cases {
		i := in(effectverify.Finding{Kind: k.kind, AsOf: t0, Matches: &yes})
		k.mut(&i)
		got, err := effectverify.Decide(i)
		if err != nil || got.Verdict != verifier.Unknown || got.Reason != k.reason || got.AbsenceProven {
			t.Errorf("%s: got %+v err %v, want UNKNOWN/%s and no proven absence", k.name, got, err, k.reason)
		}
	}
	fresh := in(effectverify.Finding{Kind: effectverify.Found, AsOf: t0.Add(-30 * time.Second), Matches: &yes})
	fresh.MaxAge = time.Minute
	if got, err := effectverify.Decide(fresh); err != nil || got.Verdict != verifier.Achieved {
		t.Errorf("a fresh read inside the limit is ACHIEVED: %+v %v", got, err)
	}
}

// A888 and the order on noema#1186 (REQ-VER-006, INV-04, INV-28, INV-37, INV-38; faults stale_read and status_lag): evidence from before the settle window ended is NOT_YET_KNOWN: it waits as
// PENDING_EXTERNAL until the watch deadline, is UNKNOWN from then on or when the watch has no usable deadline, and it never gives ACHIEVED, NOT_ACHIEVED or a proven absence.
func TestEvidenceFromBeforeTheSettleWindowIsNotYetKnown(t *testing.T) {
	for _, kind := range []effectverify.Kind{effectverify.Found, effectverify.AbsentAuthoritative} {
		mk := func(mut func(*effectverify.Input)) effectverify.Input {
			i := in(effectverify.Finding{Kind: kind, AsOf: settled.Add(-time.Second), Matches: &yes})
			mut(&i)
			return i
		}
		cases := []struct {
			name    string
			in      effectverify.Input
			verdict verifier.Verdict
			reason  verifier.Reason
		}{
			{"before the watch deadline", mk(func(*effectverify.Input) {}), verifier.PendingExternal, verifier.ReasonPendingCondition},
			{"at the watch deadline", mk(func(i *effectverify.Input) { i.Now = deadline }), verifier.Unknown, verifier.ReasonIncompleteRead},
			{"with no usable watch deadline", mk(func(i *effectverify.Input) { i.WatchDeadline = time.Time{} }), verifier.Unknown, verifier.ReasonWatchUnusable},
		}
		for _, c := range cases {
			got, err := effectverify.Decide(c.in)
			if err != nil || got.Verdict != c.verdict || got.Reason != c.reason || got.AbsenceProven {
				t.Errorf("%s, %s: got %+v err %v, want %s/%s and no proven absence", kind, c.name, got, err, c.verdict, c.reason)
			}
		}
	}
}

// A missing settle time is no verdict at all (fail closed, INV-04): there is no way to know that the write could have settled, so the decision returns an error and nothing is decided, whatever the
// finding says.
func TestAMissingSettleTimeGivesNoVerdict(t *testing.T) {
	for _, f := range []effectverify.Finding{{Kind: effectverify.Found, Matches: &yes}, {Kind: effectverify.AbsentAuthoritative}, {Kind: effectverify.NotYetKnown}} {
		i := in(f)
		i.SettleUntil = time.Time{}
		got, err := effectverify.Decide(i)
		if !errors.Is(err, effectverify.ErrNoSettleTime) || got != (effectverify.Decision{}) {
			t.Errorf("%s with no settle time: got %+v err %v, want ErrNoSettleTime and an empty decision", f.Kind, got, err)
		}
	}
	failed := effectverify.Input{ReadErr: errors.New("timeout"), Now: t0, WatchDeadline: deadline}
	if got, err := effectverify.Decide(failed); !errors.Is(err, effectverify.ErrNoSettleTime) || got != (effectverify.Decision{}) {
		t.Errorf("a failed read with no settle time: got %+v err %v, want ErrNoSettleTime", got, err)
	}
}

// Codex on noema#1186 (the classified failures): a typed read failure keeps its cause. An unavailable read after the retry budget is READS_EXHAUSTED; a read the reader could not parse is
// MALFORMED_READ; a refused read (the query or the credential is wrong) is READ_REFUSED. Every one is UNKNOWN, none proves an absence.
func TestAClassifiedReadFailureKeepsItsCause(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		reason verifier.Reason
	}{
		{"unavailable", &verifier.ReadError{Kind: verifier.ReadUnavailable}, verifier.ReasonReadsExhausted},
		{"malformed", &verifier.ReadError{Kind: verifier.ReadMalformed}, verifier.ReasonMalformedRead},
		{"refused", &verifier.ReadError{Kind: verifier.ReadRefused}, verifier.ReasonReadRefused},
		{"wrapped malformed", fmt.Errorf("find_effect: %w", &verifier.ReadError{Kind: verifier.ReadMalformed}), verifier.ReasonMalformedRead},
		{"unclassified", errors.New("boom"), verifier.ReasonReadsExhausted},
	}
	for _, c := range cases {
		i := effectverify.Input{ReadErr: c.err, Now: t0, SettleUntil: settled, WatchDeadline: deadline}
		got, err := effectverify.Decide(i)
		if err != nil || got.Verdict != verifier.Unknown || got.Reason != c.reason || got.AbsenceProven {
			t.Errorf("%s: got %+v err %v, want UNKNOWN/%s", c.name, got, err, c.reason)
		}
	}
}

// A945 and A1013 (INV-37; REQ-VER-006; fault late_original_success): an absence is proven only by a read strictly after the dispatch time plus the connector's in-flight horizon (`absence_conditions.
// in_flight_horizon_seconds`, from its qualification record, computed by the caller as InFlightUntil). A read at the horizon, or before it, could miss an original that is still in flight: it is not an absence.
// It waits as NOT_YET_KNOWN (PENDING_EXTERNAL until the watch deadline, UNKNOWN after it). Equal timestamps count as a trip (A945).
func TestAnAbsenceIsProvenOnlyByAReadStrictlyAfterTheInFlightHorizon(t *testing.T) {
	cases := []struct {
		name          string
		horizon       time.Time
		now           time.Time
		verdict       verifier.Verdict
		reason        verifier.Reason
		absenceProven bool
	}{
		{"a read before the horizon", t0.Add(time.Nanosecond), t0, verifier.PendingExternal, verifier.ReasonPendingCondition, false},
		{"a read at the horizon (equal counts as a trip)", t0, t0, verifier.PendingExternal, verifier.ReasonPendingCondition, false},
		{"a read one nanosecond after the horizon", t0.Add(-time.Nanosecond), t0, verifier.NotAchieved, verifier.ReasonVerifiedAbsent, true},
		{"a read before the horizon, at the watch deadline", t0.Add(time.Nanosecond), deadline, verifier.Unknown, verifier.ReasonIncompleteRead, false},
	}
	for _, c := range cases {
		i := in(effectverify.Finding{Kind: effectverify.AbsentAuthoritative, AsOf: t0})
		i.InFlightUntil, i.Now = c.horizon, c.now
		got, err := effectverify.Decide(i)
		if err != nil || got.Verdict != c.verdict || got.Reason != c.reason || got.AbsenceProven != c.absenceProven {
			t.Errorf("%s: got %+v err %v, want %s/%s and absence proven %v", c.name, got, err, c.verdict, c.reason, c.absenceProven)
		}
	}
}

// The horizon bounds an absence and nothing else: a FOUND effect read before it still counts (the effect is there whatever is in flight), and NOT_YET_KNOWN is unchanged.
func TestTheInFlightHorizonBoundsAnAbsenceOnly(t *testing.T) {
	later := t0.Add(time.Hour)
	for _, c := range []struct {
		f       effectverify.Finding
		verdict verifier.Verdict
		reason  verifier.Reason
	}{
		{effectverify.Finding{Kind: effectverify.Found, Matches: &yes}, verifier.Achieved, verifier.ReasonPredicateTrue},
		{effectverify.Finding{Kind: effectverify.Found, Matches: &no}, verifier.NotAchieved, verifier.ReasonPredicateFalse},
		{effectverify.Finding{Kind: effectverify.NotYetKnown}, verifier.PendingExternal, verifier.ReasonPendingCondition},
	} {
		i := in(c.f)
		i.InFlightUntil = later
		got, err := effectverify.Decide(i)
		if err != nil || got.Verdict != c.verdict || got.Reason != c.reason || got.AbsenceProven {
			t.Errorf("%s with the horizon in the future: got %+v err %v, want %s/%s", c.f.Kind, got, err, c.verdict, c.reason)
		}
	}
}

// Fail closed (A945, INV-37): an absence with no in-flight horizon gives no verdict at all, as a missing settle time does. Only an absence needs the horizon.
func TestAnAbsenceWithNoInFlightHorizonGivesNoVerdict(t *testing.T) {
	i := in(effectverify.Finding{Kind: effectverify.AbsentAuthoritative})
	i.InFlightUntil = time.Time{}
	got, err := effectverify.Decide(i)
	if !errors.Is(err, effectverify.ErrNoInFlightHorizon) || got != (effectverify.Decision{}) {
		t.Errorf("an absence with no in-flight horizon: got %+v err %v, want ErrNoInFlightHorizon and an empty decision", got, err)
	}
	for _, f := range []effectverify.Finding{{Kind: effectverify.Found, Matches: &yes}, {Kind: effectverify.NotYetKnown}} {
		j := in(f)
		j.InFlightUntil = time.Time{}
		if _, err := effectverify.Decide(j); err != nil {
			t.Errorf("%s with no in-flight horizon: got error %v, want a verdict (only an absence needs the horizon)", f.Kind, err)
		}
	}
}
