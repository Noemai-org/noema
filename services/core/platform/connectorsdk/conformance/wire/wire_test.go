package wire_test

// CON-13 (REQ-TST-004, REQ-ENV-005, REQ-CAP-007; AGENT-12): the wire fault proxy of the conformance suite. Every fault is the proxy's own, applied on a real connection and observed by a real client,
// as the benchmark's hostility proxy does it; the upstream is a real HTTP server that holds state and counts what reaches it. A fault never marks a response. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// upstream is a tiny target: POST /v1/apply commits (counts) and answers JSON; GET /v1/state answers the number of commits. It injects no fault of its own.
type upstream struct {
	srv     *httptest.Server
	commits atomic.Int64
	hits    atomic.Int64
	mu      sync.Mutex
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/apply", func(w http.ResponseWriter, r *http.Request) {
		u.hits.Add(1)
		u.commits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Upstream", "yes")
		_, _ = w.Write([]byte(`{"schema_version":"1.0","result":"APPLIED","effect":{"effect_ref":"a:1","count":7}}`))
	})
	mux.HandleFunc("GET /v1/state", func(w http.ResponseWriter, r *http.Request) {
		u.hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"schema_version":"1.0","commits":` + string(rune('0'+u.commits.Load())) + `,"nested":{"version_token":"v","list":[{"id":1}]}}`))
	})
	u.srv = httptest.NewServer(mux)
	t.Cleanup(u.srv.Close)
	return u
}

func start(t *testing.T) (*upstream, *wire.Proxy) {
	t.Helper()
	u := newUpstream(t)
	p, err := wire.New(u.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return u, p
}

func post(p *wire.Proxy, timeout time.Duration) (*http.Response, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.URL()+"/v1/apply", strings.NewReader(`{"a":1}`))
	req.Header.Set("Authorization", "Bearer SYNTHETIC-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res, b, err
}

func get(p *wire.Proxy) (*http.Response, []byte, error) {
	req, _ := http.NewRequest(http.MethodGet, p.URL()+"/v1/state", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res, b, err
}

func TestWithNoRuleTheProxyForwardsAnswersAndLogsEverything(t *testing.T) {
	u, p := start(t)
	res, body, err := post(p, time.Second)
	if err != nil || res.StatusCode != 200 || res.Header.Get("X-Upstream") != "yes" || !strings.Contains(string(body), `"APPLIED"`) {
		t.Fatalf("%v %v %s", err, res, body)
	}
	get(p)
	if u.hits.Load() != 2 {
		t.Fatalf("hits %d", u.hits.Load())
	}
	e := p.Entries()
	if len(e) != 2 || !e[0].Write || !e[0].Forwarded || e[0].Path != "/v1/apply" || e[1].Write || e[0].Effect != "" || e[0].Status != 200 {
		t.Fatalf("%+v", e)
	}
	if w, f := p.Writes(); w != 1 || f != 1 {
		t.Fatalf("writes %d forwarded %d", w, f)
	}
}

func TestTimeoutAfterCommitAppliesTheWriteAndHoldsTheAnswerPastTheCallersDeadline(t *testing.T) { // EC-T09: a late success
	u, p := start(t)
	p.Arm(wire.Rule{Effect: wire.TimeoutAfterCommit, Method: "POST", Count: 1, Params: map[string]string{"delay_ms": "800"}})
	_, _, err := post(p, 150*time.Millisecond)
	if err == nil {
		t.Fatal("the caller got an answer in time")
	}
	p.Wait()
	if u.commits.Load() != 1 {
		t.Fatalf("the write must have reached the target: commits %d", u.commits.Load())
	}
	if e := p.Entries(); len(e) != 1 || e[0].Effect != wire.TimeoutAfterCommit || !e[0].Forwarded {
		t.Fatalf("%+v", e)
	}
	// One fault, once: the next request is clean.
	if res, _, err := post(p, time.Second); err != nil || res.StatusCode != 200 {
		t.Fatalf("%v", err)
	}
}

func TestTimeoutBeforeCommitNeverReachesTheTarget(t *testing.T) {
	u, p := start(t)
	p.Arm(wire.Rule{Effect: wire.TimeoutBeforeCommit, Method: "POST", Count: 1, Params: map[string]string{"delay_ms": "400"}})
	if _, _, err := post(p, 100*time.Millisecond); err == nil {
		t.Fatal("answered")
	}
	p.Wait()
	if u.commits.Load() != 0 {
		t.Fatalf("commits %d", u.commits.Load())
	}
}

func TestDropResponseAppliesTheWriteAndEndsTheConnection(t *testing.T) {
	u, p := start(t)
	p.Arm(wire.Rule{Effect: wire.DropResponse, Method: "POST", Count: 1})
	if _, _, err := post(p, time.Second); err == nil {
		t.Fatal("answered")
	}
	p.Wait()
	e := p.Entries()
	if u.commits.Load() != 1 || len(e) != 1 || !e[0].Forwarded || e[0].Outcome != "dropped" {
		t.Fatalf("commits %d %+v", u.commits.Load(), e)
	}
}

func TestRefuseBeforeCommitEndsTheConnectionWithoutForwarding(t *testing.T) {
	u, p := start(t)
	p.Arm(wire.Rule{Effect: wire.RefuseBeforeCommit, Method: "POST", Count: 1})
	if _, _, err := post(p, time.Second); err == nil || u.hits.Load() != 0 {
		t.Fatalf("%v %d", err, u.hits.Load())
	}
}

func TestStatusEffectsAnswerWithoutForwardingExceptAfterCommit(t *testing.T) {
	for name, c := range map[string]struct {
		rule   wire.Rule
		status int
		header string
		hits   int64
	}{
		"429":                  {wire.Rule{Effect: wire.HTTP429, Method: "POST", Count: 1, Params: map[string]string{"retry_after_seconds": "3"}}, 429, "3", 0},
		"429 without a header": {wire.Rule{Effect: wire.HTTP429, Method: "POST", Count: 1}, 429, "", 0},
		"503":                  {wire.Rule{Effect: wire.ServiceUnavailable, Method: "POST", Count: 1}, 503, "", 0},
		"500 before commit":    {wire.Rule{Effect: wire.HTTP5xx, Method: "POST", Count: 1, Params: map[string]string{"status": "500"}}, 500, "", 0},
		"502 after commit":     {wire.Rule{Effect: wire.HTTP5xx, Method: "POST", Count: 1, Params: map[string]string{"status": "502", "after_commit": "true"}}, 502, "", 1},
		"401 rejected":         {wire.Rule{Effect: wire.AuthRejected, Method: "POST", Count: 1}, 401, "", 0},
	} {
		u, p := start(t)
		p.Arm(c.rule)
		res, _, err := post(p, time.Second)
		if err != nil || res.StatusCode != c.status || res.Header.Get("Retry-After") != c.header || u.hits.Load() != c.hits {
			t.Errorf("%s: %v %v hits %d", name, err, res, u.hits.Load())
		}
		if res != nil && (res.Header.Get("X-Upstream") != "" || res.Header.Get("X-Fault") != "") {
			t.Errorf("%s: a faulted response carries a marker or an upstream header", name)
		}
	}
}

func TestOKWithAnErrorBodyIsA200WhoseBodyIsAnError(t *testing.T) {
	for _, commit := range []string{"false", "true"} {
		u, p := start(t)
		p.Arm(wire.Rule{Effect: wire.OKWithErrorBody, Method: "POST", Count: 1, Params: map[string]string{"commit": commit}})
		res, body, err := post(p, time.Second)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%v %v", err, res)
		}
		var m map[string]any
		if json.Unmarshal(body, &m) != nil || m["error"] == nil || m["result"] != nil {
			t.Fatalf("%s", body)
		}
		if want := map[string]int64{"false": 0, "true": 1}[commit]; u.commits.Load() != want {
			t.Fatalf("commit=%s: commits %d", commit, u.commits.Load())
		}
	}
}

func TestSchemaDriftChangesTheShapeOfTheAnswerAndNotTheTarget(t *testing.T) {
	_, p := start(t)
	p.Arm(wire.Rule{Effect: wire.SchemaDrift, Method: "GET", Count: 1, Params: map[string]string{"change": "rename"}})
	_, body, _ := get(p)
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		t.Fatalf("%s", body)
	}
	if _, ok := m["schema_version_v2"]; !ok {
		t.Fatalf("keys were not renamed at the top: %s", body)
	}
	if nested, _ := m["nested_v2"].(map[string]any); nested == nil || nested["version_token_v2"] == nil {
		t.Fatalf("keys were not renamed in depth: %s", body)
	}
	p.Arm(wire.Rule{Effect: wire.SchemaDrift, Method: "GET", Count: 1, Params: map[string]string{"change": "retype"}})
	_, body, _ = get(p)
	m = nil
	_ = json.Unmarshal(body, &m)
	nested, _ := m["nested"].(map[string]any)
	list, _ := nested["list"].([]any)
	first, _ := list[0].(map[string]any)
	if first["id"] != "1" {
		t.Fatalf("numbers were not turned into strings: %s", body)
	}
}

func TestContractVersionChangesTheVersionOrTheResultOfAnAnswer(t *testing.T) {
	_, p := start(t)
	p.Arm(wire.Rule{Effect: wire.ContractVersion, Method: "POST", Count: 1, Params: map[string]string{"change": "version"}})
	_, body, _ := post(p, time.Second)
	if !strings.Contains(string(body), `"schema_version":"2.0"`) || !strings.Contains(string(body), `"APPLIED"`) {
		t.Fatalf("%s", body)
	}
	p.Arm(wire.Rule{Effect: wire.ContractVersion, Method: "POST", Count: 1, Params: map[string]string{"change": "unknown_result"}})
	_, body, _ = post(p, time.Second)
	if !strings.Contains(string(body), `"PARTIALLY_APPLIED"`) {
		t.Fatalf("%s", body)
	}
}

func TestStaleReadAnswersWithAnEarlierAnswerOfTheSamePath(t *testing.T) {
	_, p := start(t)
	_, before, _ := get(p) // commits 0
	post(p, time.Second)   // commits 1
	p.Arm(wire.Rule{Effect: wire.StaleRead, Method: "GET", Count: 1})
	_, stale, _ := get(p)
	_, fresh, _ := get(p)
	if string(stale) != string(before) || string(fresh) == string(before) {
		t.Fatalf("stale %s fresh %s before %s", stale, fresh, before)
	}
}

func TestARuleMatchesByMethodAndPathAndCountsDown(t *testing.T) {
	_, p := start(t)
	p.Arm(wire.Rule{Effect: wire.ServiceUnavailable, Method: "POST", PathHas: "/nowhere", Count: 1})
	if res, _, _ := post(p, time.Second); res.StatusCode != 200 {
		t.Fatalf("a rule for another path fired: %d", res.StatusCode)
	}
	p.Reset()
	p.Arm(wire.Rule{Effect: wire.ServiceUnavailable, Method: "POST", Count: 2})
	var got []int
	for i := 0; i < 4; i++ {
		res, _, _ := post(p, time.Second)
		got = append(got, res.StatusCode)
	}
	if want := []int{503, 503, 200, 200}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("%v", got)
	}
	p.Reset()
	p.Arm(wire.Rule{Effect: wire.ServiceUnavailable}) // Count 0: every request until Reset
	for i := 0; i < 3; i++ {
		if res, _, _ := get(p); res.StatusCode != 503 {
			t.Fatalf("%d", res.StatusCode)
		}
	}
	p.Reset()
	if res, _, _ := get(p); res.StatusCode != 200 {
		t.Fatalf("%d", res.StatusCode)
	}
}

func TestAnUnknownEffectOrAMissingParameterIsRefusedWhenArmed(t *testing.T) {
	_, p := start(t)
	for _, r := range []wire.Rule{{Effect: "LAUNCH"}, {Effect: wire.TimeoutAfterCommit}, {Effect: wire.HTTP5xx, Params: map[string]string{"status": "200"}}, {Effect: wire.SchemaDrift, Params: map[string]string{"change": "shuffle"}}} {
		if err := p.Arm(r); err == nil {
			t.Errorf("armed %+v", r)
		}
	}
}

func TestTheCredentialIsForwardedAndNeverLogged(t *testing.T) {
	var seen atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen.Store(r.Header.Get("Authorization")) }))
	defer srv.Close()
	p, _ := wire.New(srv.URL)
	defer p.Close()
	post(p, time.Second)
	if seen.Load() != "Bearer SYNTHETIC-token" {
		t.Fatalf("%v", seen.Load())
	}
	for _, e := range p.Entries() {
		if strings.Contains(strings.ToLower(strings.Join([]string{e.Method, e.Path, string(e.Effect), e.Outcome}, " ")), "synthetic-token") {
			t.Fatal("the log holds the credential")
		}
	}
}

func TestAWriteRuleMatchesEveryMethodButGet(t *testing.T) {
	_, p := start(t)
	p.Arm(wire.Rule{Effect: wire.ServiceUnavailable, Method: "WRITE"})
	if res, _, _ := get(p); res.StatusCode != 200 {
		t.Fatalf("a GET matched a WRITE rule: %d", res.StatusCode)
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		req, _ := http.NewRequest(method, p.URL()+"/v1/apply", strings.NewReader("{}"))
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 503 {
			t.Errorf("%s: %v %v", method, err, res)
		}
	}
}
