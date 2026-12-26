package intake

// A2158, OD-P-313 (PERD 27.2; REQ-EXE-005, INV-02, INV-12, INV-19; SYNTHETIC): the reason of the matter a continuation acts on comes from the MatterReasons port and from nowhere else, it is stored with the plan's
// inputs, and a matter whose reason cannot be read is planned for nothing.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type matterReasonFake struct {
	reason string
	err    error
	asked  []MatterReasonQuery
}

func (f *matterReasonFake) MatterReason(_ context.Context, q MatterReasonQuery) (string, error) {
	f.asked = append(f.asked, q)
	return f.reason, f.err
}

func matterReasonEv(t *testing.T, p MatterReasons, step *stepScope) *evaluation {
	t.Helper()
	ev := newEv(t, &fake{})
	ev.svc.MatterReasons, ev.step = p, step
	return ev
}

const tMatterFact = "matter_id"

func forgedStep() *stepScope {
	return &stepScope{capabilityID: tCreateCap, facts: map[string]string{tMatterFact: "matter_1", MatterReasonFact: "FORGED"}}
}

func TestTheMattersReasonIsTheOnlySourceOfTheFactItNames(t *testing.T) {
	for name, c := range map[string]struct {
		port MatterReasons
		want string
	}{"the matter's reason": {&matterReasonFake{reason: "FROM_THE_MATTER"}, "FROM_THE_MATTER"}, "none is needed": {&matterReasonFake{}, ""}, "no port": {nil, ""}} {
		ev := matterReasonEv(t, c.port, forgedStep())
		if err := ev.readMatterReason(context.Background()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		stored := ev.planInputs(1)
		for what, facts := range map[string]map[string]string{"the plan request": ev.planRequest().Facts, "the stored inputs": stored.Facts} {
			got, held := facts[MatterReasonFact]
			if got != c.want || held != (c.want != "") || facts[tMatterFact] != "matter_1" {
				t.Errorf("%s, %s: %v; want the reason %q", name, what, facts, c.want)
			}
		}
		if ev.step.facts[MatterReasonFact] != "FORGED" {
			t.Errorf("%s: the step's own facts were changed", name)
		}
	}
}

func TestAMatterReasonThatCannotBeReadPlansNothing(t *testing.T) {
	down := errors.New("SYNTHETIC: unreadable")
	f := &matterReasonFake{reason: "HALF_READ", err: down}
	ev := matterReasonEv(t, f, forgedStep())
	if got := ev.t14(context.Background()); !reflect.DeepEqual(got, decide.FailStep(down)) || ev.late.plan != nil || ev.matterReason != "" {
		t.Errorf("T14 %+v, plan %v, reason %q; want the read's own failure, no plan and no reason", got, ev.late.plan, ev.matterReason)
	}
	want := MatterReasonQuery{TenantID: ev.intent.TenantID, SnapshotID: ev.snapshotID, CapabilityID: tCreateCap, Facts: forgedStep().facts}
	if len(f.asked) != 1 || !reflect.DeepEqual(f.asked[0], want) {
		t.Errorf("asked %+v; want once, %+v", f.asked, want)
	}
}

func TestAFirstEvaluationActsOnNoMatterAndAsksForNoReason(t *testing.T) {
	f := &matterReasonFake{reason: "X"}
	ev := matterReasonEv(t, f, nil)
	if err := ev.readMatterReason(context.Background()); err != nil || len(f.asked) != 0 || ev.matterReason != "" {
		t.Errorf("%v, asked %v, reason %q; want nothing asked", err, f.asked, ev.matterReason)
	}
}
