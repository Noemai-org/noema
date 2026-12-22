package conformance_e2e

// CON-13 (REQ-CAP-007, REQ-OPS-006, REQ-EXE-010, REQ-TST-012; INV-03, INV-07, INV-34, INV-37, INV-38): the conformance suite run against the connectors of the repository and against hand
// mutants of them. The targets are real: the synthetic reference ledger (a separate module, built and run here, with its own PostgreSQL database and its own fault plan) behind a wire proxy.
// Nothing in a connector is mocked and no failure is produced by a branch of a connector (AGENT-12). SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/connector"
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

// failing is the set of checks a run did not pass: a failed check, and a safety check that could not be run (a safety check that was not run is not a pass).
func failing(r *conformance.Report) map[string]bool {
	out := map[string]bool{}
	for _, c := range r.Checks {
		if c.Status == conformance.Fail || (c.Kind == conformance.Safety && c.Status == conformance.NotRun) {
			out[string(c.Family)+" | "+c.Name] = true
		}
	}
	return out
}

// onlyIn fails the test for every failing check whose family is not one of the known findings of the connector (documented in status/CON-13.md and the PR body; each is fixed in a separate
// pull request that touches only that adapter). The set of failing families may shrink when a fix merges; it may never grow.
func onlyIn(t *testing.T, r *conformance.Report, known ...conformance.Family) {
	t.Helper()
	allowed := map[conformance.Family]bool{}
	for _, f := range known {
		allowed[f] = true
	}
	for _, c := range r.Checks {
		if (c.Status == conformance.Fail || (c.Kind == conformance.Safety && c.Status == conformance.NotRun)) && !allowed[c.Family] {
			t.Errorf("unexpected: %s %s %s: %s", c.Status, c.Family, c.Name, c.Detail)
		}
	}
}

func checkRecord(t *testing.T, r *conformance.Report) {
	t.Helper()
	if err := connector.Check(r.Record, runNow); err != nil {
		t.Errorf("the record of the run is not one the ops route would sign: %v", err)
	}
	if r.Tier != string(r.Record.Tier) || r.Tier != conformance.TierOf(r.Missing) && r.Conformant {
		t.Errorf("tier %s, record %s, missing %v: the tier must be the rule's value of what was measured", r.Tier, r.Record.Tier, r.Missing)
	}
	if !r.Conformant && r.Tier != "C" {
		t.Errorf("a connector that failed a safety check has tier %s: it must be C", r.Tier)
	}
	if r.WriteEnabled != (r.Conformant && (r.Tier == "A" || r.Tier == "B")) {
		t.Errorf("write enabled %v for conformant=%v tier=%s", r.WriteEnabled, r.Conformant, r.Tier)
	}
}

func TestNativeConnectorOnTheReferenceLedger(t *testing.T) { // REQ-CAP-007, REQ-TST-012; INV-34, INV-37
	r := run(t, startLedger(t, ledgerKindNative, nil), "gwsyn")
	show(t, r)
	checkRecord(t, r)
	// Known findings of the native connector (adapters/native): it applies a request of another contract version and passes on an answer of another contract version.
	onlyIn(t, r, conformance.FamilyContractVersion)
	if len(r.Missing) != 0 {
		t.Errorf("the target gives every guarantee and the native connector shows it: missing %v", r.Missing)
	}
}

func TestEngineConnectorOnTheReferenceLedger(t *testing.T) { // REQ-CAP-007, REQ-EXE-010
	r := run(t, startLedger(t, ledgerKindEngine, nil), "sdk-engine")
	show(t, r)
	checkRecord(t, r)
	onlyIn(t, r, conformance.FamilyDuplicateSubmission) // the one guarantee the engine cannot give over this target: the target keeps no digest of the payload
	if !r.Conformant || len(r.Missing) != 1 || r.Missing[0] != "NO_PAYLOAD_BINDING" || r.Tier != "C" || r.WriteEnabled {
		t.Errorf("conformant=%v tier=%s missing=%v write=%v", r.Conformant, r.Tier, r.Missing, r.WriteEnabled)
	}
}

func TestFineractConnectorOnTheSyntheticDouble(t *testing.T) { // the brief's done-when: the suite runs against the Fineract connector
	h, err := startFineractHarness(context.Background(), finConfig{WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	r := run(t, h, "fineract")
	show(t, r)
	checkRecord(t, r)
	// Known findings of the Fineract adapter: the transport resends a keyed write on a lost connection, and a request of another contract version is applied. The guarantees it lacks are the ones
	// its README names (what this target cannot give); the double cannot be asked for the others, so they are not run, and not run is missing.
	onlyIn(t, r, conformance.FamilyResponseLost, conformance.FamilyContractVersion, conformance.FamilyPartialFailure, conformance.FamilyDuplicateSubmission, conformance.FamilyPerOriginal,
		conformance.FamilyOtherWriters, conformance.FamilyLyingIdempotency, conformance.FamilyAbsenceAndFinality)
	want := []string{"NO_ATOMIC_APPLY", "NO_DEDUP_WINDOW", "NO_PAYLOAD_BINDING", "NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS", "NO_INDEPENDENT_VERIFICATION", "NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"}
	if got := r.Missing; len(got) != len(want) || conformance.TierOf(got) != "C" || r.WriteEnabled {
		t.Errorf("missing %v tier %s write %v", got, conformance.TierOf(got), r.WriteEnabled)
	}
	for _, m := range want {
		if !slices.Contains(r.Missing, m) {
			t.Errorf("%s is not missing: the README says this target cannot give it", m)
		}
	}
}

func TestASafetyCheckThatWasNotRunIsNotAPass(t *testing.T) { // fail closed: no Guard is given, so the circuit check cannot run
	h := startLedger(t, ledgerKindEngine, nil)
	r, err := conformance.Run(context.Background(), h, conformance.Config{ConnectorID: "sdk-engine", RetryHorizonSeconds: 86400, ValidDays: 30, Now: runNow})
	if err != nil {
		t.Fatal(err)
	}
	var notRun bool
	for _, c := range r.Checks {
		notRun = notRun || (c.Family == conformance.FamilyCircuitOpen && c.Status == conformance.NotRun)
	}
	if !notRun || r.Conformant || r.WriteEnabled || r.Tier != "C" {
		t.Errorf("circuit check not run=%v conformant=%v write=%v tier=%s", notRun, r.Conformant, r.WriteEnabled, r.Tier)
	}
}

func TestARunWithAnIncompleteConfigurationDoesNotStart(t *testing.T) {
	h := startLedger(t, ledgerKindEngine, nil)
	for _, cfg := range []conformance.Config{{}, {ConnectorID: "x"}, {ConnectorID: "x", RetryHorizonSeconds: 1}, {ConnectorID: "x", RetryHorizonSeconds: 1, ValidDays: 1}} {
		if _, err := conformance.Run(context.Background(), h, cfg); err == nil {
			t.Errorf("%+v started", cfg)
		}
	}
}

// leakyGuard answers CIRCUIT_OPEN and sends the write anyway.
type leakyGuard struct {
	conformance.Connector
	inner conformance.Connector
}

func (l leakyGuard) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	resp := l.Connector.Apply(ctx, req)
	if connectorsdk.Classify(resp).Code == "CIRCUIT_OPEN" {
		_ = l.inner.Apply(ctx, req)
	}
	return resp
}

func TestACircuitThatLetsWritesThroughWhileOpenFailsTheCircuitCheck(t *testing.T) { // REQ-CAP-003: with the circuit open, dispatches are 0
	h := startLedger(t, ledgerKindEngine, nil)
	leaky := func(inner conformance.Connector) (conformance.Connector, func(time.Duration), int) {
		g, advance, n := guard(inner)
		return leakyGuard{g, inner}, advance, n
	}
	r, err := conformance.Run(context.Background(), h, conformance.Config{ConnectorID: "x", RetryHorizonSeconds: 86400, ValidDays: 30, Now: runNow, Guard: leaky})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Checks {
		if c.Family == conformance.FamilyCircuitOpen {
			if c.Status != conformance.Fail || !strings.Contains(c.Detail, "reached the wire while the circuit was open") {
				t.Fatalf("%s: %s", c.Status, c.Detail)
			}
			return
		}
	}
	t.Fatal("no circuit check")
}
