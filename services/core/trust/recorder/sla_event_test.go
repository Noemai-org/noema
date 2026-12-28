package recorder_test

// REQ-TRU-006, REQ-AUD-001 (PERD 23.5, 32.2; A632, A640, interim, relayed, not yet committed): the Trust Writer appends one SLA_EVALUATED event per clock evaluation, in the caller's
// transaction, written by the emitter's own identity, with every field of the evaluation as its payload. If the append fails nothing remains (the Record comes first, PERD 32.4).
// All values are SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

const slaCorrelation = "corr_sla01"

func slaStatus() clocks.Status {
	started, deadline, remaining := int64(1_000), int64(1_000+259_200), int64(100)
	return clocks.Status{ClockID: "syn.clock.test_72h", Label: contracts.ClockV1LabelSYNTHETIC, StartedAt: &started, DeadlineAt: &deadline, Elapsed: 259_100, Remaining: &remaining, Phase: clocks.AtRisk}
}

func (w *world) appendSLA(t *testing.T, r recorder.SLARequest, commit bool) error {
	t.Helper()
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if aerr := w.w.AppendSLAEvaluated(ctx(t), tx, r); aerr != nil || !commit {
		_ = tx.Rollback(ctx(t))
		return aerr
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return nil
}

// routingMembers are what no SLA_EVALUATED event may hold (A1862, A1887): the routing stays in the pack.
var routingMembers = []string{"owner_queue", "priority", "priority_raised", "reroute"}

func TestNoSLAEvaluatedEventHoldsAQueueOrAPriority(t *testing.T) { // A1862, A1887: the event is permanent, so nothing of a routing reaches it, whatever the clock's phase
	w := newWorld(t)
	started, deadline, remaining := int64(1_000), int64(260_200), int64(0)
	for i, phase := range []clocks.Phase{clocks.NotStarted, clocks.Running, clocks.AtRisk, clocks.Breached} {
		e := slaStatus()
		e.ClockID, e.Phase = contracts.CommonV1PackId("syn.clock.n"+string(rune('a'+i))), phase
		e.StartedAt, e.DeadlineAt, e.Remaining = &started, &deadline, &remaining
		if phase == clocks.NotStarted {
			e.StartedAt, e.DeadlineAt, e.Remaining, e.Elapsed = nil, nil, nil, 0
		}
		if err := w.appendSLA(t, recorder.SLARequest{TenantID: tenant, CorrelationID: slaCorrelation, Status: e}, true); err != nil {
			t.Fatal(err)
		}
	}
	rows := w.eventsOf(t, "SLA_EVALUATED")
	if len(rows) != 4 {
		t.Fatalf("%d events, want 4", len(rows))
	}
	for _, r := range rows {
		var got map[string]any
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &got) != nil {
			t.Fatal("the event carries no readable payload")
		}
		for _, m := range routingMembers {
			if _, there := got[m]; there {
				t.Errorf("%v: the event holds %s: %v", got["phase"], m, got)
			}
		}
		for m := range got { // sla-evaluated-payload.v2 and nothing else
			switch m {
			case "clock_id", "label", "phase", "started_at", "deadline_at", "elapsed", "remaining":
			default:
				t.Errorf("%v: the event holds %s", got["phase"], m)
			}
		}
		if got["label"] != "SYNTHETIC" { // AGENT-25
			t.Errorf("%v: the label is %v", got["phase"], got["label"])
		}
		var body struct {
			SchemaVersion string `json:"schema_version"`
		}
		if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
			t.Fatal(err)
		}
		if minor, ok := contracts.EventMinor("SLA_EVALUATED"); !ok || minor != "4.12" || r.SchemaVersion != minor || body.SchemaVersion != minor {
			t.Errorf("%v: written at %s, the signed body says %s, the table says %s", got["phase"], r.SchemaVersion, body.SchemaVersion, minor)
		}
	}
}

func TestAClockEvaluationAppendsOneSLAEvaluatedEventWithItsClock(t *testing.T) { // REQ-TRU-006 "SLA_EVALUATED (all fields)" of the clock
	w := newWorld(t)
	if err := w.appendSLA(t, recorder.SLARequest{TenantID: tenant, CorrelationID: slaCorrelation, Status: slaStatus()}, true); err != nil {
		t.Fatal(err)
	}
	rows, err := chain.ReadChain(ctx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].EventType != "SLA_EVALUATED" || rows[0].ObjectRef != slaCorrelation {
		t.Fatalf("got %d events, first %+v; want exactly one SLA_EVALUATED naming the correlation", len(rows), rows)
	}
	if rows[0].WrittenBy != "core-trust" || rows[0].Actor != "core-trust" {
		t.Errorf("written_by %q actor %q; the emitter's own identity is both (INV-12)", rows[0].WrittenBy, rows[0].Actor)
	}
	var got map[string]any
	if rows[0].Payload == nil || json.Unmarshal([]byte(*rows[0].Payload), &got) != nil {
		t.Fatal("the event carries no readable payload")
	}
	for k, v := range slaStatus().EventPayload() {
		b, _ := json.Marshal(v)
		g, _ := json.Marshal(got[k])
		if string(b) != string(g) {
			t.Errorf("payload %s: got %s, want %s", k, g, b)
		}
	}
	if len(got) != len(slaStatus().EventPayload()) {
		t.Errorf("payload has %d members, want %d: %v", len(got), len(slaStatus().EventPayload()), got)
	}
}

func TestARolledBackTransactionLeavesNoSLAEvaluatedEvent(t *testing.T) { // REQ-AUD-001
	w := newWorld(t)
	if err := w.appendSLA(t, recorder.SLARequest{TenantID: tenant, CorrelationID: slaCorrelation, Status: slaStatus()}, false); err != nil {
		t.Fatal(err)
	}
	if got := w.events(t); len(got) != 0 {
		t.Fatalf("events remain after the rollback: %v", got)
	}
}

func TestAFailedSLAEvaluatedAppendIsReturnedAndLeavesNothing(t *testing.T) { // PERD 32.4, EC-E16: the Record comes first
	w := newWorld(t)
	clk := clock.NewManual(epoch)
	base := ids.New(clk, rand.New(rand.NewSource(3)))
	w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: base, prefix: "recev", nth: 1})
	err := w.appendSLA(t, recorder.SLARequest{TenantID: tenant, CorrelationID: slaCorrelation, Status: slaStatus()}, true)
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "append SLA_EVALUATED") {
		t.Fatalf("got %v, want the SLA_EVALUATED append failure", err)
	}
	if got := w.events(t); len(got) != 0 {
		t.Fatalf("events remain: %v", got)
	}
}

func TestARequestThatIsNotAnEvaluationIsRefusedBeforeAnythingIsWritten(t *testing.T) { // INV-16
	good := slaStatus()
	noPhase := slaStatus()
	noPhase.Phase = ""
	noClock := slaStatus()
	noClock.ClockID = ""
	// A694 (SR on noema#977): the Recorder re-checks what the evaluator promised; a caller that builds a Status by hand gets no further than the refusal.
	mod := func(f func(e *clocks.Status)) clocks.Status {
		e := slaStatus()
		f(&e)
		return e
	}
	neg := int64(-1)
	for name, r := range map[string]recorder.SLARequest{
		"no tenant":          {CorrelationID: slaCorrelation, Status: good},
		"bad tenant":         {TenantID: "tenant-a", CorrelationID: slaCorrelation, Status: good},
		"no correlation":     {TenantID: tenant, Status: good},
		"bad correlation":    {TenantID: tenant, CorrelationID: "case 1", Status: good},
		"no phase":           {TenantID: tenant, CorrelationID: slaCorrelation, Status: noPhase},
		"no clock":           {TenantID: tenant, CorrelationID: slaCorrelation, Status: noClock},
		"zero value":         {},
		"negative elapsed":   {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) { e.Elapsed = -1 })},
		"negative remaining": {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) { e.Remaining = &neg })},
		"not started names a start": {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) {
			e.Phase = clocks.NotStarted
			e.Elapsed = 0
			e.Remaining = nil
			e.DeadlineAt = nil
		})},
		"not started with an elapsed time": {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) {
			*e = clocks.Status{ClockID: e.ClockID, Label: e.Label, Phase: clocks.NotStarted, Elapsed: 1}
		})},
		"not started names a remaining": {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) {
			e.Phase = clocks.NotStarted
			e.Elapsed = 0
			e.StartedAt = nil
			e.DeadlineAt = nil
		})},
		"running without a start":     {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) { e.StartedAt = nil })},
		"running without a deadline":  {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) { e.DeadlineAt = nil })},
		"running without a remaining": {TenantID: tenant, CorrelationID: slaCorrelation, Status: mod(func(e *clocks.Status) { e.Remaining = nil })},
	} {
		w := newWorld(t)
		err := w.appendSLA(t, r, true)
		if !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: got %v, want ErrRequest", name, err)
		}
		if got := w.events(t); len(got) != 0 {
			t.Errorf("%s: events remain: %v", name, got)
		}
	}
}

func TestAnEvaluationForAnotherTenantIsRefusedByTheDatabaseAndLeavesNothing(t *testing.T) { // REQ-SEC-004
	w := newWorld(t)
	if err := w.appendSLA(t, recorder.SLARequest{TenantID: "ten_bb", CorrelationID: slaCorrelation, Status: slaStatus()}, true); err == nil {
		t.Fatal("an event naming another tenant than the login's was appended")
	}
	if got := w.events(t); len(got) != 0 {
		t.Fatalf("events remain: %v", got)
	}
}
