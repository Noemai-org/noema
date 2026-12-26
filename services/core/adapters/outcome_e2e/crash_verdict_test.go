//go:build !windows

package outcomee2e_test

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// TST-05, slice 3 (REQ-TST-008, G3; RESIST S9.3, A40): the third S9 point, "after verify, before the note". The write has happened and has its receipt. Outcome
// verifies it and commits the verdict, its recovery request, its watch and their Record events in one transaction (verifier.PointAfterVerdictStored); the process is
// then killed with SIGKILL, in a separate process, before the caller can write the note or the explanation. What survives is exactly the stored verdict. The redelivery
// of the same verification must find it (INV-04) and store nothing new, and the target must still hold exactly one effect (INV-07, AGENT-08). SYNTHETIC (AGENT-25).
//
// Seeded repeats (REQ-TST-008): crashSeeds (NOEMA_CRASH_SEEDS, default 3, the nightly sets 20) repeats every kill point of this package. A seed picks the hold of the
// target's own TIMEOUT_AFTER_COMMIT fault, which moves where the dying core is relative to the lost response. The seed is on every CRASH_RESULT line.

func TestCrashAfterVerdictStored(t *testing.T) {
	for _, seed := range crashSeeds(t) {
		t.Run("seed "+strconv.Itoa(seed), func(t *testing.T) {
			mc := startMockCase(t)
			st := newStack(t, mc)
			rc := st.dispatch(t) // E1 to E11: the create and its receipt
			if r, c, n := effects(t, st); r != 1 || c != 1 || n != 1 {
				t.Fatalf("before the verification the target received %d creates, committed %d and holds %d cases, want 1 of each", r, c, n)
			}
			before := st.eventTypes(t)

			killVerifyAt(t, st, mc, rc.ReceiptID, verifier.PointAfterVerdictStored)

			// What is true at the kill: the verdict transaction committed whole, and nothing after it.
			if n := st.count(t, `SELECT count(*) FROM outcome_verdict`); n != 1 {
				t.Fatalf("%d verdicts at the kill, want 1 (the verdict transaction had committed)", n)
			}
			afterKill := st.eventTypes(t)
			if len(afterKill) <= len(before) {
				t.Fatalf("no Record event was appended by the verdict transaction: %d before, %d after", len(before), len(afterKill))
			}
			if r, c, n := effects(t, st); r != 1 || c != 1 || n != 1 {
				t.Fatalf("at the kill the target received %d creates, committed %d and holds %d cases, want 1 of each (verification never writes)", r, c, n)
			}

			// The redelivery of the same verification finds the stored verdict and stores nothing new (INV-04).
			res, err := st.verify(t, rc.ReceiptID)
			if err != nil || !res.Replayed || res.Verdict != verifier.Achieved {
				t.Fatalf("the redelivery returned %+v, %v; want the stored ACHIEVED verdict, replayed", res, err)
			}
			if n := st.count(t, `SELECT count(*) FROM outcome_verdict`); n != 1 {
				t.Fatalf("%d verdicts after the redelivery, want 1", n)
			}
			if got := st.eventTypes(t); fmt.Sprint(got) != fmt.Sprint(afterKill) {
				t.Fatalf("the redelivery changed the Record: %v, was %v", got, afterKill)
			}
			if r, c, n := effects(t, st); r != 1 || c != 1 || n != 1 {
				t.Fatalf("after the redelivery the target received %d creates, committed %d and holds %d cases, want 1 of each", r, c, n)
			}
			st.chainClean(t)
			t.Logf("CRASH_RESULT point=%q s9=%q seed=%d effects_at_kill=1 effects_final=1 pass=%t", "after the verdict is stored, before the note", "S9.3 after verify, before the note", seed, !t.Failed())
		})
	}
}

// crashSeeds is the list of seeds of this run: 1..NOEMA_CRASH_SEEDS (default 3). A value that is not a positive whole number is a failure, never a silent default.
func crashSeeds(t *testing.T) []int {
	t.Helper()
	n := 3
	if v := os.Getenv("NOEMA_CRASH_SEEDS"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 1000 {
			t.Fatalf("NOEMA_CRASH_SEEDS=%q: want a whole number from 1 to 1000", v)
		}
		n = p
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}
