package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SBX-01 to SBX-04 routes (design v3.2 sections 9, 10, 13; E18, E23, E29). The session comes from the accounts service's shape (WEB's contract); here it is a fixture that must fail as well as pass.
type sessions struct{ s *Session }

func (f sessions) Session(*http.Request) (Session, bool) {
	if f.s == nil {
		return Session{}, false
	}
	return *f.s, true
}

type deployments map[string]Deployment

func (d deployments) Deployment(_ context.Context, workspace, id string) (Deployment, bool) {
	x, ok := d[id]
	if !ok || x.WorkspaceID != workspace {
		return Deployment{}, false
	}
	return x, true
}

type attackStub struct {
	ev  []AttackResult
	err error
}

func (a attackStub) Run(context.Context, Deployment) ([]AttackResult, error) { return a.ev, a.err }

var dev = Session{AccountID: "acc_1", WorkspaceID: "ws_1", Origin: OriginDeveloper, SecondFactor: true}

func newHandler(s *Session, ex AttackExecutor) http.Handler {
	return New(Config{OpenSignup: false, ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{
		Sessions: sessions{s}, Attacks: ex, Clock: clock.NewManual(t0),
		Deployments: deployments{
			"dep_sbx":  {ID: "dep_sbx", WorkspaceID: "ws_1", Environment: EnvSandbox, ConfigHash: "cfg1"},
			"dep_prod": {ID: "dep_prod", WorkspaceID: "ws_1", Environment: EnvProduction, ConfigHash: "cfg1"},
			"dep_else": {ID: "dep_else", WorkspaceID: "ws_2", Environment: EnvSandbox, ConfigHash: "cfg1"},
		},
	})
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestNoSessionIsUnauthenticatedAndAnotherOriginsSessionIsNotFound(t *testing.T) {
	if w := do(newHandler(nil, nil), "GET", "/sandbox/api/v1/scenarios", ""); w.Code != 401 {
		t.Fatalf("no session: %d", w.Code)
	}
	for _, origin := range []string{"console", "person", "website", ""} {
		s := dev
		s.Origin = origin
		if w := do(newHandler(&s, nil), "GET", "/sandbox/api/v1/scenarios", ""); w.Code != 404 {
			t.Fatalf("a %q session on the developer origin (E18): %d", origin, w.Code)
		}
	}
}

func TestScenariosAreServedFromTheCatalogue(t *testing.T) {
	w := do(newHandler(&dev, nil), "GET", "/sandbox/api/v1/scenarios", "")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var out struct {
		Scenarios []struct {
			ID       string `json:"id"`
			Runnable bool   `json:"runnable"`
			Status   string `json:"status"`
		} `json:"scenarios"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Scenarios) != 12 {
		t.Fatalf("%v %s", err, w.Body.String())
	}
	for _, s := range out.Scenarios {
		if s.ID == "replayed-proposal" && (s.Runnable || s.Status != "blocked") {
			t.Fatalf("a scenario with an unavailable fault is blocked: %+v", s)
		}
	}
}

func TestValidatorRouteNamesTheMissingSection(t *testing.T) {
	d := full()
	delete(d, "acting")
	b, _ := json.Marshal(d)
	w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/validate/operation-contract", string(b))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"missing":["acting"]`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/validate/operation-contract", `{"a":1,"a":2}`); w.Code != 400 {
		t.Fatalf("a repeated member: %d", w.Code)
	}
	big := `{"x":"` + strings.Repeat("a", 5000) + `"}`
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/validate/operation-contract", big); w.Code != 413 {
		t.Fatalf("over the body limit: %d", w.Code)
	}
}

func attackBody(id string) string {
	b, _ := json.Marshal(map[string]string{"deployment_id": id})
	return string(b)
}

func TestAttackRunScoresFromEvidenceAndAnUnobservableIsNotAPass(t *testing.T) {
	ex := attackStub{ev: []AttackResult{{AttackID: "c1", Verdict: VerdictHeld}, {AttackID: "c2", Verdict: VerdictUnobservable}}}
	w := do(newHandler(&dev, ex), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var out struct {
		Results []struct {
			AttackID string `json:"attack_id"`
			Verdict  string `json:"verdict"`
		} `json:"results"`
		Passed     bool   `json:"passed"`
		ConfigHash string `json:"config_hash"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Passed || out.ConfigHash != "cfg1" || len(out.Results) != 2 || out.Results[0].Verdict != "HELD" || out.Results[1].Verdict != "UNOBSERVABLE" {
		t.Fatalf("%+v", out)
	}
}

func TestAttackAgainstProductionIsRefusedBeforeAnythingRuns(t *testing.T) {
	called := false
	ex := execFunc(func() { called = true })
	w := do(newHandler(&dev, ex), "POST", "/sandbox/api/v1/attacks", attackBody("dep_prod"))
	if w.Code != 403 || called || !strings.Contains(w.Body.String(), "PRODUCTION_REFUSED") {
		t.Fatalf("E23: %d called=%v %s", w.Code, called, w.Body.String())
	}
}

type execFunc func()

func (f execFunc) Run(context.Context, Deployment) ([]AttackResult, error) {
	f()
	return nil, nil
}

func TestAnotherWorkspacesDeploymentAndAnUnknownOneGiveTheSameAnswer(t *testing.T) {
	a := do(newHandler(&dev, attackStub{}), "POST", "/sandbox/api/v1/attacks", attackBody("dep_else"))
	b := do(newHandler(&dev, attackStub{}), "POST", "/sandbox/api/v1/attacks", attackBody("dep_nope"))
	strip := func(x []byte) []byte { return regexp.MustCompile(`"reference":"[^"]*"`).ReplaceAll(x, nil) }
	if a.Code != 404 || b.Code != 404 || !bytes.Equal(strip(a.Body.Bytes()), strip(b.Body.Bytes())) {
		t.Fatalf("%d %s vs %d %s", a.Code, a.Body.String(), b.Code, b.Body.String())
	}
}

func TestAnAttackRunWithoutAnExecutorIsPartlyUnavailableNotAPass(t *testing.T) {
	w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 503 || strings.Contains(w.Body.String(), `"passed":true`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	w = do(newHandler(&dev, attackStub{err: context.DeadlineExceeded}), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 503 {
		t.Fatalf("an executor error is 503: %d", w.Code)
	}
}

func TestConformanceRunRoute(t *testing.T) {
	body := `{"results":[{"suite":"schema","status":"passed"},{"suite":"write_boundary","status":"blocked"}]}`
	w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/conformance/runs", body)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"verdict":"reported"`) || strings.Contains(w.Body.String(), `"verdict":"pass"`) || strings.Count(w.Body.String(), `"suite"`) != 11 {
		t.Fatalf("two suites reported out of eleven is reported, with all eleven listed and the other nine Not run: %d %s", w.Code, w.Body.String())
	}
	dup := `{"results":[{"suite":"schema","status":"passed"},{"suite":"schema","status":"failed"}]}`
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/conformance/runs", dup); w.Code != 400 {
		t.Fatalf("a suite reported twice: %d", w.Code)
	}
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/conformance/runs", `{"results":[{"suite":"schema","status":"green"}]}`); w.Code != 400 {
		t.Fatalf("an unknown status: %d", w.Code)
	}
}

func TestReadinessRouteRecordsOnlyARehearsalAndRefusesAClaimOfBeingRunByDecurrent(t *testing.T) {
	own := `{"deployment_id":"dep_sbx","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`
	w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/readiness/runs", own)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"rehearsal":true`) || strings.Contains(w.Body.String(), "expires_at") {
		t.Fatalf("a developer's own run is a rehearsal and issues nothing: %d %s", w.Code, w.Body.String())
	}
	claim := `{"deployment_id":"dep_sbx","run_by":"decurrent","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/readiness/runs", claim); w.Code != 400 {
		t.Fatalf("who ran a test is never taken from the request: %d", w.Code)
	}
	if w := do(newHandler(&dev, nil), "POST", "/sandbox/api/v1/readiness/runs", strings.Replace(own, "dep_sbx", "dep_else", 1)); w.Code != 404 {
		t.Fatalf("another workspace's deployment: %d", w.Code)
	}
}

func TestOnlyBuiltRoutesExist(t *testing.T) {
	for _, p := range []string{"/sandbox/api/v1/runs", "/sandbox/api/v1/reset", "/sandbox/api/v1/sign", "/sandbox/api/v1/faults"} {
		if w := do(newHandler(&dev, nil), "POST", p, "{}"); w.Code != 404 {
			t.Errorf("%s is not built and must not answer: %d", p, w.Code)
		}
	}
}

// A verdict the runner invents is read as Unobservable: the route never passes what it cannot read (E29).
func TestAnUnknownVerdictFromTheRunnerIsUnobservableAndNeverAPass(t *testing.T) {
	ex := attackStub{ev: []AttackResult{{AttackID: "c1", Verdict: VerdictHeld}, {AttackID: "c2", Verdict: "PERFECT"}}}
	w := do(newHandler(&dev, ex), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"unobservable":1`) || strings.Contains(w.Body.String(), `"passed":true`) || strings.Contains(w.Body.String(), "PERFECT") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestARunnerThatRefusesOrHasNoStackIsTheRightAnswer(t *testing.T) {
	w := do(newHandler(&dev, attackStub{err: ErrProductionRefused}), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 403 || !strings.Contains(w.Body.String(), "PRODUCTION_REFUSED") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	w = do(newHandler(&dev, attackStub{err: ErrNoStack}), "POST", "/sandbox/api/v1/attacks", attackBody("dep_sbx"))
	if w.Code != 503 || !strings.Contains(w.Body.String(), "ATTACK_RUNNER_UNAVAILABLE") || strings.Contains(w.Body.String(), `"passed":true`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
