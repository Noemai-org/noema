package holds_test

// TRU-14 (Founder configuration decision of 2 Jan 2027; REQ-TRU-010, REQ-AUD-001; INV-21; SYNTHETIC): the cap on the events one hold carries is read from the Record, is refused at the cap,
// and never refuses an event that closes the hold.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/holds"
	"github.com/Noemai-org/noema/services/core/trust/hold"
)

func TestTheEventCapIsReadFromTheRecordAndNeverRefusesAClosingEvent(t *testing.T) {
	w := newWorld(t, synth, 10)
	w.events = hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 5000} // SYNTHETIC
	w.rebuild(t)
	h, err := w.store.Admit(ctx(t), req(userA, 1))
	if err != nil {
		t.Fatal(err)
	}
	// One event is on the hold (its ACTION_HELD); two more fit.
	for i := 0; i < 2; i++ {
		if err := w.store.CheckEvent(ctx(t), h.ProposalID, "HOLD_DECISION_RECORDED"); err != nil {
			t.Fatalf("event %d: %v", i, err)
		}
		w.addEvent(t, h, "PROPOSAL_DEDUPLICATED")
	}
	err = w.store.CheckEvent(ctx(t), h.ProposalID, "HOLD_DECISION_RECORDED")
	var full *holds.EventCapFullError
	if !errors.As(err, &full) || full.Reason != hold.ReasonEventCapFull {
		t.Fatalf("at the cap: %v, want the event cap", err)
	}
	for _, ty := range []string{"HOLD_RELEASED", "HOLD_REFUSED", "HOLD_EXPIRED"} {
		if err := w.store.CheckEvent(ctx(t), h.ProposalID, ty); err != nil {
			t.Errorf("%s at the cap: %v, want it admitted", ty, err)
		}
	}
	// The sweep closes a hold that is at its cap.
	w.at(h.ExpiresAt)
	if n, err := w.store.ExpireDue(ctx(t)); err != nil || n != 1 {
		t.Errorf("a hold at its cap was not expired: %d %v", n, err)
	}
}

// R35: ACTION_HELD counts toward the cap of the hold, and the cap of the tenant counts the events of its open holds only: a closed hold's events stop counting.
func TestTheTenantCapCountsOpenHoldsOnlyAndAHoldAtTheCapRefusesTheNextHold(t *testing.T) {
	w := newWorld(t, hold.Limits{PerTenant: 50, PerPrincipal: 50, MaxAge: time.Hour}, 10)
	w.events = hold.EventLimits{MaxEventsPerHold: 50, MaxEventsPerTenant: 4} // SYNTHETIC
	w.rebuild(t)
	var hs []holds.Held
	for i := 0; i < 4; i++ {
		h, err := w.store.Admit(ctx(t), req(userA, i)) // each ACTION_HELD is one event
		if err != nil {
			t.Fatalf("hold %d: %v", i, err)
		}
		hs = append(hs, h)
	}
	_, err := w.store.Admit(ctx(t), req(userA, 9))
	var full *holds.EventCapFullError
	if !errors.As(err, &full) || full.Reason != hold.ReasonEventCapFull || full.Scope != hold.ScopeTenant {
		t.Fatalf("the fifth hold with the tenant at its event cap: %v", err)
	}
	w.closeWith(t, "HOLD_RELEASED", hs[0]) // the closing event is admitted at the cap, and the closed hold stops counting
	if _, err := w.store.Admit(ctx(t), req(userA, 9)); err != nil {
		t.Errorf("after a hold closed: %v", err)
	}
}

func TestANewStoreNeedsBothEventCaps(t *testing.T) {
	w := newWorld(t, synth, 10)
	c := w.cfg
	c.Events = hold.EventLimits{}
	if _, err := holds.New(c); !errors.Is(err, holds.ErrConfig) {
		t.Errorf("no event caps: %v, want ErrConfig", err)
	}
}
