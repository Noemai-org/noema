package trustport

// TRU-11 (REQ-TRU-012, REQ-TRU-004; INV-03, INV-12, INV-21; rulings A1726, A1675, A662): a person's write is limited to the hourly rate the capability declares. The intake is the
// real one, T1 to T15, over the production Rates and RecorderAdapter and a real PostgreSQL; the ports that are not about the rate answer from rateIntake. No grant means no dispatch: Execution spends a grant or it does nothing (INV-03). All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const ratePerson, rateNode = "usr_88213", "work.exception.investigate"

// ratePolicy is the policy newRecFacts binds the decision to.
var ratePolicy = newRecFacts().f.PolicyID

// rateIntake answers every port of the intake that is not the rate, the Recorder or a dispatch count, so that a well-formed request is an ALLOW with one step of recCap (a write) or
// with none (a read). The stored intent is read back from its ID: int_rate<n>, of the principal the session names.
type rateIntake struct {
	read      bool
	principal string
}

func (x rateIntake) Get(_ context.Context, tenant, id string, version int) (intake.AdmittedIntent, error) {
	return intake.AdmittedIntent{TenantID: tenant, IntentID: id, Version: version, IntentNode: rateNode, IntentHash: recHash(id[len(id)-1]), CorrelationID: "corr_ABC123", PrincipalID: x.principal,
		TargetRef: recTarget, View: decide.IntentView{Version: version}}, nil
}
func (rateIntake) LatestVersion(context.Context, string, string) (int, error) { return 2, nil }
func (rateIntake) Verify(context.Context, intake.AdmittedIntent) error        { return nil }
func (x rateIntake) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) {
	return !x.read, nil
}
func (rateIntake) Enabled(context.Context, string) (bool, error) { return true, nil }
func (rateIntake) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: recCap, Registered: true, RoleAllowed: true}, true, nil
}
func (rateIntake) Check(_ context.Context, _, id, _ string) (intake.Capability, error) {
	return intake.Capability{ID: id, Registered: true, RoleAllowed: true}, nil
}
func (rateIntake) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{recCap}, nil
}
func (rateIntake) InScope(context.Context, string, string) (bool, error) { return true, nil }
func (rateIntake) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}
func (rateIntake) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return intake.TargetCandidates{}, intake.ErrCandidatesNotNeeded
}
func (rateIntake) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return true, nil
}

// SnapshotFreshness reads the intent back from the snapshot ID evs_<snap>FOR<n>.
func (rateIntake) SnapshotFreshness(_ context.Context, _, snapshot string) (intake.SnapshotEvidence, error) {
	_, n, _ := strings.Cut(snapshot, "FOR")
	return intake.SnapshotEvidence{IntentID: "int_rate" + n, IntentVersion: 2, Items: []intake.SourceItem{{Status: contracts.EnumsV1FactStatusKNOWN,
		Freshness: decide.Freshness{EvidenceID: "ev_1", EffectiveAt: recEpoch.Unix() - 30, Source: "work.src.synthetic", AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitByTrustProfile}}}}, nil
}
func (rateIntake) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	return intake.Reconciliation{Classification: reconcile.SuccessConfirmed}, nil
}
func (rateIntake) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Permit, Rules: []decide.PolicyRuleVersion{{RuleID: "work.pol.default.permit", PolicyID: ratePolicy, Version: "3.1"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: ratePolicy, Version: "3.1"}}, PermitMatched: true}, nil
}
func (rateIntake) Applicable(context.Context, intake.ClockQuery) (intake.ClockSet, error) {
	return intake.ClockSet{}, nil
}
func (rateIntake) Route(context.Context, intake.ClockQuery, []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{}, nil
}
func (rateIntake) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{Status: intake.ConfirmationNotRequired}, nil
}
func (x rateIntake) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	if x.read {
		return intake.Plan{Hash: recHash(12)}, nil
	}
	return intake.Plan{Hash: recHash(12), Steps: []intake.PlanStep{{CapabilityID: recCap, TargetRef: recTarget, ParamsHash: recHash(11)}}, Path: recPath(1)}, nil
}
func (rateIntake) Count(context.Context, intake.DispatchKey) (intake.DispatchCount, error) {
	return intake.DispatchCount{Limit: 1}, nil
}
func (rateIntake) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return []string{recCap}, nil
}

// personWorld is the real database, Recorder and Rates of two tenants, over one declared rate for recCap.
type personWorld struct {
	*a519World
	rates intake.Rates
}

func newPersonWorld(t *testing.T, limit int) *personWorld {
	t.Helper()
	l := rateLimitsStub{limit: limit, declared: true}
	w := newA519WorldLimits(t, l)
	r, err := NewTenantRates(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust, a519OtherTenant: w.other}), l, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return &personWorld{a519World: w, rates: r}
}

// ask evaluates intent int_rate<n> of the principal on its snapshot number snap, as a person of the tenant.
func (w *personWorld) ask(t *testing.T, x rateIntake, tenant string, n, snap int) (intake.Result, error) {
	t.Helper()
	if x.principal == "" {
		x.principal = ratePerson
	}
	svc := &intake.Service{Ports: intake.Ports{Intents: x, Writes: x, Capabilities: x, Scope: x, Authority: x, Candidates: x, Ownership: x, Evidence: x, Reconciler: x, Policies: x,
		Clocks: x, Confirmations: x, Planner: x, Recorder: w.a, Dispatches: x}, Runnable: x, Rates: w.rates, Clock: clock.NewManual(recEpoch), PackVersion: "work.pack@1.0.0"}
	return svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: tenant, PrincipalID: x.principal, Role: "requester"}, CorrelationID: "corr_ABC123",
		TurnID: fmt.Sprintf("00000000-0000-4000-8000-%012d", n*100+snap), IntentRef: fmt.Sprintf("int_rate%d@2", n), EvidenceSnapshotID: fmt.Sprintf("evs_%dFOR%d", snap, n)})
}

// allowed asks and wants an ALLOW, with one grant for a write and none for a read.
func (w *personWorld) allowed(t *testing.T, name string, x rateIntake, tenant string, n int) intake.Result {
	t.Helper()
	res, err := w.ask(t, x, tenant, n, 1)
	want := 1
	if x.read {
		want = 0
	}
	if err != nil || res.Decision.Outcome() != decide.Allow || len(res.GrantIDs) != want {
		t.Fatalf("%s: %s %v, %d grants, failed %q %v, %v; want ALLOW with %d grant(s)", name, res.Decision.Outcome(), reasonCodes(res.Decision), len(res.GrantIDs), res.FailedBecause, res.FailedError, err, want)
	}
	return res
}

func (w *personWorld) grants(t *testing.T) int {
	return w.count(t, `SELECT count(*) FROM decision_grant`)
}

// A1726, REQ-TRU-012: with a rate of five, a person's sixth write in the hour is REJECT RATE_LIMITED with no grant. A read is not limited, and neither another principal nor
// the same principal of another tenant is.
func TestAPersonsWritePastTheRateIsRejectedRateLimitedWithNoGrant(t *testing.T) {
	const limit = 5
	w := newPersonWorld(t, limit)
	for n := 0; n < limit; n++ {
		w.allowed(t, fmt.Sprintf("write %d of %d", n+1, limit), rateIntake{}, recTenant, n)
	}
	res, err := w.ask(t, rateIntake{}, recTenant, limit, 1)
	if err != nil || res.Decision.Outcome() != decide.Reject || !slices.Equal(reasonCodes(res.Decision), []string{"RATE_LIMITED"}) || len(res.GrantIDs) != 0 {
		t.Fatalf("write %d of a rate of %d: %s %v, grants %v, %v; want REJECT RATE_LIMITED and no grant", limit+1, limit, res.Decision.Outcome(), reasonCodes(res.Decision), res.GrantIDs, err)
	}
	if last := res.Trace[len(res.Trace)-1]; last.Step != decide.T11Policy {
		t.Fatalf("the refusal is at %v; want T11", last)
	}
	if g := w.grants(t); g != limit {
		t.Fatalf("%d grants stored; want %d", g, limit)
	}
	w.allowed(t, "a read past the rate", rateIntake{read: true}, recTenant, 6)
	w.allowed(t, "another principal", rateIntake{principal: "usr_SYNTHOTHER"}, recTenant, 7)
	w.allowed(t, "the same principal in another tenant", rateIntake{}, a519OtherTenant, 8)
}

// A662 (DEBT-59): at the rate, a retry of the evaluation whose ALLOW is stored gets that ALLOW and its grant back, issues nothing and is not RATE_LIMITED. The same intent on
// fresh evidence is a new input and would be a new grant: it is refused at the grant issue, so the exclusion of a retry never opens the rate.
func TestARetryOfAPersonsStoredAllowAtTheRateIsNotRefused(t *testing.T) {
	const limit = 2
	w := newPersonWorld(t, limit)
	first := w.allowed(t, "write 1", rateIntake{}, recTenant, 0)
	w.allowed(t, "write 2", rateIntake{}, recTenant, 1)
	again := w.allowed(t, "a retry of write 1 at the rate", rateIntake{}, recTenant, 0)
	if again.DecisionID != first.DecisionID || !slices.Equal(again.GrantIDs, first.GrantIDs) {
		t.Fatalf("the retry: %s %v; want the stored %s %v", again.DecisionID, again.GrantIDs, first.DecisionID, first.GrantIDs)
	}
	// Only that very input is left out of T11's count: another intent, another hash, another snapshot, or an input that is not named, is over the rate.
	q := intake.RateQuery{TenantID: recTenant, PrincipalID: ratePerson, CapabilityID: recCap, IntentID: "int_rate0", IntentHash: recHash('0'), SnapshotID: "evs_1FOR0"}
	for name, tc := range map[string]struct {
		change func(*intake.RateQuery)
		over   bool
	}{
		"the stored input": {func(*intake.RateQuery) {}, false}, "another intent": {func(q *intake.RateQuery) { q.IntentID = "int_rate9" }, true},
		"another hash": {func(q *intake.RateQuery) { q.IntentHash = recHash('9') }, true}, "another snapshot": {func(q *intake.RateQuery) { q.SnapshotID = "evs_2FOR0" }, true},
		"no snapshot": {func(q *intake.RateQuery) { q.SnapshotID = "" }, true},
	} {
		c := q
		tc.change(&c)
		if over, err := w.rates.Exceeded(recCtx(t), c); err != nil || over != tc.over {
			t.Errorf("%s: over %v, %v; want %v", name, over, err, tc.over)
		}
	}
	res, err := w.ask(t, rateIntake{}, recTenant, 0, 2)
	if err != nil || res.Decision.Outcome() == decide.Allow || len(res.GrantIDs) != 0 {
		t.Fatalf("the same intent on fresh evidence at the rate: %s, grants %v, %v; want no ALLOW and no grant", res.Decision.Outcome(), res.GrantIDs, err)
	}
	if g := w.grants(t); g != limit {
		t.Fatalf("%d grants stored; want %d", g, limit)
	}
}

// A1675, A662: k writes of one person at once never pass the rate. Every one that is not an ALLOW is REJECT RATE_LIMITED with no grant, and is on the Record:
// T11 saw the rate used up, or the grant issue counted again under the lock and refused.
func TestConcurrentWritesOfOnePersonNeverPassTheRate(t *testing.T) {
	const limit, k = 2, 6
	w := newPersonWorld(t, limit)
	got, errs := make([]intake.Result, k), make([]error, k)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for n := 0; n < k; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[n], errs[n] = w.ask(t, rateIntake{}, recTenant, n, 1)
		}()
	}
	close(start)
	wg.Wait()
	allows := 0
	for n, res := range got {
		switch o := res.Decision.Outcome(); {
		case errs[n] != nil:
			t.Errorf("write %d: %v", n, errs[n])
		case o == decide.Allow && len(res.GrantIDs) == 1:
			allows++
		case len(res.GrantIDs) != 0:
			t.Errorf("write %d: %s with grants %v", n, o, res.GrantIDs)
		case o == decide.Reject && slices.Equal(reasonCodes(res.Decision), []string{"RATE_LIMITED"}) && res.DecisionID != "":
		default:
			t.Errorf("write %d: %s %v, failed %v; want a refusal of the rate", n, o, reasonCodes(res.Decision), res.FailedError)
		}
	}
	if g := w.grants(t); allows != limit || g != limit {
		t.Fatalf("%d ALLOWs and %d grants of %d writes at once; want exactly the rate, %d", allows, g, k, limit)
	}
}

// failingRates is a SYNTHETIC intake.Rates whose count cannot be read.
type failingRates struct{ err error }

func (f failingRates) Exceeded(context.Context, intake.RateQuery) (bool, error) { return false, f.err }

// REQ-NFR-002: a person's write whose rate cannot be told is UNKNOWN with no grant (a failing port, and the production port as a typed nil); a read goes on. With no port at all
// the grant issue still holds the rate: a missing T11 check never lets a write past it.
func TestAPersonsWriteFailsClosedWithoutAWorkingRatePort(t *testing.T) {
	const limit = 1
	w := newPersonWorld(t, limit)
	var typedNil *Rates
	for name, r := range map[string]intake.Rates{"a failing port": failingRates{errors.New("SYNTHETIC: the count failed")}, "a typed nil port": typedNil} {
		w.rates = r
		res, err := w.ask(t, rateIntake{}, recTenant, 0, 1)
		if err != nil || res.Decision.Outcome() != decide.Unknown || len(res.GrantIDs) != 0 || w.grants(t) != 0 {
			t.Errorf("%s: %s, grants %v, %v; want UNKNOWN and no grant", name, res.Decision.Outcome(), res.GrantIDs, err)
		}
	}
	w.allowed(t, "a read with a rate port that fails", rateIntake{read: true}, recTenant, 6)
	w.rates = nil
	w.allowed(t, "write 1 with no port", rateIntake{}, recTenant, 1)
	res, err := w.ask(t, rateIntake{}, recTenant, 2, 1)
	if err != nil || res.Decision.Outcome() == decide.Allow || len(res.GrantIDs) != 0 || w.grants(t) != limit {
		t.Errorf("write 2 of a rate of 1 with no port: %s, grants %v, %v; want no grant", res.Decision.Outcome(), res.GrantIDs, err)
	}
}
