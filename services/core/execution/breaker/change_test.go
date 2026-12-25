package breaker_test

// CAP-01 part 5 (A1548; REQ-CAP-003, REQ-AUD-004; AGENT-15): each state change reports what CIRCUIT_STATE_CHANGED (record-event 4.8) records: the states, one reason of the closed enum and
// the window's calls and failures at the change, exactly as the contract binds them per reason. SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type changes struct {
	got  []breaker.Change
	fail func(breaker.Change) error
}

func (c *changes) note(ch breaker.Change) error {
	c.got = append(c.got, ch)
	if c.fail != nil {
		return c.fail(ch)
	}
	return nil
}

func reporting(t *testing.T, clk clock.Clock, c *changes) *breaker.Breaker {
	t.Helper()
	p, err := breaker.ParamsOfV3(limitsV3("0.5", 60, 3000, 5))
	if err != nil {
		t.Fatal(err)
	}
	b, err := breaker.NewReporting(clk, p, policy(3, time.Minute), c.note)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func settle(t *testing.T, b *breaker.Breaker, ok bool) {
	t.Helper()
	pm, err := b.Allow()
	if err != nil {
		t.Fatalf("Allow refused: %v", err)
	}
	_ = pm.Done(ok)
}

func ch(from, to breaker.State, r contracts.RecordEventV4CircuitChangeReason, calls, failures int) breaker.Change {
	return breaker.Change{From: from, To: to, Reason: r, WindowCalls: calls, WindowFailures: failures}
}

func TestEveryChangeReportsItsReasonAndTheWindowAtTheChange(t *testing.T) {
	clk, c := clock.NewManual(t0), &changes{}
	b := reporting(t, clk, c)
	settle(t, b, true)
	settle(t, b, false)
	settle(t, b, false) // 3 calls, 2 failures: the rate is reached
	clk.Advance(time.Minute)
	settle(t, b, false) // the cooldown elapsed; the probe fails
	clk.Advance(time.Minute)
	settle(t, b, true) // the next probe succeeds
	want := []breaker.Change{
		ch(breaker.Closed, breaker.Open, contracts.RecordEventV4CircuitChangeReasonERRORRATEREACHED, 3, 2),
		ch(breaker.Open, breaker.HalfOpen, contracts.RecordEventV4CircuitChangeReasonCOOLDOWNELAPSED, 0, 0),
		ch(breaker.HalfOpen, breaker.Open, contracts.RecordEventV4CircuitChangeReasonPROBEFAILED, 1, 1),
		ch(breaker.Open, breaker.HalfOpen, contracts.RecordEventV4CircuitChangeReasonCOOLDOWNELAPSED, 0, 0),
		ch(breaker.HalfOpen, breaker.Closed, contracts.RecordEventV4CircuitChangeReasonPROBESUCCEEDED, 1, 0),
	}
	if len(c.got) != len(want) {
		t.Fatalf("changes %+v; want %+v", c.got, want)
	}
	for i := range want {
		if c.got[i] != want[i] {
			t.Errorf("change %d: %+v; want %+v", i, c.got[i], want[i])
		}
	}
}

func TestAChangeTheRecordRefusesIsUndoneAndTheUndoSaysSo(t *testing.T) {
	clk, c := clock.NewManual(t0), &changes{}
	b := reporting(t, clk, c)
	settle(t, b, false)
	settle(t, b, false)
	settle(t, b, false)
	clk.Advance(time.Minute)
	c.fail = func(x breaker.Change) error {
		if x.To == breaker.HalfOpen {
			return errors.New("synthetic: the Record refused")
		}
		return nil
	}
	if _, err := b.Allow(); err == nil {
		t.Fatal("the probe was allowed although its change was not recorded")
	}
	last := c.got[len(c.got)-1]
	if want := ch(breaker.HalfOpen, breaker.Open, contracts.RecordEventV4CircuitChangeReasonCHANGENOTRECORDED, 0, 0); last != want {
		t.Fatalf("the undo reported %+v; want %+v", last, want)
	}
	if b.State() != breaker.Open {
		t.Fatalf("state %s; want OPEN", b.State())
	}
}

func TestTheSetReportsTheCircuitsKeyWithItsChange(t *testing.T) {
	type keyed struct {
		k breaker.Key
		c breaker.Change
	}
	var got []keyed
	s, err := breaker.NewSetReporting(clock.NewManual(t0), paramsFor(t, "cap_a"), policy(2, time.Minute), func(k breaker.Key, c breaker.Change) error {
		got = append(got, keyed{k, c})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fail(t, s, "ten_aa", "cap_a")
	fail(t, s, "ten_aa", "cap_a")
	want := keyed{breaker.Key{TenantID: "ten_aa", CapabilityID: "cap_a"}, ch(breaker.Closed, breaker.Open, contracts.RecordEventV4CircuitChangeReasonERRORRATEREACHED, 2, 2)}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("reported %+v; want %+v", got, want)
	}
	if _, err := breaker.NewSetReporting(clock.NewManual(t0), paramsFor(t, "cap_a"), policy(2, time.Minute), nil); err == nil {
		t.Fatal("a set with no recorder was accepted")
	}
}
