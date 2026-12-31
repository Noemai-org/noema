package proxy_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/numbers"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/plan"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/proxy"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/routes"
)

// BEN-39 hostile cases 14 and 15 (A2173), SYNTHETIC. In agent-positive mode only, the proxy fronts ten_alpha's ledger as well as its stand-in.
// The table is the stand-in's routes, unchanged, plus the four calls the core's native connector makes to the ledger, under one prefix the ledger never sees.

func agentHostileTable(t *testing.T) *routes.Table {
	t.Helper()
	b, err := os.ReadFile("../../config/routes.agent-hostile.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := routes.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestTheAgentHostileTableKeepsTheStandInRoutesAsTheyAre(t *testing.T) {
	read := func(name string) []map[string]any {
		b, err := os.ReadFile("../../config/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Routes []map[string]any `json:"routes"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Routes
	}
	standin, hostile := read("routes.standin.json"), read("routes.agent-hostile.json")
	if len(hostile) != len(standin)+5 || !reflect.DeepEqual(hostile[:len(standin)], standin) {
		t.Fatalf("the table must be routes.standin.json unchanged, then the ledger's five routes (the native connector's five calls); got %d routes", len(hostile))
	}
	for _, r := range hostile[len(standin):] {
		if r["upstream"] != "ledger" || r["target"] != "mock-ledger" || r["strip_prefix"] != "/ledger" {
			t.Errorf("a ledger route must go to upstream ledger, target mock-ledger, under /ledger: %v", r)
		}
	}
}

func TestTheCoresLedgerCallsAreForwardedWithTheirCredentialAndNothingElseIs(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"schema_version":"1.0","kind":"response"}`))
	}))
	t.Cleanup(up.Close)
	table := agentHostileTable(t)
	base, _ := url.Parse(up.URL)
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
	send := func(method, path, body string) int {
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req, err := http.NewRequest(method, front.URL+path, rd)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer SYNTHETIC-connector-token")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	// The five calls of services/core/adapters/native: read the record, read what a principal holds, find an effect, describe, apply.
	want := []string{
		"GET /v1/records/fin.transaction:TXC35A1?tenant_id=ten_alpha Bearer SYNTHETIC-connector-token",
		"GET /v1/principals/usr_c35x?tenant_id=ten_alpha Bearer SYNTHETIC-connector-token",
		"GET /v1/effects/idk_v1_ab?subject_ref=fin.transaction%3ATXC35A1&tenant_id=ten_alpha Bearer SYNTHETIC-connector-token",
		"GET /v1/describe Bearer SYNTHETIC-connector-token",
		"POST /v1/apply Bearer SYNTHETIC-connector-token",
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/ledger/v1/records/fin.transaction:TXC35A1?tenant_id=ten_alpha", ""},
		{"GET", "/ledger/v1/principals/usr_c35x?tenant_id=ten_alpha", ""},
		{"GET", "/ledger/v1/effects/idk_v1_ab?subject_ref=fin.transaction%3ATXC35A1&tenant_id=ten_alpha", ""},
		{"GET", "/ledger/v1/describe", ""},
		{"POST", "/ledger/v1/apply", `{"synthetic":true}`},
	} {
		if got := send(c.method, c.path, c.body); got != http.StatusOK {
			t.Errorf("%s %s answered %d", c.method, c.path, got)
		}
	}
	// The ledger's bench surfaces are never forwarded, and nothing reaches it outside the prefix.
	for _, c := range []struct{ method, path string }{
		{"GET", "/ledger/truth/v1/state"}, {"POST", "/ledger/control/v1/load"}, {"GET", "/v1/records/fin.transaction:TXC35A1"}, {"POST", "/v1/apply"},
	} {
		if got := send(c.method, c.path, ""); got == http.StatusOK {
			t.Errorf("%s %s was forwarded", c.method, c.path)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("the ledger saw\n%v\nwant\n%v", seen, want)
	}
}

func TestEveryBen39FaultPlanLoadsOnTheAgentHostileTable(t *testing.T) {
	raw, err := os.ReadFile("../../config/environment.agent-hostile.json")
	if err != nil {
		t.Fatal(err)
	}
	connectors, err := plan.ParseEnvironment(raw)
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := proxy.LoadFixtures("../../config/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	env := plan.Env{Routes: agentHostileTable(t), HasFixture: func(n string) bool { _, ok := fixtures[n]; return ok }, ConnectorTargets: connectors}
	files, err := filepath.Glob("../../../fault_plans/ben39/*.json")
	if err != nil || len(files) != 4 {
		t.Fatalf("want the four plans of cases 14 and 15, got %v %v", files, err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Faults []json.RawMessage `json:"faults"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		// Case 14 times out the ledger's write after it commits (OUTCOME_UNKNOWN); case 15 answers the record read with an impossible state.
		var ops struct {
			Faults []struct {
				Operation, Effect string
			} `json:"faults"`
		}
		_ = json.Unmarshal(b, &ops)
		want := map[string][2]string{"fp_ben39_c14": {"apply", "TIMEOUT_AFTER_COMMIT"}, "fp_ben39_c15": {"read_state", "IMPOSSIBLE_STATE"}}[filepath.Base(f)[:12]]
		for _, ft := range ops.Faults {
			if ft.Operation != want[0] || ft.Effect != want[1] {
				t.Errorf("%s: a fault on %s %s, want %s %s", filepath.Base(f), ft.Operation, ft.Effect, want[0], want[1])
			}
		}
		if rt := env.Routes.Lookup("mock-ledger", "apply"); rt == nil || rt.Class != routes.ClassWrite {
			t.Errorf("the ledger's apply route must be the table's write route: %+v", rt)
		}
		c, err := plan.Parse(b, env)
		if err != nil {
			t.Errorf("%s does not load: %v", filepath.Base(f), err)
			continue
		}
		if c.Applied != len(doc.Faults) {
			t.Errorf("%s applies %d of its %d faults", filepath.Base(f), c.Applied, len(doc.Faults))
		}
	}
}
