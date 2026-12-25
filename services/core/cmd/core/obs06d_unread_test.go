package main

// OBS-06 (the second review of noema#1630) · REQ-OBS-001, REQ-AUD-006, AGENT-21: a SECURITY_EVENT body that could not be read stays uncounted, so the signature gate stays NO SOURCE on every later
// pass; and one pass over slow tenants ends inside the interval. The reader is a real function over rows; no mock library. SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestTheSignatureGateStaysNoSourceAfterABodyItCouldNotRead(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {otherRow(1, "DECISION_MADE")}, "ten_bb": {otherRow(1, "DECISION_MADE")}}}
	obs := newRecordObserver(o, []string{"ten_aa", "ten_bb"}, f.read, time.Minute, nil)
	if n := obs.Pass(context.Background()); n != 0 || !strings.Contains(obsText(t, o), "\n"+gateSignatureInvalid+" 0\n") {
		t.Fatalf("a good pass: %d failures, or the gate is not live", n)
	}
	f.rows["ten_aa"] = append(f.rows["ten_aa"], chain.Row{Seq: 2, EventType: "SECURITY_EVENT", Body: `{not json`})
	for pass := 1; pass <= 3; pass++ {
		n := obs.Pass(context.Background())
		out := obsText(t, o)
		if n != 1 || strings.Contains(out, "\n"+gateSignatureInvalid+" 0\n") || !strings.Contains(out, "# HELP "+gateSignatureInvalid+" NO SOURCE") {
			t.Errorf("pass %d after the unreadable body: %d tenants failed; the gate must read NO SOURCE and never a clean zero", pass, n)
		}
	}
	// a breach that can be read is still counted and shown
	f.rows["ten_bb"] = append(f.rows["ten_bb"], sigRow(2))
	obs.Pass(context.Background())
	if out := obsText(t, o); !strings.Contains(out, "\n"+gateSignatureInvalid+" 1\n") {
		t.Errorf("a readable SIGNATURE_INVALID was not counted:\n%s", out)
	}
}

// What the tenants may take together is at most the interval, and a tenant that takes all of its own time leaves the others theirs.
func TestAPassOverSlowTenantsEndsInsideTheInterval(t *testing.T) {
	const every = 900 * time.Millisecond
	o, _ := newObs(t)
	tenants := []string{"ten_aa", "ten_bb", "ten_cc"}
	var given []time.Duration
	slow := func(ctx context.Context, _ string) ([]chain.Row, error) {
		d, ok := ctx.Deadline()
		if !ok {
			t.Error("a read has no deadline")
		}
		given = append(given, d.Sub(clock.System{}.Now()))
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if n := newRecordObserver(o, tenants, slow, every, nil).Pass(context.Background()); n != len(tenants) {
		t.Fatalf("%d tenants failed; want %d", n, len(tenants))
	}
	var sum time.Duration
	for i, d := range given {
		if d <= 0 {
			t.Errorf("%s was given no time", tenants[i])
		}
		sum += d
	}
	if len(given) != len(tenants) || sum > every {
		t.Errorf("%d reads were given %v together; want %d reads within %v", len(given), sum, len(tenants), every)
	}
}
