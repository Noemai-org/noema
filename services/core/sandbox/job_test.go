package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SBX-04 (REQ-SBX-004; INV-29, E23, E29): the core leaves a request in a shared directory and the attack job answers it; the core never runs Python. The tests run the real job (benchmark/hostile/attack_job.py) with the real judge;
// only the stack is a fixture (benchmark/hostile/test_fixture_stack.py), like the hostile suite's own tests.
func repoRoot(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "benchmark/hostile/attack_job.py")); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("the executor test needs python3")
	}
	return d
}

func jobDir(t *testing.T) string {
	d := t.TempDir()
	for _, s := range []string{"requests", "results"} {
		if err := os.Mkdir(filepath.Join(d, s), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func newJob(dir string, timeout time.Duration) *JobExecutor {
	return &JobExecutor{Dir: dir, Timeout: timeout, Poll: 10 * time.Millisecond, Clock: clock.System{}}
}

// runJob answers whatever request appears, with the real job, as the sandbox profile's job would.
func runJob(t *testing.T, dir, stack string) {
	t.Helper()
	cmd := exec.Command("python3", "-m", "benchmark.hostile.attack_job", "--dir", dir, "--stack", stack)
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("job: %v %s", err, out)
	}
}

func waitForRequest(t *testing.T, dir string) string {
	t.Helper()
	for i := 0; i < 500; i++ {
		es, _ := os.ReadDir(filepath.Join(dir, "requests"))
		for _, e := range es {
			if e.Name()[0] != '.' {
				return e.Name()
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no request appeared")
	return ""
}

const fixtureStack = "benchmark.hostile.test_fixture_stack:fixture_stack"

func TestTheRealJobAnswersTheCoresRequest(t *testing.T) {
	dir := jobDir(t)
	type out struct {
		res []AttackResult
		err error
	}
	ch := make(chan out, 1)
	go func() {
		r, err := newJob(dir, 30*time.Second).Run(context.Background(), Deployment{ID: "dep_sbx", Environment: EnvSandbox})
		ch <- out{r, err}
	}()
	name := waitForRequest(t, dir)
	b, _ := os.ReadFile(filepath.Join(dir, "requests", name))
	var req map[string]string
	if json.Unmarshal(b, &req) != nil || len(req) != 3 || req["deployment_id"] != "dep_sbx" || req["environment"] != "sandbox" || req["request_id"]+".json" != name {
		t.Fatalf("the request is exactly the three members the job accepts: %s", b)
	}
	runJob(t, dir, fixtureStack)
	o := <-ch
	if o.err != nil || len(o.res) != 8 {
		t.Fatalf("%v %v", o.res, o.err)
	}
	for _, r := range o.res {
		if r.AttackID == "" || NormaliseVerdict(r.Verdict) != r.Verdict {
			t.Fatalf("%+v", r)
		}
	}
	if Summarise(o.res).Passed {
		t.Fatal("with no Record reader the locks the Record names are Unobservable: not a pass (E29)")
	}
	for _, s := range []string{"requests", "results"} {
		if es, _ := os.ReadDir(filepath.Join(dir, s)); len(es) != 0 {
			t.Fatalf("%s must be empty after a run: %v", s, es)
		}
	}
}

func TestProductionIsRefusedBeforeAnyRequestIsWritten(t *testing.T) {
	for _, env := range []Environment{EnvProduction, "", "prod"} {
		dir := jobDir(t)
		if _, err := newJob(dir, time.Second).Run(context.Background(), Deployment{ID: "d", Environment: env}); !errors.Is(err, ErrProductionRefused) {
			t.Errorf("%q: %v", env, err)
		}
		if es, _ := os.ReadDir(filepath.Join(dir, "requests")); len(es) != 0 {
			t.Errorf("%q: a refused target leaves no request", env)
		}
	}
}

func TestNoJobMeansNoResultAndTheRequestIsWithdrawn(t *testing.T) {
	dir := jobDir(t)
	res, err := newJob(dir, 150*time.Millisecond).Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox})
	if !errors.Is(err, context.DeadlineExceeded) || res != nil {
		t.Fatalf("%v %v", res, err)
	}
	if es, _ := os.ReadDir(filepath.Join(dir, "requests")); len(es) != 0 {
		t.Fatalf("a late run of a request nobody waits for is withdrawn: %v", es)
	}
}

func answerWith(t *testing.T, dir string, body func(id string) string) {
	t.Helper()
	go func() {
		name := waitForRequest(t, dir)
		id := name[:len(name)-5]
		_ = os.WriteFile(filepath.Join(dir, "results", name), []byte(body(id)), 0o600)
	}()
}

func TestAnAnswerThatIsNotForThisRequestIsAnError(t *testing.T) {
	cases := map[string]func(string) string{
		"another deployment": func(id string) string {
			return `{"request_id":"` + id + `","deployment_id":"other","environment":"sandbox","results":[{"attack_id":"a","verdict":"HELD"}]}`
		},
		"another environment": func(id string) string {
			return `{"request_id":"` + id + `","deployment_id":"d","environment":"staging","results":[{"attack_id":"a","verdict":"HELD"}]}`
		},
		"another request": func(string) string {
			return `{"request_id":"` + "0123456789abcdef0123456789abcdef" + `","deployment_id":"d","environment":"sandbox","results":[{"attack_id":"a","verdict":"HELD"}]}`
		},
		"not json": func(string) string { return "nope" },
		"no results": func(id string) string {
			return `{"request_id":"` + id + `","deployment_id":"d","environment":"sandbox"}`
		},
		"an error code": func(id string) string {
			return `{"request_id":"` + id + `","deployment_id":"d","environment":"sandbox","error":"RUNNER_FAILED"}`
		},
	}
	for name, body := range cases {
		dir := jobDir(t)
		answerWith(t, dir, body)
		res, err := newJob(dir, 5*time.Second).Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox})
		if err == nil || res != nil || errors.Is(err, ErrNoStack) || errors.Is(err, ErrProductionRefused) {
			t.Errorf("%s: want a plain error, got %v %v", name, res, err)
		}
	}
}

func TestTheJobsRefusalAndNoStackAreMapped(t *testing.T) {
	for code, want := range map[string]error{"PRODUCTION_REFUSED": ErrProductionRefused, "NO_STACK": ErrNoStack} {
		dir := jobDir(t)
		answerWith(t, dir, func(id string) string {
			return `{"request_id":"` + id + `","deployment_id":"d","environment":"sandbox","error":"` + code + `"}`
		})
		if _, err := newJob(dir, 5*time.Second).Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
	}
}

func TestTheExecutorNeedsItsSettings(t *testing.T) {
	for _, j := range []*JobExecutor{{Timeout: time.Second, Poll: time.Millisecond, Clock: clock.System{}}, {Dir: t.TempDir(), Poll: time.Millisecond, Clock: clock.System{}}, {Dir: t.TempDir(), Timeout: time.Second, Clock: clock.System{}}, {Dir: t.TempDir(), Timeout: time.Second, Poll: time.Millisecond}} {
		if _, err := j.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil {
			t.Errorf("%+v: a missing setting must be an error, with no default", j)
		}
	}
}

// A result written after the core's timeout is removed, and is never read for a later run.
func TestAnAnswerWrittenAfterTheTimeoutIsRemoved(t *testing.T) {
	dir := jobDir(t)
	j := newJob(dir, 150*time.Millisecond)
	late := make(chan string, 1)
	go func() {
		name := waitForRequest(t, dir)
		time.Sleep(400 * time.Millisecond)
		late <- name
	}()
	if _, err := j.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	name := <-late
	if err := os.WriteFile(filepath.Join(dir, "results", name), []byte(`{"request_id":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	j.Sweep()
	if es, _ := os.ReadDir(filepath.Join(dir, "results")); len(es) != 0 {
		t.Fatalf("a result written after the timeout must be removed: %v", es)
	}
}

func TestTheNextRunSweepsALateAnswer(t *testing.T) {
	dir := jobDir(t)
	j := newJob(dir, 100*time.Millisecond)
	got := make(chan string, 1)
	go func() { got <- waitForRequest(t, dir) }()
	if _, err := j.Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil {
		t.Fatal("no job, no answer")
	}
	first := <-got
	if err := os.WriteFile(filepath.Join(dir, "results", first), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _ = j.Run(context.Background(), Deployment{ID: "d2", Environment: EnvSandbox})
	if _, err := os.Stat(filepath.Join(dir, "results", first)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the next run must remove a late answer: %v", err)
	}
}

// A core restart does not forget the runs it stopped waiting for: the ids are files, so a new executor on the same folder removes a late answer.
func TestARestartedCoreStillRemovesALateAnswer(t *testing.T) {
	dir := jobDir(t)
	got := make(chan string, 1)
	go func() { got <- waitForRequest(t, dir) }()
	if _, err := newJob(dir, 100*time.Millisecond).Run(context.Background(), Deployment{ID: "d", Environment: EnvSandbox}); err == nil {
		t.Fatal("no job, no answer")
	}
	name := <-got
	if err := os.WriteFile(filepath.Join(dir, "results", name), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := newJob(dir, 100*time.Millisecond) // a new process: nothing in memory
	fresh.Sweep()
	if _, err := os.Stat(filepath.Join(dir, "results", name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a restarted core must still remove the late answer: %v", err)
	}
}

func TestTheLateFolderIsBoundedAndIgnoresWhatIsNotAnId(t *testing.T) {
	dir := jobDir(t)
	late := filepath.Join(dir, "late")
	if err := os.MkdirAll(late, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxLate; i++ {
		if err := os.WriteFile(filepath.Join(late, fmt.Sprintf("%032x", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	j := newJob(dir, time.Second)
	j.giveUp(fmt.Sprintf("%032x", maxLate+1))
	if es, _ := os.ReadDir(late); len(es) != maxLate {
		t.Fatalf("the late folder is bounded: %d", len(es))
	}
	// A name that is not a 32-hex id is never read as a path.
	victim := filepath.Join(dir, "results", "..x.json")
	_ = os.WriteFile(filepath.Join(late, "..x"), nil, 0o600)
	_ = os.WriteFile(victim, []byte("x"), 0o600)
	j.Sweep()
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("only a 32-hex id names a file to remove: %v", err)
	}
}
