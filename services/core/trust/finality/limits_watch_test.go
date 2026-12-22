package finality_test

// A1187 (the watch window of a governed remedy is the pack's `late_arrival_watch_ms`, read from its governed-write limits file, which the manifest verifies; no limits file means no remedy: a
// governed remedy whose pack declares no window is refused BEFORE dispatch; REQ-TRU-014, REQ-VER-007; INV-32, INV-37; AGENT-16). SYNTHETIC values only (AGENT-25).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

func TestAPackThatDeclaresNoWatchWindowAdmitsNoRemedyBeforeDispatch(t *testing.T) {
	l := a873()
	l.WatchWindowSeconds = 0
	adm, err := finality.Admit(l, finality.Usage{}, inCur(100))
	if !errors.Is(err, finality.ErrNoWatchWindow) || !errors.Is(err, finality.ErrLimits) {
		t.Fatalf("Admit with no watch window: %v; want ErrNoWatchWindow (which is an ErrLimits)", err)
	}
	if adm != (finality.Admission{}) {
		t.Fatalf("a remedy was admitted without a watch window: %+v", adm)
	}
	if err := l.Validate(); !errors.Is(err, finality.ErrNoWatchWindow) {
		t.Fatalf("Validate: %v", err)
	}
	l.WatchWindowSeconds = -1
	if _, err := finality.Admit(l, finality.Usage{}, inCur(100)); !errors.Is(err, finality.ErrNoWatchWindow) {
		t.Fatalf("a negative window: %v", err)
	}
}

func TestTheWatchWindowIsThePacksAndHasNoDefault(t *testing.T) {
	l := a873()
	l.WatchWindowSeconds = 3 * 24 * 60 * 60
	if got, err := l.WatchWindow(); err != nil || got != 72*time.Hour {
		t.Fatalf("WatchWindow = %v, %v; want 72h", got, err)
	}
	if _, err := (finality.Limits{}).WatchWindow(); !errors.Is(err, finality.ErrNoWatchWindow) {
		t.Fatalf("the zero limits have a window: %v", err)
	}
	if _, err := finality.Admit(l, finality.Usage{}, inCur(100)); err != nil {
		t.Fatalf("a whole set with a window admits: %v", err)
	}
}

func TestTheParsedLimitsCarryTheLateArrivalWatchAsTheWindow(t *testing.T) {
	g, err := finality.ParseLimits([]byte(goodLimits))
	if err != nil {
		t.Fatal(err)
	}
	if g.Limits.WatchWindowSeconds != 3600 || g.Limits.WatchWindowSeconds != g.LateArrivalWatchSeconds {
		t.Fatalf("the window is %d seconds, the file's late-arrival watch is %d", g.Limits.WatchWindowSeconds, g.LateArrivalWatchSeconds)
	}
	if d, err := g.Limits.WatchWindow(); err != nil || d != time.Hour {
		t.Fatalf("WatchWindow = %v, %v", d, err)
	}
}
