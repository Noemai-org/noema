package conformance_e2e

// CON-13 (REQ-CAP-007, REQ-OPS-006, REQ-EXE-010, REQ-TST-012; INV-03, INV-07, INV-34, INV-37, INV-38): the conformance suite run against the connectors of the repository and against hand
// mutants of them. The targets are real: the synthetic reference ledger (a separate module, built and run here, with its own PostgreSQL database and its own fault plan) behind a wire proxy.
// Nothing in a connector is mocked and no failure is produced by a branch of a connector (AGENT-12). SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, _ := os.Getwd()
	repo, err := findRepo(wd)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

var ledgerBinary struct {
	dir  string
	path string
}

// ledger builds the reference ledger once per test binary.
func ledger(t *testing.T) string {
	t.Helper()
	if ledgerBinary.path == "" {
		wd, _ := os.Getwd()
		repo, err := findRepo(wd)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp("", "conformance-ledger-")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		if ledgerBinary.path, err = buildLedger(ctx, repo, dir); err != nil {
			t.Fatal(err)
		}
		ledgerBinary.dir = dir
	}
	return ledgerBinary.path
}

// database makes an empty database on the test server for one run of the ledger.
var dbSeq atomic.Int64

func database(t *testing.T) string {
	t.Helper()
	server := testpg.ServerURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("conf_%d_%d", os.Getpid(), dbSeq.Add(1))
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if a, err := pgxpool.New(c, server); err == nil {
			defer a.Close()
			_, _ = a.Exec(c, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		}
	})
	return strings.Replace(server, "/postgres?", "/"+name+"?", 1)
}

func startLedger(t *testing.T, kind ledgerKind, wrap func(conformance.Connector, ledgerWire) conformance.Connector) *ledgerHarness {
	t.Helper()
	h, err := startLedgerHarness(context.Background(), ledgerConfig{Repo: repoRoot(t), Binary: ledger(t), WorkDir: t.TempDir(), DSN: database(t), Kind: kind, Wrap: wrap})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

var runNow = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// breakerCircuit adapts execution/breaker's Breaker to the SDK's Circuit port (the same 12 lines as in the SDK's tests and in the guide).
type breakerCircuit struct{ b *breaker.Breaker }

func (c breakerCircuit) Allow() (connectorsdk.Permit, error) {
	p, err := c.b.Allow()
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (c breakerCircuit) Timeout() time.Duration { return c.b.Timeout() }

// guard puts the SDK's guard, on the existing breaker and rate limiter, in front of a connector. The numbers are this test's inputs, as a descriptor's would be (AGENT-16): the circuit opens at
// an error rate of one half over a minute once two outcomes are in, and stays open for thirty seconds of the guard's own simulated clock.
func guard(inner conformance.Connector) (conformance.Connector, func(time.Duration), int) {
	clk := clock.NewManual(runNow)
	params, err := breaker.ParamsOf(contracts.CapabilityDescriptorV2Limits{RatePerPrincipalPerHour: 100000, TimeoutMs: 20000,
		CircuitBreaker: contracts.CapabilityDescriptorV2LimitsCircuitBreaker{ErrorRate: json.Number("0.5"), WindowS: 60}})
	if err != nil {
		panic(err)
	}
	b, err := breaker.New(clk, params, breaker.Policy{MinSamples: 2, Cooldown: 30 * time.Second}, nil)
	if err != nil {
		panic(err)
	}
	l, err := breaker.NewRateLimiter(clk, params)
	if err != nil {
		panic(err)
	}
	g, err := connectorsdk.NewGuard(inner, breakerCircuit{b}, l)
	if err != nil {
		panic(err)
	}
	return g, clk.Advance, 2
}

func run(t *testing.T, h conformance.Harness, id string) *conformance.Report {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	r, err := conformance.Run(ctx, h, conformance.Config{ConnectorID: id, RetryHorizonSeconds: 86400, ValidDays: 30, Now: runNow, Guard: guard})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func show(t *testing.T, r *conformance.Report) {
	t.Helper()
	var b strings.Builder
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "\n  %-9s %-9s %-26s %s [%s] %s", c.Status, c.Kind, c.Family, c.Name, c.Missing, c.Detail)
	}
	raw, _ := json.Marshal(r.Record)
	t.Logf("connector %s command %s: conformant=%v tier=%s write_enabled=%v missing=%v%s\n  record %s", r.ConnectorID, r.Command, r.Conformant, r.Tier, r.WriteEnabled, r.Missing, b.String(), raw)
}

func TestNativeConnectorOnTheReferenceLedger(t *testing.T) {
	h := startLedger(t, ledgerKindNative, nil)
	r := run(t, h, "gwsyn")
	show(t, r)
}

func TestEngineConnectorOnTheReferenceLedger(t *testing.T) {
	h := startLedger(t, ledgerKindEngine, nil)
	r := run(t, h, "sdk-engine")
	show(t, r)
}

func TestFineractConnectorOnTheSyntheticDouble(t *testing.T) {
	h, err := startFineractHarness(context.Background(), finConfig{WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	r := run(t, h, "fineract")
	show(t, r)
}
