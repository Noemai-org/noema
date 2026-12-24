package main

// EXE-18 (A1869, A1891; REQ-TRU-010, REQ-VER-004; INV-04, INV-12; SYNTHETIC): the arrivals run in the composition's own Outcome watch, on its cadence, with Outcome's own key and logins read from
// files. Nobody calls the sweep here: the loop does. Without the orchestrator's recorder the watch still runs and moves nothing.

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

func TestA1891TheComposedWatchMovesAnOpenedHandoffOnItsOwn(t *testing.T) {
	keyDir := outcomeKeyDir(t)
	ring, err := signing.LoadRing(outcomeIdentity, keyDir, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := newEndWorldWith(t, ring)
	readDir := t.TempDir()
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", endTenant)
	if err := os.WriteFile(filepath.Join(readDir, endTenant), []byte(reader.Config().ConnString()+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	env := Env{Getenv: envMap{EnvOutcomeDSNDir: "unused: the Execution parts hold the logins", EnvOutcomeKeyDir: keyDir, EnvOutcomeKeyMaxActive: "1", EnvOutcomeWatchSweepMS: "50",
		EnvOutcomeWatchSweepTimeoutMS: "20000", EnvOutcomeWatchRollbackTimeoutMS: "5000", EnvOutcomeWatchPageLimit: "5", EnvRecordReadDSNDir: readDir}.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	ref := w.decide(t, endCorrelation, "arr0001", toConsole, nil)
	w.open(t, ref)
	parts := &executionParts{OutcomePools: map[string]*pgxpool.Pool{endTenant: w.out}}
	start := func(orch *orchestratorRecorder) (stop func()) {
		c, cancel := context.WithCancel(t.Context())
		watch, closeWatch, err := buildOutcomeWatch(c, env, clock.System{}, ids.New(clock.System{}, nil), parts, exposureIn{}, orch, slog.New(slog.DiscardHandler))
		if err != nil || watch == nil {
			cancel()
			t.Fatalf("watch %v, %v", watch, err)
		}
		return func() { closeWatch(); cancel() }
	}
	stop := start(nil)
	time.Sleep(500 * time.Millisecond) // several rounds of the 50 ms loop
	stop()
	w.mustBe(t, "inv_esc0001", "ESCALATING", 0)

	stop = start(w.ends.rec)
	defer stop()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if s, _ := w.state(t, "inv_esc0001"); s == "ESCALATED" {
			break
		}
	}
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
}

// The round runs the arrivals after Trust's side too, and a failure of either other side does not stop them.
func TestA1891TheRoundOfATenantWithAnExposureDriverRunsTheArrivals(t *testing.T) {
	w := newEndWorld(t)
	w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
	w.open(t, w.decide(t, endCorrelation, "arr0001", toConsole, nil))
	boom := errors.New("synthetic failure")
	sweep := watchSweep(map[string]*fakeDue{endTenant: {err: boom}}, map[string]exposureRunner{endTenant: &fakeExposure{err: boom}}, w.arrivals, clock.System{}, 5)
	if _, err := sweep(endCtx(t), endTenant); !errors.Is(err, boom) {
		t.Fatalf("err %v; want the other sides' failure", err)
	}
	w.mustBe(t, "inv_esc0001", "ESCALATED", 1)
}
