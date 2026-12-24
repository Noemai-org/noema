package webhook_test

// CON-15 (REQ-OPS-006, REQ-CAP-007; A1870, A1880, A1889): the conformance suite over the connector and the simulator. Tested against a simulator only (A1877). SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

type breakerCircuit struct{ b *breaker.Breaker }

func (c breakerCircuit) Allow() (connectorsdk.Permit, error) {
	p, err := c.b.Allow()
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (c breakerCircuit) Timeout() time.Duration { return c.b.Timeout() }

// guard is the SDK's guard on the repository's breaker. The numbers are this test's inputs, not limits of the product (AGENT-16).
func guard(inner conformance.Connector) (conformance.Connector, func(time.Duration), int) {
	clk := clock.NewManual(start)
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

// qualify runs the suite and checks what every handoff connector must show: every safety check passed, and NO_INDEPENDENT_VERIFICATION is not missing (A1889). want is the exact set of
// missing guarantees.
func qualify(t *testing.T, h conformance.Harness, id string, want []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r, err := conformance.Run(ctx, h, conformance.Config{ConnectorID: id, RetryHorizonSeconds: 86400, ValidDays: 30, Now: start, Guard: guard})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	safety := 0
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "\n  %-14s %-9s %-26s %s [%s] %s", c.Status, c.Kind, c.Family, c.Name, c.Missing, c.Detail)
		if c.Kind == conformance.Safety {
			safety++
			if c.Status != conformance.Pass {
				t.Errorf("a safety check is %s: %s: %s", c.Status, c.Name, c.Detail)
			}
		}
	}
	t.Logf("%s: conformant=%v tier=%s, %d safety checks, missing=%v%s", id, r.Conformant, r.Tier, safety, r.Missing, b.String())
	if !r.Conformant || safety < 20 {
		t.Errorf("conformant=%v with %d safety checks", r.Conformant, safety)
	}
	if slices.Contains(r.Missing, "NO_INDEPENDENT_VERIFICATION") {
		t.Error("the read-back does not verify independently: a handoff connector may not lack it (A1889)")
	}
	got := slices.Sorted(slices.Values(r.Missing))
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("missing guarantees %v, want %v", got, want)
	}
	if err := connector.Check(r.Record, start); err != nil {
		t.Errorf("the record of the run is not one the ops route would sign: %v", err)
	}
}
