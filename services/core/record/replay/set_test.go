package replay

// REC-11 (N7), INV-03, INV-17: a set of recorded decisions replayed against a candidate policy that is loaded in memory and never published; the output is a report. SYNTHETIC.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// candidate rejects every lookup: a TENANT_SECURITY rule outranks the pack's permit.
func candidatePack(t *testing.T) []byte {
	return variantPack(t, "3.2", rule("fin.pol.tenant.hold_lookups", "TENANT_SECURITY", "AT_DECISION", lookup, "true", "REJECT", "fin.reason.admission_hold"))
}

func candidate(t *testing.T) intake.Policies {
	t.Helper()
	c, err := NewCandidatePolicies(candidatePack(t), adm{at: t1 + 60}, facts{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestASetReplaysAgainstACandidateAndReportsWhatChanged(t *testing.T) {
	a := recorded("dec_a", "ALLOW", nil, lookup)
	b := recorded("dec_b", "REJECT", []string{"PROHIBITED_CAPABILITY"}, transfer)
	for _, d := range []*Recorded{&a, &b} {
		d.PolicyVersion = composite(t, "3.1")
	}
	pinned, _ := pinnedPolicies(t, facts{})
	rep, err := ReplaySet(ctx(t), newSource(a, b), pinned, candidate(t), tenant, []string{"dec_a", "dec_b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 2 || rep.Changed != 1 || rep.NotReplayable != 0 {
		t.Fatalf("%+v", rep)
	}
	ra, rb := rep.Rows[0], rep.Rows[1]
	if ra.DecisionID != "dec_a" || ra.Recorded != "ALLOW" || ra.Pinned.Verdict != VerdictSame || !ra.Changed || ra.Candidate.Stage != "REJECT" || ra.Candidate.Verdict != VerdictDifferent {
		t.Fatalf("row a %+v", ra)
	}
	wantDiff := []Difference{{Field: "outcome", Recorded: "ALLOW", Replayed: "REJECT"}, {Field: "reason_codes", Recorded: "", Replayed: "fin.reason.admission_hold"}}
	if !reflect.DeepEqual(ra.Candidate.Differences, wantDiff) {
		t.Fatalf("differences %+v", ra.Candidate.Differences)
	}
	if rb.Changed || rb.Pinned.Verdict != VerdictSame || rb.Candidate.Stage != "REJECT" {
		t.Fatalf("row b %+v", rb)
	}
}

func TestACandidateIsNeverPublishedAndTheReplayReadsOnly(t *testing.T) {
	a := recorded("dec_a", "ALLOW", nil, lookup)
	a.PolicyVersion = composite(t, "3.1")
	pinned, pubs := pinnedPolicies(t, facts{})
	before := append(pubs.pubs[:0:0], pubs.pubs...)
	src := newSource(a)
	if _, err := ReplaySet(ctx(t), src, pinned, candidate(t), tenant, []string{"dec_a"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pubs.pubs, before) {
		t.Fatalf("the tenant's publications changed: %+v", pubs.pubs)
	}
	if pubs.calls == 0 || src.calls == 0 {
		t.Fatal("the replay did not read what it replays")
	}
}

func TestACandidateOfThePinnedVersionAlsoReplaysAndAnUnreplayableDecisionIsCounted(t *testing.T) {
	a := recorded("dec_a", "ALLOW", nil, lookup)
	a.PolicyVersion = composite(t, "3.1")
	early := recorded("dec_e", "REJECT", []string{"INTENT_INVALID"}, lookup)
	early.SnapshotID = ""
	same, err := NewCandidatePolicies(realPack(t), adm{at: t1 + 60}, facts{})
	if err != nil {
		t.Fatal(err)
	}
	pinned, _ := pinnedPolicies(t, facts{})
	rep, err := ReplaySet(ctx(t), newSource(a, early), pinned, same, tenant, []string{"dec_a", "dec_e"})
	if err != nil || rep.Changed != 0 || rep.NotReplayable != 1 || rep.Rows[1].Candidate.Verdict != VerdictNotReplayable || rep.Rows[1].Changed {
		t.Fatalf("err %v %+v", err, rep)
	}
}

func TestASetNeedsDecisionsAndAreasonableInput(t *testing.T) {
	pinned, _ := pinnedPolicies(t, facts{})
	src := newSource(recorded("dec_a", "ALLOW", nil, lookup))
	if _, err := ReplaySet(ctx(t), src, pinned, candidate(t), tenant, nil); !errors.Is(err, ErrInput) {
		t.Fatal("an empty set was replayed")
	}
	if _, err := ReplaySet(ctx(t), src, pinned, candidate(t), tenant, []string{"dec_a", "dec_a"}); !errors.Is(err, ErrInput) {
		t.Fatal("a decision twice in one set was replayed")
	}
	if _, err := ReplaySet(ctx(t), src, pinned, nil, tenant, []string{"dec_a"}); !errors.Is(err, ErrConfig) {
		t.Fatal("a set with no candidate was replayed")
	}
	if _, err := ReplaySet(ctx(t), src, nil, candidate(t), tenant, []string{"dec_a"}); !errors.Is(err, ErrConfig) {
		t.Fatal("a set with no pinned policies was replayed")
	}
	if _, err := ReplaySet(t.Context(), src, pinned, candidate(t), tenant, []string{"dec_a"}); !errors.Is(err, ErrNoDeadline) {
		t.Fatal("a context with no deadline was accepted")
	}
}

func TestACandidateIsBuiltOnlyFromAValidPackAndItsPorts(t *testing.T) {
	if _, err := NewCandidatePolicies([]byte(`{`), adm{}, facts{}); !errors.Is(err, ErrPack) {
		t.Fatal("a pack that is not JSON became a candidate")
	}
	if _, err := NewCandidatePolicies(candidatePack(t), nil, facts{}); !errors.Is(err, ErrConfig) {
		t.Fatal("a candidate with no admissions")
	}
	if _, err := NewCandidatePolicies(candidatePack(t), adm{}, nil); !errors.Is(err, ErrConfig) {
		t.Fatal("a candidate with no facts")
	}
	var _ intakeadapters.Admissions = adm{}
}

// SR finding on noema#1154 (REQ-REC-011, INV-03): a candidate that loosens a refusal reports Changed: true. The pinned policies refuse the lookup (the recorded REJECT is the policy's), the candidate permits it,
// and the report says so; it does not read as unchanged because the permit leaves a later step to decide.
func TestALoosenedCandidateReportsChanged(t *testing.T) {
	d := recorded("dec_l", "REJECT", []string{"fin.reason.admission_hold"}, lookup)
	d.PolicyVersion = composite(t, "3.2")
	tight, err := NewCandidatePolicies(candidatePack(t), adm{at: t1 + 60}, facts{})
	if err != nil {
		t.Fatal(err)
	}
	loose, _ := pinnedPolicies(t, facts{})
	rep, err := ReplaySet(ctx(t), newSource(d), tight, loose, tenant, []string{"dec_l"})
	if err != nil {
		t.Fatal(err)
	}
	row := rep.Rows[0]
	if row.Pinned.Stage != "REJECT" || row.Candidate.Stage != "CONTINUE" || !row.Changed || rep.Changed != 1 {
		t.Fatalf("a loosened candidate must report Changed: %+v (changed %d)", row, rep.Changed)
	}
}

// SR finding on noema#1154 (INV-16, INV-07): an evaluation failure is counted as UNKNOWN in the report and never reads as SAME or as a change.
func TestAnEvaluationFailureInASetIsUnknownAndNeverSame(t *testing.T) {
	u := recorded("dec_u", "UNKNOWN", []string{"INTERNAL_ERROR"}, lookup)
	u.PolicyVersion = composite(t, "3.1")
	boom, _ := pinnedPolicies(t, facts{err: errors.New("the sealed snapshot does not hold the facts")})
	good, _ := pinnedPolicies(t, facts{})
	rep, err := ReplaySet(ctx(t), newSource(u), boom, good, tenant, []string{"dec_u"})
	if err != nil {
		t.Fatal(err)
	}
	row := rep.Rows[0]
	if row.Pinned.Verdict != VerdictUnknown || row.Pinned.Verdict == VerdictSame || rep.Unknown != 1 {
		t.Fatalf("an evaluation failure must be UNKNOWN and counted: %+v (unknown %d)", row, rep.Unknown)
	}
}

// Order on noema#1154 (INV-16; SR's replay count): a failed baseline is UNKNOWN whatever the recorded outcome, never unchanged, and the report says how many decisions were replayed and how many failed.
// Replayed counts the decisions whose pinned and candidate replays both reached a policy stage; Failed counts the decisions where either evaluation failed; the rest have no policy stage by design (NotReplayable).
func TestAFailedBaselineIsUnknownAndTheReportCountsReplayedAndFailed(t *testing.T) {
	ok := recorded("dec_ok", "ALLOW", nil, lookup)
	ok.PolicyVersion = composite(t, "3.1")
	early := recorded("dec_e", "REJECT", []string{"INTENT_INVALID"}, lookup)
	early.SnapshotID = ""
	boom, _ := pinnedPolicies(t, facts{err: errors.New("the sealed snapshot does not hold the facts")})
	good, _ := pinnedPolicies(t, facts{})
	// the baseline fails for every decision that has a policy stage; the candidate evaluates
	rep, err := ReplaySet(ctx(t), newSource(ok, early), boom, good, tenant, []string{"dec_ok", "dec_e"})
	if err != nil {
		t.Fatal(err)
	}
	if got := rep.Rows[0]; got.Pinned.Verdict != VerdictUnknown || got.Changed {
		t.Fatalf("a failed baseline on a recorded ALLOW is UNKNOWN and no change: %+v", got)
	}
	if rep.Replayed != 0 || rep.Failed != 1 || rep.NotReplayable != 1 || rep.Unknown != 1 || rep.Replayed+rep.Failed+rep.NotReplayable != len(rep.Rows) {
		t.Fatalf("counts: replayed %d failed %d not replayable %d unknown %d of %d rows", rep.Replayed, rep.Failed, rep.NotReplayable, rep.Unknown, len(rep.Rows))
	}
	both, _ := pinnedPolicies(t, facts{})
	rep, err = ReplaySet(ctx(t), newSource(ok, early), both, good, tenant, []string{"dec_ok", "dec_e"})
	if err != nil || rep.Replayed != 1 || rep.Failed != 0 || rep.NotReplayable != 1 || rep.Replayed+rep.Failed+rep.NotReplayable != len(rep.Rows) {
		t.Fatalf("err %v counts: replayed %d failed %d not replayable %d of %d rows", err, rep.Replayed, rep.Failed, rep.NotReplayable, len(rep.Rows))
	}
}
