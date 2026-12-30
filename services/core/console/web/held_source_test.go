package web

// UI-08 (REQ-UI-003; INV-03, INV-07, INV-12; O9 of docs#485): the controls the core offers on a hold, from what the database stores of it and the clock. The console decides nothing: a hold that is decided,
// expired, of an unknown result or one that does not offer an override says so in the plain words it shows. SYNTHETIC data (AGENT-25).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

type fakeHolds struct {
	row   read.Hold
	found bool
	err   error
}

func (f fakeHolds) HoldOf(context.Context, string) (read.Hold, bool, error) {
	return f.row, f.found, f.err
}

var now = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func row(state string) read.Hold {
	return read.Hold{Ref: "hld_one", Version: "h" + "abcdefghijklmnopabcdefghijklmnopabcdefghijklmnopabcdefghijklmnop", State: state, ActionText: "Change the delivery address", HoldReason: "The identity source could not be reached.",
		Evidence: []read.HoldFact{{Label: "Source", Value: "identity"}}, NotAfter: now.Add(time.Hour)}
}

func controls(t *testing.T, r read.Hold) map[string]HeldControl {
	t.Helper()
	s := NewHeldSource(fakeHolds{row: r, found: true}, clock.NewManual(now))
	f, asOf, found, err := s.Held(context.Background(), "inv_one")
	if err != nil || !found || !asOf.Equal(now) || f.Ref != "inv_one" {
		t.Fatalf("held: %+v %v %v %v", f, asOf, found, err)
	}
	out := map[string]HeldControl{}
	for _, c := range f.Controls {
		out[c.Kind] = c
	}
	return out
}

func TestAHoldNotYetDecidedOffersAnOverrideAndARefusal(t *testing.T) {
	c := controls(t, row("NOT_SENT"))
	if len(c) != 2 || !c["OVERRIDE"].Enabled || !c["REFUSE"].Enabled {
		t.Errorf("controls %+v", c)
	}
}

func TestAnUnknownResultOffersOnlyARecheckAndARecordedOutcome(t *testing.T) { // INV-07
	c := controls(t, row("SENT_RESULT_UNKNOWN"))
	if len(c) != 2 || !c["RECHECK"].Enabled || !c["RECORD_OUTCOME"].Enabled || c["OVERRIDE"].Kind != "" || c["REFUSE"].Kind != "" {
		t.Errorf("controls %+v", c)
	}
}

func TestADisabledOverrideSaysWhy(t *testing.T) { // O9: visible but disabled, with the reason, for a prohibition or contradictory authoritative evidence
	r := row("NOT_SENT")
	r.OverrideDisabledReason = "This action is prohibited by policy."
	c := controls(t, r)
	if c["OVERRIDE"].Enabled || c["OVERRIDE"].DisabledReason != "This action is prohibited by policy." || !c["REFUSE"].Enabled {
		t.Errorf("controls %+v", c)
	}
}

func TestADecidedOrExpiredHoldOffersNothingToDo(t *testing.T) { // O4, O9: void if the hold expired; once
	for name, mutate := range map[string]func(*read.Hold){"decided": func(r *read.Hold) { r.Terminal = "REFUSE" }, "expired": func(r *read.Hold) { r.NotAfter = now.Add(-time.Second) }} {
		for _, state := range []string{"NOT_SENT", "SENT_RESULT_UNKNOWN"} {
			r := row(state)
			mutate(&r)
			for kind, c := range controls(t, r) {
				if c.Enabled || c.DisabledReason == "" {
					t.Errorf("%s %s: %s is %+v", name, state, kind, c)
				}
			}
		}
	}
	if c := controls(t, func() read.Hold { r := row("NOT_SENT"); r.NotAfter = now; return r }()); !c["OVERRIDE"].Enabled {
		t.Error("at the very expiry the hold still stands")
	}
}

func TestNoHoldAndAFaultAreTheCallersToHandle(t *testing.T) {
	s := NewHeldSource(fakeHolds{}, clock.NewManual(now))
	if _, _, found, err := s.Held(context.Background(), "inv_one"); err != nil || found {
		t.Errorf("no hold: %v %v", found, err)
	}
	s = NewHeldSource(fakeHolds{err: errors.New("down")}, clock.NewManual(now))
	if _, _, _, err := s.Held(context.Background(), "inv_one"); err == nil {
		t.Error("a fault was read as no hold")
	}
}
