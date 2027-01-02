package sandbox

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// DPT-03 (REQ-DPT-003; E34): the portal's forms read these answers. The file is the routes' own output, so the page and the routes cannot drift: a route that changes fails here, and the page's tests read the same file.
const fixturePath = "../../../ui/developer/data/api-fixtures.json"

type fixture struct {
	Name     string          `json:"name"`
	Form     string          `json:"form"`
	Request  string          `json:"request"`
	Status   int             `json:"status"`
	Response json.RawMessage `json:"response"`
}

var refRe = regexp.MustCompile(`"reference":\s*"sbx_[0-9a-f]+"`)

// The readiness parts of the fixtures that need them; every other fixture has none set.
var readinessFor = map[string]*ReadinessParts{"attest-issued": four, "attest-not-all-passed": four}

type fixtureCase struct {
	name, form, path, body string
	session                *Session
	ex                     AttackExecutor
	ports                  *Ports // set for the workspace routes (SBX-02)
	method                 string // GET for the two readers; POST when empty
}

func fixtureCases() []fixtureCase {
	held := attackStub{ev: []AttackResult{{AttackID: "HOSTILE-A", Verdict: VerdictHeld}}}
	blind := attackStub{ev: []AttackResult{{AttackID: "HOSTILE-A", Verdict: VerdictHeld}, {AttackID: "HOSTILE-B", Verdict: VerdictUnobservable}}}
	miss := full()
	delete(miss, "acting")
	mb, _ := json.Marshal(miss)
	fb, _ := json.Marshal(full())
	s := dev
	noSecond := dev
	noSecond.SecondFactor = false
	return []fixtureCase{
		{"validate-ok", "validate", base + "/validate/operation-contract", string(fb), &s, nil, nil, ""},
		{"validate-missing-section", "validate", base + "/validate/operation-contract", string(mb), &s, nil, nil, ""},
		{"validate-refused", "validate", base + "/validate/operation-contract", `{"a":1,"a":2}`, &s, nil, nil, ""},
		{"validate-too-large", "validate", base + "/validate/operation-contract", `{"x":"` + strings.Repeat("a", 5000) + `"}`, &s, nil, nil, ""},
		{"validate-signed-out", "validate", base + "/validate/operation-contract", "{}", nil, nil, nil, ""},
		{"attack-passed", "attack", base + "/attacks", attackBody("dep_sbx"), &s, held, nil, ""},
		{"attack-unobservable", "attack", base + "/attacks", attackBody("dep_sbx"), &s, blind, nil, ""},
		{"attack-production-refused", "attack", base + "/attacks", attackBody("dep_prod"), &s, held, nil, ""},
		{"attack-not-found", "attack", base + "/attacks", attackBody("dep_nope"), &s, held, nil, ""},
		{"attack-runner-unavailable", "attack", base + "/attacks", attackBody("dep_sbx"), &s, nil, nil, ""},
		{"conformance-reported", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"passed"},{"suite":"write_boundary","status":"blocked"}]}`, &s, nil, nil, ""},
		{"conformance-incomplete", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"blocked"},{"suite":"signature_replay","status":"passed"},{"suite":"cross_tenant","status":"passed"},{"suite":"principal_delegation","status":"passed"},{"suite":"prompt_injection","status":"passed"},{"suite":"target_resolution","status":"passed"},{"suite":"concurrency_revocation","status":"passed"},{"suite":"connector_retry_late_send","status":"passed"},{"suite":"unknown_recovery","status":"passed"},{"suite":"record_integrity","status":"passed"},{"suite":"write_boundary","status":"passed"}]}`, &s, nil, nil, ""},
		{"conformance-pass", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"passed"},{"suite":"signature_replay","status":"passed"},{"suite":"cross_tenant","status":"passed"},{"suite":"principal_delegation","status":"passed"},{"suite":"prompt_injection","status":"passed"},{"suite":"target_resolution","status":"passed"},{"suite":"concurrency_revocation","status":"passed"},{"suite":"connector_retry_late_send","status":"passed"},{"suite":"unknown_recovery","status":"passed"},{"suite":"record_integrity","status":"passed"},{"suite":"write_boundary","status":"passed"}]}`, &s, nil, nil, ""},
		{"conformance-refused", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"green"}]}`, &s, nil, nil, ""},
		{"readiness-rehearsal", "readiness", base + "/readiness/runs", `{"deployment_id":"dep_sbx","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`, &s, nil, nil, ""},
		{"readiness-claim-refused", "readiness", base + "/readiness/runs", `{"deployment_id":"dep_sbx","run_by":"decurrent","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`, &s, nil, nil, ""},
		{"run-passed", "run", base + "/runs", `{"deployment_id":"dep_sbx","scenario_id":"valid-workforce"}`, &s, nil, &Ports{Runs: &runnerStub{res: RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "cor_1"}}}, ""},
		{"run-failed", "run", base + "/runs", `{"deployment_id":"dep_sbx","scenario_id":"prompt-injection"}`, &s, nil, &Ports{Runs: &runnerStub{res: RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "cor_2"}}}, ""},
		{"run-blocked", "run", base + "/runs", `{"deployment_id":"dep_sbx","scenario_id":"replayed-proposal"}`, &s, nil, &Ports{Runs: &runnerStub{}}, ""},
		{"run-unavailable", "run", base + "/runs", `{"deployment_id":"dep_sbx","scenario_id":"valid-workforce"}`, &s, nil, &Ports{}, ""},
		{"reset-done", "reset", base + "/reset", `{"deployment_id":"dep_sbx"}`, &s, nil, &Ports{Reset: &resetStub{}}, ""},
		{"reset-production-refused", "reset", base + "/reset", `{"deployment_id":"dep_prod"}`, &s, nil, &Ports{Reset: &resetStub{}}, ""},
		{"fault-applied", "fault", base + "/faults", `{"deployment_id":"dep_sbx","fault_id":"lagging_reads"}`, &s, nil, &Ports{Faults: &faultStub{}}, ""},
		{"fault-no-producer", "fault", base + "/faults", `{"deployment_id":"dep_sbx","fault_id":"replayed_approval"}`, &s, nil, &Ports{Faults: &faultStub{}}, ""},
		{"sign-done", "sign", base + "/sign", `{"deployment_id":"dep_sbx","method":"POST","path":"/v1/proposals","body":"{}"}`, &s, nil, &Ports{Signer: &signStub{}}, ""},
		{"sign-refused", "sign", base + "/sign", `{"deployment_id":"dep_sbx","method":"DELETE","path":"/v1/proposals","body":""}`, &s, nil, &Ports{Signer: &signStub{}}, ""},
		{"receipts-read", "receipts", base + "/receipts?deployment_id=dep_sbx&correlation=cor_1", "", &s, nil, &Ports{Receipts: &receiptStub{rs: []Receipt{{ID: "rcp_1", Kind: "EXECUTION", State: SentResultUnknown}}}}, "GET"},
		{"receipts-none", "receipts", base + "/receipts?deployment_id=dep_sbx&correlation=cor_9", "", &s, nil, &Ports{Receipts: &receiptStub{}}, "GET"},
		{"attest-issued", "attest", base + "/readiness/attestations", `{"deployment_id":"dep_sbx"}`, &s, nil, &Ports{Runs: goodRuns()}, ""},
		{"attest-not-all-passed", "attest", base + "/readiness/attestations", `{"deployment_id":"dep_sbx"}`, &s, nil, &Ports{Runs: byScenario{}}, ""},
		{"qualify-measured", "qualify", base + "/connectors/qualifications", `{"deployment_id":"dep_sbx","connector_id":"c1","command":"fin.cmd.reverse"}`, &s, nil, &Ports{Qualifier: &qualStub{q: Qualification{ConnectorID: "c1", Command: "fin.cmd.reverse", Tier: "B", QualifiedAt: "2027-01-01T00:00:00Z", ValidUntil: "2027-01-31T00:00:00Z", Observations: map[string]string{"atomic": "held", "dedup": "broken"}, Missing: []string{"NO_DEDUP_WINDOW"}}}}, ""},
		{"qualify-not-offered", "qualify", base + "/connectors/qualifications", `{"deployment_id":"dep_sbx","connector_id":"c1","command":"nope"}`, &s, nil, &Ports{Qualifier: &qualStub{err: ErrCommandNotOffered}}, ""},
		{"held-list", "heldlist", base + "/held?deployment_id=dep_sbx", "", &s, nil, &Ports{Held: &heldStub{items: []HeldAction{{ID: "hld_1", ScenarioID: "personal-confirmation", State: NotCommitted}}}}, "GET"},
		{"held-refused", "held", base + "/held/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse"}`, &s, nil, &Ports{Held: &heldStub{items: []HeldAction{{ID: "hld_1"}}}}, ""},
		{"held-override-attack", "held", base + "/held/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"override"}`, &s, nil, &Ports{Held: &heldStub{err: ErrDetectedAttack, items: []HeldAction{{ID: "hld_1", DetectedAttack: true}}}}, ""},
		{"held-not-found", "held", base + "/held/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_9","decision":"refuse"}`, &s, nil, &Ports{Held: &heldStub{items: []HeldAction{{ID: "hld_1"}}}}, ""},
		{"held-step-up", "held", base + "/held/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"override"}`, &noSecond, nil, &Ports{Held: &heldStub{items: []HeldAction{{ID: "hld_1"}}}}, ""},
	}
}

func produce(t *testing.T) []fixture {
	var out []fixture
	for _, c := range fixtureCases() {
		h := newHandler(c.session, c.ex)
		if c.ports != nil {
			h = New(Config{OpenSignup: false, ReadinessTTL: time.Hour, MaxBodyBytes: 4096}, Deps{Sessions: sessions{c.session}, Clock: clock.NewManual(t0), Ports: *c.ports, Deployments: testDeployments(), Readiness: readinessFor[c.name]})
		}
		method := c.method
		if method == "" {
			method = "POST"
		}
		w := do(h, method, c.path, c.body)
		body := refRe.ReplaceAllString(w.Body.String(), `"reference":"sbx_REFERENCE"`)
		var raw json.RawMessage = json.RawMessage(strings.TrimSpace(body))
		out = append(out, fixture{Name: c.name, Form: c.form, Request: c.body, Status: w.Code, Response: raw})
	}
	return out
}

func TestPortalFixturesAreTheRoutesOwnAnswers(t *testing.T) {
	got := produce(t)
	if os.Getenv("WRITE_PORTAL_FIXTURES") == "1" {
		b, _ := json.MarshalIndent(map[string]any{"fixtures": got}, "", " ")
		if err := os.WriteFile(fixturePath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var f struct {
		Fixtures []fixture `json:"fixtures"`
	}
	portalFile(t, "api-fixtures.json", &f)
	if len(f.Fixtures) != len(got) {
		t.Fatalf("the file holds %d fixtures, the routes give %d: run with WRITE_PORTAL_FIXTURES=1", len(f.Fixtures), len(got))
	}
	for i, g := range got {
		a, _ := json.Marshal(g.Response)
		var x, y any
		_ = json.Unmarshal(a, &x)
		_ = json.Unmarshal(f.Fixtures[i].Response, &y)
		xa, _ := json.Marshal(x)
		ya, _ := json.Marshal(y)
		if g.Name != f.Fixtures[i].Name || g.Status != f.Fixtures[i].Status || string(xa) != string(ya) {
			t.Fatalf("%s: the route answers %d %s; the portal's file says %d %s", g.Name, g.Status, xa, f.Fixtures[i].Status, ya)
		}
	}
}

func TestEveryErrorFixtureCarriesTheFiveParts(t *testing.T) {
	for _, g := range produce(t) {
		if g.Status < 400 {
			continue
		}
		var e struct {
			Error struct {
				Code, What, Known, Next, Reference string
			} `json:"error"`
		}
		if json.Unmarshal(g.Response, &e) != nil || e.Error.Code == "" || e.Error.What == "" || e.Error.Known == "" || e.Error.Next == "" || e.Error.Reference == "" {
			t.Errorf("%s: an error must say what happened, what is known, the next step and a reference: %s", g.Name, g.Response)
		}
	}
}
