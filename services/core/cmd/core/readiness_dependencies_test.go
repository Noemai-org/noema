package main

// OBS-05 (P14): /readyz refuses to report ready while a required dependency is down. REQ-NFR-002 and INV-16 (a failed dependency never yields a green light), INV-30 (Postgres is
// the only authoritative store; Temporal is required to run the workflows and is never authoritative), REQ-SEC-003 and AGENT-13 (the reason is fixed text: no DSN, address, driver
// text or tenant). Databases are the local test server's (SYNTHETIC); every other dependency is a probe the test controls.

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const probeBound = 100 * time.Millisecond // a test's own bound: short so a hung probe is seen quickly

func upProbe(context.Context) error { return nil }

func dep(name string, check func(context.Context) error) dependency {
	return dependency{Name: name, Check: check}
}

func ready() (bool, string) { return true, "" }

// REQ-NFR-002: ready only when the composition is ready and every dependency answers.
func TestReadyOnlyWhenEveryDependencyAnswers(t *testing.T) {
	check := withDependencies(ready, []dependency{dep("record database", upProbe), dep("trust database", upProbe)}, probeBound)
	if ok, reason := check(); !ok || reason != "" {
		t.Fatalf("ready %v, reason %q; want ready", ok, reason)
	}
}

// REQ-NFR-002, INV-16: a dependency that is down makes the core not ready, and the reason names it and carries nothing of the cause (AGENT-13).
func TestADownDependencyIsNotReadyAndTheReasonCarriesNoCause(t *testing.T) {
	cause := errors.New("dial tcp 10.9.8.7:5432: password authentication failed for user noema_secret dsn=postgres://u:hunter2@db")
	check := withDependencies(ready, []dependency{dep("record database", upProbe), dep("trust database", func(context.Context) error { return cause })}, probeBound)
	ok, reason := check()
	if ok || reason != "dependency not available: trust database" {
		t.Fatalf("ready %v, reason %q", ok, reason)
	}
	for _, leak := range []string{"hunter2", "10.9.8.7", "noema_secret", "dsn", "password"} {
		if strings.Contains(reason, leak) {
			t.Errorf("the reason carries %q", leak)
		}
	}
}

// Every down dependency is named, in the order given, so an operator sees all of them at once.
func TestEveryDownDependencyIsNamedInOrder(t *testing.T) {
	down := func(context.Context) error { return errors.New("down") }
	check := withDependencies(ready, []dependency{dep("a", down), dep("b", upProbe), dep("c", down)}, probeBound)
	if ok, reason := check(); ok || reason != "dependency not available: a, c" {
		t.Fatalf("ready %v, reason %q", ok, reason)
	}
}

// INV-16: a probe that hangs is a failed probe, within the bound; /readyz does not hang with it.
func TestAHungDependencyIsNotReadyWithinTheBound(t *testing.T) {
	hang := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	check := withDependencies(ready, []dependency{dep("record database", hang)}, probeBound)
	start := clock.System{}.Now()
	ok, reason := check()
	if ok || reason != "dependency not available: record database" {
		t.Fatalf("ready %v, reason %q", ok, reason)
	}
	if took := nowSince(start); took > 20*probeBound {
		t.Fatalf("the check took %v for a bound of %v", took, probeBound)
	}
}

// A probe that ignores its context and never returns is still bounded: the check answers not ready at the bound and does not wait for it.
func TestAProbeThatIgnoresItsContextIsStillBounded(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	check := withDependencies(ready, []dependency{dep("record database", func(context.Context) error { <-release; return nil })}, probeBound)
	start := clock.System{}.Now()
	if ok, _ := check(); ok {
		t.Fatal("ready with a probe that never returned")
	}
	if took := nowSince(start); took > 20*probeBound {
		t.Fatalf("the check took %v for a bound of %v", took, probeBound)
	}
}

// INV-16: a probe that panics is a failed probe, not a crashed process.
func TestAPanickingProbeIsNotReady(t *testing.T) {
	check := withDependencies(ready, []dependency{dep("record database", func(context.Context) error { panic("synthetic") })}, probeBound)
	if ok, reason := check(); ok || reason != "dependency not available: record database" {
		t.Fatalf("ready %v, reason %q", ok, reason)
	}
}

// The composition's own reason comes first and nothing is dialled while a component is missing.
func TestAMissingComponentIsNamedFirstAndNothingIsProbed(t *testing.T) {
	var probed atomic.Int32
	count := func(context.Context) error { probed.Add(1); return nil }
	notYet := func() (bool, string) { return false, "not configured: trust" }
	check := withDependencies(notYet, []dependency{dep("record database", count)}, probeBound)
	if ok, reason := check(); ok || reason != "not configured: trust" || probed.Load() != 0 {
		t.Fatalf("ready %v, reason %q, probed %d", ok, reason, probed.Load())
	}
}

// A dependency that comes back makes the core ready again: no state is latched.
func TestADependencyThatRecoversMakesTheCoreReadyAgain(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	check := withDependencies(ready, []dependency{dep("record database", func(context.Context) error {
		if down.Load() {
			return errors.New("down")
		}
		return nil
	})}, probeBound)
	if ok, _ := check(); ok {
		t.Fatal("ready while down")
	}
	down.Store(false)
	if ok, reason := check(); !ok {
		t.Fatalf("not ready after recovery: %q", reason)
	}
	down.Store(true)
	if ok, _ := check(); ok {
		t.Fatal("ready after going down again")
	}
}

// /readyz is public: callers that arrive while a probe is running share its answer, so the number of database round trips does not grow with the number of callers.
func TestCallersThatArriveDuringAProbeShareIt(t *testing.T) {
	var calls atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	slow := func(context.Context) error {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-release
		return nil
	}
	check := withDependencies(ready, []dependency{dep("record database", slow)}, 10*time.Second)
	var wg sync.WaitGroup
	results := make([]bool, 20)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i], _ = check() }()
	}
	<-entered
	time.Sleep(50 * time.Millisecond) // the other callers are now waiting on the one probe
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d probes for 20 concurrent callers; want 1", n)
	}
	for i, r := range results {
		if !r {
			t.Errorf("caller %d was told not ready", i)
		}
	}
}

// With no dependencies given the answer is the composition's own; with an unusable one the core is never ready.
func TestNoDependenciesLeavesTheInnerAnswerAndAnUnusableOneNeverReady(t *testing.T) {
	if ok, _ := withDependencies(ready, nil, probeBound)(); !ok {
		t.Error("no dependencies: the inner answer must stand")
	}
	for name, c := range map[string]struct {
		d dependency
		t time.Duration
	}{
		"no check":      {dependency{Name: "record database"}, probeBound},
		"no name":       {dep("", upProbe), probeBound},
		"a zero bound":  {dep("record database", upProbe), 0},
		"a negative":    {dep("record database", upProbe), -time.Second},
		"a name with a": {dep(`record "database"`, upProbe), probeBound},
	} {
		if ok, _ := withDependencies(ready, []dependency{c.d}, c.t)(); ok {
			t.Errorf("%s: ready", name)
		}
	}
}

// ---- the real probes ----

type oneTenantDBs map[string]*pgxpool.Pool

func (m oneTenantDBs) For(tenant string) (reconstruct.TxBeginner, error) {
	p, ok := m[tenant]
	if !ok {
		return nil, errors.New("no pool for the tenant")
	}
	return p, nil
}

func probeOf(t *testing.T, deps []dependency, name string) dependency {
	t.Helper()
	for _, d := range deps {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("no dependency %q among %d", name, len(deps))
	return dependency{}
}

// REQ-NFR-002, INV-30: the record database dependency asks every served tenant's own Record login to open a read-only transaction. A reachable database answers; a closed pool, a pool
// whose database is not reachable, a tenant with no login and a core serving no tenant all fail.
func TestTheRecordDatabaseProbeAnswersForAReachableDatabaseAndFailsOtherwise(t *testing.T) {
	pool, _ := testpg.NewDatabase(t)
	c := Components{Records: oneTenantDBs{"ten_a": pool}, ServedTenants: []string{"ten_a"}}
	d := probeOf(t, dependenciesOf(c, nil), "record database")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := d.Check(ctx); err != nil {
		t.Fatalf("a reachable database: %v", err)
	}
	// a database that cannot be reached: a pool on a closed port
	dead, err := pgxpool.New(t.Context(), "postgres://synthetic:synthetic@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()
	for name, c := range map[string]Components{
		"unreachable":        {Records: oneTenantDBs{"ten_a": dead}, ServedTenants: []string{"ten_a"}},
		"one of two tenants": {Records: oneTenantDBs{"ten_a": pool, "ten_b": dead}, ServedTenants: []string{"ten_a", "ten_b"}},
		"no login":           {Records: oneTenantDBs{"ten_a": pool}, ServedTenants: []string{"ten_a", "ten_b"}},
		"no tenant served":   {Records: oneTenantDBs{"ten_a": pool}},
	} {
		d := probeOf(t, dependenciesOf(c, nil), "record database")
		cctx, ccancel := context.WithTimeout(t.Context(), 5*time.Second)
		if err := d.Check(cctx); err == nil {
			t.Errorf("%s: the probe answered", name)
		}
		ccancel()
	}
	pool.Close()
	closed := probeOf(t, dependenciesOf(c, nil), "record database")
	if err := closed.Check(t.Context()); err == nil {
		t.Error("a closed pool: the probe answered")
	}
}

// The trust database dependency pings each tenant's Trust login.
func TestTheTrustDatabaseProbePingsEveryTenantLogin(t *testing.T) {
	good, _ := testpg.NewDatabase(t)
	dead, err := pgxpool.New(t.Context(), "postgres://synthetic:synthetic@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	d := probeOf(t, dependenciesOf(Components{TrustLogins: map[string]*pgxpool.Pool{"ten_a": good}}, nil), "trust database")
	if err := d.Check(ctx); err != nil {
		t.Fatalf("a reachable login: %v", err)
	}
	d = probeOf(t, dependenciesOf(Components{TrustLogins: map[string]*pgxpool.Pool{"ten_a": good, "ten_b": dead}}, nil), "trust database")
	if err := d.Check(ctx); err == nil {
		t.Fatal("one tenant's login is down and the probe answered")
	}
	for _, name := range depNames(dependenciesOf(Components{}, nil)) {
		t.Errorf("a core with no Record reader, no Trust login and no worker has no dependency to probe, got %q", name)
	}
}

func depNames(ds []dependency) (names []string) {
	for _, d := range ds {
		names = append(names, d.Name)
	}
	return names
}

type healthConn struct {
	err   error
	asked atomic.Int32
}

func (h *healthConn) NewWorker(string) temporalWorker { return nil }
func (h *healthConn) Close()                          {}
func (h *healthConn) CheckHealth(context.Context) error {
	h.asked.Add(1)
	return h.err
}

// INV-30, REQ-VER-004: the workflow engine is a required dependency of a core that runs workflows; its health is asked of the connection the worker already holds.
func TestTheWorkflowEngineProbeAsksTheWorkersConnection(t *testing.T) {
	conn := &healthConn{}
	d := probeOf(t, dependenciesOf(Components{}, &RunningWorker{c: conn}), "workflow engine")
	if err := d.Check(t.Context()); err != nil || conn.asked.Load() != 1 {
		t.Fatalf("a healthy engine: %v, asked %d times", err, conn.asked.Load())
	}
	conn.err = errors.New("synthetic")
	if err := d.Check(t.Context()); err == nil {
		t.Fatal("an engine that is down answered")
	}
	// a connection that cannot say is not assumed healthy
	d = probeOf(t, dependenciesOf(Components{}, &RunningWorker{c: &mcConn{}}), "workflow engine")
	if err := d.Check(t.Context()); err == nil {
		t.Fatal("a connection with no health call was assumed healthy")
	}
}

// The production process carries the probes; the composition tests, which build their own dependencies, carry none.
func TestTheProductionProcessCarriesTheDependencyProbes(t *testing.T) {
	if liveDeps().Dependencies == nil {
		t.Fatal("the production process has no dependency probes")
	}
	if productionDeps().Dependencies != nil {
		t.Fatal("the composition tests' dependencies must not dial a database")
	}
	if dependencyProbeTimeout != probeTimeout {
		t.Fatal("the readiness probe bound is the container probe's, no new number")
	}
}

// A whole core composed with every setting (the G1 composition test's inputs) is ready, goes not ready when a dependency goes down, and is ready again when it returns.
func TestTheWholeCoreFollowsItsDependenciesThroughReadyz(t *testing.T) {
	var down atomic.Bool
	p := composeWholeCore(t, func(d *composeDeps) {
		d.StandingStart = noStandingStart // the tenants' logins are lazy here and cannot answer the start-up class read (TRU-22); this test is about readiness, and the real check runs against a real database in compose_standing_test.go (as compose_full_test.go)
		d.Dependencies = func(Components, *RunningWorker) []dependency {
			return []dependency{dep("record database", func(context.Context) error {
				if down.Load() {
					return errors.New("synthetic")
				}
				return nil
			})}
		}
	})
	get := func() (int, string) {
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := get(); code != http.StatusOK {
		t.Fatalf("up: %d %s", code, body)
	}
	down.Store(true)
	if code, body := get(); code != http.StatusServiceUnavailable || !strings.Contains(body, "dependency not available: record database") {
		t.Fatalf("down: %d %s", code, body)
	}
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("liveness must not depend on a dependency: %d", rec.Code)
	}
	down.Store(false)
	if code, body := get(); code != http.StatusOK {
		t.Fatalf("recovered: %d %s", code, body)
	}
}

// composeWholeCore composes the whole core the way TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap does (every setting, every seam, SYNTHETIC; the Postgres
// list of idle investigations and the Temporal server are stood for) and lets the test change the dependencies first.
func composeWholeCore(t *testing.T, change func(*composeDeps)) *Process {
	t.Helper()
	e := fullEnv(t)
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	var sink strings.Builder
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
	change(&d)
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), &sink, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err != nil {
		t.Fatalf("the composition stopped on a setting: %v", err)
	}
	if p.Surfaces.Recovery == nil {
		t.Fatalf("the core has no recovery runner; its gaps: %v", p.Surfaces.Gaps)
	}
	<-p.Surfaces.Recovery.Done()
	return p
}

// REQ-NFR-002 on a real outage: the database stops accepting connections (the server's own switch, and its sessions are ended), the next /readyz check says not ready, and when it accepts
// connections again the check says ready. No fake stands in for the database.
func TestARealDatabaseOutageMakesTheCoreNotReadyAndRecoveryMakesItReady(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	var name string
	if err := admin.QueryRow(t.Context(), `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	probePool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer probePool.Close()
	c := Components{Records: oneTenantDBs{"ten_a": probePool}, ServedTenants: []string{"ten_a"}}
	check := withDependencies(ready, dependenciesOf(c, nil), 5*time.Second)
	if ok, reason := check(); !ok {
		t.Fatalf("before the outage: %q", reason)
	}
	// the maintenance connection is the admin pool's own database, which stays reachable: switch the probed database off from there
	maint, err := pgxpool.New(t.Context(), strings.Replace(dsn, "/"+name, "/postgres", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()
	if _, err := maint.Exec(t.Context(), `ALTER DATABASE "`+name+`" ALLOW_CONNECTIONS false`); err != nil {
		t.Fatalf("cannot start the outage: %v", err)
	}
	t.Cleanup(func() { _, _ = maint.Exec(context.Background(), `ALTER DATABASE "`+name+`" ALLOW_CONNECTIONS true`) })
	if _, err := maint.Exec(t.Context(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`, name); err != nil {
		t.Fatal(err)
	}
	if ok, reason := check(); ok || reason != "dependency not available: record database" {
		t.Fatalf("during the outage: ready %v, reason %q", ok, reason)
	}
	if _, err := maint.Exec(t.Context(), `ALTER DATABASE "`+name+`" ALLOW_CONNECTIONS true`); err != nil {
		t.Fatal(err)
	}
	if ok, reason := check(); !ok {
		t.Fatalf("after the outage: %q", reason)
	}
}

// INV-16, bounded goroutines: a probe that has not returned from an earlier check is not started again; the dependency counts as down until it returns.
func TestAProbeStillRunningIsNotStartedAgain(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	check := withDependencies(ready, []dependency{dep("record database", func(context.Context) error { calls.Add(1); <-release; return nil })}, probeBound)
	for i := 0; i < 5; i++ {
		if ok, _ := check(); ok {
			t.Fatal("ready while the probe has not returned")
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("the probe was started %d times while the first had not returned", n)
	}
	close(release)
	time.Sleep(2 * probeBound) // the first probe returns and its mark is cleared
	if ok, reason := check(); !ok {
		t.Fatalf("not ready after the probe returned: %q", reason)
	}
}

// The binary runs the live dependencies: main passes liveDeps() to newProcess, not productionDeps() (a source check, because main itself cannot be called from a test).
func TestMainComposesTheProcessWithTheLiveDependencies(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var arg string
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "newProcess" && len(c.Args) > 0 {
				if last, ok := c.Args[len(c.Args)-1].(*ast.CallExpr); ok {
					if lid, ok := last.Fun.(*ast.Ident); ok {
						arg = lid.Name
					}
				}
			}
		}
		return true
	})
	if arg != "liveDeps" {
		t.Fatalf("main builds the process with %q; want liveDeps", arg)
	}
}

// nowSince is the time since start, read through the clock package (the only place the core reads time).
func nowSince(start time.Time) time.Duration { return clock.System{}.Now().Sub(start) }
