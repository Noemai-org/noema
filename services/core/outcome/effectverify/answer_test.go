package effectverify_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// OUT-06 slice 2 (A1091; REQ-VER-006, REQ-VER-008; INV-37, INV-04): the decision also says which find_effect answer Outcome believes, because that is what a finding on the Record states. "Outcome records
// ABSENT_AUTHORITATIVE only for an absence it believed" (A888): an absence read at or before the in-flight horizon is NOT_YET_KNOWN on the Record, never ABSENT_AUTHORITATIVE; a read that gave no usable answer
// (it failed, or it is undated, from the future or stale) states nothing at all. SYNTHETIC data only.
func TestTheDecisionSaysWhichAnswerOutcomeBelieves(t *testing.T) {
	before := func(f effectverify.Finding, edit func(*effectverify.Input)) effectverify.Input {
		i := in(f)
		edit(&i)
		return i
	}
	none := func(*effectverify.Input) {}
	cases := []struct {
		name string
		in   effectverify.Input
		want effectverify.Kind
	}{
		{"FOUND with a true predicate", in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes}), effectverify.Found},
		{"FOUND with a false predicate", in(effectverify.Finding{Kind: effectverify.Found, Matches: &no}), effectverify.Found},
		{"FOUND with a predicate that could not be evaluated", in(effectverify.Finding{Kind: effectverify.Found}), effectverify.Found},
		{"ABSENT_AUTHORITATIVE read after the horizon", in(effectverify.Finding{Kind: effectverify.AbsentAuthoritative}), effectverify.AbsentAuthoritative},
		{"ABSENT_AUTHORITATIVE read at the horizon", before(effectverify.Finding{Kind: effectverify.AbsentAuthoritative}, func(i *effectverify.Input) { i.InFlightUntil = t0 }), effectverify.NotYetKnown},
		{"ABSENT_AUTHORITATIVE read before the horizon", before(effectverify.Finding{Kind: effectverify.AbsentAuthoritative}, func(i *effectverify.Input) { i.InFlightUntil = t0.Add(time.Nanosecond) }), effectverify.NotYetKnown},
		{"ABSENT_AUTHORITATIVE read before the settle window ended (status_lag)", before(effectverify.Finding{Kind: effectverify.AbsentAuthoritative, AsOf: settled.Add(-time.Second)}, none), effectverify.NotYetKnown},
		{"FOUND read before the settle window ended (status_lag)", before(effectverify.Finding{Kind: effectverify.Found, Matches: &yes, AsOf: settled.Add(-time.Second)}, none), effectverify.NotYetKnown},
		{"NOT_YET_KNOWN before the watch deadline", in(effectverify.Finding{Kind: effectverify.NotYetKnown}), effectverify.NotYetKnown},
		{"NOT_YET_KNOWN at the watch deadline", before(effectverify.Finding{Kind: effectverify.NotYetKnown}, func(i *effectverify.Input) { i.Now = deadline }), effectverify.NotYetKnown},
		{"NOT_YET_KNOWN with no usable deadline", before(effectverify.Finding{Kind: effectverify.NotYetKnown}, func(i *effectverify.Input) { i.WatchDeadline = time.Time{} }), effectverify.NotYetKnown},
	}
	for _, c := range cases {
		got, err := effectverify.Decide(c.in)
		if err != nil || got.Answer != c.want {
			t.Errorf("%s: answer %q err %v, want %q", c.name, got.Answer, err, c.want)
		}
		if (got.Answer == effectverify.AbsentAuthoritative) != got.AbsenceProven {
			t.Errorf("%s: answer %q but absence proven %v: an absence is on the Record only when it is proven", c.name, got.Answer, got.AbsenceProven)
		}
	}
}

// A read that gave no usable answer states nothing: the decision's answer is empty, so no finding is written for it (A888; INV-04, INV-37).
func TestAReadThatGaveNoUsableAnswerStatesNothing(t *testing.T) {
	undated := in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes})
	undated.Finding.AsOf = time.Time{}
	future := in(effectverify.Finding{Kind: effectverify.AbsentAuthoritative, AsOf: t0.Add(time.Second)})
	stale := in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes, AsOf: t0.Add(-time.Hour)})
	stale.MaxAge = time.Minute
	for _, c := range []struct {
		name string
		in   effectverify.Input
	}{
		{"a failed read", effectverify.Input{ReadErr: errors.New("timeout"), Now: t0, SettleUntil: settled, WatchDeadline: deadline}},
		{"a refused read", effectverify.Input{ReadErr: &verifier.ReadError{Kind: verifier.ReadRefused}, Now: t0, SettleUntil: settled, WatchDeadline: deadline}},
		{"a malformed read", effectverify.Input{ReadErr: &verifier.ReadError{Kind: verifier.ReadMalformed}, Now: t0, SettleUntil: settled, WatchDeadline: deadline}},
		{"an undated answer", undated},
		{"an answer from the future", future},
		{"a stale answer", stale},
		{"an answer that is none of the three", in(effectverify.Finding{Kind: "MAYBE"})},
	} {
		got, err := effectverify.Decide(c.in)
		if err != nil || got.Answer != "" || got.AbsenceProven {
			t.Errorf("%s: got %+v err %v, want UNKNOWN with an empty answer", c.name, got, err)
		}
	}
	// No verdict at all (an error) states nothing either.
	i := in(effectverify.Finding{Kind: effectverify.Found, Matches: &yes})
	i.SettleUntil = time.Time{}
	if got, err := effectverify.Decide(i); err == nil || got != (effectverify.Decision{}) {
		t.Errorf("no settle time: got %+v err %v, want an error and an empty decision", got, err)
	}
}
