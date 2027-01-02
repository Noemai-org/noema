package sandbox

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// SBX-02 (REQ-SBX-002; E13, E23, AGENT-21, INV-07): the job adapters put each port call into the shared folder as one request with a kind and its arguments, and take only an answer for that request. An error word is
// an error, never a result. The job's own answers are tested in benchmark/hostile/test_workspace_job.py.
func answerOnce(t *testing.T, dir string, body func(id string, req map[string]any) string) (got chan map[string]any) {
	t.Helper()
	got = make(chan map[string]any, 1)
	go func() {
		name := waitForRequest(t, dir)
		raw, err := os.ReadFile(filepath.Join(dir, "requests", name))
		if err != nil {
			t.Error(err)
			return
		}
		var req map[string]any
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Error(err)
			return
		}
		got <- req
		id := name[:len(name)-5]
		_ = os.WriteFile(filepath.Join(dir, "results", name), []byte(body(id, req)), 0o600)
	}()
	return got
}

func head(id string) string {
	return `"request_id":"` + id + `","deployment_id":"d","environment":"sandbox"`
}

var dep = Deployment{ID: "d", Environment: EnvSandbox}

func TestRunnerAsksForTheScenarioAndTakesTheDoorsOwnOutcomeAndState(t *testing.T) {
	dir := jobDir(t)
	got := answerOnce(t, dir, func(id string, _ map[string]any) string {
		return `{` + head(id) + `,"outcome":"HOLD","state":"NOT_COMMITTED","correlation":"cor_1"}`
	})
	res, err := JobPorts{J: newJob(dir, 5*time.Second)}.Runs().Run(context.Background(), dep, Scenario{ID: "valid-workforce"})
	if err != nil || res != (RunResult{Outcome: "HOLD", State: NotCommitted, Correlation: "cor_1"}) {
		t.Fatalf("got %v %v", res, err)
	}
	req := <-got
	args, _ := req["args"].(map[string]any)
	if req["kind"] != "run" || args["scenario_id"] != "valid-workforce" || len(args) != 1 {
		t.Fatalf("request %v", req)
	}
}

func TestEveryPortRefusesWhatTheJobDidNotSayAndNeverInventsAResult(t *testing.T) {
	bad := map[string]func(id string) string{
		"error word": func(id string) string { return `{` + head(id) + `,"error":"DOOR_REFUSED"}` },
		"empty":      func(id string) string { return `{` + head(id) + `}` },
		"other state": func(id string) string {
			return `{` + head(id) + `,"outcome":"EXECUTE","state":"GREAT","correlation":"c"}`
		},
		"no outcome": func(id string) string { return `{` + head(id) + `,"state":"NOT_COMMITTED","correlation":"c"}` },
	}
	calls := map[string]func(p JobPorts) error{
		"run": func(p JobPorts) error {
			_, err := p.Runs().Run(context.Background(), dep, Scenario{ID: "s"})
			return err
		},
		"reset": func(p JobPorts) error { return p.Resets().Reset(context.Background(), dep) },
		"fault": func(p JobPorts) error {
			return p.FaultAppliers().Apply(context.Background(), dep, Fault{ID: "lagging_reads"})
		},
		"sign": func(p JobPorts) error {
			_, err := p.Signers().Sign(context.Background(), dep, SignRequest{Method: "POST", Path: "/v1/proposals"})
			return err
		},
		"receipt": func(p JobPorts) error { _, err := p.Readers().Receipts(context.Background(), dep, "cor_1"); return err },
	}
	for name, call := range calls {
		for why, body := range bad {
			if name != "run" && (why == "other state" || why == "no outcome") {
				continue
			}
			dir := jobDir(t)
			answerOnce(t, dir, func(id string, _ map[string]any) string { return body(id) })
			if err := call(JobPorts{J: newJob(dir, 5*time.Second)}); err == nil {
				t.Errorf("%s with %s: want an error", name, why)
			}
		}
	}
}

func TestResetFaultSignAndReceiptsAreAskedForByKindAndTakenByShape(t *testing.T) {
	ctx := context.Background()
	dir := jobDir(t)
	got := answerOnce(t, dir, func(id string, _ map[string]any) string { return `{` + head(id) + `,"reset":true}` })
	if err := (JobPorts{J: newJob(dir, 5*time.Second)}).Resets().Reset(ctx, dep); err != nil || (<-got)["kind"] != "reset" {
		t.Fatalf("reset %v", err)
	}
	dir = jobDir(t)
	got = answerOnce(t, dir, func(id string, _ map[string]any) string { return `{` + head(id) + `,"applied":true}` })
	if err := (JobPorts{J: newJob(dir, 5*time.Second)}).FaultAppliers().Apply(ctx, dep, Fault{ID: "lagging_reads"}); err != nil {
		t.Fatal(err)
	}
	if r := <-got; r["kind"] != "fault" || r["args"].(map[string]any)["fault_id"] != "lagging_reads" {
		t.Fatalf("fault %v", r)
	}
	dir = jobDir(t)
	got = answerOnce(t, dir, func(id string, _ map[string]any) string {
		return `{` + head(id) + `,"header_name":"Noema-Agent-Signature","header_value":"kid=agk_x, created=1"}`
	})
	h, err := (JobPorts{J: newJob(dir, 5*time.Second)}).Signers().Sign(ctx, dep, SignRequest{Method: "POST", Path: "/v1/proposals", Body: "{}"})
	if err != nil || h != (SignedHeader{Name: "Noema-Agent-Signature", Value: "kid=agk_x, created=1"}) {
		t.Fatalf("sign %v %v", h, err)
	}
	if a := (<-got)["args"].(map[string]any); a["method"] != "POST" || a["path"] != "/v1/proposals" || a["body"] != "{}" {
		t.Fatalf("sign args %v", a)
	}
	dir = jobDir(t)
	answerOnce(t, dir, func(id string, _ map[string]any) string {
		return `{` + head(id) + `,"receipts":[{"id":"evt_1","kind":"DECISION_MADE"}]}`
	})
	rs, err := (JobPorts{J: newJob(dir, 5*time.Second)}).Readers().Receipts(ctx, dep, "cor_1")
	if err != nil || len(rs) != 1 || rs[0].ID != "evt_1" || rs[0].Kind != "DECISION_MADE" {
		t.Fatalf("receipts %v %v", rs, err)
	}
}

func TestProductionIsRefusedBeforeAnythingIsWrittenForEveryPort(t *testing.T) {
	dir := jobDir(t)
	p := JobPorts{J: newJob(dir, time.Second)}
	prod := Deployment{ID: "d", Environment: "production"}
	ctx := context.Background()
	_, e1 := p.Runs().Run(ctx, prod, Scenario{ID: "s"})
	e2 := p.Resets().Reset(ctx, prod)
	e3 := p.FaultAppliers().Apply(ctx, prod, Fault{ID: "lagging_reads"})
	_, e4 := p.Signers().Sign(ctx, prod, SignRequest{Method: "POST", Path: "/"})
	_, e5 := p.Readers().Receipts(ctx, prod, "c")
	for i, err := range []error{e1, e2, e3, e4, e5} {
		if err == nil {
			t.Errorf("port %d: production was not refused", i)
		}
	}
	if es, _ := os.ReadDir(filepath.Join(dir, "requests")); len(es) != 0 {
		t.Fatalf("a request was written for production: %v", es)
	}
}
