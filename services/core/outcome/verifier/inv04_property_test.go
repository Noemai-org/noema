package verifier_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326; SR2 on noema#1917): INV-04, the settle-window half, as a property. The transition-table half is the property in
// orchestrator/verdictlifecycle. SYNTHETIC. Whatever settle window a definition has and whatever the clock says, nothing is read and no verdict is decided
// before dispatched_at plus the window, and a verifier past it decides.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"pgregory.net/rapid"
)

func TestINV04NothingIsReadOrDecidedInsideTheSettleWindowWhateverTheWindowAndTheClock(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		secs := int64(rapid.IntRange(1, 600).Draw(rt, "settle window seconds"))
		window := time.Duration(secs) * time.Second
		// the offsets that matter: the last nanosecond before the window, the instant it closes, and anything on either side
		offset := rapid.OneOf(
			rapid.Just(window-time.Nanosecond),
			rapid.Just(window),
			rapid.Map(rapid.IntRange(0, int(2*secs*1000)), func(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }),
		).Draw(rt, "offset from dispatch")
		w := newWorld(t, at(offset), func(w *world) { w.req.Definition.SettleWindowSeconds = secs })
		_, err := w.verify(t)
		var open *verifier.ErrSettleWindowOpen
		if offset < window {
			if !errors.As(err, &open) || !open.ReadyAt.Equal(t0.Add(window)) {
				rt.Fatalf("offset %s inside a %s window: want ErrSettleWindowOpen at %s, got %v", offset, window, t0.Add(window), err)
			}
			if w.read.reads() != 0 || len(w.store.writes) != 0 {
				rt.Fatalf("offset %s inside a %s window: %d reads and %d writes", offset, window, w.read.reads(), len(w.store.writes))
			}
			return
		}
		if err != nil {
			rt.Fatalf("offset %s past a %s window: %v", offset, window, err)
		}
	})
}
