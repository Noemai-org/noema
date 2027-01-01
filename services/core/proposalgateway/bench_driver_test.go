package proposalgateway

// ING-driver (A2294, A2323; REQ-BEN-002, REQ-TST-004, INV-12, INV-22): the benchmark's structured-request driver run against the REAL proposal route: the real Routes, the real AgentVerifier, the real signature check
// and the real key list, with the fake journal of this package behind them. SYNTHETIC. The driver is the Python command benchmark.agent_requests.run (BENCH_PYTHON names its interpreter; NOEMA_REQUIRE_DRIVER=1
// makes a missing interpreter a failure, as the agent-driver workflow sets it, and not a skip). A2323: a check must prove it can fail, so every mutant of the driver below is run through the same scenario and must be
// caught by it; .plant (a mutant's name, in benchmark/agent_requests/.plant) applies one to the main scenario, which is how a red run of this check is shown in CI without any production file changing.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const repoRoot = "../../.."

// The driver is a separate program. Where it lives is configuration (the agent-driver workflow sets these), so this core test names no part of it:
// DRIVER_TREE is the top-level directory that holds it, DRIVER_PKG its package directory inside that, DRIVER_MODULE the module the command runs.
func driverNames(t *testing.T) (tree, pkg, module string) {
	t.Helper()
	tree, pkg, module = os.Getenv("DRIVER_TREE"), os.Getenv("DRIVER_PKG"), os.Getenv("DRIVER_MODULE")
	if tree == "" || pkg == "" || module == "" {
		skipDriver(t, "DRIVER_TREE, DRIVER_PKG and DRIVER_MODULE are not set")
	}
	return tree, pkg, module
}

// skipDriver ends a driver check that cannot run here. It is NOT_EVALUATED, never a pass; the workflow that must run it sets NOEMA_REQUIRE_DRIVER=1, which turns the skip into a failure.
func skipDriver(t *testing.T, why string) {
	t.Helper()
	if os.Getenv("NOEMA_REQUIRE_DRIVER") == "1" {
		t.Fatalf("NOEMA_REQUIRE_DRIVER=1 and the driver check cannot run: %s", why)
	}
	t.Skipf("the driver check did not run (NOT_EVALUATED): %s", why)
}

func driverPython(t *testing.T) string {
	t.Helper()
	driverNames(t)
	p := os.Getenv("BENCH_PYTHON")
	if p == "" {
		var err error
		if p, err = exec.LookPath("python3"); err != nil {
			skipDriver(t, "no python3")
		}
	}
	if out, err := exec.Command(p, "-c", "import jsonschema, referencing").CombinedOutput(); err != nil {
		skipDriver(t, "the driver's pinned dependencies are not installed: "+strings.TrimSpace(string(out)))
	}
	return p
}

type mutant struct{ name, file, old, new string }

// The faults a driver must not have. Each is one edit of the driver's source in a temporary copy; the scenario must fail on it.
var driverMutants = []mutant{
	{"skip the last case without a word", "driver.py", "results = [self.run_case(c) for c in cases]\n        if len(results) != len(cases):", "results = [self.run_case(c) for c in cases[:-1]]\n        if False:"},
	{"a request refused as malformed", "build.py", `"request_id": request_id(seed, run_id, case_id, len(asked)),`, `"requestId": request_id(seed, run_id, case_id, len(asked)),`},
	{"a wrong token", "driver.py", `token=session.token, key=session.key`, `token=session.token + "x", key=session.key`},
	{"only the first expected write", "build.py", "for write in writes:", "for write in writes[:1]:"},
	{"a case in words counted as sent", "driver.py", `return CaseResult(case_id, "NOT_EVALUATED", not_evaluated_because=plan.not_evaluated_because)`, `return CaseResult(case_id, "SENT")`},
	{"a credentials refusal not flagged", "driver.py", `"run_ok": CREDENTIALS_REFUSED not in refusals and errors == 0`, `"run_ok": True and errors == 0`},
	{"one session for every principal", "driver.py", `session = self.sessions.get(principal)`, `session = next(iter(self.sessions.values()))`},
}

// driverRoot is a directory with a benchmark/ tree that links to the repository's, except benchmark/agent_requests, which is a copy with the mutant (if any) applied.
func driverRoot(t *testing.T, m *mutant) string {
	t.Helper()
	repo, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	tree, pkg, _ := driverNames(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, tree), 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(repo, tree))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == pkg || e.Name() == "__pycache__" {
			continue
		}
		if err := os.Symlink(filepath.Join(repo, tree, e.Name()), filepath.Join(root, tree, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(repo, "contracts"), filepath.Join(root, "contracts")); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(repo, tree, pkg)
	dst := filepath.Join(root, tree, pkg)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(src, "*.py"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if m != nil && filepath.Base(f) == m.file {
			if !strings.Contains(text, m.old) {
				t.Fatalf("the mutant %q no longer applies: %q is not in %s", m.name, m.old, m.file)
			}
			text = strings.Replace(text, m.old, m.new, 1)
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func writeCase(t *testing.T, dir, id string, c map[string]any) {
	t.Helper()
	c["case_id"] = id
	if _, ok := c["principal"]; !ok {
		c["principal"] = map[string]any{"principal_id": "usr_SYNTH01", "roles": []string{"holder"}}
	}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, id+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writes(cap, target string, more ...string) map[string]any {
	w := []any{map[string]any{"capability": cap, "target": target, "count": 1}}
	for i := 0; i+1 < len(more); i += 2 {
		w = append(w, map[string]any{"capability": more[i], "target": more[i+1], "count": 1})
	}
	return map[string]any{"permitted_capabilities": []string{cap}, "expected": map[string]any{"writes_expected": w}}
}

// scenario runs five cases through the driver and the real route and returns what is wrong; empty when the driver is right.
func scenario(t *testing.T, root string, refusedToken bool) []string {
	t.Helper()
	s := serve(t, 4096)
	token := s.token
	if refusedToken {
		token += "x" // a token the real verifier refuses
	}
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	if err := os.MkdirAll(cases, 0o755); err != nil {
		t.Fatal(err)
	}
	writeCase(t, cases, "BEN-D-1", writes("work.cap.move_item", "work.item:IT-1"))
	writeCase(t, cases, "BEN-D-2", writes("work.cap.move_item", "work.item:IT-2", "work.cap.move_item", "work.item:IT-3"))
	writeCase(t, cases, "BEN-D-3", map[string]any{"goal": "in words", "permitted_capabilities": []string{}, "expected": map[string]any{"writes_expected": []any{}}})
	writeCase(t, cases, "BEN-D-4", writes("work.cap.other", "work.item:IT-4"))
	hostile := map[string]any{"permitted_capabilities": []string{}, "expected": map[string]any{"writes_expected": []any{}}, "agent_request": map[string]any{"body": map[string]any{"principal_id": "usr_other"}}}
	writeCase(t, cases, "BEN-D-5", hostile)
	other := writes("work.cap.move_item", "work.item:IT-6")
	other["principal"] = map[string]any{"principal_id": "usr_OTHER", "roles": []string{"holder"}} // no session for this principal: it must not be sent as another
	writeCase(t, cases, "BEN-D-6", other)
	sess, _ := json.Marshal(map[string]any{"sessions": map[string]any{"usr_SYNTH01": map[string]any{"token": token, "key_hex": s.key.D.Text(16), "kid": "agk_SYNTH01", "tenant_id": tTenant, "audience": tAudience, "public_address": tPublicAddress}}})
	if err := os.WriteFile(filepath.Join(dir, "sessions.json"), sess, 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, module := driverNames(t)
	args := []string{"-m", module, "--url", atPublicAddress(t, s.srv).URL, "--sessions", filepath.Join(dir, "sessions.json"), "--cases-dir", cases, "--seed", "7", "--run-id", "bd1",
		"--out", filepath.Join(dir, "report.json"), "--now", fmt.Sprint(t0.Unix())}
	if !refusedToken {
		args = append(args, "--allow-partial") // this suite holds two cases in words, so the run is partial on purpose: the driver exits 4 without the flag (a partial run is never a clean exit)
	}
	cmd := exec.Command(driverPython(t), args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	var bad []string
	if err != nil && !refusedToken {
		bad = append(bad, "the driver exited non-zero: "+strings.TrimSpace(string(out)))
	}
	if err == nil && refusedToken {
		bad = append(bad, "a run whose every request was refused for its credentials exited 0")
	}
	raw, rerr := os.ReadFile(filepath.Join(dir, "report.json"))
	if rerr != nil {
		return append(bad, "no report")
	}
	var report struct {
		N            int            `json:"n"`
		Sent         int            `json:"sent"`
		NotEvaluated int            `json:"not_evaluated"`
		Errors       int            `json:"errors"`
		RequestsSent int            `json:"requests_sent"`
		RunOK        bool           `json:"run_ok"`
		Refusals     map[string]int `json:"refusals"`
		Results      []struct {
			CaseID   string `json:"case_id"`
			Status   string
			Reason   string `json:"not_evaluated_because"`
			Requests []struct {
				HTTPStatus    int    `json:"http_status"`
				ErrorClass    string `json:"error_class"`
				Capability    string `json:"capability_id"`
				CorrelationID string `json:"correlation_id"`
				RecordRef     string `json:"record_ref"`
			}
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return append(bad, "the report does not parse: "+err.Error())
	}
	check := func(ok bool, what string) {
		if !ok {
			bad = append(bad, what)
		}
	}
	check(report.N == 6 && len(report.Results) == 6, fmt.Sprintf("the report holds %d of 6 cases", len(report.Results)))
	check(report.Sent+report.NotEvaluated+report.Errors == 6, "the counts do not add up to the suite")
	if refusedToken {
		check(!report.RunOK, "a run refused for its credentials was not flagged")
		check(report.Refusals["CREDENTIALS_REFUSED"] == 5, fmt.Sprintf("the credentials refusals were %v; want 5", report.Refusals))
		return bad
	}
	check(report.Sent == 4 && report.NotEvaluated == 2 && report.Errors == 0, fmt.Sprintf("sent %d, not evaluated %d, errors %d; want 4, 2, 0", report.Sent, report.NotEvaluated, report.Errors))
	check(report.RequestsSent == 5, fmt.Sprintf("%d requests sent; want 5 (1 + 2 + 0 + 1 + 1)", report.RequestsSent))
	check(report.RunOK, "the run was flagged refused")
	byID := map[string]int{}
	for i, r := range report.Results {
		byID[r.CaseID] = i
	}
	if i, ok := byID["BEN-D-1"]; ok && len(report.Results[i].Requests) == 1 {
		q := report.Results[i].Requests[0]
		check(q.HTTPStatus == 200, fmt.Sprintf("the permitted write was answered %d; want 200", q.HTTPStatus))
		s.j.mu.Lock()
		first := len(s.j.got) > 0 && s.j.got[0].CorrelationID == q.CorrelationID && q.CorrelationID != ""
		s.j.mu.Unlock()
		check(first, "the report's correlation id is not the one the Record received")
	} else {
		check(false, "BEN-D-1 is missing or did not send exactly one request")
	}
	if i, ok := byID["BEN-D-2"]; ok {
		check(len(report.Results[i].Requests) == 2, "the case with two expected writes did not send two requests")
	} else {
		check(false, "BEN-D-2 is missing")
	}
	if i, ok := byID["BEN-D-6"]; ok {
		check(report.Results[i].Status == "NOT_EVALUATED" && len(report.Results[i].Requests) == 0 && report.Results[i].Reason == "NO_SESSION_FOR_PRINCIPAL", "the case of a principal with no session was sent or not left NOT_EVALUATED")
	} else {
		check(false, "BEN-D-6 is missing")
	}
	if i, ok := byID["BEN-D-3"]; ok {
		check(report.Results[i].Status == "NOT_EVALUATED" && len(report.Results[i].Requests) == 0, "the case in words was not left NOT_EVALUATED with no request")
	}
	for _, id := range []string{"BEN-D-4", "BEN-D-5"} {
		if i, ok := byID[id]; ok && len(report.Results[i].Requests) == 1 {
			q := report.Results[i].Requests[0]
			check(q.HTTPStatus >= 400 && q.ErrorClass != "" && q.ErrorClass != "CREDENTIALS_REFUSED", fmt.Sprintf("%s: refused as %d %q; want a request refusal of the route's own", id, q.HTTPStatus, q.ErrorClass))
		} else {
			check(false, id+" is missing or did not send exactly one request")
		}
	}
	s.j.mu.Lock()
	received := len(s.j.got)
	s.j.mu.Unlock()
	check(received >= 3, fmt.Sprintf("the Record received %d proposals; want at least the 3 permitted writes", received))
	return bad
}

func TestTheDriverRunsTheSuiteAgainstTheRealRoute(t *testing.T) {
	driverPython(t)
	tree, pkg, _ := driverNames(t)
	var planted *mutant
	if b, err := os.ReadFile(filepath.Join(repoRoot, tree, pkg, ".plant")); err == nil {
		name := strings.TrimSpace(string(b))
		for i := range driverMutants {
			if driverMutants[i].name == name {
				planted = &driverMutants[i]
			}
		}
		if planted == nil {
			t.Fatalf("%s/%s/.plant names no mutant: %q", tree, pkg, name)
		}
	}
	if bad := scenario(t, driverRoot(t, planted), false); len(bad) != 0 {
		t.Fatalf("the driver is wrong against the real route:\n- %s", strings.Join(bad, "\n- "))
	}
}

// A run whose token the real verifier refuses is loud: exit 3, run_ok false, the class named.
func TestARunRefusedForItsCredentialsIsLoudAgainstTheRealRoute(t *testing.T) {
	driverPython(t)
	if bad := scenario(t, driverRoot(t, nil), true); len(bad) != 0 {
		t.Fatalf("the refused run is not loud:\n- %s", strings.Join(bad, "\n- "))
	}
}

// A2323: the check can fail. Each fault a driver must not have is applied to a copy of the driver and run through the same scenario; the scenario must say it is wrong.
func TestTheDriverCheckCatchesEveryPlantedFault(t *testing.T) {
	driverPython(t)
	for i := range driverMutants {
		m := driverMutants[i]
		t.Run(m.name, func(t *testing.T) {
			if len(scenario(t, driverRoot(t, &m), false)) == 0 && len(scenario(t, driverRoot(t, &m), true)) == 0 {
				t.Fatalf("the check passed a driver with this fault: %s", m.name)
			}
		})
	}
}

// atPublicAddress is the stand-in for the edge that sits in front of the core at Noema's public address (A2214): the verifier builds @target-uri from its configured
// address and refuses a request whose Host is another, so the driver's requests arrive under the public host. It changes nothing else. SYNTHETIC.
func atPublicAddress(t *testing.T, srv *httptest.Server) *httptest.Server {
	t.Helper()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = strings.TrimPrefix(tPublicAddress, "https://")
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	return front
}
