package intake

// TRU-11 (REQ-TRU-012, REQ-TRU-004; PERD 23.3 T11, 23.5 reason RATE_LIMITED; INV-03, INV-12, AGENT-16): the policy layer refuses a write whose principal has used up the rate of a
// capability: REJECT RATE_LIMITED, with no grant and no write. The limit and the count belong to the Rates port's adapter (pack data and the database clock); Trust holds no number.
// Every value is SYNTHETIC.

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// rateFake is the Rates port: the capabilities over their rate, an optional fault, and what it was asked.
type rateFake struct {
	over  map[string]bool
	err   error
	panic bool
	asked []RateQuery
}

func (r *rateFake) Exceeded(_ context.Context, q RateQuery) (bool, error) {
	r.asked = append(r.asked, q)
	if r.panic {
		panic("injected panic in Exceeded")
	}
	return r.over[q.CapabilityID], r.err
}

// writeEv is an evaluation of a write whose authorized set is the given capabilities, with the Rates port wired and a PERMIT waiting at the policy.
func writeEv(t *testing.T, caps []string, rates Rates) (*evaluation, *fake) {
	t.Helper()
	f := &fake{pol: decided(policy.Permit, ""), authorized: caps}
	ev := newEv(t, f)
	ev.late.needsWrite = true
	ev.svc.Rates = rates
	return ev, f
}

func TestAPrincipalOverTheRateOfACapabilityIsRejectedRateLimitedAtT11(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, f := writeEv(t, []string{tCreateCap}, rf)
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "over the rate", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
	if f.called("Evaluate") {
		t.Error("the policy was evaluated for a principal that is over the rate: the rate check comes first and ends the evaluation")
	}
}

func TestAnyCapabilityOfTheSetOverItsRateRejectsTheWrite(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tWriteCap: true}}
	ev, _ := writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "second capability over", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
	if len(rf.asked) == 0 {
		t.Fatal("the port was never asked")
	}
}

func TestAPrincipalUnderTheRateGoesOnToThePolicyAndIsAskedOnceForEachCapabilityOfTheSet(t *testing.T) {
	rf := &rateFake{}
	ev, f := writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "under the rate", trace, decide.T11Policy)
	want := []RateQuery{{TenantID: tTenant, PrincipalID: "usr_synth01", CapabilityID: tWriteCap, IntentID: ev.intent.IntentID, IntentHash: ev.intent.IntentHash, SnapshotID: ev.snapshotID}, {TenantID: tTenant, PrincipalID: "usr_synth01", CapabilityID: tCreateCap, IntentID: ev.intent.IntentID, IntentHash: ev.intent.IntentHash, SnapshotID: ev.snapshotID}} // sorted: adjust_record before create_case
	if !reflect.DeepEqual(rf.asked, want) {
		t.Errorf("asked %+v, want %+v: the tenant and the principal of the session, one question for each capability of the sorted set", rf.asked, want)
	}
	if !f.called("Evaluate") {
		t.Error("the policy was not evaluated for a principal under the rate")
	}
}

func TestARequestThatLeadsToNoWriteIsNeverRateChecked(t *testing.T) {
	rf := &rateFake{over: map[string]bool{"": true, tCreateCap: true}}
	f := &fake{pol: decided(policy.Permit, "")}
	ev := newEv(t, f).withCapability(tCreateCap)
	ev.svc.Rates = rf // a read: needsWrite is false
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a read", trace, decide.T11Policy)
	if len(rf.asked) != 0 {
		t.Errorf("a read asked the rate port: %+v", rf.asked)
	}
}

func TestWithNoRatesPortNoCapabilityIsLimited(t *testing.T) {
	ev, _ := writeEv(t, []string{tCreateCap}, nil)
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "no port", trace, decide.T11Policy)
}

func TestTheRateCheckFailsClosedOnAnErrorAndAPanic(t *testing.T) {
	for name, rf := range map[string]*rateFake{"an error": {err: errFault}, "a panic": {panic: true}} {
		ev, f := writeEv(t, []string{tCreateCap}, rf)
		d, trace := run(t, ev, decide.T11Policy)
		failedClosed(t, name, d, trace, decide.T11Policy)
		if f.called("Evaluate") {
			t.Errorf("%s: the policy was evaluated after the rate check failed", name)
		}
	}
}

// TRU-11, A662: the question names the stored intent, its hash and the snapshot, so the adapter can leave a retry of the very same evaluation out of its count.
func TestTheRateQueryNamesTheEvaluation(t *testing.T) {
	rf := &rateFake{}
	ev, _ := writeEv(t, []string{tCreateCap}, rf)
	ev.intent.IntentHash = "sha256:synthetic"
	want := RateQuery{TenantID: ev.req.Session.TenantID, PrincipalID: ev.req.Session.PrincipalID, CapabilityID: tCreateCap,
		IntentID: ev.intent.IntentID, IntentHash: ev.intent.IntentHash, SnapshotID: ev.snapshotID}
	if want.IntentID == "" || want.SnapshotID == "" {
		t.Fatalf("the evaluation names %+v: the test needs all three", want)
	}
	run(t, ev, decide.T11Policy)
	if len(rf.asked) != 1 || rf.asked[0] != want {
		t.Fatalf("asked %+v; want one question %+v", rf.asked, want)
	}
}

// A1968: the hourly limit never blocks a handoff. A step of the handoff plan is not asked about, even when the person has used the hour up; every other capability of the set still is, and
// a set that holds both is refused for the other one alone.
func TestA1968TheRateIsNeverAskedAboutAHandoffStep(t *testing.T) {
	rf := &rateFake{over: map[string]bool{tCreateCap: true}}
	ev, f := writeEv(t, []string{tCreateCap}, rf)
	ev.svc.Escalation = planSet{tCreateCap: true}
	_, trace := run(t, ev, decide.T11Policy)
	wentOn(t, "a handoff step over the rate", trace, decide.T11Policy)
	if len(rf.asked) != 0 || !f.called("Evaluate") {
		t.Fatalf("asked %+v; want no question about a handoff step, and the policy asked", rf.asked)
	}
	rf = &rateFake{over: map[string]bool{tCreateCap: true, tWriteCap: true}}
	ev, _ = writeEv(t, []string{tCreateCap, tWriteCap}, rf)
	ev.svc.Escalation = planSet{tCreateCap: true}
	d, trace := run(t, ev, decide.T11Policy)
	stopped(t, "another write over the rate", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
	if len(rf.asked) != 1 || rf.asked[0].CapabilityID != tWriteCap {
		t.Fatalf("asked %+v; want one question, about the write that is not a handoff step", rf.asked)
	}
}

// overRateRecorder answers the ALLOW as a Recorder whose own count passed the rate, and any other decision as f13 does.
type overRateRecorder struct {
	*f13
	then func()
}

func (r overRateRecorder) Record(ctx context.Context, q RecordRequest) (RecordResult, error) {
	if q.Decision.Outcome() != decide.Allow {
		return RecordResult{DecisionID: "dec_synthrefusal"}, r.hit(ctx, "Recorder.Refusal")
	}
	if r.then != nil {
		r.then()
	}
	return RecordResult{}, fmt.Errorf("SYNTHETIC: %w", ErrOverRate)
}

// A1675, REQ-TRU-012 (done_when: WAIT or REJECT, never a write): when only the count inside the grant-issue transaction sees the rate used up, the answer is the one T11 gives, and the
// refusal is on the Record. A refusal that cannot be recorded, and an evaluation whose time is up, stay UNKNOWN; no case has a grant.
func TestAWriteThatLosesTheRaceForTheRateIsRejectedRateLimited(t *testing.T) {
	const turn = "00000000-0000-4000-8000-000000000001"
	f := newFake13()
	ev := newEval13(t, f)
	ev.req.TurnID = turn
	ev.svc.Ports.Recorder = overRateRecorder{f13: f}
	res := run13(t, ev)
	if res.Decision.Outcome() != decide.Reject || !reflect.DeepEqual(codes13(res.Decision), []string{"RATE_LIMITED"}) || len(res.GrantIDs) != 0 || res.DecisionID != "dec_synthrefusal" {
		t.Fatalf("%s %v, decision %q, grants %v; want REJECT RATE_LIMITED, recorded, with no grant", res.Decision.Outcome(), codes13(res.Decision), res.DecisionID, res.GrantIDs)
	}
	if last := lastTrace(res); last.Step != decide.T15DecisionRecorded || last.Result != decide.StepTerminal || res.FailedBecause != "" || res.FailedError != nil {
		t.Errorf("trace ends %v, failed %q %v; want T15 terminal and no failure", last, res.FailedBecause, res.FailedError)
	}

	f = newFake13()
	f.failAt = "Recorder.Refusal"
	ev = newEval13(t, f)
	ev.req.TurnID = turn
	ev.svc.Ports.Recorder = overRateRecorder{f13: f}
	wantUnknown(t, "a refusal that cannot be recorded", run13(t, ev), "INTERNAL_ERROR", decide.T15DecisionRecorded, decide.StepFailed)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f = newFake13()
	ev = newEval13(t, f)
	ev.req.TurnID = turn
	ev.svc.Ports.Recorder = overRateRecorder{f13: f, then: cancel}
	if res := ev.run(ctx, ev.steps()); res.Decision.Outcome() != decide.Unknown || len(res.GrantIDs) != 0 || f.called("Recorder.Refusal") != 0 {
		t.Errorf("the time is up: %s, grants %v, %d refusals asked for; want UNKNOWN and none", res.Decision.Outcome(), res.GrantIDs, f.called("Recorder.Refusal"))
	}
}
