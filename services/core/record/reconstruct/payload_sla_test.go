package reconstruct

import (
	"reflect"
	"testing"
)

// TRU-06 (A1862, A1887; REQ-AUD-003, REQ-TRU-006; INV-16, AGENT-15): the payload of SLA_EVALUATED under record-event.v4 minor 4.12: the clock, and no routing. SYNTHETIC data only.

func notStarted() map[string]any {
	return map[string]any{"clock_id": "synth.clock.window", "label": "SYNTHETIC", "phase": "NOT_STARTED", "elapsed": jn("0")}
}

func TestAClockEvaluationIsServedInEveryPhase(t *testing.T) {
	stored := []map[string]any{notStarted()}
	for _, phase := range []string{"RUNNING", "AT_RISK", "BREACHED"} {
		stored = append(stored, with(validPayloads()["SLA_EVALUATED"], "phase", phase))
	}
	for _, s := range stored {
		out, defined := servePayload("SLA_EVALUATED", s)
		if !defined || out.omitted || out.dropped != 0 || len(out.payload) != len(s) {
			t.Errorf("%v: served %+v (defined %v)", s["phase"], out, defined)
		}
	}
}

func TestAStoredQueueOrPriorityIsNeverServed(t *testing.T) { // A1862: an event of the older form keeps its bytes and its hash, and the view shows its clock without the routing
	plain, _ := servePayload("SLA_EVALUATED", validPayloads()["SLA_EVALUATED"])
	old := with(validPayloads()["SLA_EVALUATED"], "priority", "HIGH", "owner_queue", "SYNTHETIC_QUEUE", "priority_raised", true, "reroute", true)
	out, _ := servePayload("SLA_EVALUATED", old)
	if out.omitted || !reflect.DeepEqual(out.payload, plain.payload) || out.payload["clock_id"] == nil {
		t.Errorf("served %+v, want the clock alone: %v", out, plain.payload)
	}
}

func TestAClockThatNamesTimesItCannotHaveIsNotServedAsStated(t *testing.T) { // INV-16: a clock with no anchor has no time, and a started one has all three
	for _, member := range []string{"started_at", "deadline_at", "remaining"} {
		out, _ := servePayload("SLA_EVALUATED", with(notStarted(), member, jn("5")))
		if out.omitted || out.dropped != 1 || out.payload[member] != nil {
			t.Errorf("not started with %s: %+v, want that member dropped", member, out)
		}
		short := validPayloads()["SLA_EVALUATED"]
		delete(short, member)
		if out, _ := servePayload("SLA_EVALUATED", short); !out.omitted || out.payload != nil {
			t.Errorf("started without %s: %+v, want the payload omitted", member, out)
		}
	}
	if out, _ := servePayload("SLA_EVALUATED", with(notStarted(), "elapsed", jn("7"))); !out.omitted || out.payload != nil {
		t.Errorf("not started with an elapsed time: %+v, want the payload omitted", out)
	}
	if out, _ := servePayload("SLA_EVALUATED", with(notStarted(), "phase", "PAUSED")); !out.omitted {
		t.Errorf("an unknown phase: %+v, want the payload omitted", out)
	}
}
