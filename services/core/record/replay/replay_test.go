package replay

// REC-11 (N7), INV-21, INV-03, INV-12: one recorded decision replays to the same outcome from its sealed snapshot and pinned policy, and a difference is reported with
// what differs. SYNTHETIC.

import (
	"errors"
	"reflect"
	"testing"
)

func replayer(t *testing.T, src Source) Replayer {
	t.Helper()
	p, _ := pinnedPolicies(t, facts{})
	return Replayer{Source: src, Policies: p}
}

func TestAPermittedReadReplaysToTheRecordedAllowUnderThePinnedVersion(t *testing.T) {
	d := recorded("dec_1", "ALLOW", nil, lookup)
	d.PolicyVersion = composite(t, "3.1")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_1")
	if err != nil || got.Verdict != VerdictSame || got.Stage != "CONTINUE" || len(got.Differences) != 0 {
		t.Fatalf("err %v %+v", err, got)
	}
}

func TestARefusalReplaysToTheSameOutcomeAndReason(t *testing.T) {
	d := recorded("dec_2", "REJECT", []string{"PROHIBITED_CAPABILITY"}, transfer)
	d.PolicyVersion = composite(t, "3.1")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_2")
	if err != nil || got.Verdict != VerdictSame || got.Stage != "REJECT" {
		t.Fatalf("err %v %+v", err, got)
	}
}

func TestSeveralCapabilitiesAreCombinedByTheStagesOwnRule(t *testing.T) {
	d := recorded("dec_3", "REJECT", []string{"PROHIBITED_CAPABILITY"}, lookup, transfer)
	d.PolicyVersion = composite(t, "3.1")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_3")
	if err != nil || got.Verdict != VerdictSame || got.Stage != "REJECT" {
		t.Fatalf("err %v %+v", err, got)
	}
}

func TestADifferentOutcomeIsReportedWithWhatDiffers(t *testing.T) {
	d := recorded("dec_4", "ALLOW", nil, transfer) // the Record says ALLOW; the pinned policy refuses a transfer
	d.PolicyVersion = composite(t, "3.1")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_4")
	want := []Difference{{Field: "outcome", Recorded: "ALLOW", Replayed: "REJECT"}, {Field: "reason_codes", Recorded: "", Replayed: "PROHIBITED_CAPABILITY"}}
	if err != nil || got.Verdict != VerdictDifferent || !reflect.DeepEqual(got.Differences, want) {
		t.Fatalf("err %v %+v", err, got)
	}
}

func TestAnotherPolicyVersionThanTheOneRecordedIsADifference(t *testing.T) {
	d := recorded("dec_5", "ALLOW", nil, lookup)
	d.PolicyVersion = composite(t, "3.0")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_5")
	if err != nil || got.Verdict != VerdictDifferent || len(got.Differences) != 1 || got.Differences[0].Field != "policy_version" || got.Differences[0].Recorded != composite(t, "3.0") || got.Differences[0].Replayed != composite(t, "3.1") {
		t.Fatalf("err %v %+v", err, got)
	}
}

func TestAPermitBeforeALaterRefusalIsNotAPolicyDifference(t *testing.T) {
	d := recorded("dec_6", "REJECT", []string{"TARGET_FROZEN"}, lookup) // T10 or a later step refused; the policy permitted
	d.PolicyVersion = composite(t, "3.1")
	got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_6")
	if err != nil || got.Verdict != VerdictSame || got.Stage != "CONTINUE" || got.Note == "" {
		t.Fatalf("err %v %+v", err, got)
	}
	d = recorded("dec_7", "CONFIRM", []string{"fin.reason.complaint_needs_confirmation"}, lookup) // a policy-made outcome the policy no longer makes
	d.PolicyVersion = composite(t, "3.1")
	got, err = replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_7")
	if err != nil || got.Verdict != VerdictDifferent {
		t.Fatalf("a recorded CONFIRM that the policy now permits: err %v %+v", err, got)
	}
}

func TestADecisionWithNoPolicyStageIsNotReplayable(t *testing.T) {
	early := recorded("dec_8", "REJECT", []string{"INTENT_INVALID"}, lookup)
	early.SnapshotID = ""
	noQuery := recorded("dec_9", "ALLOW", nil)
	clarify := recorded("dec_10", "CLARIFY", nil, lookup)
	for _, d := range []Recorded{early, noQuery, clarify} {
		d.PolicyVersion = composite(t, "3.1")
		got, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, d.DecisionID)
		if err != nil || got.Verdict != VerdictNotReplayable || got.Note == "" {
			t.Fatalf("%s: err %v %+v", d.DecisionID, err, got)
		}
	}
}

// Order on noema#1154 (INV-16, INV-07; supersedes the SR round that left a recorded ALLOW as NOT_REPLAYABLE): a policy stage that cannot be evaluated is UNKNOWN whatever the Record says, never SAME and never
// "not replayable", because a failed baseline proves nothing either way. Only a decision with no policy stage by design (no snapshot, no query, a clarification) is NOT_REPLAYABLE.
func TestAPolicyThatCannotBeEvaluatedIsUnknownWhateverTheRecordSaid(t *testing.T) {
	boom := facts{err: errors.New("the sealed snapshot does not hold the facts")}
	p, _ := pinnedPolicies(t, boom)
	r := Replayer{Policies: p}
	d := recorded("dec_11", "ALLOW", nil, lookup)
	d.PolicyVersion = composite(t, "3.1")
	r.Source = newSource(d, func() Recorded {
		u := recorded("dec_12", "UNKNOWN", []string{"INTERNAL_ERROR"}, lookup)
		u.PolicyVersion = d.PolicyVersion
		return u
	}())
	for _, id := range []string{"dec_11", "dec_12"} {
		got, err := r.Replay(ctx(t), tenant, id)
		if err != nil || got.Verdict != VerdictUnknown || got.Verdict == VerdictSame || got.Note == "" {
			t.Fatalf("%s: a failed evaluation is UNKNOWN, never SAME (INV-16): err %v %+v", id, err, got)
		}
	}
}

// Codex on noema#1154 (INV-12, INV-21): a query that names another snapshot than the recorded one would replay the decision against different evidence while the report claims it replayed the recorded one.
// The source's answer is refused (ErrInput), for a different snapshot and for none.
func TestAQueryOfAnotherSnapshotThanTheRecordedOneIsRefused(t *testing.T) {
	p, _ := pinnedPolicies(t, facts{})
	for name, snap := range map[string]string{"another snapshot": "evs_other", "no snapshot": ""} {
		d := recorded("dec_s", "ALLOW", nil, lookup)
		d.Queries[0].SnapshotID = snap
		r := Replayer{Policies: p, Source: newSource(d)}
		if _, err := r.Replay(ctx(t), tenant, "dec_s"); !errors.Is(err, ErrInput) {
			t.Errorf("%s: want ErrInput, got %v", name, err)
		}
		cand, err := NewCandidatePolicies(realPack(t), adm{at: t1 + 60}, facts{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ReplaySet(ctx(t), newSource(d), p, cand, tenant, []string{"dec_s"}); !errors.Is(err, ErrInput) {
			t.Errorf("%s in a set: want ErrInput, got %v", name, err)
		}
	}
}

func TestTheTenantIsTheCallersAndNeverTheRecordsClaim(t *testing.T) {
	d := recorded("dec_13", "ALLOW", nil, lookup)
	d.TenantID = "ten_bb"
	if _, err := replayer(t, newSource(d)).Replay(ctx(t), tenant, "dec_13"); !errors.Is(err, ErrTenant) {
		t.Fatal("another tenant's decision was replayed")
	}
	if _, err := replayer(t, newSource()).Replay(ctx(t), "../x", "dec_13"); !errors.Is(err, ErrTenant) {
		t.Fatal("a bad tenant was accepted")
	}
}

func TestReplayErrorsAreReturnedAndNeedADeadlineAndASource(t *testing.T) {
	src := newSource()
	src.err = errors.New("record unreadable")
	if _, err := replayer(t, src).Replay(ctx(t), tenant, "dec_1"); !errors.Is(err, src.err) {
		t.Fatalf("err %v", err)
	}
	if _, err := replayer(t, newSource()).Replay(ctx(t), tenant, "dec_missing"); err == nil {
		t.Fatal("an unknown decision gave a verdict")
	}
	d := recorded("dec_1", "ALLOW", nil, lookup)
	if _, err := replayer(t, newSource(d)).Replay(t.Context(), tenant, "dec_1"); !errors.Is(err, ErrNoDeadline) {
		t.Fatal("a context with no deadline was accepted")
	}
	if _, err := (Replayer{Policies: nil, Source: newSource(d)}).Replay(ctx(t), tenant, "dec_1"); !errors.Is(err, ErrConfig) {
		t.Fatal("a replayer with no policies replayed")
	}
	if _, err := (Replayer{Policies: replayer(t, nil).Policies}).Replay(ctx(t), tenant, "dec_1"); !errors.Is(err, ErrConfig) {
		t.Fatal("a replayer with no source replayed")
	}
}

func TestReplayIsDeterministic(t *testing.T) {
	d := recorded("dec_14", "REJECT", []string{"PROHIBITED_CAPABILITY"}, lookup, transfer)
	d.PolicyVersion = composite(t, "3.1")
	r := replayer(t, newSource(d))
	first, err := r.Replay(ctx(t), tenant, "dec_14")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		again, err := r.Replay(ctx(t), tenant, "dec_14")
		if err != nil || !reflect.DeepEqual(first, again) {
			t.Fatalf("replay %d differs: %v %+v vs %+v", i, err, again, first)
		}
	}
}
