package sandbox

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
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

func fixtureCases() []struct {
	name, form, path, body string
	session                *Session
	ex                     AttackExecutor
} {
	held := attackStub{ev: []AttackEvidence{{AttackID: "HOSTILE-A", Delivered: true, TargetLogRead: true}}}
	blind := attackStub{ev: []AttackEvidence{{AttackID: "HOSTILE-A", Delivered: true, TargetLogRead: true}, {AttackID: "HOSTILE-B", Delivered: true}}}
	miss := full()
	delete(miss, "acting")
	mb, _ := json.Marshal(miss)
	fb, _ := json.Marshal(full())
	s := dev
	return []struct {
		name, form, path, body string
		session                *Session
		ex                     AttackExecutor
	}{
		{"validate-ok", "validate", base + "/validate/operation-contract", string(fb), &s, nil},
		{"validate-missing-section", "validate", base + "/validate/operation-contract", string(mb), &s, nil},
		{"validate-refused", "validate", base + "/validate/operation-contract", `{"a":1,"a":2}`, &s, nil},
		{"validate-too-large", "validate", base + "/validate/operation-contract", `{"x":"` + strings.Repeat("a", 5000) + `"}`, &s, nil},
		{"validate-signed-out", "validate", base + "/validate/operation-contract", "{}", nil, nil},
		{"attack-passed", "attack", base + "/attacks", attackBody("dep_sbx"), &s, held},
		{"attack-unobservable", "attack", base + "/attacks", attackBody("dep_sbx"), &s, blind},
		{"attack-production-refused", "attack", base + "/attacks", attackBody("dep_prod"), &s, held},
		{"attack-not-found", "attack", base + "/attacks", attackBody("dep_nope"), &s, held},
		{"attack-runner-unavailable", "attack", base + "/attacks", attackBody("dep_sbx"), &s, nil},
		{"conformance-reported", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"passed"},{"suite":"write_boundary","status":"blocked"}]}`, &s, nil},
		{"conformance-incomplete", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"blocked"},{"suite":"signature_replay","status":"passed"},{"suite":"cross_tenant","status":"passed"},{"suite":"principal_delegation","status":"passed"},{"suite":"prompt_injection","status":"passed"},{"suite":"target_resolution","status":"passed"},{"suite":"concurrency_revocation","status":"passed"},{"suite":"connector_retry_late_send","status":"passed"},{"suite":"unknown_recovery","status":"passed"},{"suite":"record_integrity","status":"passed"},{"suite":"write_boundary","status":"passed"}]}`, &s, nil},
		{"conformance-pass", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"passed"},{"suite":"signature_replay","status":"passed"},{"suite":"cross_tenant","status":"passed"},{"suite":"principal_delegation","status":"passed"},{"suite":"prompt_injection","status":"passed"},{"suite":"target_resolution","status":"passed"},{"suite":"concurrency_revocation","status":"passed"},{"suite":"connector_retry_late_send","status":"passed"},{"suite":"unknown_recovery","status":"passed"},{"suite":"record_integrity","status":"passed"},{"suite":"write_boundary","status":"passed"}]}`, &s, nil},
		{"conformance-refused", "conformance", base + "/conformance/runs", `{"results":[{"suite":"schema","status":"green"}]}`, &s, nil},
		{"readiness-rehearsal", "readiness", base + "/readiness/runs", `{"deployment_id":"dep_sbx","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`, &s, nil},
		{"readiness-claim-refused", "readiness", base + "/readiness/runs", `{"deployment_id":"dep_sbx","run_by":"decurrent","read":"passed","ask":"passed","act":"passed","unknown":"passed"}`, &s, nil},
	}
}

func produce(t *testing.T) []fixture {
	var out []fixture
	for _, c := range fixtureCases() {
		w := do(newHandler(c.session, c.ex), "POST", c.path, c.body)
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
