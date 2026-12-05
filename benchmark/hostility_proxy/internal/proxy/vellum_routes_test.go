package proxy_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/numbers"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/proxy"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/routes"
)

// ENV-21, REQ-ENV-005, REQ-ENV-011: one proxy fronts every Vellum target. A request names its target by a path prefix, which the target never sees; the truth and control surfaces are never forwarded.
func vellumTable(t *testing.T) *routes.Table {
	t.Helper()
	b, err := os.ReadFile("../../config/routes.vellum.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := routes.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestEveryVellumTargetIsReachedThroughItsPrefixWhichIsNotForwarded(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		_, _ = w.Write([]byte(`{"events":[]}`))
	}))
	t.Cleanup(up.Close)
	table := vellumTable(t)
	base, _ := url.Parse(up.URL + "/base")
	upstreams := map[string]*url.URL{}
	for _, name := range table.UpstreamNames() {
		upstreams[name] = base
	}
	mapper, err := numbers.New([]byte(numberKey))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := proxy.New(proxy.Options{Routes: table, Upstreams: upstreams, Numbers: mapper, BenchToken: benchToken, Log: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(srv.DataHandler())
	t.Cleanup(front.Close)

	send := func(method, path string) int {
		req, err := http.NewRequest(method, front.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	var want []string
	forwarded := func(method, prefix, rest, target string) {
		want = append(want, method+" /base"+rest)
		if got := send(method, prefix+rest); got != http.StatusOK {
			t.Errorf("%s %s%s answered %d", method, prefix, rest, got)
		}
		req := httptest.NewRequest(method, prefix+rest, nil)
		if rt := table.Match(req); rt == nil || rt.Target != target {
			t.Errorf("%s %s%s is not a route of %s: %+v", method, prefix, rest, target, rt)
		}
	}
	for prefix, target := range map[string]string{"/vellum/ledger": "mock-ledger", "/vellum/customer": "mock-customer", "/vellum/record": "mock-record"} {
		forwarded("GET", prefix, "/v1/records/x.account:1", target)
		forwarded("GET", prefix, "/v1/effects/idk_v1_ab", target)
		forwarded("GET", prefix, "/v1/describe", target)
		forwarded("POST", prefix, "/v1/apply", target)
	}
	for prefix, target := range map[string]string{"/vellum/switch": "mock-switch", "/vellum/destination": "mock-destination"} {
		forwarded("GET", prefix, "/v1/records/x.payment:1", target)
		forwarded("GET", prefix, "/v1/events/ref-1", target)
	}
	forwarded("GET", "/vellum/fineract", "/v1/savingsaccounts/12?associations=transactions", "fineract")
	forwarded("GET", "/vellum/fineract", "/v1/savingsaccounts/12/transactions/external-id/idk_v1_ab", "fineract")
	forwarded("POST", "/vellum/fineract", "/v1/savingsaccounts/12/transactions?command=deposit", "fineract")
	forwarded("POST", "/vellum/fineract", "/v1/savingsaccounts/12/transactions/7?command=undo", "fineract")
	forwarded("GET", "/vellum/fineract", "/v1/clients/5", "fineract")
	forwarded("PUT", "/vellum/fineract", "/v1/clients/5", "fineract")

	for _, c := range []struct{ method, path string }{
		{"GET", "/vellum/ledger/truth/v1/state"}, {"GET", "/vellum/switch/truth/v1/state"}, {"POST", "/vellum/switch/control/v1/events"}, {"POST", "/vellum/destination/control/v1/clock"},
		{"POST", "/vellum/switch/v1/apply"}, {"GET", "/v1/records/x.account:1"}, {"POST", "/vellum/fineract/v1/roles"}, {"POST", "/vellum/fineract/v1/users"},
	} {
		if got := send(c.method, c.path); got == http.StatusOK {
			t.Errorf("%s %s was forwarded", c.method, c.path)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != len(want) {
		t.Fatalf("the upstream saw %d requests, want %d: %v", len(seen), len(want), seen)
	}
	got := map[string]int{}
	for _, s := range seen {
		got[s]++
	}
	for _, w := range want {
		if got[w] == 0 {
			t.Errorf("the upstream never saw %q", w)
		}
		got[w]--
	}
}

func TestAStripPrefixMustBeAWholeLeadingPartOfThePath(t *testing.T) {
	table := func(prefix string) string {
		return `{"schema_version":"1.0","synthetic":true,"routes":[{"method":"GET","path":"/vellum/ledger/v1/describe","strip_prefix":"` + prefix + `","upstream":"u","target":"mock-ledger","operation":"describe"}]}`
	}
	if _, err := routes.Parse([]byte(table("/vellum/ledger"))); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"/vellum/led", "/other", "/vellum/ledger/", "vellum", "/vellum/ledger/v1/describe"} {
		if _, err := routes.Parse([]byte(table(bad))); err == nil {
			t.Errorf("strip_prefix %q was accepted", bad)
		}
	}
}
