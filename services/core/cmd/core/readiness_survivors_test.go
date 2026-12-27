package main

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// readiness_survivors_test.go: tests that kill the mutants of the IO QA re-run (A1794) that survived the first suite (OBS-05; REQ-NFR-002, INV-16, INV-30). SYNTHETIC: every database
// and server here is local and holds no real data.

// REQ-NFR-002, INV-16: a bound that is not positive is never ready, and the probe is never started: the answer is "not configured", not whatever a probe happens to say in time.
func TestANonPositiveBoundIsNeverReadyAndNothingIsProbed(t *testing.T) {
	for name, bound := range map[string]time.Duration{"zero": 0, "negative": -time.Second} {
		var calls atomic.Int32
		d := dep("record database", func(context.Context) error { calls.Add(1); return nil })
		for i := 0; i < 20; i++ {
			ok, reason := withDependencies(ready, []dependency{d}, bound)()
			if ok {
				t.Fatalf("%s bound: ready", name)
			}
			if reason != "dependency probe is not configured" {
				t.Fatalf("%s bound: reason %q, want the not-configured answer", name, reason)
			}
		}
		time.Sleep(2 * probeBound)
		if n := calls.Load(); n != 0 {
			t.Fatalf("%s bound: the probe was started %d times", name, n)
		}
	}
}

// INV-16: a Trust login that is nil in the map is a failed probe, never skipped, and a good login beside it does not hide it.
func TestANilTrustLoginFailsTheTrustDatabaseProbe(t *testing.T) {
	good, _ := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for name, logins := range map[string]map[string]*pgxpool.Pool{
		"only a nil login":    {"ten_a": nil},
		"a nil beside a good": {"ten_a": good, "ten_b": nil},
		"a nil before a good": {"ten_a": nil, "ten_b": good},
	} {
		d := probeOf(t, dependenciesOf(Components{TrustLogins: logins}, nil), "trust database")
		if err := d.Check(ctx); err == nil {
			t.Errorf("%s: the probe answered", name)
		}
		ok, reason := withDependencies(ready, []dependency{d}, probeBound*20)()
		if ok || reason != "dependency not available: trust database" {
			t.Errorf("%s: ready %v, reason %q", name, ok, reason)
		}
	}
}

// txRecorder is the real pool behind the Record probe's BeginTx; it keeps the options asked for and, inside the transaction the probe opened, attempts a write.
type txRecorder struct {
	pool  *pgxpool.Pool
	opts  []pgx.TxOptions
	write []error
}

func (r *txRecorder) BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	r.opts = append(r.opts, o)
	tx, err := r.pool.BeginTx(ctx, o)
	if err != nil {
		return nil, err
	}
	_, werr := tx.Exec(ctx, "CREATE TEMP TABLE readiness_probe_write_attempt (x int)")
	r.write = append(r.write, werr)
	if werr != nil { // a failed statement aborts the transaction; the probe's rollback still ends it
		return tx, nil
	}
	return tx, nil
}

type recorderDBs map[string]*txRecorder

func (m recorderDBs) For(tenant string) (reconstruct.TxBeginner, error) { return m[tenant], nil }

// INV-30, INV-16: the readiness transaction on the Record database is read-only, so the probe can never write: a write attempted inside it is refused by the database.
func TestTheRecordProbeTransactionIsReadOnlyAndRefusesAWrite(t *testing.T) {
	pool, _ := testpg.NewDatabase(t)
	rec := &txRecorder{pool: pool}
	c := Components{Records: recorderDBs{"ten_a": rec}, ServedTenants: []string{"ten_a"}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := probeOf(t, dependenciesOf(c, nil), "record database").Check(ctx); err != nil {
		t.Fatalf("a reachable database: %v", err)
	}
	if len(rec.opts) != 1 || rec.opts[0].AccessMode != pgx.ReadOnly {
		t.Fatalf("the probe asked for %+v, want one read-only transaction", rec.opts)
	}
	if len(rec.write) != 1 || rec.write[0] == nil || !strings.Contains(rec.write[0].Error(), "read-only transaction") {
		t.Fatalf("a write inside the probe's transaction: %v, want the read-only refusal", rec.write)
	}
}

// serveHealth serves the gRPC health service on a local port with the status for the workflow service name; the returned function stops it.
func serveHealth(t *testing.T, status healthpb.HealthCheckResponse_ServingStatus) (addr string, h *health.Server, stop func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	h = health.NewServer()
	h.SetServingStatus("temporal.api.workflowservice.v1.WorkflowService", status)
	healthpb.RegisterHealthServer(srv, h)
	go func() { _ = srv.Serve(lis) }()
	return lis.Addr().String(), h, srv.Stop
}

// INV-30, REQ-VER-004: the real SDK connection's CheckHealth asks a real gRPC health server and relays its answer: serving is nil; not serving, an unknown service and a stopped server are errors.
func TestTheSDKConnectionHealthCheckAsksTheServer(t *testing.T) {
	addr, h, stop := serveHealth(t, healthpb.HealthCheckResponse_SERVING)
	defer stop()
	c, err := client.NewLazyClient(client.Options{HostPort: addr})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var conn Connection = sdkConnection{c: c, f: newFatalState()}
	hc, ok := conn.(healthChecker)
	if !ok {
		t.Fatal("the SDK connection cannot report its health")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := hc.CheckHealth(ctx); err != nil {
		t.Fatalf("a serving server: %v", err)
	}
	h.SetServingStatus("temporal.api.workflowservice.v1.WorkflowService", healthpb.HealthCheckResponse_NOT_SERVING)
	if err := hc.CheckHealth(ctx); err == nil {
		t.Fatal("a server that is not serving: the health check answered")
	}
	h.SetServingStatus("temporal.api.workflowservice.v1.WorkflowService", healthpb.HealthCheckResponse_SERVING)
	if err := hc.CheckHealth(ctx); err != nil {
		t.Fatalf("serving again: %v", err)
	}
	stop()
	sctx, scancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer scancel()
	if err := hc.CheckHealth(sctx); err == nil {
		t.Fatal("a stopped server: the health check answered")
	}
}

// INV-30: through the probe the core holds, an unhealthy real SDK connection makes the workflow engine dependency down.
func TestTheWorkflowEngineProbeFailsForAnUnhealthyRealConnection(t *testing.T) {
	addr, _, stop := serveHealth(t, healthpb.HealthCheckResponse_NOT_SERVING)
	defer stop()
	c, err := client.NewLazyClient(client.Options{HostPort: addr})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	rw := &workerHandle{rw: &RunningWorker{c: sdkConnection{c: c, f: newFatalState()}}}
	d := probeOf(t, dependenciesOf(Components{}, rw), "workflow engine")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := d.Check(ctx); err == nil {
		t.Fatal("a server that is not serving: the workflow engine probe answered")
	}
}
