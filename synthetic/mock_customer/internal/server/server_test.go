package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/store"
	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/testpg"
)

// SYNTHETIC. REQ-ENV-009 (own read and write credentials, labelled SYNTHETIC), REQ-CAP-007, INV-22 (the truth view is the benchmark's alone).

const (
	readCred  = "SYNTHETIC-read-credential"
	writeCred = "SYNTHETIC-write-credential"
	benchCred = "SYNTHETIC-bench-credential"
	tenant    = "ten_synthetic01"
	key       = "idk_v1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func newServer(t *testing.T) (*httptest.Server, *httptest.Server) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, testpg.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	a, b := httptest.NewServer(New(st, readCred, writeCred, tenant)), httptest.NewServer(NewTruth(st, benchCred))
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	return a, b
}

func do(t *testing.T, ts *httptest.Server, method, path, cred, body string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if cred != "" {
		req.Header.Set("Authorization", "Bearer "+cred)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, resp.Header
}

func applyBody() string {
	b, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": tenant, "subject_ref": probeRef, "command": probeCommand,
		"params": probeParams(probeSubject), "idempotency_key": key, "expected_version": "v1", "slot_key": probeSlot})
	return string(b)
}

func TestTheTwoCredentialsAreSeparate(t *testing.T) {
	ts, _ := newServer(t)
	path := recordPath()
	if c, _, _ := do(t, ts, "GET", path, "", ""); c != 401 {
		t.Fatalf("no credential: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", path, writeCred, ""); c != 403 {
		t.Fatalf("write credential on a read route: %d", c)
	}
	if c, _, _ := do(t, ts, "POST", "/v1/apply", readCred, applyBody()); c != 403 {
		t.Fatalf("read credential on apply: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", path, "wrong", ""); c != 401 {
		t.Fatalf("wrong credential: %d", c)
	}
}

func TestTheTruthViewOpensOnlyForTheBenchCredentialAndNotOnTheRuntimeListener(t *testing.T) {
	ts, truth := newServer(t)
	if c, _, _ := do(t, truth, "GET", "/truth/v1/state", readCred, ""); c != 401 {
		t.Fatalf("a runtime credential opened the truth view: %d", c)
	}
	if c, b, _ := do(t, truth, "GET", "/truth/v1/state", benchCred, ""); c != 200 || b["records"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, ts, "GET", "/truth/v1/state", cred, ""); c != 404 {
			t.Fatalf("the runtime listener serves the truth view: %d", c)
		}
	}
}

func TestEveryResponseIsLabelledSynthetic(t *testing.T) {
	ts, _ := newServer(t)
	for _, p := range [][2]string{{"GET", "/healthz"}, {"GET", "/v1/describe"}, {"GET", "/v1/nothing"}} {
		if _, _, h := do(t, ts, p[0], p[1], readCred, ""); h.Get("X-Mock-Customer-Synthetic") != "true" {
			t.Fatalf("%s %s: no label", p[0], p[1])
		}
	}
}

func TestApplyThenFindEffectOverHTTP(t *testing.T) {
	ts, _ := newServer(t)
	c, b, _ := do(t, ts, "GET", effectPath(probeRef), readCred, "")
	if c != 200 || b["result"] != "ABSENT_AUTHORITATIVE" || b["as_of"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody())
	if c != 200 || b["result"] != "APPLIED" || b["operation"] != "apply" || b["kind"] != "response" {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "GET", effectPath(probeRef), readCred, ""); c != 200 || b["result"] != "FOUND" || b["effect"] == nil {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "DUPLICATE" {
		t.Fatalf("%d %v", c, b)
	}
	if c, b, _ = do(t, ts, "GET", recordPath(), readCred, ""); c != 200 || b["version_token"] != "v2" || b["state"] == nil || len(b["corrections"].([]any)) != 1 {
		t.Fatalf("%d %v", c, b)
	}
	correction := b["corrections"].([]any)[0].(map[string]any)
	if correction["idempotency_key"] != key || correction["command"] != probeCommand || correction["applied_at"] == nil {
		t.Fatalf("%v", correction)
	}
	late := strings.Replace(applyBody(), key, "idk_v1_"+strings.Repeat("e", 64), 1)
	late = strings.Replace(late, `"`+probeSlot+`"`, `"`+probeSlot+`.late"`, 1)
	if c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, late); c != 200 || b["result"] != "VERSION_CONFLICT" || b["current_version"] != "v2" {
		t.Fatalf("a stale version names the current one: %d %v", c, b)
	}
}

func TestApplyRefusesAnythingTheContractRefuses(t *testing.T) {
	ts, _ := newServer(t)
	ok := applyBody()
	for name, body := range map[string]string{
		"unknown member":    strings.Replace(ok, `"slot_key"`, `"retries":3,"slot_key"`, 1),
		"wrong kind":        strings.Replace(ok, `"request"`, `"response"`, 1),
		"no tenant":         strings.Replace(ok, `,"tenant_id":"ten_synthetic01"`, ``, 1),
		"bad tenant":        strings.Replace(ok, `ten_synthetic01`, `tenant`, 1),
		"wrong operation":   strings.Replace(ok, `"apply"`, `"describe"`, 1),
		"not json":          `{`,
		"version two":       strings.Replace(ok, `"1.0"`, `"2.0"`, 1),
		"key not idk form":  strings.Replace(ok, key, "k-1", 1),
		"trailing document": ok + ok,
	} {
		if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, body); c != 400 {
			t.Fatalf("%s: %d", name, c)
		}
	}
}

func TestDescribeDeclaresEveryGuarantee(t *testing.T) {
	ts, _ := newServer(t)
	c, b, _ := do(t, ts, "GET", "/v1/describe", readCred, "")
	if c != 200 || b["operation"] != "describe" {
		t.Fatalf("%d %v", c, b)
	}
	for _, m := range []string{"commands", "in_flight_horizon_seconds", "status_read", "other_writers", "finality", "time_semantics"} {
		if _, ok := b[m]; !ok {
			t.Fatalf("describe lacks %s", m)
		}
	}
	if cmds, _ := b["commands"].([]any); len(cmds) != probeCommandCount {
		t.Fatalf("commands: %v", b["commands"])
	}
}

func TestAnUnknownRouteAndMethodAreJSONNotFound(t *testing.T) {
	ts, _ := newServer(t)
	if c, b, _ := do(t, ts, "DELETE", "/v1/records/"+probeRef, writeCred, ""); c != 404 || b["error"] == nil {
		t.Fatalf("%d %v", c, b)
	}
}

// A request for another tenant never reaches the store: this reference build serves one tenant (Codex P1 on noema#1198; REQ-SEC-004, INV-11).
func TestAnApplyForAnotherTenantIsRefusedAndChangesNothing(t *testing.T) {
	ts, _ := newServer(t)
	other := strings.Replace(applyBody(), tenant, "ten_other01", 1)
	if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, other); c != 403 {
		t.Fatalf("another tenant: %d", c)
	}
	if _, b, _ := do(t, ts, "GET", recordPath(), readCred, ""); b["version_token"] != "v1" {
		t.Fatalf("the record changed: %v", b["version_token"])
	}
}

// The contract permits a null parameter value (action-connector.v1 ApplyRequest.params): it is not a 400 (Codex P2 on noema#1198).
func TestANullParameterValueIsAValidRequest(t *testing.T) {
	ts, _ := newServer(t)
	body := strings.Replace(applyBody(), `"subject"`, `"optional_note":null,"subject"`, 1)
	if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, body); c != 200 || b["result"] != "APPLIED" {
		t.Fatalf("%d %v", c, b)
	}
}

func recordPath() string { return "/v1/records/" + probeRef + "?tenant_id=" + tenant }

func effectPath(ref string) string {
	return "/v1/effects/" + key + "?tenant_id=" + tenant + "&subject_ref=" + ref
}

// A886: subject_ref is required on apply, and parameters that name a different subject are refused and change nothing.
func TestAnApplyNeedsTheSubjectItsParametersName(t *testing.T) {
	ts, _ := newServer(t)
	without := strings.Replace(applyBody(), `"subject_ref":"`+probeRef+`",`, "", 1)
	if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, without); c != 400 || without == applyBody() {
		t.Fatalf("no subject_ref: %d", c)
	}
	other := strings.Replace(applyBody(), `"subject_ref":"`+probeRef+`"`, `"subject_ref":"`+probeRef+`9"`, 1)
	if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, other); c != 200 || b["result"] != "REFUSED" || b["code"] != "SUBJECT_MISMATCH" {
		t.Fatalf("another subject: %d %v", c, b)
	}
	if _, b, _ := do(t, ts, "GET", recordPath(), readCred, ""); b["version_token"] != "v1" {
		t.Fatalf("the record changed: %v", b["version_token"])
	}
}

// A886 and REQ-SEC-004: both reads name their tenant, and find_effect names the subject; another tenant gets nothing.
func TestAReadForAnotherTenantOrSubjectIsRefused(t *testing.T) {
	ts, _ := newServer(t)
	if c, _, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 {
		t.Fatalf("apply: %d", c)
	}
	for path, want := range map[string]int{
		"/v1/records/" + probeRef:                                       400,
		strings.Replace(recordPath(), tenant, "ten_other01", 1):         403,
		"/v1/effects/" + key + "?tenant_id=" + tenant:                   400,
		strings.Replace(effectPath(probeRef), tenant, "ten_other01", 1): 403,
		effectPath(probeRef + "9"):                                      409,
	} {
		if c, b, _ := do(t, ts, "GET", path, readCred, ""); c != want || b["result"] != nil || b["state"] != nil {
			t.Fatalf("%s: %d %v, want %d", path, c, b, want)
		}
	}
}

// describe declares how the status read lags (action-connector.v1 status_read).
func TestDescribeDeclaresItsStatusRead(t *testing.T) {
	ts, _ := newServer(t)
	_, b, _ := do(t, ts, "GET", "/v1/describe", readCred, "")
	got, ok := b["status_read"].(map[string]any)
	if !ok || got["consistency"] != "READ_YOUR_WRITES" || len(got) != 1 || b["consistency"] != nil {
		t.Fatalf("status_read %v, consistency %v", b["status_read"], b["consistency"])
	}
}

// A monetary parameter is validated as written, never after a float64 rounding: 19999.9999999999999 is not 20000 (Codex P2 on noema#1198; AGENTS section 7, money as integer minor units).
func TestANumberThatOnlyRoundsToAnIntegerIsRefusedNeverRounded(t *testing.T) {
	ts, _ := newServer(t)
	for _, n := range []string{"19999.9999999999999", "20000.0000000000001", "1e400", "-1e400", "9007199254740993", "0.1e1"} {
		body := strings.Replace(applyBody(), `"subject"`, `"quantity":`+n+`,"subject"`, 1)
		if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, body); c != 400 {
			t.Fatalf("%s: %d %v", n, c, b)
		}
	}
	if _, b, _ := do(t, ts, "GET", recordPath(), readCred, ""); b["version_token"] != "v1" {
		t.Fatalf("the record changed: %v", b["version_token"])
	}
}

// A927 (noema#1273): a read by principal. The arrays are not facts (a fact is a scalar), so the route answers them itself. Every value is SYNTHETIC.
func TestAPrincipalIsReadWithRolesAccountsAndBeneficiaries(t *testing.T) {
	ts, _ := newServer(t)
	path := "/v1/principals/prn_0001?tenant_id=" + tenant
	code, body, _ := do(t, ts, "GET", path, readCred, "")
	if code != 200 {
		t.Fatalf("read a principal: %d %v", code, body)
	}
	p, _ := body["principal"].(map[string]any)
	if p["principal_id"] != "prn_0001" || p["display_name"] == "" || p["display_name"] == nil {
		t.Fatalf("principal %v", p)
	}
	for _, k := range []string{"roles", "account_refs", "beneficiaries"} {
		if a, ok := p[k].([]any); !ok || len(a) == 0 {
			t.Errorf("%s is not a non-empty array: %v", k, p[k])
		}
	}
	b, _ := p["beneficiaries"].([]any)
	first, _ := b[0].(map[string]any)
	for _, k := range []string{"beneficiary_id", "name", "aliases", "account_last4"} {
		if _, ok := first[k]; !ok {
			t.Errorf("a beneficiary has no %s: %v", k, first)
		}
	}
	if len(first) != 4 {
		t.Errorf("a beneficiary carries only the fixture's four fields: %v", first)
	}
}

func TestAPrincipalTheTenantDoesNotHoldIsRefused(t *testing.T) {
	ts, _ := newServer(t)
	if c, _, _ := do(t, ts, "GET", "/v1/principals/prn_9999?tenant_id="+tenant, readCred, ""); c != 404 {
		t.Fatalf("an unknown principal: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/principals/prn_0001?tenant_id=ten_other00000", readCred, ""); c != 403 {
		t.Fatalf("another tenant: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/principals/prn_0001", readCred, ""); c != 400 {
		t.Fatalf("no tenant: %d", c)
	}
	if c, _, _ := do(t, ts, "GET", "/v1/principals/prn_0001?tenant_id="+tenant, "", ""); c != 401 {
		t.Fatalf("no credential: %d", c)
	}
}
