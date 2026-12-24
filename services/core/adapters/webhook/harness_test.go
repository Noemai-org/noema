package webhook_test

// The conformance harness over the simulator: the real service behind the suite's wire proxy, its own faults, its own clock and its own log. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

const command = "deliver_handoff"

// maker builds one connector against a base URL with a deadline.
type maker func(s *sim, base string, timeout time.Duration) (*connectorsdk.Engine, error)

type harness struct {
	s       *sim
	face    string
	midway  string // the fault that is a failure half way on this face
	make    maker
	proxy   *wire.Proxy
	mark, n int
	mu      sync.Mutex
	engines []*connectorsdk.Engine
	main    conformance.Connector
}

var _ conformance.Harness = (*harness)(nil)

func newHarness(t *testing.T, face, midway string, m maker) *harness {
	t.Helper()
	s := startSim(t)
	p, err := wire.New(s.url)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{s: s, face: face, midway: midway, make: m, proxy: p}
	t.Cleanup(h.Close)
	if h.main, err = h.ConnectorWith(context.Background(), conformance.Options{}); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) Tenant() contracts.CommonV1TenantId { return tenant }
func (h *harness) Command() string                    { return command }
func (h *harness) SyntheticTarget() bool              { return true }
func (h *harness) Secrets() []string                  { return h.s.secrets }
func (h *harness) Connector() conformance.Connector   { return h.main }
func (h *harness) ForeignSubject() string             { return "zzz.thing:hof_other" }
func (h *harness) Mark()                              { h.mark = len(h.proxy.Entries()) }
func (h *harness) Quiesce()                           { h.proxy.Wait() }
func (h *harness) Close()                             { h.proxy.Close() }
func (h *harness) Attempts() conformance.Attempts {
	return conformance.CountAttempts(h.proxy.Entries()[h.mark:])
}

func (h *harness) ConnectorWith(ctx context.Context, o conformance.Options) (conformance.Connector, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	e, err := h.make(h.s, h.proxy.URL(), timeout)
	if err != nil {
		return nil, err
	}
	if err := e.Bind(ctx); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.engines = append(h.engines, e)
	return e, nil
}

func (h *harness) Recover(ctx context.Context, _ conformance.Connector) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.engines {
		if err := e.Bind(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (h *harness) NewSubject(context.Context) (conformance.Subject, error) {
	h.n++
	ref := fmt.Sprintf("hof_SYN%05dEND", h.n)
	return conformance.Subject{Ref: "noema.handoff:" + ref, ID: ref}, nil
}

func (h *harness) Request(_ context.Context, s conformance.Subject, key, version, _ string, v conformance.Variant) (contracts.ActionConnectorV1ApplyRequest, error) {
	req := request(s.ID, key, version)
	switch v {
	case conformance.VariantOtherPayload:
		req.Params["reason"] = quoted("ANOTHER_REASON")
	case conformance.VariantOtherSubject:
		req.Params["handoff_ref"] = quoted("hof_SYNOTHER")
	}
	return req, nil
}

func quoted(s string) contracts.ActionConnectorV1ApplyRequestParamsValue {
	return contracts.ActionConnectorV1ApplyRequestParamsValue(fmt.Sprintf("%q", s))
}

func request(handoff, key, version string) contracts.ActionConnectorV1ApplyRequest {
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: tenant, SubjectRef: contracts.CommonV1ResourceRef("noema.handoff:" + handoff),
		Command: command, IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: version, SlotKey: "slot-1",
		Params: map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{"handoff_ref": quoted(handoff), "decision_ref": quoted("dec_SYN01"), "reason": quoted("EVIDENCE_CONFLICT"),
			"unresolved": quoted("record.state"), "evidence_refs": quoted("evd_01,evd_02"), "target_ref": quoted("x.record:****1234")}}
}

func (h *harness) TrueEffects(_ context.Context, s conformance.Subject) (int, error) {
	v, err := h.s.arrived()
	n := 0
	for _, a := range v.Arrivals {
		if a.Face == h.face && (a.Reference == s.ID || strings.Contains(a.Text, s.ID)) {
			n++
		}
	}
	return n, err
}

func (h *harness) Arm(_ context.Context, f conformance.Fault, s conformance.Subject) error {
	switch {
	case conformance.IsWireKind(f.Kind):
		return conformance.ArmWire(h.proxy, f)
	case f.Kind == conformance.TargetLyingAck:
		return h.s.arm(h.face, "lying_ack", s.ID, 1, nil)
	case f.Kind == conformance.TargetCommitThenDrop:
		return h.s.arm(h.face, "commit_then_drop", s.ID, 1, nil)
	case f.Kind == conformance.TargetCrashMidway:
		return h.s.arm(h.face, h.midway, s.ID, 1, map[string]string{"code": "500"})
	}
	return fmt.Errorf("%w: %s", conformance.ErrUnsupported, f.Kind)
}

func (h *harness) Disarm(context.Context) error {
	h.proxy.Reset()
	return h.s.control("POST", "/control/v1/reset", nil, nil)
}

func (h *harness) AdvanceClock(_ context.Context, seconds int64) error { return h.s.advance(seconds) }

// HoldInFlight sends one delivery and waits until the simulator holds it. The connector under test sends it, so that what it knows of its own dispatch is measured.
func (h *harness) HoldInFlight(ctx context.Context, s conformance.Subject, key, version string) (func(), error) {
	req, err := h.Request(ctx, s, key, version, "", conformance.VariantPlain)
	if err != nil {
		return nil, err
	}
	if err := h.s.arm(h.face, "hold", s.ID, 1, map[string]string{"max_ms": "15000"}); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() { defer close(done); h.main.Apply(ctx, req) }()
	for range 400 {
		if v, err := h.s.arrived(); err == nil && v.InFlight == 1 {
			return func() { _ = h.s.control("POST", "/control/v1/release", nil, nil); <-done }, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, errors.New("the delivery did not reach the simulator")
}

// A channel has no other writer the bench can play against one handoff, and no hold: the guarantee stays missing.
func (h *harness) WriteAs(context.Context, string, conformance.Subject) (bool, error) {
	return false, conformance.ErrUnsupported
}
func (h *harness) PlaceHold(context.Context, conformance.Subject) error {
	return conformance.ErrUnsupported
}
