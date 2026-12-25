package breaker_test

// CAP-01 (REQ-CAP-003; INV-11; AGENT-16; EC-E08): one circuit per tenant and capability, built from that capability's descriptor limits and the pack's policy. One tenant's
// failures never open another tenant's circuit, and one capability's never open another's. A capability with no descriptor limits has no circuit, so it is refused, never given a
// default one. Every state change is recorded under its tenant and capability before it takes effect; a change that cannot be recorded keeps the circuit closed to calls. Time
// comes only from a simulated clock. SYNTHETIC: tenants and capabilities are opaque names.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type change struct {
	key      breaker.Key
	from, to breaker.State
}

type changeLog struct {
	got  []change
	fail func(breaker.Key, breaker.State, breaker.State) error
}

func (l *changeLog) record(k breaker.Key, from, to breaker.State) error {
	l.got = append(l.got, change{k, from, to})
	if l.fail != nil {
		return l.fail(k, from, to)
	}
	return nil
}

func paramsFor(t *testing.T, caps ...string) map[string]breaker.Params {
	t.Helper()
	out := map[string]breaker.Params{}
	for _, c := range caps {
		p, err := breaker.ParamsOfV3(limitsV3("0.5", 60, 3000, 5))
		if err != nil {
			t.Fatal(err)
		}
		out[c] = p
	}
	return out
}

func newSet(t *testing.T, clk clock.Clock, log *changeLog) *breaker.Set {
	t.Helper()
	s, err := breaker.NewSet(clk, paramsFor(t, "cap_a", "cap_b"), policy(2, time.Minute), log.record)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func fail(t *testing.T, s *breaker.Set, tenant, capability string) {
	t.Helper()
	p, err := s.Allow(tenant, capability)
	if err != nil {
		t.Fatalf("Allow(%s, %s) refused while closed: %v", tenant, capability, err)
	}
	_ = p.Done(false)
}

func isOpen(err error) bool {
	var open *breaker.OpenError
	return errors.As(err, &open)
}

func TestOneTenantsFailuresNeverOpenAnotherTenantsCircuit(t *testing.T) {
	log := &changeLog{}
	s := newSet(t, clock.NewManual(t0), log)
	fail(t, s, "ten_one", "cap_a")
	fail(t, s, "ten_one", "cap_a")
	if _, err := s.Allow("ten_one", "cap_a"); !isOpen(err) {
		t.Fatalf("after two failures of two, ten_one's cap_a allowed a call: %v", err)
	}
	for _, k := range []breaker.Key{{TenantID: "ten_two", CapabilityID: "cap_a"}, {TenantID: "ten_one", CapabilityID: "cap_b"}} {
		p, err := s.Allow(k.TenantID, k.CapabilityID)
		if err != nil {
			t.Fatalf("%+v was refused by another circuit's failures: %v", k, err)
		}
		_ = p.Done(true)
	}
	want := change{breaker.Key{TenantID: "ten_one", CapabilityID: "cap_a"}, breaker.Closed, breaker.Open}
	if len(log.got) != 1 || log.got[0] != want {
		t.Fatalf("changes %+v; want exactly %+v", log.got, want)
	}
}

func TestACapabilityWithNoLimitsOrACallWithNoTenantIsRefused(t *testing.T) {
	s := newSet(t, clock.NewManual(t0), &changeLog{})
	for _, k := range []breaker.Key{{TenantID: "ten_one", CapabilityID: "cap_unknown"}, {TenantID: "", CapabilityID: "cap_a"}, {TenantID: "ten_one", CapabilityID: ""}} {
		p, err := s.Allow(k.TenantID, k.CapabilityID)
		if err == nil || p != nil {
			t.Errorf("Allow(%q, %q) = %v, %v; want a refusal and no permit", k.TenantID, k.CapabilityID, p, err)
		}
		if isOpen(err) {
			t.Errorf("Allow(%q, %q): a missing circuit is not an open one: %v", k.TenantID, k.CapabilityID, err)
		}
	}
}

func TestTheSetNeedsAClockLimitsAPolicyAndARecorder(t *testing.T) {
	ok := paramsFor(t, "cap_a")
	rec := (&changeLog{}).record
	for name, build := range map[string]func() (*breaker.Set, error){
		"no clock": func() (*breaker.Set, error) { return breaker.NewSet(nil, ok, policy(2, time.Minute), rec) },
		"no limits": func() (*breaker.Set, error) {
			return breaker.NewSet(clock.NewManual(t0), nil, policy(2, time.Minute), rec)
		},
		"no policy": func() (*breaker.Set, error) { return breaker.NewSet(clock.NewManual(t0), ok, breaker.Policy{}, rec) },
		"no recorder": func() (*breaker.Set, error) {
			return breaker.NewSet(clock.NewManual(t0), ok, policy(2, time.Minute), nil)
		},
		"limits not from ParamsOf": func() (*breaker.Set, error) {
			return breaker.NewSet(clock.NewManual(t0), map[string]breaker.Params{"cap_a": {}}, policy(2, time.Minute), rec)
		},
		"a capability with no name": func() (*breaker.Set, error) {
			return breaker.NewSet(clock.NewManual(t0), map[string]breaker.Params{"": ok["cap_a"]}, policy(2, time.Minute), rec)
		},
	} {
		if s, err := build(); err == nil || s != nil {
			t.Errorf("%s: NewSet = %v, %v; want a refusal", name, s, err)
		}
	}
}

// A change that lets calls through again (OPEN to HALF_OPEN) and cannot be recorded is undone: the circuit stays OPEN and the probe is refused (fail closed).
func TestAChangeThatCannotBeRecordedKeepsTheCircuitShut(t *testing.T) {
	clk := clock.NewManual(t0)
	log := &changeLog{}
	s := newSet(t, clk, log)
	fail(t, s, "ten_one", "cap_a")
	fail(t, s, "ten_one", "cap_a")
	log.fail = func(_ breaker.Key, _, to breaker.State) error {
		if to == breaker.HalfOpen {
			return errors.New("synthetic: the Record refused the append")
		}
		return nil
	}
	clk.Advance(2 * time.Minute)
	if p, err := s.Allow("ten_one", "cap_a"); err == nil || p != nil {
		t.Fatalf("a probe went through on an unrecorded HALF_OPEN: %v, %v", p, err)
	}
	if st := s.State("ten_one", "cap_a"); st != breaker.Open {
		t.Fatalf("state %s; want OPEN after the record failed", st)
	}
}

// The timeout a caller applies is the capability's own descriptor timeout.
func TestTheTimeoutIsTheCapabilitysDescriptorTimeout(t *testing.T) {
	s := newSet(t, clock.NewManual(t0), &changeLog{})
	if d, err := s.Timeout("cap_a"); err != nil || d != 3*time.Second {
		t.Fatalf("Timeout(cap_a) = %v, %v; want 3 s", d, err)
	}
	if _, err := s.Timeout("cap_unknown"); err == nil {
		t.Fatal("a capability with no limits has a timeout")
	}
}
