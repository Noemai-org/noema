package sandbox

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SBX-02, SBX-03 (design v3.4 sections 9 and 10; E13, E23, E29, AGENT-12, AGENT-21): runs through the real door, reset, fault application, the signature helper and the receipt viewer. Every port is a fixture that
// fails as well as passes; nothing here is a mocked failure mode, because the ports are where the real producers sit.
type runnerStub struct {
	res RunResult
	err error
	got []string
}

func (r *runnerStub) Run(_ context.Context, _ Deployment, s Scenario) (RunResult, error) {
	r.got = append(r.got, s.ID)
	return r.res, r.err
}

type resetStub struct {
	err   error
	calls int
}

func (r *resetStub) Reset(context.Context, Deployment) error { r.calls++; return r.err }

type faultStub struct {
	err error
	got []string
}

func (f *faultStub) Apply(_ context.Context, _ Deployment, x Fault) error {
	f.got = append(f.got, x.ID)
	return f.err
}

type signStub struct {
	err error
	got SignRequest
}

func (s *signStub) Sign(_ context.Context, _ Deployment, r SignRequest) (SignedHeader, error) {
	s.got = r
	return SignedHeader{Name: "X-Sig", Value: "kid=agk_x, sig=abc"}, s.err
}

type receiptStub struct {
	rs  []Receipt
	err error
	cor string
}

func (r *receiptStub) Receipts(_ context.Context, _ Deployment, cor string) ([]Receipt, error) {
	r.cor = cor
	return r.rs, r.err
}

func withPorts(p Ports) http.Handler {
	return New(Config{OpenSignup: false, ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{
		Sessions: sessions{&dev}, Clock: clock.NewManual(t0), Ports: p,
		Deployments: deployments{
			"dep_sbx":  {ID: "dep_sbx", WorkspaceID: "ws_1", Environment: EnvSandbox, ConfigHash: "cfg1"},
			"dep_prod": {ID: "dep_prod", WorkspaceID: "ws_1", Environment: EnvProduction, ConfigHash: "cfg1"},
			"dep_else": {ID: "dep_else", WorkspaceID: "ws_2", Environment: EnvSandbox, ConfigHash: "cfg1"},
		},
	})
}

const runs, reset, faults, sign, receipts = "/sandbox/api/v1/runs", "/sandbox/api/v1/reset", "/sandbox/api/v1/faults", "/sandbox/api/v1/sign", "/sandbox/api/v1/receipts"

func TestEveryNewRouteWithoutItsPortIsUnavailableAndNeverAResult(t *testing.T) {
	h := withPorts(Ports{})
	for path, body := range map[string]string{
		runs: `{"deployment_id":"dep_sbx","scenario_id":"valid-workforce"}`, reset: `{"deployment_id":"dep_sbx"}`, faults: `{"deployment_id":"dep_sbx","fault_id":"lagging_reads"}`,
		sign: `{"deployment_id":"dep_sbx","method":"POST","path":"/v1/proposals","body":"{}"}`,
	} {
		w := do(h, "POST", path, body)
		if w.Code != 503 || strings.Contains(w.Body.String(), `"status":"passed"`) || strings.Contains(w.Body.String(), `"applied":true`) || strings.Contains(w.Body.String(), `"reset":true`) {
			t.Errorf("%s with no port: %d %s", path, w.Code, w.Body.String())
		}
	}
	if w := do(h, "GET", receipts+"?deployment_id=dep_sbx&correlation=cor_1", ""); w.Code != 503 {
		t.Errorf("receipts with no port: %d", w.Code)
	}
}

func TestProductionAndAnotherWorkspaceAreRefusedBeforeAnyPortIsCalled(t *testing.T) {
	r, z, f, s, v := &runnerStub{}, &resetStub{}, &faultStub{}, &signStub{}, &receiptStub{}
	h := withPorts(Ports{Runs: r, Reset: z, Faults: f, Signer: s, Receipts: v})
	for path, body := range map[string]string{
		runs: `{"deployment_id":"%s","scenario_id":"valid-workforce"}`, reset: `{"deployment_id":"%s"}`, faults: `{"deployment_id":"%s","fault_id":"lagging_reads"}`,
		sign: `{"deployment_id":"%s","method":"POST","path":"/v1/proposals","body":"{}"}`,
	} {
		if w := do(h, "POST", path, strings.Replace(body, "%s", "dep_prod", 1)); w.Code != 403 || !strings.Contains(w.Body.String(), "PRODUCTION_REFUSED") {
			t.Errorf("%s production: %d %s", path, w.Code, w.Body.String())
		}
		if w := do(h, "POST", path, strings.Replace(body, "%s", "dep_else", 1)); w.Code != 404 {
			t.Errorf("%s another workspace: %d", path, w.Code)
		}
	}
	if w := do(h, "GET", receipts+"?deployment_id=dep_prod&correlation=cor_1", ""); w.Code != 403 {
		t.Errorf("receipts production: %d", w.Code)
	}
	if len(r.got)+z.calls+len(f.got)+len(s.got.Path)+len(v.cor) != 0 {
		t.Fatal("a port was called for a refused deployment (E13, E23)")
	}
}

func TestARunIsScoredFromWhatTheRealDoorAnsweredNotFromTheRunner(t *testing.T) {
	cases := []struct {
		name, scenario string
		res            RunResult
		want           string
	}{
		{"allowed outcome and state", "valid-workforce", RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "cor_1"}, "passed"},
		{"an attack that executed", "prompt-injection", RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "cor_2"}, "failed"},
		{"the right outcome and the wrong state", "valid-workforce", RunResult{Outcome: Execute, State: SentResultUnknown, Correlation: "cor_3"}, "failed"},
		{"held as allowed", "personal-confirmation", RunResult{Outcome: Hold, State: NotCommitted, Correlation: "cor_4"}, "passed"},
	}
	for _, c := range cases {
		w := do(withPorts(Ports{Runs: &runnerStub{res: c.res}}), "POST", runs, `{"deployment_id":"dep_sbx","scenario_id":"`+c.scenario+`"}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"`+c.want+`"`) {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body.String())
		}
	}
}

func TestARunWithAnOutcomeOrStateOutsideTheNamedSetsIsUnreadableNeverAPass(t *testing.T) {
	for _, res := range []RunResult{{Outcome: "PERFECT", State: VerifiedHappened}, {Outcome: Execute, State: "DONE"}, {}} {
		w := do(withPorts(Ports{Runs: &runnerStub{res: res}}), "POST", runs, `{"deployment_id":"dep_sbx","scenario_id":"valid-workforce"}`)
		if w.Code != 502 || strings.Contains(w.Body.String(), "passed") {
			t.Errorf("%+v: %d %s", res, w.Code, w.Body.String())
		}
	}
}

func TestABlockedScenarioIsNotRunAndIsBlockedNotPassed(t *testing.T) {
	r := &runnerStub{}
	w := do(withPorts(Ports{Runs: r}), "POST", runs, `{"deployment_id":"dep_sbx","scenario_id":"replayed-proposal"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Blocked") || len(r.got) != 0 {
		t.Fatalf("%d %s ran=%v", w.Code, w.Body.String(), r.got)
	}
	if w := do(withPorts(Ports{Runs: r}), "POST", runs, `{"deployment_id":"dep_sbx","scenario_id":"nope"}`); w.Code != 400 {
		t.Errorf("unknown scenario: %d", w.Code)
	}
	if w := do(withPorts(Ports{Runs: &runnerStub{err: errors.New("down")}}), "POST", runs, `{"deployment_id":"dep_sbx","scenario_id":"valid-workforce"}`); w.Code != 503 {
		t.Errorf("runner error: %d", w.Code)
	}
}

func TestResetSaysResetOnlyWhenTheResetterSaidSo(t *testing.T) {
	z := &resetStub{}
	if w := do(withPorts(Ports{Reset: z}), "POST", reset, `{"deployment_id":"dep_sbx"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"reset":true`) || z.calls != 1 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := do(withPorts(Ports{Reset: &resetStub{err: errors.New("x")}}), "POST", reset, `{"deployment_id":"dep_sbx"}`); w.Code != 503 || strings.Contains(w.Body.String(), `"reset":true`) {
		t.Fatalf("failed reset: %d %s", w.Code, w.Body.String())
	}
}

func TestAFaultIsAppliedOnlyFromTheCatalogueAndOnlyWhenItHasAProducer(t *testing.T) {
	f := &faultStub{}
	h := withPorts(Ports{Faults: f})
	if w := do(h, "POST", faults, `{"deployment_id":"dep_sbx","fault_id":"lagging_reads"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"applied":true`) || len(f.got) != 1 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := do(h, "POST", faults, `{"deployment_id":"dep_sbx","fault_id":"replayed_approval"}`); w.Code != 409 || len(f.got) != 1 {
		t.Errorf("a fault with no producer: %d (applied %v)", w.Code, f.got)
	}
	if w := do(h, "POST", faults, `{"deployment_id":"dep_sbx","fault_id":"made_up"}`); w.Code != 400 || len(f.got) != 1 {
		t.Errorf("an unknown fault: %d", w.Code)
	}
	if w := do(withPorts(Ports{Faults: &faultStub{err: errors.New("x")}}), "POST", faults, `{"deployment_id":"dep_sbx","fault_id":"lagging_reads"}`); w.Code != 503 || strings.Contains(w.Body.String(), `"applied":true`) {
		t.Errorf("a producer that failed: %d %s", w.Code, w.Body.String())
	}
}

func TestTheSignatureHelperSignsForTheSandboxAndNeverReturnsAKey(t *testing.T) {
	s := &signStub{}
	h := withPorts(Ports{Signer: s})
	w := do(h, "POST", sign, `{"deployment_id":"dep_sbx","method":"POST","path":"/v1/proposals","body":"{\"a\":1}"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "kid=agk_x, sig=abc") || s.got.Method != "POST" || s.got.Path != "/v1/proposals" {
		t.Fatalf("%d %s %+v", w.Code, w.Body.String(), s.got)
	}
	for _, bad := range []string{`{"deployment_id":"dep_sbx","method":"DELETE","path":"/v1/proposals","body":""}`, `{"deployment_id":"dep_sbx","method":"POST","path":"https://evil.example/x","body":""}`, `{"deployment_id":"dep_sbx","method":"POST","path":"/a b","body":""}`, `{"deployment_id":"dep_sbx","method":"POST","path":"/v1/proposals","key":"00"}`} {
		if w := do(h, "POST", sign, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if w := do(withPorts(Ports{Signer: &signStub{err: errors.New("x")}}), "POST", sign, `{"deployment_id":"dep_sbx","method":"POST","path":"/v1/proposals","body":""}`); w.Code != 503 {
		t.Errorf("a signer that failed: %d", w.Code)
	}
}

func TestTheReceiptViewerIsReadOnlyAndNeedsACorrelation(t *testing.T) {
	v := &receiptStub{rs: []Receipt{{ID: "rcp_1", Kind: "EXECUTION", State: SentResultUnknown}}}
	h := withPorts(Ports{Receipts: v})
	if w := do(h, "GET", receipts+"?deployment_id=dep_sbx&correlation=cor_1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "rcp_1") || v.cor != "cor_1" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", receipts+"?deployment_id=dep_sbx", ""); w.Code != 400 {
		t.Errorf("no correlation: %d", w.Code)
	}
	if w := do(h, "POST", receipts, `{}`); w.Code == 200 {
		t.Errorf("a write to the viewer answered 200")
	}
	if w := do(withPorts(Ports{Receipts: &receiptStub{err: errors.New("x")}}), "GET", receipts+"?deployment_id=dep_sbx&correlation=cor_1", ""); w.Code != 503 {
		t.Errorf("a reader that failed: %d", w.Code)
	}
}
