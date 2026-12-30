package postremedy_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-36 (the watch half) as a property over the real writer and the database. After a compensating write Outcome watches until the finality window closes: a close with
// no late success is refused at every instant before the window ends and accepted from its end on, whatever the offset, so a watch is never closed early. Runs against the database. Data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

func TestINV36ThePostRemedyWatchCannotBeClosedBeforeTheFinalityWindowEnds(t *testing.T) {
	w := newWorld(t) // one database for the whole property: a database per case exhausts the server's connection slots
	n := 0
	rapid.Check(t, func(rt *rapid.T) {
		n++
		o := w.open(t, w.remedy(t, n)) // a new remedy, and so a new watch, for each case; the manual clock only moves forward, each watch's window starts at its own open
		offset := time.Duration(rapid.IntRange(-3000, 3000).Draw(rt, "milliseconds from the window's end")) * time.Millisecond
		w.clk.Advance(time.Hour + offset)
		res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
		if offset < 0 {
			if !errors.Is(err, postremedy.ErrWindowOpen) || res != (postremedy.CloseResult{}) {
				rt.Fatalf("%v before the window's end: closed or the wrong refusal: %+v %v", -offset, res, err)
			}
			return
		}
		if err != nil {
			rt.Fatalf("%v after the window's end: refused: %v", offset, err)
		}
	})
}
