package main

// SEC-24, A2401 (REQ-AUD-001; INV-07, INV-29): what the composition root does with the tracker. It is built once, after the orchestrator's Recorder (whose key signs the summary), and every writer that
// signs is given its port: the chain appenders built through the process's metrics, Trust's decision writer and the Execution controllers (whose sweeper settles). Keys and DSNs are SYNTHETIC.

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func testObsWithOutage(t *testing.T, port signoutage.Port) *obsMetrics {
	t.Helper()
	o, err := newObsMetrics(clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if port != nil {
		o.outage = port
	}
	return o
}

func someOutagePort(t *testing.T) *signingOutagePort {
	t.Helper()
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
	if err != nil || p == nil {
		t.Fatalf("the port: %v", err)
	}
	t.Cleanup(closer)
	return p
}

// A chain appender the composition builds through the metrics reports to the port; with no port it reports to nobody, and a nil metrics changes nothing.
func TestAnAppenderBuiltThroughTheMetricsReportsToThePort(t *testing.T) {
	port := someOutagePort(t)
	if a := testObsWithOutage(t, port).appender(&chain.Appender{}); a.Outage != signoutage.Port(port) {
		t.Fatalf("the appender's port is %v, want the tracker's", a.Outage)
	}
	if a := testObsWithOutage(t, nil).appender(&chain.Appender{}); a.Outage != nil {
		t.Fatal("an appender reports to a port that was never built")
	}
	var none *obsMetrics
	if a := none.appender(&chain.Appender{}); a.Outage != nil || none.outagePort() != nil {
		t.Fatal("a nil metrics gave a port")
	}
}

// The decision writer's configuration carries the port (the classes DECISION_RECORD_SIGNING and GRANT_ISSUANCE), and so does each Execution controller (RECEIPT_SIGNING, and the sweeper's settle).
func TestTheDecisionWriterAndEveryControllerAreGivenThePort(t *testing.T) {
	port := someOutagePort(t)
	in := decInputs(t, nil)
	in.Obs = testObsWithOutage(t, port)
	cfg, missing, err := decisionRecorderConfig(in)
	if err != nil || len(missing) > 0 {
		t.Fatalf("config: %v, %v", err, missing)
	}
	if cfg.Outage != signoutage.Port(port) {
		t.Errorf("the decision writer's port is %v, want the tracker's", cfg.Outage)
	}
	d, parts := sideParts(t, "ten_aa", "ten_bb")
	seams := sideSeams()
	seams.Obs = testObsWithOutage(t, port)
	side, err := buildExecutionSide(sideEnv(d, nil), parts, seams)
	if err != nil || side == nil || len(side.Controllers) != 2 {
		t.Fatalf("side %+v, err %v", side, err)
	}
	for tenant, ctl := range side.Controllers {
		if ctl.Outage != signoutage.Port(port) {
			t.Errorf("%s: the controller's port is %v, want the tracker's (the sweeper settles through it)", tenant, ctl.Outage)
		}
	}
}

// buildComponents builds the tracker from its two settings, with the orchestrator's key; without the orchestrator's settings it refuses and names what is missing.
func TestTheComponentsHoldTheTrackerOnlyWithTheOrchestratorsKeys(t *testing.T) {
	rd, _ := dsnDir(t, map[string]string{"ten_aa": synthDSN("record_read_aa")})
	o := newOrchDirs(t, "ten_aa")
	out, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	base := envMap{EnvRecordReadDSNDir: rd, EnvOrchestratorDSNDir: o.dsn, EnvOrchestratorKeyDir: o.keys, EnvOrchestratorKeyMaxActive: "2", EnvReadTimeoutMS: "2000",
		EnvSigningOutageDSNDir: out, EnvSigningOutageTimeoutMS: "10000"}
	c, closer, err := buildAll(t, base)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if tr, err := c.SigningOutage.For("ten_aa"); err != nil || tr.Timeout != 10*time.Second || tr.Rec == nil || tr.Rec.Signers[orchestratorIdentity] == nil {
		t.Fatalf("the tracker of ten_aa: %v, %+v", err, tr)
	}
	none := envMap{EnvSigningOutageDSNDir: out, EnvSigningOutageTimeoutMS: "10000"}
	if _, closer, err := buildAll(t, none); err == nil || !strings.Contains(err.Error(), EnvOrchestratorKeyDir) {
		t.Fatalf("a tracker with no orchestrator keys: %v", err)
	} else if closer != nil {
		closer()
	}
	unset := envMap{}
	for k, v := range base {
		if k != EnvSigningOutageTimeoutMS {
			unset[k] = v
		}
	}
	if _, closer, err := buildAll(t, unset); err == nil || !strings.Contains(err.Error(), EnvSigningOutageTimeoutMS) {
		t.Fatalf("the core started the tracker with its timeout unset: %v", err)
	} else if closer != nil {
		closer()
	}
}

// The port reaches the writers through the process's metrics: buildComponentsWith sets it there before any writer is built. (Mutant: the line that sets it is dropped and every writer reports to nobody.)
func TestBuildComponentsGivesTheProcessMetricsThePort(t *testing.T) {
	rd, _ := dsnDir(t, map[string]string{"ten_aa": synthDSN("record_read_aa")})
	o := newOrchDirs(t, "ten_aa")
	out, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	e := envMap{EnvRecordReadDSNDir: rd, EnvOrchestratorDSNDir: o.dsn, EnvOrchestratorKeyDir: o.keys, EnvOrchestratorKeyMaxActive: "2", EnvReadTimeoutMS: "2000",
		EnvSigningOutageDSNDir: out, EnvSigningOutageTimeoutMS: "10000"}
	clk := clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC))
	d := productionDeps()
	d.Obs = testObsWithOutage(t, nil)
	c, _, closer, err := buildComponentsWith(t.Context(), Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, clk, ids.New(clk, nil), discardLog(), d)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if c.SigningOutage == nil || d.Obs.outagePort() != signoutage.Port(c.SigningOutage) {
		t.Fatalf("the metrics' port is %v, want the components' tracker", d.Obs.outagePort())
	}
	// with no tracker settings the metrics hold no port at all
	d2 := productionDeps()
	d2.Obs = testObsWithOutage(t, nil)
	delete(e, EnvSigningOutageDSNDir)
	delete(e, EnvSigningOutageTimeoutMS)
	if _, _, closer2, err := buildComponentsWith(t.Context(), Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}, clk, ids.New(clk, nil), discardLog(), d2); err != nil || d2.Obs.outagePort() != nil {
		t.Fatalf("no settings: %v, port %v", err, d2.Obs.outagePort())
	} else {
		closer2()
	}
}
