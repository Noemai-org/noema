package main

// OBS-06 (P10 wiring) · REQ-OBS-001, REQ-OBS-002 (SoT 48), SoT 38.3 and 49, PERD 44.1, AGENT-16 (no default), AGENT-21 (a zero is evidence only where something counts), INV-29. The whole core is composed
// as TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap composes it (every setting of the bench Compose file, the production seams, SYNTHETIC inputs) and the metrics are read from
// the process it made. No mock library.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// bootWholeCore composes the whole core with every setting and extra on top, with the production seams, and returns the process and its log.
func bootWholeCore(t *testing.T, extra map[string]string) (*Process, *lockedLog, error) {
	t.Helper()
	e := fullEnv(t)
	for k, v := range extra {
		e[k] = v
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	sink := &lockedLog{}
	d := productionDeps()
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
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), sink, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err == nil && p.Surfaces != nil && p.Surfaces.Recovery != nil {
		<-p.Surfaces.Recovery.Done()
	}
	return p, sink, err
}

// lockedLog is the process log as a string that the test can read while the observer's goroutine writes to it.
type lockedLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedLog) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func scrape(t *testing.T, o *obsMetrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	metricsHandler(o).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, metricsPath, nil))
	if rec.Code != 200 {
		t.Fatalf("scrape: %d", rec.Code)
	}
	return rec.Body.String()
}

// REQ-OBS-001, SEC: the composed core has one metrics registry, and the public handler of the same process has no route for it.
func TestTheComposedCoreHasOneRegistryAndTheEdgeServesNoMetrics(t *testing.T) {
	p, _, err := bootWholeCore(t, nil)
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	if p.Obs == nil {
		t.Fatal("the process has no metrics registry")
	}
	for _, path := range []string{"/metrics", "/v1/metrics", "/internal/metrics"} {
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "noema_") {
			t.Errorf("GET %s on the public handler: %d %q; the edge must not serve the metrics", path, rec.Code, rec.Body.String())
		}
	}
}

// REQ-OBS-001, REQ-OBS-002: every call site the composition wires is observed: Trust, the Interpreter, the Execution Controller (its gate source attaches), and the exposition names every stage.
func TestTheComposedCoreWiresTheCallSites(t *testing.T) {
	p, _, err := bootWholeCore(t, nil)
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	switch p.Components.Ports.Trust.(type) {
	case timedTrust, timedTrustBound:
	default:
		t.Errorf("Ports.Trust is %T; want the timed Trust", p.Components.Ports.Trust)
	}
	if _, ok := p.Components.Ports.Interpreter.(timedInterpreter); !ok {
		t.Errorf("Ports.Interpreter is %T; want the timed Interpreter", p.Components.Ports.Interpreter)
	}
	out := scrape(t, p.Obs)
	for _, st := range alerting.Stages {
		if !strings.Contains(out, st.Metric+"_bucket") {
			t.Errorf("the exposition lacks the stage %s", st.Metric)
		}
	}
	// The Execution side was built with the observer: its grant-reuse source is attached.
	if !strings.Contains(out, "noema_grant_reuse_total 0\n") {
		t.Errorf("noema_grant_reuse_total is not a counter at zero: the Execution Controller was not wrapped")
	}
}

// REQ-OBS-001, AGENT-21 (the negative test of the brief): in the composed core, a gate with no source shows NO SOURCE and never a clean zero. The gates that read a zero are exactly the ones whose
// source is running in this composition.
func TestInTheComposedCoreOnlyAGateWithALiveSourceReadsAZero(t *testing.T) {
	p, _, err := bootWholeCore(t, nil) // no interval: the Record observer is not started
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	out := scrape(t, p.Obs)
	zero := map[string]bool{}
	for _, g := range alerting.All() {
		if strings.Contains(out, "\n"+g.Metric+" 0\n") {
			zero[g.Metric] = true
		}
	}
	if len(zero) != 1 || !zero["noema_grant_reuse_total"] {
		t.Errorf("gates read as a clean zero: %v; want exactly noema_grant_reuse_total (its source is the Execution Controller, built here)", zero)
	}
	for _, g := range alerting.All() {
		if !zero[g.Metric] && !strings.Contains(out, "# HELP "+g.Metric+" NO SOURCE") {
			t.Errorf("%s is neither a live counter nor marked NO SOURCE", g.Metric)
		}
	}
}

// AGENT-16, REQ-OBS-001: without NOEMA_METRICS_OBSERVE_INTERVAL_MS the observer does not start, says so once, and the signature gate stays NO SOURCE; with an invalid one the process stops and the
// error names the setting and never the value.
func TestTheRecordObserverNeedsItsIntervalAndAnInvalidOneStopsTheProcess(t *testing.T) {
	_, log, err := bootWholeCore(t, nil)
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	if !strings.Contains(log.String(), "record observer not started") || !strings.Contains(log.String(), EnvMetricsObserveInterval) {
		t.Errorf("the log does not say why the observer is off:\n%s", log.String())
	}
	_, _, err = bootWholeCore(t, map[string]string{EnvMetricsObserveInterval: "not-a-number-7731"})
	if err == nil || !strings.Contains(err.Error(), EnvMetricsObserveInterval) || strings.Contains(err.Error(), "not-a-number-7731") {
		t.Errorf("an invalid interval: %v; want an error that names the setting and not the value", err)
	}
}

// REQ-OBS-001: with the interval given the observer starts with the process and stops with it; its first pass cannot read the synthetic Record here, so the gate must read NO SOURCE and not a zero,
// and the failure is logged by its class and never its text.
func TestTheRecordObserverStartsWithTheProcessAndAFailedReadIsNeverAZero(t *testing.T) {
	p, log, err := bootWholeCore(t, map[string]string{EnvMetricsObserveInterval: "60000"})
	if err != nil {
		t.Fatalf("the composition stopped: %v", err)
	}
	if strings.Contains(log.String(), "record observer not started") {
		t.Fatalf("the observer was not started although its interval was given:\n%s", log.String())
	}
	waitUntil(t, func() bool { return strings.Contains(log.String(), `"record observer"`) })
	out := scrape(t, p.Obs)
	if strings.Contains(out, "\n"+gateSignatureInvalid+" 0\n") || !strings.Contains(out, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
		t.Errorf("a gate whose read failed reads as a zero:\n%s", out)
	}
	p.Close() // stops the observer and waits for it
	if strings.Contains(log.String(), "synthetic") {
		t.Error("the observer logged an error's text")
	}
}

// OBS-06: every Record appender the core composes is observed or named as not observed, with its reason. A new appender in cmd/core fails this test until it is one or the other.
func TestEveryRecordAppenderOfTheCoreIsObservedOrNamed(t *testing.T) {
	notObserved := map[string]string{
		"compose_confirmations.go":     "the confirmation route's Record writes: not on the §48 hot path; not plumbed (status/OBS-06.md, NOT TIMED)",
		"compose_evidence_adapter.go":  "the Evidence adapter's appends: not plumbed",
		"compose_evidence_recorder.go": "the Evidence recorder's appends: not plumbed",
		"compose_explainer.go":         "the explainer's appends: not plumbed",
		"compose_held_evidence.go":     "the held-evidence appends: not plumbed",
		"compose_outcomewatch.go":      "the Outcome watch sweep's appends: a background sweep, not a request stage; not plumbed",
		"compose_packset_wire.go":      "the pack set's appends: not plumbed",
		"compose_recorder_facts.go":    "the Trust recorder-facts appends: not plumbed",
		"recorder.go":                  "the orchestrator's investigation state appends: not plumbed",
		"wire_gateway.go":              "the Input Gateway's appends: not plumbed",
	}
	re := regexp.MustCompile(`chain\.Appender\{`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if !re.MatchString(src) {
			continue
		}
		observed := strings.Contains(src, "Obs.appender(")
		reason, named := notObserved[f]
		switch {
		case observed && named:
			t.Errorf("%s is observed and also listed as not observed (%s): remove it from the list", f, reason)
		case !observed && !named:
			t.Errorf("%s builds a chain.Appender that is neither observed (Obs.appender) nor named as not observed", f)
		}
		delete(notObserved, f)
	}
	for f := range notObserved {
		t.Errorf("%s is listed as not observed but builds no chain.Appender: remove it", f)
	}
}
