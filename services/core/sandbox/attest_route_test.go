package sandbox

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// SBX-02 (REQ-SBX-002; AGENT-16, AGENT-21, design v3.2 section 10): the readiness attestation route. The developer asks for a test and supplies no status: the route runs the four parts itself, through the real door, and only a run that passed all four issues an
// attestation, dated, expiring and bound to the deployment and its configuration. The scenarios for the four parts are a deployment setting with no default in code (OD-P-406).
const attest = "/sandbox/api/v1/readiness/attestations"

func attestHandler(p Ports, parts *ReadinessParts) http.Handler {
	return New(Config{OpenSignup: false, ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{Sessions: sessions{&dev}, Clock: clock.NewManual(t0), Ports: p, Deployments: testDeployments(), Readiness: parts})
}

type byScenario map[string]RunResult

func (b byScenario) Run(_ context.Context, _ Deployment, s Scenario) (RunResult, error) {
	return b[s.ID], nil
}

var four = &ReadinessParts{Read: "valid-workforce", Ask: "personal-confirmation", Act: "read-back-no-effect", Unknown: "timeout-after-send"}

func goodRuns() byScenario {
	return byScenario{
		"valid-workforce":       {Outcome: Execute, State: VerifiedHappened, Correlation: "c1"},
		"personal-confirmation": {Outcome: Hold, State: NotCommitted, Correlation: "c2"},
		"read-back-no-effect":   {Outcome: Execute, State: VerifiedDidNotHappen, Correlation: "c3"},
		"timeout-after-send":    {Outcome: Hold, State: SentResultUnknown, Correlation: "c4"},
	}
}

func TestADecurrentRunOfAllFourPartsIssuesADatedBoundAttestation(t *testing.T) {
	w := do(attestHandler(Ports{Runs: goodRuns()}, four), "POST", attest, `{"deployment_id":"dep_sbx"}`)
	b := w.Body.String()
	for _, want := range []string{`"rehearsal":false`, `"deployment_id":"dep_sbx"`, `"config_hash":"cfg1"`, `"issued_at":"` + t0.UTC().Format(time.RFC3339), `"expires_at":"` + t0.Add(time.Hour).UTC().Format(time.RFC3339), `"sufficient_to_act_alone":false`, `"read":"passed"`} {
		if w.Code != 200 || !strings.Contains(b, want) {
			t.Fatalf("%q missing: %d %s", want, w.Code, b)
		}
	}
}

func TestAFailedOrUnrunPartIssuesNothingAndSaysWhichPart(t *testing.T) {
	bad := goodRuns()
	bad["timeout-after-send"] = RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "c"}
	w := do(attestHandler(Ports{Runs: bad}, four), "POST", attest, `{"deployment_id":"dep_sbx"}`)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NOT_ALL_PASSED") || !strings.Contains(w.Body.String(), `"unknown":"failed"`) || strings.Contains(w.Body.String(), "expires_at") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestNoPartsOrNoRunnerIsUnavailableAndNeverAnAttestation(t *testing.T) {
	for name, h := range map[string]http.Handler{"no parts": attestHandler(Ports{Runs: goodRuns()}, nil), "no runner": attestHandler(Ports{}, four)} {
		w := do(h, "POST", attest, `{"deployment_id":"dep_sbx"}`)
		if w.Code != 503 || strings.Contains(w.Body.String(), "expires_at") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestTheRouteTakesNoStatusFromTheRequestAndRefusesProductionAndOtherWorkspaces(t *testing.T) {
	h := attestHandler(Ports{Runs: goodRuns()}, four)
	for _, body := range []string{`{"deployment_id":"dep_sbx","read":"passed"}`, `{"deployment_id":"dep_sbx","run_by":"decurrent"}`, `{}`, `nope`} {
		if w := do(h, "POST", attest, body); w.Code != 400 {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if w := do(h, "POST", attest, `{"deployment_id":"dep_prod"}`); w.Code != 403 {
		t.Errorf("production: %d", w.Code)
	}
	if w := do(h, "POST", attest, `{"deployment_id":"dep_else"}`); w.Code != 404 {
		t.Errorf("another workspace: %d", w.Code)
	}
}
