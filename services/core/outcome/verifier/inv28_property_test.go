package verifier_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-28 as a property. For any first-check time and any deadline, a verdict of PENDING_EXTERNAL always comes with a stored watch that has an ID, a first
// check in the future, a deadline after that first check and a recovery request; a pending condition whose times are not usable is UNKNOWN with no watch, never a pending verdict
// without a watch. Data is SYNTHETIC.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestINV28EveryPendingExternalVerdictHasAWatchWithAFutureCheckAndALaterDeadline(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		nextSecs := rapid.IntRange(-3, 600).Draw(rt, "first check, seconds from now")
		deadSecs := rapid.IntRange(-3, 700).Draw(rt, "deadline, seconds from now")
		noDeadline := rapid.Bool().Draw(rt, "no deadline")
		pend := func(w *world) {
			closed := theCase()
			closed.Status = "CLOSED"
			w.read.byKey, w.read.byTx = []step{complete(closed)}, []step{complete(closed)}
			now := w.clk.Now()
			p := &verifier.Pending{Predicate: "exists(case where case.status == 'CLOSED')", Triggers: []string{"fin.evt.settlement.updated"},
				NextCheckAt: now.Add(time.Duration(nextSecs) * time.Second), DeadlineAt: now.Add(time.Duration(deadSecs) * time.Second)}
			if noDeadline {
				p.DeadlineAt = time.Time{}
			}
			w.req.Definition.Pending = p
		}
		w := newWorld(t, pend)
		res, wr := w.decided(t)
		usable := !noDeadline && nextSecs > 0 && deadSecs >= nextSecs
		switch res.Verdict {
		case verifier.PendingExternal:
			if wr.Watch == nil || wr.Watch.WatchID == "" || !wr.Watch.NextCheckAt.After(w.clk.Now()) || wr.Watch.DeadlineAt.Before(wr.Watch.NextCheckAt) || wr.RecoveryRequestID == "" {
				rt.Fatalf("PENDING_EXTERNAL without a usable watch: %+v", wr)
			}
			if !usable {
				rt.Fatalf("times next=%d deadline=%d none=%v were accepted as a watch", nextSecs, deadSecs, noDeadline)
			}
		default:
			if wr.Watch != nil {
				rt.Fatalf("verdict %s stored a watch", res.Verdict)
			}
			if usable {
				rt.Fatalf("usable times next=%d deadline=%d gave %s, not a watch", nextSecs, deadSecs, res.Verdict)
			}
		}
	})
}
