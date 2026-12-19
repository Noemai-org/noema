package breaker_test

// CAP-01 (REQ-CAP-003; AGENT-16): the pack's descriptors are capability-descriptor.v3 (schema 3.0), so the breaker reads v3 limits by the same rules as v2: the
// values come from the descriptor, and a missing, zero, malformed or overflowing value is refused, never defaulted. SYNTHETIC.

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func limitsV3(rate string, windowS, timeoutMs, perHour int64) contracts.CapabilityDescriptorV3Limits {
	return contracts.CapabilityDescriptorV3Limits{RatePerPrincipalPerHour: perHour, TimeoutMs: timeoutMs,
		CircuitBreaker: contracts.CapabilityDescriptorV3LimitsCircuitBreaker{ErrorRate: json.Number(rate), WindowS: windowS}}
}

func TestV3ParamsComeFromTheDescriptorAndBadValuesAreRefused(t *testing.T) {
	p, err := breaker.ParamsOfV3(limitsV3("0.5", 60, 3000, 5))
	if err != nil || p.Window != time.Minute || p.Timeout != 3*time.Second || p.RatePerPrincipalPerHour != 5 {
		t.Fatalf("params = %+v, %v; want a minute, 3 s and 5", p, err)
	}
	for name, l := range map[string]contracts.CapabilityDescriptorV3Limits{
		"rate zero":                    limitsV3("0", 60, 3000, 5),
		"rate above one":               limitsV3("1.01", 60, 3000, 5),
		"rate negative":                limitsV3("-0.5", 60, 3000, 5),
		"rate not decimal":             limitsV3("half", 60, 3000, 5),
		"rate exponent":                limitsV3("5e-1", 60, 3000, 5),
		"rate empty":                   limitsV3("", 60, 3000, 5),
		"window zero":                  limitsV3("0.5", 0, 3000, 5),
		"window negative":              limitsV3("0.5", -1, 3000, 5),
		"timeout zero":                 limitsV3("0.5", 60, 0, 5),
		"timeout negative":             limitsV3("0.5", 60, -1, 5),
		"per hour zero":                limitsV3("0.5", 60, 3000, 0),
		"window overflows a Duration":  limitsV3("0.5", math.MaxInt64/int64(time.Second)+1, 3000, 5),
		"timeout overflows a Duration": limitsV3("0.5", 60, math.MaxInt64/int64(time.Millisecond)+1, 5),
	} {
		if _, err := breaker.ParamsOfV3(l); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// A v3 descriptor's limits, decoded as the contract decodes them, give the same parameters as the same numbers in v2: one rule for both versions.
func TestV3LimitsDecodedFromAContractObjectReadLikeV2(t *testing.T) {
	var l contracts.CapabilityDescriptorV3Limits
	if err := json.Unmarshal([]byte(`{"rate_per_principal_per_hour": 7, "timeout_ms": 2500, "circuit_breaker": {"error_rate": 0.25, "window_s": 30}}`), &l); err != nil {
		t.Fatal(err)
	}
	got, err := breaker.ParamsOfV3(l)
	if err != nil {
		t.Fatal(err)
	}
	want, err := breaker.ParamsOf(limits("0.25", 30, 2500, 7))
	if err != nil {
		t.Fatal(err)
	}
	if got.Window != want.Window || got.Timeout != want.Timeout || got.RatePerPrincipalPerHour != want.RatePerPrincipalPerHour {
		t.Fatalf("v3 %+v, v2 %+v: want the same parameters", got, want)
	}
}
