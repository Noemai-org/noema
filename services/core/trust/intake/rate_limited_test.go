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
	"github.com/Noemai-org/noema/services/core/trust/finality"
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
	if !f.called("Evaluate") {
		t.Error("the policy was not asked: the limit is applied only to a request that would go on to a write (A1968)")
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

// A1968: the limit never turns a handoff into a refusal. A person who has used the hour up and whose request goes to a person anyway (the policy, the governed gate or a clock says so) gets the
// ESCALATE that a person under the limit gets; what would go on to a write is refused.
func TestA1968ARequestThatGoesToAPersonIsNotRefusedForTheRate(t *testing.T) {
	over := func(t *testing.T) (*evaluation, *fake) {
		return writeEv(t, []string{tCreateCap}, &rateFake{over: map[string]bool{tCreateCap: true}})
	}
	t.Run("the policy", func(t *testing.T) {
		ev, f := over(t)
		f.pol = decided(policy.Escalate, "x.reason.person")
		d, trace := run(t, ev, decide.T11Policy)
		if d.Outcome() != decide.Escalate {
			t.Fatalf("%s %v, trace %v; want ESCALATE", d.Outcome(), reasonList(d), trace)
		}
	})
	t.Run("the governed gate", func(t *testing.T) {
		ev, _ := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Escalate, ReasonCode: gHandoffReason}})
		ev.svc.Rates = &rateFake{over: map[string]bool{gCap: true}}
		d, trace := run(t, ev, decide.T11Policy)
		if d.Outcome() != decide.Escalate || !reflect.DeepEqual(reasonList(d), []string{gHandoffReason}) {
			t.Fatalf("%s %v, trace %v; want ESCALATE for the gate's reason", d.Outcome(), reasonList(d), trace)
		}
	})
	t.Run("a confirmation is of a write, so it is refused", func(t *testing.T) {
		ev, f := over(t)
		f.pol = decided(policy.Confirm, "x.reason.confirm")
		d, trace := run(t, ev, decide.T11Policy)
		stopped(t, "a confirmation over the rate", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
	})
	t.Run("a clock", func(t *testing.T) {
		ev, f := over(t)
		f.set = ClockSet{AtRisk: quarterOf, Clocks: []ClockInstance{clockAt("x.clock.breached", 0)}}
		_, trace := run(t, ev, decide.T11Policy)
		wentOn(t, "a breached clock hands off at T12", trace, decide.T11Policy)
		d, trace := run(t, ev, decide.T12Clocks)
		stopped(t, "a breached clock over the rate", d, trace, decide.T12Clocks, decide.Escalate, []string{"CLOCK_BREACHED_UNROUTED"}, escalateAtT12)
	})
	t.Run("the governed gate lets the write go on", func(t *testing.T) {
		ev, f := governedEv(t, &governedFake{ans: GovernedAnswer{Governed: true, Disposition: finality.Eligible, Unit: "UNIT", Reserve: 250000}})
		f.dispatch = DispatchCount{Used: 0, Limit: 2}
		ev.svc.Rates = &rateFake{over: map[string]bool{gCap: true}}
		d, trace := run(t, ev, decide.T11Policy)
		stopped(t, "an eligible write over the rate", d, trace, decide.T11Policy, decide.Reject, []string{"RATE_LIMITED"}, rejectLayers)
		if ev.late.reservation != nil {
			t.Error("a refused write keeps its reservation")
		}
	})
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
