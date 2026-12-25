// Package handofftest is the one table of tests that every kind of handoff connector must pass through the core, unchanged (EXE-18; A1870, A1877; US-06, INV-07, INV-37, INV-12). A new kind brings
// a Target, not a new test. Test support only: nothing outside a _test.go file imports it. SYNTHETIC targets on loopback only.
package handofftest

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Target is one synthetic destination and its kind of connector.
type Target interface {
	// Builders is the builder map the composition would use, Kind the kind under test and Config its configuration for this target.
	Builders() map[string]handoffconn.Builder
	Kind() string
	Config() json.RawMessage
	Clock() clock.Clock
	TimeoutMS() int64
	// LoseReply makes the next delivery of a handoff arrive with its answer lost; Vanish makes it answered with a success and not kept, or not shown.
	LoseReply(handoffRef string) error
	Vanish(handoffRef string) error
	// Deliveries counts the attempts to deliver a handoff that reached the target, and Arrived what the target's own log says it holds.
	Deliveries(handoffRef string) (int, error)
	Arrived(handoffRef string) (int, error)
}

const (
	mine, other     = "ten_synthetic01", "ten_synthetic02"
	main, elsewhere = "main-desk", "other-desk"
	entity          = "handoff"
	subject         = "noema.handoff:"
)

// process is what one start of the core builds from the deployment file.
type process struct {
	t *testing.T
	d handoffconn.Dispatcher
	s handoffconn.Source
}

// boot starts a process: the registry of a file in which tenant one has the connector main-desk and tenant two other-desk, both on the same target.
func boot(t *testing.T, target Target) process {
	t.Helper()
	at := func(tenant, id string) map[string]any {
		return map[string]any{"tenant_id": tenant, "connector_id": id, "kind": target.Kind(), "config": target.Config()}
	}
	raw, err := json.Marshal(map[string]any{"schema_version": "1.0", "targets": []any{at(mine, main), at(other, elsewhere)}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := handoffconn.New(raw, target.Builders(), target.Clock())
	if err != nil {
		t.Fatal(err)
	}
	return process{t, handoffconn.Dispatcher{Registry: r, ConnectorRef: func(req controller.DispatchRequest) string { return req.CapabilityID }},
		handoffconn.Source{Registry: r, Entity: entity, ConnectorOf: func(context.Context, contracts.CommonV1TenantId, string) (string, error) { return main, nil }}}
}

func params(handoff string) map[string]any {
	return map[string]any{"handoff_ref": handoff, "decision_ref": "dec_SYN01", "reason": "EVIDENCE_CONFLICT", "unresolved": "record.state", "evidence_refs": "evd_01,evd_02", "target_ref": "x.record:****1234"}
}

func key(c string) string {
	return "idk_v1_" + strings.Repeat(c, len("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"))
}

// send dispatches a handoff, with no slot key, as the controller does: a handoff takes no slot. In this table the test puts the connector reference in the capability field.
func (p process) send(target Target, tenant, connector, handoff, k string, change func(map[string]any)) controller.TransportResult {
	p.t.Helper()
	in := params(handoff)
	if change != nil {
		change(in)
	}
	return p.d.Dispatch(p.t.Context(), controller.DispatchRequest{TenantID: tenant, CapabilityID: connector, IdempotencyKey: k, Params: in, TimeoutMS: target.TimeoutMS()})
}

func (p process) read(tenant, handoff, k string) (string, []map[string]any) {
	p.t.Helper()
	class, _, rows, err := p.s.EffectRows(p.t.Context(), contracts.CommonV1TenantId(tenant), entity, subject+handoff, k)
	if err != nil {
		p.t.Fatal(err)
	}
	return class, rows
}

func check(t *testing.T, what string, got controller.TransportResult, want controller.ExecutionState) {
	t.Helper()
	if state := controller.Classify(got); state != want {
		t.Errorf("%s: %s (%+v), want %s", what, state, got, want)
	}
}

func counts(t *testing.T, target Target, handoff string, deliveries, arrived int) {
	t.Helper()
	d, err1 := target.Deliveries(handoff)
	a, err2 := target.Arrived(handoff)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	if d != deliveries || a != arrived {
		t.Errorf("%s: %d deliveries reached the target and it holds %d, want %d and %d", handoff, d, a, deliveries, arrived)
	}
}

const (
	acknowledged = controller.StateAcknowledged
	unknown      = controller.StateOutcomeUnknown
	refused      = controller.StateRejectedByTarget
	defect       = controller.StateFailedTerminal
)

// Run is the table. start gives a fresh target.
func Run(t *testing.T, start func(t *testing.T) Target) {
	for _, c := range []struct {
		name string
		test func(*testing.T, Target)
	}{
		{"a handoff is sent once and read back", sentOnce},
		{"a lost reply is found and never sent again", lostReply},
		{"the same handoff sent at once is one delivery", atOnce},
		{"what cannot be found stays unknown and is not resent", notFound},
		{"only the tenant's own connector is selected", ownConnector},
		{"only the closed parameters are sent", closedSet},
	} {
		t.Run(c.name, func(t *testing.T) { c.test(t, start(t)) })
	}
}

func sentOnce(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_SENTONCE"
	if class, _ := p.read(mine, h, key("a")); class != "NOT_YET_KNOWN" {
		t.Errorf("before anything was sent the read-back says %s", class)
	}
	first := p.send(target, mine, main, h, key("a"), nil)
	check(t, "the send", first, acknowledged)
	class, rows := p.read(mine, h, key("a"))
	if class != "FOUND" || len(rows) != 1 || rows[0]["handoff_ref"] != h || rows[0]["effect_ref"] != first.ExternalAck || first.ExternalAck == "" {
		t.Errorf("the read-back is %s %v, the acknowledgement %q", class, rows, first.ExternalAck)
	}
	if class, _ := p.read(mine, h, key("b")); class != "NOT_YET_KNOWN" {
		t.Errorf("under a key that was never used the read-back says %s", class)
	}
	again := p.send(target, mine, main, h, key("a"), nil)
	check(t, "the same send again", again, acknowledged)
	if again.ExternalAck != first.ExternalAck {
		t.Errorf("the second answer names %q, the first %q", again.ExternalAck, first.ExternalAck)
	}
	check(t, "another key for a handoff that arrived", p.send(target, mine, main, h, key("b"), nil), refused)
	counts(t, target, h, 1, 1)
}

func lostReply(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_LOSTREPLY"
	if err := target.LoseReply(h); err != nil {
		t.Fatal(err)
	}
	check(t, "a lost reply", p.send(target, mine, main, h, key("a"), nil), unknown)
	for name, p := range map[string]process{"the same process": p, "a new process": boot(t, target)} {
		if class, rows := p.read(mine, h, key("a")); class != "FOUND" || len(rows) != 1 {
			t.Errorf("%s: the read-back says %s", name, class)
		}
		check(t, name+": the send replayed", p.send(target, mine, main, h, key("a"), nil), acknowledged)
	}
	counts(t, target, h, 1, 1)
}

func atOnce(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_ATONCE"
	answers := make(chan controller.TransportResult, len(h))
	for range h {
		go func() { answers <- p.send(target, mine, main, h, key("a"), nil) }()
	}
	arrived := false
	for range h {
		switch got := <-answers; controller.Classify(got) {
		case acknowledged:
			arrived = true
		case unknown: // another send of it was still in flight
		default:
			t.Errorf("one of the sends: %+v", got)
		}
	}
	if !arrived {
		t.Error("no send was acknowledged")
	}
	counts(t, target, h, 1, 1)
}

func notFound(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_NOTFOUND"
	if err := target.Vanish(h); err != nil {
		t.Fatal(err)
	}
	for range params(h) { // several times
		check(t, "a success the target does not show", p.send(target, mine, main, h, key("a"), nil), unknown)
		if class, rows := p.read(mine, h, key("a")); class != "NOT_YET_KNOWN" || len(rows) != 0 {
			t.Errorf("the read-back says %s %v", class, rows)
		}
	}
	check(t, "another key while the first is unknown", p.send(target, mine, main, h, key("b"), nil), refused)
	counts(t, target, h, 1, 0)
}

func ownConnector(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_OWNERSHIP"
	for name, to := range map[string][]string{"another tenant's connector": {mine, elsewhere}, "this tenant's connector, for another": {other, main}, "a connector nobody has": {mine, "nobody"},
		"no connector": {mine, ""}, "a tenant nobody is": {"ten_nobody", main}} {
		check(t, name, p.send(target, to[0], to[1], h, key("a"), nil), defect)
	}
	if class, _ := p.read(other, h, key("a")); class != "NOT_YET_KNOWN" {
		t.Errorf("a read for a tenant without the connector says %s", class)
	}
	counts(t, target, h, 0, 0)
	check(t, "the other tenant's own", p.send(target, other, elsewhere, h, key("a"), nil), acknowledged)
	counts(t, target, h, 1, 1)
}

func closedSet(t *testing.T, target Target) {
	p := boot(t, target)
	const h = "hof_CLOSEDSET"
	for name, change := range map[string]func(map[string]any){
		"one more name":       func(m map[string]any) { m["note"] = "CODE" },
		"one name missing":    func(m map[string]any) { delete(m, "reason") },
		"one name for other":  func(m map[string]any) { delete(m, "reason"); m["note"] = "CODE" },
		"prose":               func(m map[string]any) { m["reason"] = "the person asked for help" },
		"a mention":           func(m map[string]any) { m["unresolved"] = "<!channel>" },
		"a control character": func(m map[string]any) { m["evidence_refs"] = "evd_01\nevd_02" },
		"an unmasked target":  func(m map[string]any) { m["target_ref"] = "x.record:1234567890" },
		"a number":            func(m map[string]any) { m["reason"] = 1 },
		"nothing":             func(m map[string]any) { m["reason"] = nil },
		"no parameters":       func(m map[string]any) { maps.DeleteFunc(m, func(string, any) bool { return true }) },
		"another shape of handoff": func(m map[string]any) {
			m["handoff_ref"] = "HOF"
		},
	} {
		check(t, name, p.send(target, mine, main, h, key("a"), change), defect)
	}
	counts(t, target, h, 0, 0)
}
