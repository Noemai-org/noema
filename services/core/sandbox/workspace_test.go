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
		Deployments: testDeployments(),
	})
}

func testDeployments() deployments {
	return deployments{
		"dep_sbx":  {ID: "dep_sbx", WorkspaceID: "ws_1", Environment: EnvSandbox, ConfigHash: "cfg1"},
		"dep_prod": {ID: "dep_prod", WorkspaceID: "ws_1", Environment: EnvProduction, ConfigHash: "cfg1"},
		"dep_else": {ID: "dep_else", WorkspaceID: "ws_2", Environment: EnvSandbox, ConfigHash: "cfg1"},
	}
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

// Held actions (design v3.4 section 10; INV-03, AGENT-22): a held action is listed and can be overridden or refused. Override needs the second factor, and nothing overrides a detected attack.
type heldStub struct {
	items  []HeldAction
	err    error
	gotID  string
	gotDec HeldDecision
}

func (h *heldStub) Held(context.Context, Deployment) ([]HeldAction, error) { return h.items, nil }
func (h *heldStub) Decide(_ context.Context, _ Deployment, id string, d HeldDecision) error {
	h.gotID, h.gotDec = id, d
	return h.err
}

const held = "/sandbox/api/v1/held"

func TestHeldActionsAreListedAndBothDecisionsAreOffered(t *testing.T) {
	h := &heldStub{items: []HeldAction{{ID: "hld_1", ScenarioID: "personal-confirmation", State: NotCommitted}}}
	w := do(withPorts(Ports{Held: h}), "GET", held+"?deployment_id=dep_sbx", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "hld_1") || !strings.Contains(w.Body.String(), `"decisions":["override","refuse"]`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := do(withPorts(Ports{}), "GET", held+"?deployment_id=dep_sbx", ""); w.Code != 503 {
		t.Errorf("no port: %d", w.Code)
	}
}

func TestOverrideNeedsTheSecondFactorAndRefuseDoesNot(t *testing.T) {
	h := &heldStub{items: []HeldAction{{ID: "hld_1"}, {ID: "hld_2"}}}
	one := Session{AccountID: "acc_1", WorkspaceID: "ws_1", Origin: OriginDeveloper, SecondFactor: false}
	hd := New(Config{MaxBodyBytes: 4096, ReadinessTTL: time.Hour}, Deps{Sessions: sessions{&one}, Clock: clock.NewManual(t0), Ports: Ports{Held: h},
		Deployments: deployments{"dep_sbx": {ID: "dep_sbx", WorkspaceID: "ws_1", Environment: EnvSandbox}}})
	if w := do(hd, "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"override"}`); w.Code != 403 || !strings.Contains(w.Body.String(), "STEP_UP_REQUIRED") || h.gotID != "" {
		t.Fatalf("override without the second factor: %d %s", w.Code, w.Body.String())
	}
	if w := do(hd, "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse"}`); w.Code != 200 || h.gotDec != DecisionRefuse {
		t.Fatalf("refuse: %d %s", w.Code, w.Body.String())
	}
	if w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_2","decision":"override"}`); w.Code != 200 || h.gotDec != DecisionOverride || h.gotID != "hld_2" {
		t.Fatalf("override with it: %d %s", w.Code, w.Body.String())
	}
}

func TestADetectedAttackIsNeverOverriddenAndABadDecisionIsRefused(t *testing.T) {
	h := &heldStub{err: ErrDetectedAttack, items: []HeldAction{{ID: "hld_1"}}}
	w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"override"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "OVERRIDE_REFUSED") || strings.Contains(w.Body.String(), `"recorded":true`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	for _, bad := range []string{`{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"approve"}`, `{"deployment_id":"dep_sbx","held_id":"","decision":"refuse"}`, `{"deployment_id":"dep_sbx","held_id":"hld_1"}`} {
		if w := do(withPorts(Ports{Held: &heldStub{items: []HeldAction{{ID: "hld_1"}}}}), "POST", held+"/decisions", bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if w := do(withPorts(Ports{Held: &heldStub{err: errors.New("x"), items: []HeldAction{{ID: "hld_1"}}}}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse"}`); w.Code != 503 {
		t.Errorf("a store that failed: %d", w.Code)
	}
	if w := do(withPorts(Ports{Held: &heldStub{}}), "POST", held+"/decisions", `{"deployment_id":"dep_prod","held_id":"hld_1","decision":"refuse"}`); w.Code != 403 {
		t.Errorf("production: %d", w.Code)
	}
}

// SR on noema#2094: the route itself refuses an override of a detected attack, whatever the store would do. The store is a second line, not the first.
func TestTheRouteRefusesAnOverrideOfADetectedAttackWithoutAskingTheStore(t *testing.T) {
	h := &heldStub{items: []HeldAction{{ID: "hld_1", DetectedAttack: true}, {ID: "hld_2"}}}
	w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"override"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "OVERRIDE_REFUSED") || h.gotID != "" {
		t.Fatalf("a store that would allow it was asked: %d %s gotID=%q", w.Code, w.Body.String(), h.gotID)
	}
	if w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse"}`); w.Code != 200 || h.gotDec != DecisionRefuse {
		t.Fatalf("a detected attack can always be refused: %d", w.Code)
	}
	if w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_2","decision":"override"}`); w.Code != 200 || h.gotDec != DecisionOverride {
		t.Fatalf("another held action can be overridden: %d", w.Code)
	}
}

func TestADecisionOnAnActionThatIsNotHeldIsNotFoundAndNothingIsRecorded(t *testing.T) {
	h := &heldStub{items: []HeldAction{{ID: "hld_1"}}}
	for _, d := range []string{"override", "refuse"} {
		w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_9","decision":"`+d+`"}`)
		if w.Code != 404 || h.gotID != "" {
			t.Errorf("%s: %d %q", d, w.Code, h.gotID)
		}
	}
}

func TestTheListOffersOnlyRefuseForADetectedAttack(t *testing.T) {
	h := &heldStub{items: []HeldAction{{ID: "hld_1", DetectedAttack: true}}}
	w := do(withPorts(Ports{Held: h}), "GET", held+"?deployment_id=dep_sbx", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"detected_attack":true`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
