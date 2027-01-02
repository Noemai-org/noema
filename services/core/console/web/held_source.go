package web

// UI-08 (REQ-UI-003; INV-03, INV-07, INV-12; O9 of docs#485; A2381): the core's account of a hold for the page (HeldSource), made from what the database stores (read.Hold) and the clock. The console
// decides nothing here either: which controls exist follows from the stored state of the action (a hold whose result is unknown has a re-check and a recorded outcome and no override or refusal,
// INV-07), whether each is open follows from what is stored (a decision already taken, an expiry that has passed, an override the hold does not offer), and the words of a disabled control are the
// stored reason or a fixed plain sentence. The hold's own version is the database's (migration 0241).

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// HoldReader is what the source reads a hold through (read.DB implements it).
type HoldReader interface {
	HoldOf(ctx context.Context, ref string) (read.Hold, bool, error)
}

const (
	decidedText = "A decision is already recorded on this hold."
	expiredText = "This hold has expired. Decurrent needs a fresh decision."
)

type heldSource struct {
	r   HoldReader
	clk clock.Clock
}

// NewHeldSource is the HeldSource over a reader and a clock. A nil reader or clock is the caller's mistake and is never answered.
func NewHeldSource(r HoldReader, clk clock.Clock) HeldSource { return heldSource{r: r, clk: clk} }

// Held implements HeldSource.
func (s heldSource) Held(ctx context.Context, ref string) (HeldFacts, time.Time, bool, error) {
	h, found, err := s.r.HoldOf(ctx, ref)
	if err != nil || !found {
		return HeldFacts{}, time.Time{}, false, err
	}
	now := s.clk.Now().UTC()
	f := HeldFacts{Ref: ref, Version: h.Version, State: h.State, ActionText: h.ActionText, Target: h.Target, HoldReason: h.HoldReason, Advice: h.Advice}
	for _, e := range h.Evidence {
		f.Evidence = append(f.Evidence, HeldEvidence{Label: e.Label, Value: e.Value})
	}
	kinds := []string{"OVERRIDE", "REFUSE"}
	if h.State == "SENT_RESULT_UNKNOWN" {
		kinds = []string{"RECHECK", "RECORD_OUTCOME"}
	}
	for _, k := range kinds {
		c := HeldControl{Kind: k, Enabled: true}
		switch {
		case h.Terminal != "":
			c.Enabled, c.DisabledReason = false, decidedText
		case now.After(h.NotAfter):
			c.Enabled, c.DisabledReason = false, expiredText
		case k == "OVERRIDE" && h.OverrideDisabledReason != "":
			c.Enabled, c.DisabledReason = false, h.OverrideDisabledReason
		}
		f.Controls = append(f.Controls, c)
	}
	return f, now, true, nil
}
