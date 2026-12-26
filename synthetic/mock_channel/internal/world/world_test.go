package world

// CON-14 (A1877, A1885): the clock is SYNTHETIC, the log is append-only and survives a restart, and a fault the simulator does not have is refused.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func TestTheLogKeepsWhatArrivedAcrossARestartAndTheClockDoesNotGoBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	w, err := Open(start, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Advance(time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"one", "two"} {
		if _, err := w.Append(Arrival{Face: FaceChat, Text: text}, 0); err != nil {
			t.Fatal(err)
		}
	}
	again, err := Open(start, path)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Log()
	if len(got) != 2 || got[1].Text != "two" || got[1].Seq != 2 || !again.Now().Equal(start.Add(time.Hour)) {
		t.Fatalf("after a restart: %+v at %s", got, again.Now())
	}
	if a, err := again.Append(Arrival{Face: FaceChat}, 0); err != nil || a.Seq != 3 {
		t.Fatalf("%+v %v", a, err)
	}
	if _, err := w.Advance(-time.Second); err == nil {
		t.Fatal("the clock went back")
	}
}

func TestADamagedLogDoesNotStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte("{\"seq\":2}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(start, path); err == nil {
		t.Fatal("a log with a missing line was read")
	}
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, errors.New("full") }

func TestAnArrivalThatCannotBeLoggedDidNotArrive(t *testing.T) {
	w := New(start, full{})
	if _, err := w.Append(Arrival{Face: FaceChat}, 0); err == nil || len(w.Log()) != 0 {
		t.Fatalf("err %v, log %v", err, w.Log())
	}
}

func TestEveryMessageHasItsOwnIDAndALateOneIsShownLate(t *testing.T) {
	w := New(start, nil)
	a, _ := w.Append(Arrival{Face: FaceChat}, 0)
	b, _ := w.Append(Arrival{Face: FaceChat}, 10*time.Second)
	if a.TS == b.TS || len(a.TS) != 17 {
		t.Fatalf("%q %q", a.TS, b.TS)
	}
	if got := w.Visible(FaceChat); len(got) != 1 || len(w.Log()) != 2 {
		t.Fatalf("visible %d", len(got))
	}
	_, _ = w.Advance(10 * time.Second)
	if len(w.Visible(FaceChat)) != 2 || len(w.Visible(FaceHook)) != 0 {
		t.Fatal("the late message is not shown after its lag, or it is shown on the other face")
	}
}

func TestAFaultIsArmedOnlyIfItExistsAndIsCountedDown(t *testing.T) {
	w := New(start, nil)
	for name, f := range map[string]Fault{"no id": {Kind: "lying_ack", Face: FaceChat}, "unknown kind": {ID: "f", Kind: "nope", Face: FaceChat}, "wrong face": {ID: "f", Kind: "bare_ok", Face: FaceChat},
		"missing parameter": {ID: "f", Kind: "status_lag", Face: FaceChat}, "negative count": {ID: "f", Kind: "lying_ack", Face: FaceChat, Count: -1}} {
		if w.Arm(f) == nil {
			t.Errorf("%s was armed", name)
		}
	}
	if err := w.Arm(Fault{ID: "f", Kind: "lying_ack", Face: FaceChat, Match: "hof_a", Count: 1}); err != nil {
		t.Fatal(err)
	}
	for name, miss := range map[string][3]string{"other face": {FaceHook, "write", "hof_a"}, "a read": {FaceChat, "read", "hof_a"}, "another reference": {FaceChat, "write", "hof_b"}} {
		if _, ok := w.Take(miss[0], miss[1], miss[2]); ok {
			t.Errorf("%s took the fault", name)
		}
	}
	if _, ok := w.Take(FaceChat, "write", "x hof_a x"); !ok {
		t.Error("the matching request did not take the fault")
	}
	if _, ok := w.Take(FaceChat, "write", "x hof_a x"); ok {
		t.Error("a fault of count 1 fired twice")
	}
}
