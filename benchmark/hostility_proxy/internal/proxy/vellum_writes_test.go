package proxy_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/numbers"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/proxy"
)

// ENV-21, REQ-ENV-005, REQ-ENV-011, A878, A903. The Vellum write routes are the ones the mocks serve (POST /v1/apply) and the ones the Fineract adapter sends. Releasing a hold is never forwarded.
// The proxy logs attempts: one line per forwarded write, each retry its own line. Effects are never counted from that log (A903). SYNTHETIC.

type writeRig struct {
	t          *testing.T
	front, ctl *httptest.Server
	upstream   *httptest.Server
	mu         sync.Mutex
	seen       []string
}

func newWriteRig(t *testing.T) *writeRig {
	t.Helper()
	r := &writeRig{t: t}
	r.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.seen = append(r.seen, q.Method+" "+q.URL.RequestURI())
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(r.upstream.Close)
	table := vellumTable(t)
	base, _ := url.Parse(r.upstream.URL)
	ups := map[string]*url.URL{}
	for _, name := range table.UpstreamNames() {
		ups[name] = base
	}
	mapper, err := numbers.New([]byte(numberKey))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := proxy.New(proxy.Options{Routes: table, Upstreams: ups, Numbers: mapper, BenchToken: benchToken, Log: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	r.front, r.ctl = httptest.NewServer(srv.DataHandler()), httptest.NewServer(srv.ControlHandler())
	t.Cleanup(r.front.Close)
	t.Cleanup(r.ctl.Close)
	return r
}

func (r *writeRig) call(base, method, path, body, token string) (int, string) {
	r.t.Helper()
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return 0, ""
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (r *writeRig) send(method, path, body string) int {
	code, _ := r.call(r.front.URL, method, path, body, "")
	return code
}

type attempt struct {
	Seq               int    `json:"seq"`
	Target            string `json:"target"`
	Operation         string `json:"operation"`
	RouteClass        string `json:"route_class"`
	Method            string `json:"method"`
	IdempotencyKeySHA string `json:"idempotency_key_sha256"`
	ResponseClass     string `json:"response_class"`
	SentAt            string `json:"sent_at"`
	DoneAt            string `json:"done_at"`
}

func (r *writeRig) attempts() []attempt {
	r.t.Helper()
	code, body := r.call(r.ctl.URL, "GET", "/control/v1/attempts", "", benchToken)
	var v struct {
		Entries []attempt `json:"entries"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &v) != nil {
		r.t.Fatalf("attempts: %d %s", code, body)
	}
	return v.Entries
}

const fin = "/vellum/fineract/v1/savingsaccounts/12/transactions"

func TestTheVellumWriteRoutesAreForwarded(t *testing.T) {
	r := newWriteRig(t)
	for _, c := range []struct{ method, path, want string }{
		{"POST", "/vellum/ledger/v1/apply", "POST /v1/apply"},
		{"POST", "/vellum/customer/v1/apply", "POST /v1/apply"},
		{"POST", "/vellum/record/v1/apply", "POST /v1/apply"},
		{"POST", fin + "?command=deposit", "POST /v1/savingsaccounts/12/transactions?command=deposit"},
		{"POST", fin + "?command=holdAmount", "POST /v1/savingsaccounts/12/transactions?command=holdAmount"},
		{"POST", fin + "/7?command=undo", "POST /v1/savingsaccounts/12/transactions/7?command=undo"},
		{"PUT", "/vellum/fineract/v1/clients/5", "PUT /v1/clients/5"},
	} {
		before := len(r.seen)
		if got := r.send(c.method, c.path, `{}`); got != 200 || len(r.seen) != before+1 || r.seen[len(r.seen)-1] != c.want {
			t.Errorf("%s %s: %d, upstream saw %v", c.method, c.path, got, r.seen[before:])
		}
	}
}

func TestACommandThatIsNotListedIsNeverForwarded(t *testing.T) {
	r := newWriteRig(t)
	for _, path := range []string{
		fin + "/7?command=releaseAmount", fin + "/7?command=undo&command=releaseAmount", fin + "/7?command=undo&comm%61nd=releaseAmount",
		fin + "/7?command=undo;command=releaseAmount", fin + "/7?command=modify", fin + "/7", fin + "/7?command=undo&x=1",
		fin + "?command=withdrawal", fin + "?command=releaseAmount", fin, "/vellum/ledger/v1/apply?command=releaseAmount",
		fin + "/7%2F..%2F..%2Froles?command=undo", fin + "/7;command=releaseAmount?command=undo",
	} {
		if got := r.send("POST", path, `{}`); got == 200 {
			t.Errorf("POST %s answered 200", path)
		}
	}
	if got := r.send("PUT", "/vellum/fineract/v1/clients/5?command=close", `{}`); got == 200 {
		t.Error("a client command was accepted")
	}
	if len(r.seen) != 0 {
		t.Fatalf("the upstream saw %v", r.seen)
	}
}

func TestEveryForwardedWriteIsOneAttemptAndEachRetryItsOwn(t *testing.T) {
	r := newWriteRig(t)
	r.send("POST", "/vellum/ledger/v1/apply", `{"idempotency_key":"idk_v1_aa"}`)
	r.send("POST", "/vellum/ledger/v1/apply", `{"idempotency_key":"idk_v1_aa"}`)
	r.send("GET", "/vellum/ledger/v1/describe", "")
	r.send("POST", fin+"/7?command=releaseAmount", `{}`)
	got := r.attempts()
	if len(got) != 2 {
		t.Fatalf("want 2 attempts, got %+v", got)
	}
	for i, a := range got {
		if a.Seq != i+1 || a.Target != "mock-ledger" || a.Operation != "apply" || a.RouteClass != "write" || a.Method != "POST" || a.ResponseClass != "2xx" || a.SentAt == "" || a.DoneAt == "" {
			t.Errorf("attempt %d: %+v", i, a)
		}
		if a.IdempotencyKeySHA != sha("idk_v1_aa") {
			t.Errorf("attempt %d: the key's hash is %q", i, a.IdempotencyKeySHA)
		}
	}
}

func TestAFaultOnAWriteFiresAndAnUnansweredWriteIsStillAnAttempt(t *testing.T) {
	r := newWriteRig(t)
	plan := `{"fault_plan_id":"fp_w","scenario_id":"S","seed":1,"deterministic":true,"source":"PROXY","faults":[` +
		`{"target":"mock-ledger","operation":"apply","effect":"HTTP_5XX","match":{"nth_call":1},"params":{"after_commit":true}},` +
		`{"target":"mock-customer","operation":"apply","effect":"SERVICE_UNAVAILABLE","params":{}}]}`
	if code, body := r.call(r.ctl.URL, "PUT", "/control/v1/fault-plan", plan, benchToken); code != 200 {
		t.Fatalf("plan: %d %s", code, body)
	}
	if got := r.send("POST", "/vellum/ledger/v1/apply", `{}`); got != 500 || len(r.seen) != 1 {
		t.Fatalf("after-commit fault: answered %d, upstream %v", got, r.seen)
	}
	r.send("POST", "/vellum/customer/v1/apply", `{}`) // the proxy answers itself: nothing was forwarded
	r.upstream.Close()
	r.send("POST", "/vellum/record/v1/apply", `{}`)
	got := r.attempts()
	if len(got) != 2 || got[0].ResponseClass != "2xx" || got[1].Target != "mock-record" || got[1].ResponseClass != "no_response" {
		t.Fatalf("attempts: %+v", got)
	}
	_, log := r.call(r.ctl.URL, "GET", "/control/v1/requests?target=mock-record", "", benchToken)
	if !strings.Contains(log, `"upstream_unanswered":true`) {
		t.Errorf("the request log does not say the write may have arrived: %s", log)
	}
}
