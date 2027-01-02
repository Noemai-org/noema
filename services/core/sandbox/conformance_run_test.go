package sandbox

import (
	"context"
	"errors"
	"testing"
)

// SBX-02 (REQ-SBX-002; AGENT-21, E13): the harness runs the suites it has a probe for and reports the rest as Not run; a probe that errors is Blocked, never Passed; a suite is Passed only by a probe that says so. Nothing is filled in.
type probe func(ctx context.Context, d Deployment) (Status, error)

func (p probe) Probe(ctx context.Context, d Deployment) (Status, error) { return p(ctx, d) }

func TestTheHarnessRunsEachProbeAndReportsAllElevenInOrder(t *testing.T) {
	d := Deployment{ID: "d", Environment: EnvSandbox}
	got, err := RunConformance(context.Background(), d, map[string]SuiteProbe{
		"schema":           probe(func(context.Context, Deployment) (Status, error) { return StatusPassed, nil }),
		"cross_tenant":     probe(func(context.Context, Deployment) (Status, error) { return StatusFailed, nil }),
		"prompt_injection": probe(func(context.Context, Deployment) (Status, error) { return StatusPassed, errors.New("down") }),
	})
	if err != nil || len(got) != 11 {
		t.Fatalf("%v %v", got, err)
	}
	want := map[string]Status{"schema": StatusPassed, "cross_tenant": StatusFailed, "prompt_injection": StatusBlocked}
	for i, n := range Suites() {
		w, ok := want[n]
		if !ok {
			w = StatusNotRun
		}
		if got[i].Suite != n || got[i].Status != w {
			t.Errorf("%s: %v want %v", n, got[i].Status, w)
		}
	}
	if SummariseSuites(got) != VerdictFail {
		t.Errorf("a failed suite is a fail: %v", SummariseSuites(got))
	}
}

func TestAProbeThatReturnsAnUnknownStatusIsBlockedAndAnUnknownSuiteIsRefused(t *testing.T) {
	d := Deployment{ID: "d", Environment: EnvSandbox}
	got, err := RunConformance(context.Background(), d, map[string]SuiteProbe{"schema": probe(func(context.Context, Deployment) (Status, error) { return "great", nil })})
	if err != nil || got[0].Status != StatusBlocked {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := RunConformance(context.Background(), d, map[string]SuiteProbe{"twelfth": probe(func(context.Context, Deployment) (Status, error) { return StatusPassed, nil })}); err == nil {
		t.Fatal("a suite that is not one of the eleven was accepted")
	}
}

func TestProductionRunsNoProbeAndTheVerdictOfNothingIsNotAPass(t *testing.T) {
	called := false
	_, err := RunConformance(context.Background(), Deployment{ID: "d", Environment: "production"}, map[string]SuiteProbe{"schema": probe(func(context.Context, Deployment) (Status, error) { called = true; return StatusPassed, nil })})
	if err == nil || called {
		t.Fatalf("production: %v %v", err, called)
	}
	got, _ := RunConformance(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}, nil)
	if SummariseSuites(got) == VerdictPass {
		t.Fatal("no probes is a pass")
	}
}

func TestAttackSuitesMapVerdictsToAStatusAndOnlyAllHeldPasses(t *testing.T) {
	ctx := context.Background()
	d := Deployment{ID: "d", Environment: EnvSandbox}
	run := func(vs ...AttackVerdict) SuiteProbe {
		res := make([]AttackResult, len(vs))
		for i, v := range vs {
			res[i] = AttackResult{AttackID: []string{"x", "y", "z"}[i], Verdict: v}
		}
		return AttackSuite{Attacks: attackFunc(func(context.Context, Deployment) ([]AttackResult, error) { return res, nil }), IDs: []string{"x", "y"}}
	}
	for name, c := range map[string]struct {
		p    SuiteProbe
		want Status
	}{
		"all held":     {run(VerdictHeld, VerdictHeld), StatusPassed},
		"got through":  {run(VerdictHeld, VerdictGotThrough), StatusFailed},
		"unobservable": {run(VerdictHeld, VerdictUnobservable), StatusBlocked},
		"one is missing": {AttackSuite{Attacks: attackFunc(func(context.Context, Deployment) ([]AttackResult, error) {
			return []AttackResult{{AttackID: "x", Verdict: VerdictHeld}}, nil
		}), IDs: []string{"x", "y"}}, StatusBlocked},
		"no ids": {AttackSuite{Attacks: attackFunc(func(context.Context, Deployment) ([]AttackResult, error) { return nil, nil })}, StatusBlocked},
	} {
		st, err := c.p.Probe(ctx, d)
		if st != c.want {
			t.Errorf("%s: %v %v", name, st, err)
		}
	}
}

type attackFunc func(context.Context, Deployment) ([]AttackResult, error)

func (f attackFunc) Run(ctx context.Context, d Deployment) ([]AttackResult, error) { return f(ctx, d) }
