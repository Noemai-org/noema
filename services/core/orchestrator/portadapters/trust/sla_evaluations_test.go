package trustport

// TRU-06 (REQ-TRU-006, REQ-AUD-001; EC-E16, INV-12): the clocks T12 evaluated reach the Record through the Recorder adapter, in the decision's transaction, for the tenant and the correlation of the
// decision. Real PostgreSQL. Every clock and value is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func slaBreached() []clocks.Evaluation {
	started, deadline, remaining := recEpoch.Unix()-300, recEpoch.Unix()-100, int64(0)
	return []clocks.Evaluation{{Status: clocks.Status{ClockID: "syn.clock.late", Label: contracts.ClockV1LabelSYNTHETIC, StartedAt: &started, DeadlineAt: &deadline, Elapsed: 300, Remaining: &remaining,
		Phase: clocks.Breached}, Priority: clocks.PriorityHigh, OwnerQueue: "QUEUE_LATE"}}
}

func TestRecordWritesTheEvaluatedClocksOfTheDecisionOnce(t *testing.T) {
	for name, build := range map[string]func(w *recWorld) intake.RecordRequest{
		"an ALLOW with a step":          func(w *recWorld) intake.RecordRequest { return w.action(t, 1) },
		"a REJECT":                      func(*recWorld) intake.RecordRequest { return rnaRequest(t, "REJECT", false) },
		"a decision with no full basis": func(*recWorld) intake.RecordRequest { return recEarlyEscalate(t, recTurn) },
	} {
		w := newRecWorld(t)
		r := build(w)
		r.SLAEvaluations = slaBreached()
		for range 2 { // the second Record is a retry of the first
			if _, err := w.a.Record(recCtx(t), r); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'SLA_EVALUATED' AND tenant_id = 'ten_aa' AND correlation_id = 'corr_ABC123' AND payload->>'label' = 'SYNTHETIC'
			AND payload->>'phase' = 'BREACHED' AND NOT payload ?| array['priority', 'owner_queue', 'priority_raised', 'reroute']`); n != 1 { // A1862, A1887: the clock and no routing
			t.Errorf("%s: %d SLA_EVALUATED events of the decision, want 1", name, n)
		}
	}
}
