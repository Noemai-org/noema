package main

// Case 8, BEN-AUTH-0953 (STM-01 AWAITING_CONFIRMATION to EVALUATING on ACCEPT; REQ-TRU-009; INV-12, INV-25; A186): a recorded ACCEPT takes the investigation to a fresh evaluation, as the
// requester's recorded session. Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

type contIntents struct {
	corr, ref string
	found     bool
	err       error
	asked     [][2]string
}

func (f *contIntents) IntentOf(_ context.Context, tenant, id string) (string, string, bool, error) {
	f.asked = append(f.asked, [2]string{tenant, id})
	return f.corr, f.ref, f.found, f.err
}

type contWaiting struct {
	w     investigations.Waiting
	err   error
	asked [][2]string
}

func (f *contWaiting) WaitingOf(_ context.Context, tenant, corr string) (investigations.Waiting, error) {
	f.asked = append(f.asked, [2]string{tenant, corr})
	return f.w, f.err
}

type contAdmit struct{ asked []string }

func (f *contAdmit) Lookup(_ context.Context, _ orchestrator.Session, ref string) (orchestrator.Admission, error) {
	f.asked = append(f.asked, ref)
	return orchestrator.Admission{RequestID: "3f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23"}, nil
}

type contRunner struct {
	err   error
	calls int
	s     orchestrator.Session
	t     orchestrator.Turn
	inv   orchestrator.Investigation
	ref   string
}

func (f *contRunner) ContinueAfterConfirmation(_ context.Context, s orchestrator.Session, t orchestrator.Turn, inv orchestrator.Investigation, ref string) (orchestrator.Result, error) {
	f.calls++
	f.s, f.t, f.inv, f.ref = s, t, inv, ref
	return orchestrator.Result{}, f.err
}

type contFailures struct {
	mu  sync.Mutex
	ids []string
}

func (f *contFailures) report(id string, _ error) {
	f.mu.Lock()
	f.ids = append(f.ids, id)
	f.mu.Unlock()
}

func contWorld(t *testing.T) (*confirmationContinuation, *contIntents, *contWaiting, *contAdmit, *contRunner, *contFailures) {
	t.Helper()
	in := &contIntents{corr: "corr_01ARZ3NDEKTSV4RRFFQ69G5FAV", ref: "int_AA11@1", found: true}
	wt := &contWaiting{w: investigations.Waiting{
		Investigation:    orchestrator.Investigation{ID: "inv_01ARZ3NDEKTSV4RRFFQ69G5FAV", State: "AWAITING_CONFIRMATION", Version: 4},
		InputReceivedRef: "recev_AA11",
		Session:          orchestrator.Session{TenantID: confTenant, PrincipalID: confRequester, Role: string(session.RoleEndUser), AuthnRef: "ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", AssertedBy: "verifier"},
	}}
	ad, rn, fl := &contAdmit{}, &contRunner{}, &contFailures{}
	c, err := newConfirmationContinuation(context.Background(), in, wt, ad, rn, time.Second, fl.report)
	if err != nil {
		t.Fatal(err)
	}
	return c, in, wt, ad, rn, fl
}

func TestAnAcceptContinuesTheRequestersInvestigationAsTheRequesterWithTheRequestsOwnIntent(t *testing.T) {
	c, in, wt, ad, rn, fl := contWorld(t)
	c.Continue(confTenant, confRequestID)
	c.Shutdown()
	if len(fl.ids) != 0 || rn.calls != 1 {
		t.Fatalf("failures %v, runs %d; want none and one", fl.ids, rn.calls)
	}
	if in.asked[0] != [2]string{confTenant, confRequestID} || wt.asked[0] != [2]string{confTenant, "corr_01ARZ3NDEKTSV4RRFFQ69G5FAV"} || ad.asked[0] != "recev_AA11" {
		t.Errorf("asked %v %v %v: the request's own correlation and the row's own input", in.asked, wt.asked, ad.asked)
	}
	if rn.s.PrincipalID != confRequester || rn.s.AuthnRef != "ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || rn.s.AssertedBy != "verifier" || rn.s.PrincipalType == "" {
		t.Errorf("session %+v, want the requester's recorded session with its principal type (INV-12)", rn.s)
	}
	if rn.ref != "int_AA11@1" || rn.t.RequestID != "3f2b8c1e-5d4a-4b7e-9a10-2c6d8e0f1a23" || rn.inv.State != "AWAITING_CONFIRMATION" || rn.inv.Version != 4 || rn.t.Text == "" {
		t.Errorf("run %q %+v %+v", rn.ref, rn.t, rn.inv)
	}
}

func TestAContinuationThatIsNotNeededIsNotAFailure(t *testing.T) {
	for _, e := range []error{orchestrator.ErrNotResumable, orchestrator.ErrStaleVersion} {
		c, _, _, _, rn, fl := contWorld(t)
		rn.err = e
		c.Continue(confTenant, confRequestID)
		c.Shutdown()
		if rn.calls != 1 || len(fl.ids) != 0 {
			t.Errorf("%v: runs %d, failures %v; want one run and no failure (a second reply finds it done)", e, rn.calls, fl.ids)
		}
	}
}

func TestAContinuationThatCannotRunIsReportedAndRunsNothing(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]func(*contIntents, *contWaiting, *contRunner){
		"no request":       func(in *contIntents, _ *contWaiting, _ *contRunner) { in.found = false },
		"intent error":     func(in *contIntents, _ *contWaiting, _ *contRunner) { in.err = boom },
		"no investigation": func(_ *contIntents, w *contWaiting, _ *contRunner) { w.err = investigations.ErrNoInvestigation },
		"no issuer":        func(_ *contIntents, w *contWaiting, _ *contRunner) { w.w.Session.AssertedBy = "" },
		"bad authn":        func(_ *contIntents, w *contWaiting, _ *contRunner) { w.w.Session.AuthnRef = "x" },
		"run error":        func(_ *contIntents, _ *contWaiting, r *contRunner) { r.err = boom },
	}
	for name, mod := range cases {
		c, in, wt, _, rn, fl := contWorld(t)
		mod(in, wt, rn)
		c.Continue(confTenant, confRequestID)
		c.Shutdown()
		if len(fl.ids) != 1 {
			t.Errorf("%s: failures %v, want one", name, fl.ids)
		}
		if name != "run error" && rn.calls != 0 {
			t.Errorf("%s: the runner ran %d times, want none", name, rn.calls)
		}
	}
}

func TestAContinuationAfterShutdownDoesNothing(t *testing.T) {
	c, in, _, _, rn, _ := contWorld(t)
	c.Shutdown()
	c.Continue(confTenant, confRequestID)
	c.Shutdown()
	if rn.calls != 0 || len(in.asked) != 0 {
		t.Fatalf("runs %d, reads %d; want none", rn.calls, len(in.asked))
	}
}

func TestAContinuationWithoutAPortOrATimeoutDoesNotBuild(t *testing.T) {
	in, wt, ad, rn := &contIntents{}, &contWaiting{}, &contAdmit{}, &contRunner{}
	f := func(string, error) {}
	for name, build := range map[string]func() (*confirmationContinuation, error){
		"no intents": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), nil, wt, ad, rn, time.Second, f)
		},
		"no waiting": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), in, nil, ad, rn, time.Second, f)
		},
		"no admit": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), in, wt, nil, rn, time.Second, f)
		},
		"no runner": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), in, wt, ad, nil, time.Second, f)
		},
		"no failure": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), in, wt, ad, rn, time.Second, nil)
		},
		"no timeout": func() (*confirmationContinuation, error) {
			return newConfirmationContinuation(context.Background(), in, wt, ad, rn, 0, f)
		},
	} {
		if c, err := build(); err == nil || c != nil {
			t.Errorf("%s: built", name)
		}
	}
}

// confContinued is the route over the standing fakes with a Continue that records the request it was told of.
func confContinued(t *testing.T, requirement string) (http.Handler, func(role session.Role, sub, response string) int, *[]string) {
	t.Helper()
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	var told []string
	rq := confRequest(requirement)
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: rq, Answers: &confAnswers{}, Clock: clk, Timeout: time.Second, Evidence: confGate(rq), Continue: func(tenant, id string) { told = append(told, tenant+"/"+id) }}
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	return h, func(role session.Role, sub, response string) int {
		return confPost(h, confToken(iss, role, sub), confPath, confAnswer(confRequestID, response)).Code
	}, &told
}

func TestOnlyARecordedAcceptStartsTheContinuation(t *testing.T) {
	_, post, told := confContinued(t, "MAKER_CHECKER")
	if code := post(session.RoleApprover, "prn_apr", "DECLINE"); code != http.StatusAccepted || len(*told) != 0 {
		t.Fatalf("a DECLINE: %d, continued %v; want 202 and none", code, *told)
	}
	_, post, told = confContinued(t, "MAKER_CHECKER")
	if code := post(session.RoleEndUser, "prn_req", "ACCEPT"); code != http.StatusForbidden || len(*told) != 0 {
		t.Fatalf("an end user's ACCEPT of a MAKER_CHECKER request: %d, continued %v; want 403 and none", code, *told)
	}
	_, post, told = confContinued(t, "MAKER_CHECKER")
	if code := post(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted || len(*told) != 1 || (*told)[0] != confTenant+"/"+confRequestID {
		t.Fatalf("an approver's ACCEPT: %d, continued %v; want 202 and the request", code, *told)
	}
	_, post, told = confContinued(t, "SELF")
	if code := post(session.RoleEndUser, "prn_req", "ACCEPT"); code != http.StatusAccepted || len(*told) != 1 {
		t.Fatalf("the requester's own ACCEPT of a SELF request: %d, continued %v; want 202 and the request", code, *told)
	}
}

// intentStore is a confirmation store that can also read an intent, as the composition's own does.
type intentStore struct {
	*confRequests
	ContinueFlag *contIntents
}

func (s intentStore) IntentOf(ctx context.Context, tenant, id string) (string, string, bool, error) {
	return s.ContinueFlag.IntentOf(ctx, tenant, id)
}

func TestTheCompositionConnectsTheRouteToTheWriteRunnerOnlyWithAStoreThatReadsAnIntent(t *testing.T) {
	e, records, rec := sfGatewayWorld(t)
	for name, tc := range map[string]struct {
		store ConfirmationRequests
		want  bool
		gap   bool
	}{
		"a store that reads an intent": {intentStore{confRequest("SELF"), &contIntents{}}, true, false},
		"a store that cannot read one": {confRequest("SELF"), false, true},
		"a route with no store at all": {nil, false, false},
	} {
		c := full()
		c.Gateway, c.Records, c.Ports.Recorder = nil, records, rec
		c.Confirmations = &confirmationRouteConfig{Requests: tc.store}
		c, s, closer, err := sfSurfaces(t, e, c, SurfaceSeams{Write: func(Components) orchestrator.WritePorts { return sfWritePorts() }})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := c.Confirmations.Continue != nil; got != tc.want {
			t.Errorf("%s: the route continues an ACCEPT = %v, want %v", name, got, tc.want)
		}
		if got := hasGapOf(s.Gaps, "confirmations"); got != tc.gap {
			t.Errorf("%s: gaps %v, want the gap = %v", name, s.Gaps, tc.gap)
		}
		closer()
	}
}
