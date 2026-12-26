package main

// A2030 wiring (REQ-EXE-006, REQ-OPS-003; AGENT-16): the whole core, composed as in TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap, calls the Execution sweeper when
// both settings are given, and /readyz names the setting that is missing when one is not. All values are SYNTHETIC.

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func wholeCoreWith(t *testing.T, mutate func(envMap)) (*Process, string, int) {
	t.Helper()
	e := fullEnv(t)
	mutate(e)
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	var sink strings.Builder
	d := productionDeps()
	d.StandingStart = noStandingStart // the tenants' logins are lazy here and cannot answer the start-up class read (TRU-22); the real check runs against a real database in compose_standing_test.go (as compose_full_test.go)
	var log []string
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) {
		w, err := wire(in)
		if err != nil {
			return w, err
		}
		w.PackSets = map[string]packset.Set{fullTenant: realSetBoundTo(t, "en-NG")}
		return w, nil
	}
	d.Surfaces.Recovery = &sfReader{}
	d.WorkerDial = mcWorkerDeps(&log, nil, false).WorkerDial
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), &sink, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	<-p.Surfaces.Recovery.Done()
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	return p, rec.Body.String(), rec.Code
}

// With both settings the loop is built and started, /readyz is green, and its failure channel is among the process's.
func TestTheWholeCoreStartsTheExecutionSweeperWhenBothSettingsAreGiven(t *testing.T) {
	p, body, code := wholeCoreWith(t, func(envMap) {})
	if code != http.StatusOK || p.ExecutionRecovery == nil {
		t.Fatalf("/readyz %d (%s), loop %v; want 200 and a running loop", code, body, p.ExecutionRecovery)
	}
	p.Close()
	select {
	case <-p.ExecutionRecovery.Done():
	case <-time.After(5 * time.Second):
		t.Error("closing the process did not stop the sweeper loop")
	}
	found := false
	for _, c := range p.fatalChans() {
		if c == (<-chan error)(p.ExecutionRecovery.Fatal()) {
			found = true
		}
	}
	if !found {
		t.Error("the sweeper's failure channel is not among the process's fatal channels")
	}
}

// AGENT-16: with one setting gone, /readyz names it (and only it), and no loop runs.
func TestTheWholeCoreWithoutASweeperSettingIsNotReadyAndNamesIt(t *testing.T) {
	for _, name := range []string{EnvExecutionRecoverIntervalMS, EnvExecutionRecoverTimeoutMS} {
		p, body, code := wholeCoreWith(t, func(e envMap) { delete(e, name) })
		if code != http.StatusServiceUnavailable || !strings.Contains(body, "execution recovery: "+name+" missing") || p.ExecutionRecovery != nil {
			t.Errorf("without %s: /readyz %d (%s), loop %v; want 503 naming it and no loop", name, code, body, p.ExecutionRecovery)
		}
	}
}

// A2128, A2147 (REQ-OPS-003; AGENT-16): the bench Compose file carries the sweeper's two settings, SYNTHETIC, and the base file does not (a real tenant has no default). The whole-core tests take their
// values from the bench file alone.
func TestTheBenchComposeFileSuppliesTheSweeperSettingsAndTheBaseFileDoesNot(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "deploy", "compose")
	bench, base := map[string]string{}, map[string]string{}
	coreSettingsOf(t, filepath.Join(root, "bench-stack.yml"), bench)
	coreSettingsOf(t, filepath.Join(root, "docker-compose.yml"), base)
	for name, want := range map[string]string{EnvExecutionRecoverIntervalMS: "60000", EnvExecutionRecoverTimeoutMS: "5000"} {
		if bench[name] != want {
			t.Errorf("bench-stack.yml: %s is %q, want %q", name, bench[name], want)
		}
		if _, ok := base[name]; ok {
			t.Errorf("docker-compose.yml carries %s; a real tenant has no default", name)
		}
		if got := fullEnv(t)[name]; got != want {
			t.Errorf("fullEnv: %s is %q, want the bench file's %q", name, got, want)
		}
	}
}
