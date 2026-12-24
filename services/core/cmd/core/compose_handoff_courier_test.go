package main

// EXE-18: the parts the composition puts between the courier and the four powers (REQ-TRU-010, REQ-EXE-006, REQ-VER-001; INV-03, INV-12, INV-14, AGENT-08; A1853, A1855, A1867, A1893). SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/execution/handoffsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/workflows"
)

const chcDelivery = "syn.cap.deliver"

var errChc = errors.New("synthetic failure")

type chcSessions struct{ err error }

func (s chcSessions) SessionByCorrelation(context.Context, string, string) (investigations.RecordedSession, error) {
	return investigations.RecordedSession{PrincipalID: "usr_01", PrincipalRole: "ops"}, s.err
}

type chcScopes struct {
	node string
	err  error
}

func (s chcScopes) ScopeFor(context.Context, string, string, intake.Session) (trustport.RouteScope, error) {
	return trustport.RouteScope{IntentNode: s.node}, s.err
}

type chcDecider struct {
	res  trustport.RouteResult
	err  error
	runs []string
	got  trustport.StepRequest
}

func (d *chcDecider) DecideStep(_ context.Context, r trustport.StepRequest) (trustport.RouteResult, error) {
	d.got = r
	return d.res, d.err
}

func (d *chcDecider) of(r intake.Runnable) stepDecider {
	d.runs, _ = r.Runnable(context.Background(), intake.RunnableQuery{})
	return d
}

func chcHandoff() delivery.Handoff {
	return delivery.Handoff{TenantID: endTenant, Ref: "hof_synth01", CorrelationID: "corr_synth01", InvestigationID: "inv_synth01"}
}

func TestTheCourierTakesOnlyAnAllowWithOneGrantForAGrant(t *testing.T) {
	served := tenantDeliveries{only: map[string]string{endTenant: chcDelivery}}
	allow := trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_a", GrantIDs: []string{"grt_a"}}
	for name, tc := range map[string]struct {
		trust handoffTrust
		res   trustport.RouteResult
		err   error
		want  delivery.Answer
		fails error
	}{
		"an ALLOW":                       {res: allow, want: delivery.Answer{DecisionID: "dec_a", GrantID: "grt_a"}},
		"an ALLOW with no grant":         {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_a"}, fails: trustport.ErrBadAnswer},
		"an ALLOW with two grants":       {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_a", GrantIDs: []string{"grt_a", "grt_b"}}, fails: trustport.ErrBadAnswer},
		"an ALLOW with an empty grant":   {res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_a", GrantIDs: []string{""}}, fails: trustport.ErrBadAnswer},
		"an ALLOW with no decision":      {res: trustport.RouteResult{Outcome: "ALLOW", GrantIDs: []string{"grt_a"}}, fails: trustport.ErrBadAnswer},
		"a refusal":                      {res: trustport.RouteResult{Outcome: "REJECT", DecisionID: "dec_a", GrantIDs: []string{"grt_a"}, Reasons: []string{"CAPABILITY_PROHIBITED"}}, want: delivery.Answer{Ended: delivery.Failed}},
		"writes stopped":                 {res: trustport.RouteResult{Outcome: "REJECT", DecisionID: "dec_a", Reasons: []string{"OTHER", "WRITES_DISABLED"}}, want: delivery.Answer{Ended: delivery.Held}},
		"Trust cannot be asked":          {err: errChc, fails: errChc},
		"no scope for the decision":      {err: fmt.Errorf("x: %w", trustport.ErrNoRouteScope), want: delivery.Answer{Ended: delivery.Failed}},
		"no intent for the decision":     {err: fmt.Errorf("x: %w", trustport.ErrIntentRef), want: delivery.Answer{Ended: delivery.Failed}},
		"no recorded session":            {trust: handoffTrust{sessions: chcSessions{err: errChc}}, res: allow, fails: errChc},
		"a pack that delivers nothing":   {trust: handoffTrust{deliveries: tenantDeliveries{only: map[string]string{endTenant: ""}}}, res: allow, want: delivery.Answer{Ended: delivery.NotConfigured}},
		"a matter whose pack is unknown": {trust: handoffTrust{deliveries: tenantDeliveries{only: map[string]string{"ten_bb": chcDelivery}}}, res: allow, fails: errPackRouteUnknown},
		"no scope to find the pack by": {trust: handoffTrust{deliveries: tenantDeliveries{scopes: chcScopes{err: trustport.ErrNoRouteScope}, byNode: func(string, string) (string, error) { return chcDelivery, nil }}},
			res: allow, want: delivery.Answer{Ended: delivery.Failed}},
	} {
		t.Run(name, func(t *testing.T) {
			d := &chcDecider{res: tc.res, err: tc.err}
			tr := tc.trust
			tr.decider = d.of
			if tr.sessions == nil {
				tr.sessions = chcSessions{}
			}
			if reflect.DeepEqual(tr.deliveries, tenantDeliveries{}) {
				tr.deliveries = served
			}
			got, err := tr.Ask(context.Background(), chcHandoff())
			if got != tc.want || !errors.Is(err, tc.fails) || (err != nil) != (tc.fails != nil) {
				t.Errorf("Ask = %+v, %v; want %+v, %v", got, err, tc.want, tc.fails)
			}
		})
	}
}

// The step asked for is the delivery and that alone, under the handoff's own decision.
func TestTheCourierAsksForTheDeliveryOfThatHandoffAlone(t *testing.T) {
	d := &chcDecider{res: trustport.RouteResult{Outcome: "ALLOW", DecisionID: "dec_a", GrantIDs: []string{"grt_a"}}}
	tr := handoffTrust{sessions: chcSessions{}, deliveries: tenantDeliveries{only: map[string]string{endTenant: chcDelivery}}, decider: d.of}
	if _, err := tr.Ask(context.Background(), chcHandoff()); err != nil {
		t.Fatal(err)
	}
	want := trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: endTenant, CorrelationID: "corr_synth01", CapabilityID: chcDelivery}, DispositionDecisionID: "dec_synth01"}
	if !reflect.DeepEqual(d.got, want) || !reflect.DeepEqual(d.runs, []string{chcDelivery}) {
		t.Errorf("asked %+v, runnable %v; want %+v and the delivery alone", d.got, d.runs, want)
	}
}

func TestTheDeliveryIsTheOneOfTheMattersOwnPack(t *testing.T) {
	routes := tenantDeliveries{only: map[string]string{"ten_one": chcDelivery}, scopes: chcScopes{node: "syn.b"}, byNode: func(tenant, node string) (string, error) {
		return map[string]string{"ten_two syn.a": "syn.cap.a", "ten_two syn.b": "syn.cap.b"}[tenant+" "+node], nil
	}}
	for tenant, want := range map[string]string{"ten_one": chcDelivery, "ten_two": "syn.cap.b", "ten_three": ""} {
		if got, err := routes.For(context.Background(), intake.Session{TenantID: tenant}, "corr_a"); got != want || err != nil {
			t.Errorf("%s: %q, %v; want %q", tenant, got, err, want)
		}
	}
}

type chcQueues struct{ asked int }

func (q *chcQueues) QueueFor(context.Context, orchestrator.Session, string) (string, error) {
	q.asked++
	return "SYNTHETIC_QUEUE", nil
}

// One matter is handed off one way: by the pack's delivery, or, for a pack that declares none, by the escalation case as before.
func TestAMatterIsHandedOffOneWay(t *testing.T) {
	for name, tc := range map[string]struct {
		only  map[string]string
		queue string
		asked int
		err   error
	}{
		"the pack delivers":        {map[string]string{endTenant: chcDelivery}, "", 0, orchestrator.ErrDeliveredByPack},
		"the pack declares none":   {map[string]string{endTenant: ""}, "SYNTHETIC_QUEUE", 1, nil},
		"the pack cannot be found": {nil, "", 0, errPackRouteUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			next := &chcQueues{}
			got, err := deliveredQueues{deliveries: tenantDeliveries{only: tc.only}, next: next}.QueueFor(context.Background(), orchestrator.Session{TenantID: endTenant}, "dec_a")
			if got != tc.queue || next.asked != tc.asked || !errors.Is(err, tc.err) || (err != nil) != (tc.err != nil) {
				t.Errorf("QueueFor = %q, %v after %d asks; want %q, %v after %d", got, err, next.asked, tc.queue, tc.err, tc.asked)
			}
		})
	}
}

type chcVerifier struct{ err error }

func (v chcVerifier) VerifyGrant(context.Context, workflows.VerifyRequest) (string, error) {
	return "UNKNOWN", v.err
}

func TestAWriteThatCannotBeVerifiedYetIsNoError(t *testing.T) {
	for name, tc := range map[string]struct{ err, want error }{
		"verified":            {nil, nil},
		"the window is open":  {fmt.Errorf("x: %w", &outcomeverifier.ErrSettleWindowOpen{}), nil},
		"verified by another": {fmt.Errorf("x: %w", outcomeverifier.ErrAlreadyVerified), nil},
		"it cannot be read":   {errChc, errChc},
	} {
		if err := (handoffOutcome{chcVerifier{tc.err}}).Verify(context.Background(), chcHandoff()); !errors.Is(err, tc.want) || (err != nil) != (tc.want != nil) {
			t.Errorf("%s: %v; want %v", name, err, tc.want)
		}
	}
}

type chcWaiter struct{}

func (chcWaiter) Wait(context.Context, time.Duration) error { return nil }

func TestACouriersVerifierNeverWaits(t *testing.T) {
	port := verifierport.Port{Waiter: chcWaiter{}}
	for name, v := range map[string]orchestrator.Verifier{"the port": port, "the port under the governed wrapper": governedOutcome{Inner: port}} {
		if p, ok := withoutWait(v).(verifierport.Port); !ok || p.Waiter != nil {
			t.Errorf("%s: the verifier may wait", name)
		}
	}
}

type chcExec struct{ bounded bool }

func (e *chcExec) RecoverGrant(ctx context.Context, _, _ string) (int, error) {
	_, e.bounded = ctx.Deadline()
	return 1, nil
}

func TestAnAttemptIsSettledByTheTenantsOwnController(t *testing.T) {
	own := &chcExec{}
	e := handoffExecution{recover: map[string]grantRecoverer{endTenant: own}, timeout: time.Second}
	if err := e.RecoverGrant(context.Background(), endTenant, "grt_a"); err != nil || !own.bounded {
		t.Errorf("the own tenant: %v, bounded %v", err, own.bounded)
	}
	if err := e.RecoverGrant(context.Background(), "ten_bb", "grt_a"); !errors.Is(err, errNoWorkerTenant) {
		t.Errorf("another tenant: %v; want %v", err, errNoWorkerTenant)
	}
}

func TestCouriersThatAreNotThereDeliverNothing(t *testing.T) {
	for name, l := range map[string]*lateCouriers{"none composed": nil, "not built yet": {}} {
		if err := l.SweepDue(context.Background(), endTenant, 1); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	l := &lateCouriers{}
	l.set(map[string]*delivery.Courier{"ten_bb": {}})
	if err := l.SweepDue(context.Background(), endTenant, 1); err != nil {
		t.Errorf("another tenant's courier was asked: %v", err)
	}
	if err := l.SweepDue(context.Background(), "ten_bb", 1); !errors.Is(err, delivery.ErrConfig) {
		t.Errorf("the tenant's own courier was not asked: %v", err)
	}
}

// Each part a delivery cannot do without is a named gap, and no courier is built.
func TestADeliveryWithoutItsPartsIsANamedGap(t *testing.T) {
	in := couriersIn{Env: Env{Getenv: envMap{}.get}, Clock: clock.System{}, Deps: composeDeps{Pack: func(Env) (*trustpack.Pack, error) { return chsPack(t), nil }}}
	got, gaps, err := composeCouriers(in)
	want := []string{"handoff delivery: Trust missing", "handoff delivery: Execution missing", "handoff delivery: Outcome verifier missing", "handoff delivery: orchestrator store missing"}
	if err != nil || got != nil || !reflect.DeepEqual(gaps, want) {
		t.Errorf("composeCouriers = %v, %v, %v; want the gaps %v", got, gaps, err, want)
	}
	in.Deps.Pack = wpPack(t)
	if got, gaps, err := composeCouriers(in); got != nil || gaps != nil || err != nil {
		t.Errorf("a pack that declares no handoff: %v, %v, %v; want nothing", got, gaps, err)
	}
}

type chrPins struct {
	pins handoffPins
	err  error
}

func (p chrPins) HandoffStep(context.Context, string, string) (handoffPins, error) {
	return p.pins, p.err
}

type chrRest struct{ dispatched, revalidated int }

func (r *chrRest) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	r.dispatched++
	return controller.TransportResult{RawCode: "THE_REST"}
}

func (r *chrRest) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	r.revalidated++
	return controller.Revalidation{Passed: true}, nil
}

// chrRoute is the route of one delivery over the in-memory kind.
func chrRoute(t *testing.T, pins chrPins) (*handoffRoute, *chrRest, *whdPage) {
	t.Helper()
	page, rest := &whdPage{}, &chrRest{}
	reg, _, err := page.loader()(nil, clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	return &handoffRoute{caps: map[string]bool{chcDelivery: true}, pins: pins, restD: rest, restR: rest,
		out: handoffconn.Dispatcher{Registry: reg, ConnectorRef: func(r controller.DispatchRequest) string { return r.ConnectorRef }}}, rest, page
}

func TestTheChoiceIsReadAgainBeforeTheSend(t *testing.T) {
	const ref = "hof_synth01"
	good := handoffPins{HandoffRef: ref, ConnectorID: whdConnector}
	step := controller.PlanStep{CapabilityID: chcDelivery, ConnectorRef: whdConnector, Params: map[string]any{handoffRefParam: ref}}
	changed := controller.Revalidation{ChangedFacts: []string{factHandoffSetting}}
	for name, tc := range map[string]struct {
		pins   chrPins
		step   controller.PlanStep
		tenant string
		want   controller.Revalidation
		err    error
	}{
		"the same choice": {chrPins{pins: good}, step, endTenant,
			controller.Revalidation{Passed: true, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "noema.handoff:" + ref, VersionToken: "empty"}}}, nil},
		"no longer a step of a handoff":     {chrPins{err: errNoHandoffStep}, step, endTenant, changed, nil},
		"it cannot be read":                 {chrPins{err: errChc}, step, endTenant, controller.Revalidation{}, errChc},
		"another connector":                 {chrPins{pins: handoffPins{HandoffRef: ref, ConnectorID: "synthetic_other"}}, step, endTenant, changed, nil},
		"another handoff":                   {chrPins{pins: handoffPins{HandoffRef: "hof_synth02", ConnectorID: whdConnector}}, step, endTenant, changed, nil},
		"no connector at all":               {chrPins{pins: handoffPins{HandoffRef: ref}}, controller.PlanStep{CapabilityID: chcDelivery, Params: step.Params}, endTenant, changed, nil},
		"no handoff at all":                 {chrPins{pins: handoffPins{ConnectorID: whdConnector}}, controller.PlanStep{CapabilityID: chcDelivery, ConnectorRef: whdConnector, Params: map[string]any{handoffRefParam: ""}}, endTenant, changed, nil},
		"a destination that cannot be read": {chrPins{pins: good}, step, "ten_bb", controller.Revalidation{}, handoffconn.ErrNoVersion},
	} {
		t.Run(name, func(t *testing.T) {
			r, rest, _ := chrRoute(t, tc.pins)
			got, err := r.Revalidate(endCtx(t), controller.Grant{TenantID: tc.tenant}, tc.step)
			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.err) || (err != nil) != (tc.err != nil) || rest.revalidated != 0 {
				t.Errorf("Revalidate = %+v, %v (%d of the rest); want %+v, %v", got, err, rest.revalidated, tc.want, tc.err)
			}
		})
	}
}

func TestEveryOtherWriteGoesWhereItWent(t *testing.T) {
	r, rest, page := chrRoute(t, chrPins{err: errChc})
	other := controller.PlanStep{CapabilityID: "syn.cap.other"}
	if got, err := r.Revalidate(endCtx(t), controller.Grant{TenantID: endTenant}, other); err != nil || !got.Passed || rest.revalidated != 1 {
		t.Errorf("Revalidate = %+v, %v", got, err)
	}
	if got := r.Dispatch(endCtx(t), controller.DispatchRequest{TenantID: endTenant, CapabilityID: "syn.cap.other"}); got.RawCode != "THE_REST" || rest.dispatched != 1 {
		t.Errorf("Dispatch = %+v", got)
	}
	r.restD, r.restR = nil, nil
	if _, err := r.Revalidate(endCtx(t), controller.Grant{TenantID: endTenant}, other); !errors.Is(err, errHandoffRest) {
		t.Errorf("Revalidate with no rest: %v", err)
	}
	if got := r.Dispatch(endCtx(t), controller.DispatchRequest{TenantID: endTenant, CapabilityID: "syn.cap.other"}); got.Class != controller.TransportDefect {
		t.Errorf("Dispatch with no rest = %+v; want a defect", got)
	}
	whdArrived(t, page, 0)
}

type chrRow struct{ err error }

func (r chrRow) Scan(dst ...any) error {
	if r.err == nil {
		*dst[0].(*string) = whdConnector
	}
	return r.err
}

type chrPool struct{ err error }

func (p chrPool) QueryRow(context.Context, string, ...any) pgx.Row { return chrRow{p.err} }

func TestAReadBackGoesWhereTheTenantsMessageWentOrNowhere(t *testing.T) {
	for name, tc := range map[string]struct {
		tenant contracts.CommonV1TenantId
		row    error
		want   string
		err    error
	}{
		"the own tenant":      {endTenant, nil, whdConnector, nil},
		"another tenant":      {"ten_bb", nil, "", errNoGovernedTenant},
		"a handoff not bound": {endTenant, pgx.ErrNoRows, "", errNoHandoffStep},
		"a read that fails":   {endTenant, errChc, "", errChc},
	} {
		got, err := sentThrough(map[string]chrPool{endTenant: {tc.row}})(context.Background(), tc.tenant, "hof_synth01")
		if got != tc.want || !errors.Is(err, tc.err) || (err != nil) != (tc.err != nil) {
			t.Errorf("%s: %q, %v; want %q, %v", name, got, err, tc.want, tc.err)
		}
	}
}

func TestOneCapabilityHasOneReadBack(t *testing.T) {
	a, b := &handoffEffects{}, &handoffEffects{}
	if got, err := joinedEffects(map[string]effectread.Source{"syn.a": a}, map[string]effectread.Source{"syn.b": b}); err != nil || got["syn.a"] != a || got["syn.b"] != b || len(got) != 2 {
		t.Errorf("joinedEffects = %v, %v", got, err)
	}
	if _, err := joinedEffects(map[string]effectread.Source{"syn.a": a}, map[string]effectread.Source{"syn.a": b}); err == nil {
		t.Error("one of two read-backs of a capability was lost without an error")
	}
}

// Without a delivery that may go to a connector, or without a loader, the write seams are the ones they were.
func TestTheSeamsStayAsTheyWereWithoutADelivery(t *testing.T) {
	rest := &chrRest{}
	before := writePathSeams{Dispatcher: rest, Revalidator: rest}
	p := chsPack(t)
	for name, tc := range map[string]struct {
		in   handoffSeamsIn
		gaps []string
	}{
		"no delivery":       {handoffSeamsIn{Parts: &executionParts{}}, nil},
		"the console alone": {handoffSeamsIn{Parts: &executionParts{}, Deliveries: []servedDelivery{{Capability: chcDelivery, Pack: p}}}, nil},
	} {
		after, effects, gaps, err := completeHandoffSeams(tc.in, before)
		if err != nil || effects != nil || !reflect.DeepEqual(gaps, tc.gaps) || after.Dispatcher != before.Dispatcher || after.Revalidator != before.Revalidator {
			t.Errorf("%s: %+v, %v, %v, %v", name, after, effects, gaps, err)
		}
	}
	// A delivery that may go to a connector and has no outcome that reads it back stops the start: it could never be proven.
	if _, _, _, err := completeHandoffSeams(handoffSeamsIn{Parts: &executionParts{}, Deliveries: []servedDelivery{{Capability: chsDelivery(), Pack: p, Connector: true}}}, before); err == nil {
		t.Error("a delivery that cannot be proven was composed")
	}
	proven := []servedDelivery{{Capability: chsDelivery(), Pack: whdPack(t), Connector: true}}
	if after, _, gaps, err := completeHandoffSeams(handoffSeamsIn{Parts: &executionParts{}, Deliveries: proven}, before); err != nil || len(gaps) != 1 || after.Dispatcher != before.Dispatcher {
		t.Errorf("no loader: %v, %v; want the one gap", gaps, err)
	}
}

func TestADeploymentWithNoTargetsSendsNothingAndSaysSo(t *testing.T) {
	delivery := []servedDelivery{{Capability: chsDelivery(), Pack: whdPack(t), Connector: true}}
	pools := psPools(t)
	after, effects, gaps, err := completeHandoffSeams(handoffSeamsIn{Env: Env{Getenv: envMap{}.get}, Clock: clock.System{}, Parts: &executionParts{ExecutionPools: pools, OutcomePools: pools}, Deliveries: delivery,
		Connectors: handoffsource.FromEnv}, writePathSeams{})
	if err != nil || !reflect.DeepEqual(gaps, []string{"execution: " + handoffconn.EnvTargetsFile + " missing"}) || effects[chsDelivery()] == nil {
		t.Fatalf("completeHandoffSeams = %v, %v, %v; want the named gap and the read-back", effects, gaps, err)
	}
	got := after.Dispatcher.Dispatch(endCtx(t), controller.DispatchRequest{TenantID: endTenant, CapabilityID: chsDelivery(), ConnectorRef: whdConnector})
	if got.Class != controller.TransportDefect {
		t.Errorf("Dispatch = %+v; want a defect, nothing sent", got)
	}
}

func TestAPackFileOfAnyMinorOfItsMajorIsDecoded(t *testing.T) {
	for schema, want := range map[string]bool{"1.0": true, "3.0": true, "3.1": true, "1.1": false, "2.0": false, "": false, "30.0": false} {
		if decodable(schema) != want {
			t.Errorf("decodable(%q) = %v", schema, !want)
		}
	}
}
