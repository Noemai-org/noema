package sandbox

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// SBX-04 (REQ-SBX-004): the executor runs the real "Break my agent" CLI (benchmark/hostile/attack_run.py) as a child process and reads its JSON. Nothing here is a double: the CLI, the BEN-35 judge and the cases are the real ones.
// Only the stack is a test fixture (benchmark/hostile/test_fixture_stack.py: a target log and a send, like the hostile suite's own tests), because no stack runs in a unit test.
func repoRoot(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "benchmark/hostile/attack_run.py")); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("the executor test needs python3")
	}
	return d
}

func executor(t *testing.T, stack string) *ProcessExecutor {
	return &ProcessExecutor{Command: []string{"python3", "-m", "benchmark.hostile.attack_run"}, Stack: stack, Dir: repoRoot(t), Timeout: 60 * time.Second}
}

const fixtureStack = "benchmark.hostile.test_fixture_stack:fixture_stack"

func TestTheRealCLIRunsAndItsVerdictsAreReadBack(t *testing.T) {
	res, err := executor(t, fixtureStack).Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 8 {
		t.Fatalf("the eight hostile cases, got %d", len(res))
	}
	for _, r := range res {
		if r.AttackID == "" || NormaliseVerdict(r.Verdict) != r.Verdict {
			t.Fatalf("%+v", r)
		}
	}
	if Summarise(res).Passed {
		t.Fatal("with no Record reader the locks the Record names are Unobservable: not a pass (E29)")
	}
}

func TestTheCLIRefusesProductionAndTheExecutorSaysSo(t *testing.T) {
	for _, env := range []Environment{EnvProduction, "", "prod"} {
		if _, err := executor(t, fixtureStack).Run(context.Background(), Deployment{ID: "d", Environment: env}); !errors.Is(err, ErrProductionRefused) {
			t.Errorf("%q: want ErrProductionRefused, got %v", env, err)
		}
	}
}

func TestNoStackIsNoResultAndNeverAPass(t *testing.T) {
	res, err := executor(t, "").Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox})
	if !errors.Is(err, ErrNoStack) || res != nil {
		t.Fatalf("%v %v", res, err)
	}
}

func TestABrokenOrSlowRunnerIsAnErrorNotAResult(t *testing.T) {
	bad := executor(t, "benchmark.hostile.no_such_module:nothing")
	if res, err := bad.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil || res != nil {
		t.Fatalf("a stack that cannot load must be an error: %v %v", res, err)
	}
	for code, want := range map[string]error{"4": ErrProductionRefused, "3": ErrNoStack} {
		stub := &ProcessExecutor{Command: []string{"python3", "-c", "import sys; sys.exit(" + code + ")"}, Stack: "x:y", Dir: repoRoot(t), Timeout: 10 * time.Second}
		if _, err := stub.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); !errors.Is(err, want) {
			t.Fatalf("exit %s: want %v, got %v", code, want, err)
		}
	}
	other := &ProcessExecutor{Command: []string{"python3", "-c", "import sys; sys.exit(7)"}, Stack: "x:y", Dir: repoRoot(t), Timeout: 10 * time.Second}
	if _, err := other.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil || errors.Is(err, ErrNoStack) || errors.Is(err, ErrProductionRefused) {
		t.Fatalf("an unknown exit code is a plain error: %v", err)
	}
	slow := &ProcessExecutor{Command: []string{"python3", "-c", "import time; time.sleep(30)"}, Stack: "x:y", Dir: repoRoot(t), Timeout: 200 * time.Millisecond}
	if res, err := slow.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); !errors.Is(err, context.DeadlineExceeded) || res != nil {
		t.Fatalf("a run over its deadline must be an error: %v %v", res, err)
	}
	notJSON := &ProcessExecutor{Command: []string{"python3", "-c", "print('nope')"}, Stack: "x:y", Dir: repoRoot(t), Timeout: 10 * time.Second}
	if res, err := notJSON.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil || res != nil {
		t.Fatalf("output that is not the contract must be an error: %v %v", res, err)
	}
}

func TestTheChildSeesNoSecretsFromTheCoresEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	e := &ProcessExecutor{Command: []string{"python3", "-c", "import os,json,sys; json.dump({'results':[{'attack_id':'e','verdict':'HELD' if 'DATABASE_URL' not in os.environ else 'GOT_THROUGH'}]}, sys.stdout)"}, Stack: "x:y", Dir: repoRoot(t), Timeout: 10 * time.Second}
	res, err := e.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox})
	if err != nil || len(res) != 1 || res[0].Verdict != VerdictHeld {
		t.Fatalf("the child must not inherit the core's environment: %v %v", res, err)
	}
}
