package modegate_test

// SEC-24 (A2402, the Architect's ruling of 31 Dec 2026, item 4; REQ-SEC-005, REQ-TRU-017; SoT §47.4): a key that has been in force longer than the rotation interval (60 days in the approved
// bench configuration) raises an alert while GOVERNED still stands; only the ceiling (90 days) is the hard lapse. Both are configuration with no default: the tests inject them. SYNTHETIC.
// Written before the fix and seen failing (the code did not compile: no RotationAlertAfter, no RotationAlerter).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

type dueAlerts struct {
	alerts
	dueMu sync.Mutex
	due   []string
}

func (d *dueAlerts) RotationDue(_ context.Context, tenantID, capabilityID string) {
	d.dueMu.Lock()
	defer d.dueMu.Unlock()
	d.due = append(d.due, tenantID+"/"+capabilityID)
}

func (d *dueAlerts) dueCount() int { d.dueMu.Lock(); defer d.dueMu.Unlock(); return len(d.due) }

const day = 24 * time.Hour

func (w *world) heldCustodyWithKeyAge(t *testing.T, age, alertAfter time.Duration) *modegate.KeyCustody {
	t.Helper()
	n := w.clk.Now().Add(-time.Minute)
	w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
	return w.custody(t, func(c *modegate.KeyCustodyConfig) {
		c.Base.RotationInterval = 90 * day // the hard ceiling
		c.Base.RotationAlertAfter = alertAfter
		c.KeyCreated = func(context.Context, string) (time.Time, bool, error) { return w.clk.Now().Add(-age), true, nil }
	})
}

func TestAKeyPastTheRotationIntervalRaisesTheAlertAndGovernedStillStands(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	al := &dueAlerts{}
	g := w.gatedBy(t, w.heldCustodyWithKeyAge(t, 61*day, 60*day), al)
	b, err := w.authorizeWith(g, tenantA, "")
	if err != nil || b.Effective != modes.Governed || b.CustodyLapse {
		t.Fatalf("a key at 61 days: %+v %v; want GOVERNED, no lapse", b, err)
	}
	if al.dueCount() != 1 || al.count() != 0 {
		t.Errorf("rotation alerts %d, lapse alerts %d; want 1 and 0", al.dueCount(), al.count())
	}
}

func TestAKeyWithinTheRotationIntervalRaisesNoAlertAndTheIntervalIsTheLimitExactly(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	al := &dueAlerts{}
	g := w.gatedBy(t, w.heldCustodyWithKeyAge(t, 60*day, 60*day), al) // exactly the interval: not yet past it
	if _, err := w.authorizeWith(g, tenantA, ""); err != nil {
		t.Fatal(err)
	}
	if al.dueCount() != 0 {
		t.Errorf("%d alerts at exactly the interval, want none", al.dueCount())
	}
}

func TestOnlyTheCeilingIsTheHardLapseOfAKeyAndNoIntervalIsAssumed(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	al := &dueAlerts{}
	past := w.gatedBy(t, w.heldCustodyWithKeyAge(t, 91*day, 60*day), al)
	b, err := w.authorizeWith(past, tenantA, "")
	if modes.CodeOf(err) != modes.CodeApprovalRequired && !(err == nil && b.CustodyLapse) {
		t.Fatalf("a key at 91 days: %+v %v; want the lapse (ASSISTED)", b, err)
	}
	if al.count() != 1 {
		t.Errorf("lapse alerts %d, want 1", al.count())
	}
	none := &dueAlerts{}
	unset := w.gatedBy(t, w.heldCustodyWithKeyAge(t, 80*day, 0), none) // no interval configured: no alert, never a guessed one
	if _, err := w.authorizeWith(unset, tenantA, ""); err != nil {
		t.Fatal(err)
	}
	if none.dueCount() != 0 {
		t.Errorf("an alert with no interval configured")
	}
}

func TestAGateWhoseAlerterCannotHearARotationAlertStillWorks(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	al := &alerts{} // the lapse alerter alone
	g := w.gatedBy(t, w.heldCustodyWithKeyAge(t, 61*day, 60*day), al)
	if b, err := w.authorizeWith(g, tenantA, ""); err != nil || b.Effective != modes.Governed {
		t.Fatalf("%+v %v", b, err)
	}
}
