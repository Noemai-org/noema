package main

// CAP-01, EC-E08 (REQ-CAP-003; TM-18; INV-16, AGENT-07, AGENT-12): the target system is down. The write path of rcv06_rig_test.go, with the circuits of the shipped pack at E6, over the synthetic target's
// own binary; every write is answered 503 before the target commits, by the conformance suite's proxy on the real connection. All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// EC-E08: the circuit opens on the pack's own numbers, the change is on the Record before anything is refused, and the next grant is voided at E6 with no spend, no dispatch and no queued write.
func TestCAP01ECE08TheTargetIsDownSoTheCircuitOpensAndNothingIsDispatched(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t, rcvOverWire, rcvWithCircuits)
	ctx, n, before := rcvCtx(t), capPolicy(t, capPack(t)).MinSamples, r.tg.effects(t)
	r.armWire(t, wire.Rule{Effect: wire.ServiceUnavailable, Method: "WRITE", Count: 10 * n})
	issue := func() string {
		r.another() // each write is of a subject of its own: no slot is held by the one before
		g, _, err := r.rcvIssue(ctx, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}

	// 1. Each of the pack's minimum of calls is dispatched once, answered 503 before commit, and is OUTCOME_UNKNOWN.
	for i := 1; i <= n; i++ {
		out, err := r.ctl.Execute(ctx, rcvTenant, issue())
		if err != nil || out.Void != "" || out.Receipt == nil || out.Receipt.State != controller.StateOutcomeUnknown {
			t.Fatalf("grant %d: %+v, %v; want a receipt OUTCOME_UNKNOWN (a 5xx is never an outcome)", i, out, err)
		}
	}

	// 2. The circuit opened, and the Record holds exactly that one change, as the Execution writer, at the event's own minor, with the window's own counts.
	var writtenBy, minor, raw string
	var circuitSeq int64
	if err := r.admin.QueryRow(ctx, `SELECT written_by, schema_version, payload::text, seq FROM record_event WHERE tenant_id = $1 AND event_type = 'CIRCUIT_STATE_CHANGED'`, rcvTenant).
		Scan(&writtenBy, &minor, &raw, &circuitSeq); err != nil {
		t.Fatalf("one CIRCUIT_STATE_CHANGED: %v", err)
	}
	if c := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'CIRCUIT_STATE_CHANGED'`, rcvTenant); c != 1 {
		t.Errorf("%d CIRCUIT_STATE_CHANGED; want 1", c)
	}
	want, _ := contracts.EventMinor("CIRCUIT_STATE_CHANGED")
	var p contracts.RecordEventV4CircuitStateChangedPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("the payload is not a CircuitStateChangedPayload: %v", err)
	}
	if writtenBy != executionWriter || minor != want || string(p.CapabilityId) != r.cap || p.FromState != "CLOSED" || p.ToState != "OPEN" ||
		p.Reason != contracts.RecordEventV4CircuitChangeReasonERRORRATEREACHED || p.WindowCalls != int64(n) || p.WindowFailures != int64(n) {
		t.Errorf("event by %s at %s, payload %+v; want the Execution writer at %s, CLOSED to OPEN for the error rate over %d calls, all failed", writtenBy, minor, p, want, n)
	}

	// 3. The next grant, of a new subject: voided at E6, back to Trust as a recovery request, nothing spent or dispatched. The refusal is after the circuit's change on the Record.
	next := issue()
	seen := len(r.px.Entries())
	out, err := r.ctl.Execute(ctx, rcvTenant, next)
	if err != nil || out.Void != controller.VoidCircuitOpen || out.Receipt != nil {
		t.Errorf("%+v, %v; want the grant void with CIRCUIT_OPEN and no receipt", out, err)
	}
	if c := r.count(`SELECT count(*) FROM recovery_request WHERE tenant_id = $1 AND grant_id = $2 AND reason = 'CIRCUIT_OPEN'`, rcvTenant, next); c != 1 {
		t.Errorf("%d recovery requests for the refused grant; want 1, for Trust", c)
	}
	if c := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND object_ref = $2 AND payload->>'reason' = 'CIRCUIT_OPEN' AND seq > $3`, rcvTenant, next, circuitSeq); c != 1 {
		t.Errorf("%d GRANT_VOIDED of the refused grant after the circuit's change; want 1", c)
	}
	for _, ev := range []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if all, its := r.has(ev, ""), r.has(ev, next); all != n || its != 0 {
			t.Errorf("%d %s, %d of the refused grant; want %d and none", all, ev, its, n)
		}
	}

	// 4. The refused grant reached the target not at all, not even to read it; nothing was committed and no blind write was queued.
	if now := len(r.px.Entries()); now != seen {
		t.Errorf("the refused grant made %d requests to the target; want none", now-seen)
	}
	if sent, forwarded := r.px.Writes(); sent != n || forwarded != 0 || r.tg.effects(t) != before {
		t.Errorf("%d writes were sent, %d reached the target, %d effects; want %d, 0 and %d", sent, forwarded, r.tg.effects(t), n, before)
	}
	if _, err := chain.Verify(ctx, r.admin, rcvTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}
