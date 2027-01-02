package verifier_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-21 (the verdict half) as a property. The same receipt, target answers and pack, verified at any later time, give the same verdict, the same reason: nothing in the verdict is read from the wall clock once the settle window has passed. Data is SYNTHETIC.

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestINV21TheSameEvidenceGivesTheSameVerdictWhenItIsReplayedAtAnotherTime(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		closed := theCase()
		closed.Status = "CLOSED"
		pick := func(name string) step {
			switch rapid.IntRange(0, 3).Draw(rt, name) {
			case 0:
				return complete(theCase())
			case 1:
				return complete(closed)
			case 2:
				return down()
			default:
				return complete()
			}
		}
		byKey, byTx := pick("by key"), pick("by transaction")
		queryable := rapid.Bool().Draw(rt, "queryable by key")
		run := func(offset time.Duration) (string, string) {
			w := newWorld(t, at(offset), func(w *world) {
				w.read.byKey, w.read.byTx = []step{byKey}, []step{byTx}
				w.req.QueryableByKey = queryable
			})
			res, _ := w.decided(t)
			return string(res.Verdict), string(res.Reason)
		}
		base := time.Duration(rapid.IntRange(1, 9).Draw(rt, "hours of 1000")) * 1000 * time.Hour
		v1, r1 := run(1000 * time.Hour)
		v2, r2 := run(base + time.Duration(rapid.IntRange(0, 100000).Draw(rt, "later seconds"))*time.Second)
		if v1 != v2 || r1 != r2 {
			rt.Fatalf("replay differs: %s/%s then %s/%s", v1, r1, v2, r2)
		}
	})
}
