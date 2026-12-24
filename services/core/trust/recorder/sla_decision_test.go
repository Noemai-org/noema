package recorder_test

// TRU-06 (REQ-TRU-006, REQ-AUD-001; PERD 23.5, 32.2; A681, A694; INV-16, INV-21, EC-E16, EC-T05): the Writer appends one SLA_EVALUATED for each clock the evaluation evaluated, in the decision's own
// transaction, after POLICY_EVALUATED (T11) and before DECISION_MADE, as A1290 does for the steps before it. No clock, no event. Real PostgreSQL. Every clock and value is SYNTHETIC.

import (
	"errors"
	"math/rand"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// withClocks gives a request the evaluations of two clocks: one with no anchor event, one that crossed its boundary.
func withClocks(r recorder.Request) recorder.Request {
	idle := clocks.Evaluation{Status: clocks.Status{ClockID: "syn.clock.idle", Label: contracts.ClockV1LabelSYNTHETIC, Phase: clocks.NotStarted}, Priority: clocks.PriorityLow, OwnerQueue: "QUEUE_IDLE"}
	late := slaEvaluation()
	zero := int64(0)
	late.Status.Phase, late.Status.Elapsed, late.Status.Remaining = clocks.Breached, 259_300, &zero
	for _, ev := range []clocks.Evaluation{idle, late} {
		r.SLAEvaluations = append(r.SLAEvaluations, recorder.SLARequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Evaluation: ev})
	}
	return r
}

func (w *world) slaPayloads(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range w.eventsOf(t, "SLA_EVALUATED") {
		out = append(out, *r.Payload)
	}
	return out
}

func TestEachEvaluatedClockIsOneSLAEvaluatedOfTheDecisionInTheContractsForm(t *testing.T) { // REQ-TRU-006 "SLA_EVALUATED (all fields)", EC-T05
	for _, o := range []decide.Outcome{decide.Escalate, decide.Reject, decide.Allow} {
		w := newWorld(t)
		b := evaluated(t)
		r := request(t, decision(t, o, b), b)
		if o == decide.Allow {
			r = request(t, decision(t, o, b), b, step(t))
		}
		if _, err := w.write(t, withClocks(withStepEvents(r)), true); err != nil {
			t.Fatal(err)
		}
		var order []string
		for _, e := range w.events(t) {
			name, _, _ := strings.Cut(e, ":")
			order = append(order, name)
		}
		want := "CANDIDATES_RESOLVED,STATE_RECONCILED,POLICY_EVALUATED,SLA_EVALUATED,SLA_EVALUATED,DECISION_MADE"
		if o == decide.Allow {
			want += ",GRANT_ISSUED"
		}
		if o == decide.Reject {
			want += ",TRUST_REFUSED" // TRU-14
		}
		if got := strings.Join(order, ","); got != want {
			t.Fatalf("%s: events %s, want %s", o, got, want)
		}
		sameJSON(t, w.slaPayloads(t),
			`{"clock_id":"syn.clock.idle","label":"SYNTHETIC","phase":"NOT_STARTED","elapsed":0}`,
			`{"clock_id":"syn.clock.test_72h","label":"SYNTHETIC","phase":"BREACHED","started_at":1000,"deadline_at":260200,"elapsed":259300,"remaining":0}`)
		for _, e := range w.eventsOf(t, "SLA_EVALUATED") {
			var p contracts.SlaEvaluatedPayloadV2
			if err := p.UnmarshalJSON([]byte(*e.Payload)); err != nil {
				t.Errorf("%s: the payload is not sla-evaluated-payload.v2: %v", o, err)
			}
			if p.Label != "SYNTHETIC" || e.WrittenBy != "core-trust" || e.Actor != "core-trust" || e.CorrelationID != "corr_ABC123" || e.ObjectRef != "corr_ABC123" {
				t.Errorf("%s: the event is %+v with label %q", o, e, p.Label)
			}
		}
		if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != int64(len(order)) {
			t.Errorf("%s: chain verify: %d %v", o, n, err)
		}
	}
}

func TestNothingADecisionRecordsHoldsTheRoutingOfItsClocks(t *testing.T) { // A1862, A1887: both clocks were routed to a queue and a priority, and no SLA_EVALUATED holds either; nor does any other event of the write name the queue
	for _, o := range []decide.Outcome{decide.Allow, decide.Escalate} {
		w := newWorld(t)
		b := evaluated(t)
		r := request(t, decision(t, o, b), b)
		if o == decide.Allow {
			r = request(t, decision(t, o, b), b, step(t))
		}
		if _, err := w.write(t, withClocks(withStepEvents(r)), true); err != nil {
			t.Fatal(err)
		}
		rows, err := chain.ReadChain(ctx(t), w.reader)
		if err != nil {
			t.Fatal(err)
		}
		clocksSeen := 0
		for _, e := range rows {
			stored := e.Body
			if e.Payload != nil {
				stored += *e.Payload
			}
			for _, queue := range []string{"QUEUE_IDLE", "SYNTHETIC_QUEUE"} {
				if strings.Contains(stored, queue) {
					t.Errorf("%s: %s holds the queue %s: %s", o, e.EventType, queue, stored)
				}
			}
			if e.EventType != "SLA_EVALUATED" {
				continue
			}
			clocksSeen++
			for _, member := range []string{"priority", "queue", "reroute"} {
				if strings.Contains(stored, member) {
					t.Errorf("%s: an SLA_EVALUATED holds %q: %s", o, member, stored)
				}
			}
			if minor, ok := contracts.EventMinor("SLA_EVALUATED"); !ok || e.SchemaVersion != minor || minor != "4.12" {
				t.Errorf("%s: an SLA_EVALUATED is written at %s, the table says %s, want 4.12", o, e.SchemaVersion, minor)
			}
		}
		if clocksSeen != 2 {
			t.Errorf("%s: %d SLA_EVALUATED events, want 2: the test proves nothing without them", o, clocksSeen)
		}
	}
}

func TestADecisionThatEvaluatedNoClockWritesNoSLAEvaluated(t *testing.T) { // A1290
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, withStepEvents(request(t, decision(t, decide.Escalate, b), b)), true); err != nil {
		t.Fatal(err)
	}
	if got := w.slaPayloads(t); len(got) != 0 {
		t.Fatalf("SLA_EVALUATED %v for a decision that evaluated no clock", got)
	}
}

func TestARolledBackDecisionLeavesNoSLAEvaluated(t *testing.T) { // EC-E16
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, withClocks(request(t, decision(t, decide.Escalate, b), b)), false); err != nil {
		t.Fatal(err)
	}
	w.nothingRemains(t, "a rolled-back decision")
}

func TestAFailedAppendAroundTheClocksLeavesNoDecision(t *testing.T) { // EC-E16: a crash at each event of the write
	for i, want := range []string{"append POLICY_EVALUATED", "append SLA_EVALUATED", "append SLA_EVALUATED", "append DECISION_MADE"} {
		w := newWorld(t)
		clk := clock.NewManual(epoch)
		w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: i + 1})
		b := evaluated(t)
		res, err := w.write(t, withClocks(request(t, decision(t, decide.Allow, b), b, step(t))), true)
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), want) {
			t.Fatalf("append %d: got %v, want the failure of %q", i+1, err, want)
		}
		if res.Record.DecisionId != "" || len(res.Grants) != 0 {
			t.Errorf("append %d: a failed write returned %+v", i+1, res)
		}
		w.nothingRemains(t, want)
	}
}

func TestARetryAndConcurrentWritersRecordTheClocksOnce(t *testing.T) { // A186
	w := newWorld(t)
	b := evaluated(t)
	r := withClocks(request(t, decision(t, decide.Escalate, b), b))
	c := ctx(t)
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := w.trust.Begin(c)
			if err != nil {
				errs[i] = err
				return
			}
			defer func() { _ = tx.Rollback(c) }()
			if _, err = w.w.Write(c, tx, r); err == nil {
				err = tx.Commit(c)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if _, err := w.write(t, r, true); err != nil { // and a later retry
		t.Fatal(err)
	}
	if got := w.slaPayloads(t); len(got) != 2 {
		t.Fatalf("%d SLA_EVALUATED events, want one for each of the two clocks: %v", len(got), got)
	}
}

func TestAClockEvaluationThatIsNotTheDecisionsIsRefusedBeforeAnythingIsWritten(t *testing.T) { // INV-12, INV-16
	w := newWorld(t)
	clk := clock.NewManual(epoch)
	b := evaluated(t)
	for name, mutate := range map[string]func(*recorder.Request){
		"another tenant's evaluation":      func(r *recorder.Request) { r.SLAEvaluations[1].TenantID = "ten_bb" },
		"another correlation's evaluation": func(r *recorder.Request) { r.SLAEvaluations[1].CorrelationID = "corr_other" },
		"no label":                         func(r *recorder.Request) { r.SLAEvaluations[1].Evaluation.Status.Label = "" },
		"a priority that is not one":       func(r *recorder.Request) { r.SLAEvaluations[1].Evaluation.Priority = "URGENT" },
		"one clock evaluated twice":        func(r *recorder.Request) { r.SLAEvaluations[1] = r.SLAEvaluations[0] },
	} {
		r := withClocks(request(t, decision(t, decide.Escalate, b), b))
		mutate(&r)
		// the first append fails, so a refusal that came after an append is not ErrRequest
		w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: 1})
		if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: got %v, want ErrRequest", name, err)
		}
	}
	w.nothingRemains(t, "a refused clock evaluation")
}
