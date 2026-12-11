package server

// SYNTHETIC. A1017, A1031 (REQ-ENV-009, REQ-ENV-011; INV-22, INV-37): the clock control the qualification kit needs to measure the in-flight horizon and finality (noema#1433), in the shape of mock_ledger's.

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
	"github.com/Noemai-org/noema/synthetic/mock_record/internal/testpg"
)

const maxYear = 31536000

func advance(t *testing.T, bench *httptest.Server, seconds int64) {
	t.Helper()
	control(t, bench, "/control/v1/clock", fmt.Sprintf(`{"advance_seconds":%d}`, seconds))
}

func horizonOf(t *testing.T, run *httptest.Server) int64 {
	t.Helper()
	c, out, _ := do(t, run, "GET", "/v1/describe", readCred, "")
	h, ok := out["in_flight_horizon_seconds"].(float64)
	if c != 200 || !ok {
		t.Fatalf("describe: %d %v", c, out)
	}
	return int64(h)
}

func found(t *testing.T, run *httptest.Server) any {
	t.Helper()
	_, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, "")
	return out["result"]
}

// answered is the apply's answer, which must come well before the hold's own timer would end it.
func answered(t *testing.T, done <-chan any) any {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("the apply did not answer")
		return nil
	}
}

func holdOne(t *testing.T, run, bench *httptest.Server) <-chan any {
	t.Helper()
	control(t, bench, "/control/v1/hold", `{"ref":"`+ref+`","duration_ms":4000}`)
	done := applying(t, run)
	held(t, run)
	return done
}

func nothingLanded(t *testing.T, run, bench *httptest.Server) {
	t.Helper()
	effects, rec := truthOf(t, bench)
	if r := found(t, run); r != "ABSENT_AUTHORITATIVE" || effects != 0 || rec["_version"] != "v1" || rec["recredited_minor"].(float64) != 0 {
		t.Fatalf("it landed, or is not called absent: %v %d %v", r, effects, rec)
	}
}

func TestADispatchHeldPastTheHorizonIsDroppedAndNeverLands(t *testing.T) {
	run, bench := newServer(t)
	h := horizonOf(t, run)
	if want := int64((ReadTimeout + RequestDeadline) / time.Second); h != want {
		t.Fatalf("declared horizon %d, want %d", h, want)
	}
	done := holdOne(t, run, bench)
	start := time.Now()
	advance(t, bench, h+1)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("the advance waited out the hold instead of dropping it: %v", time.Since(start))
	}
	nothingLanded(t, run, bench) // at once, with no release
	if r := answered(t, done); r != "REFUSED" {
		t.Fatalf("the dropped dispatch answered %v", r)
	}
	if out := control(t, bench, "/control/v1/release", `{}`); out["released"].(float64) != 0 {
		t.Fatalf("a dropped dispatch was still held: %v", out)
	}
	for _, s := range []int64{1, 172800, maxYear} { // finality: the confirmed absence stays
		advance(t, bench, s)
		nothingLanded(t, run, bench)
	}
	if _, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); out["result"] != "APPLIED" {
		t.Fatalf("a new dispatch of the same key: %v", out)
	}
	advance(t, bench, maxYear)
	if r := found(t, run); r != "FOUND" {
		t.Fatalf("the effect did not stay: %v", r)
	}
}

func TestADispatchAtTheHorizonIsStillInFlightAndLandsOnRelease(t *testing.T) {
	run, bench := newServer(t)
	done := holdOne(t, run, bench)
	advance(t, bench, horizonOf(t, run))
	if r := found(t, run); r != "NOT_YET_KNOWN" {
		t.Fatalf("at the horizon: %v", r)
	}
	control(t, bench, "/control/v1/release", `{}`)
	if r := answered(t, done); r != "APPLIED" || found(t, run) != "FOUND" {
		t.Fatalf("at the horizon it must land: %v", r)
	}
}

func TestAdvancesAddUpForADispatchInFlight(t *testing.T) {
	run, bench := newServer(t)
	advance(t, bench, maxYear) // before it arrived: does not count
	done := holdOne(t, run, bench)
	advance(t, bench, horizonOf(t, run))
	if r := found(t, run); r != "NOT_YET_KNOWN" {
		t.Fatalf("time before the arrival counted: %v", r)
	}
	advance(t, bench, 1)
	nothingLanded(t, run, bench)
	if r := answered(t, done); r != "REFUSED" {
		t.Fatalf("%v", r)
	}
}

func TestThePartialApplyFaultDoesNotLandPastTheHorizon(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "apply_partial", `{}`)
	done := holdOne(t, run, bench)
	advance(t, bench, horizonOf(t, run)+1)
	nothingLanded(t, run, bench)
	if r := answered(t, done); r != "REFUSED" {
		t.Fatalf("%v", r)
	}
}

// The race of noema#1199 (A1043): the clock passes the horizon after the dispatch has started writing and before it commits. The dispatch is stopped inside its transaction by a lock on the effect sequence.
func TestADispatchTheClockOvertakesWhileItWritesDoesNotCommit(t *testing.T) {
	ctx := context.Background()
	dsn := testpg.New(t)
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	f := NewFaults(st)
	run, bench := httptest.NewServer(New(st, readCred, writeCred, "ten_synthetic01", f)), httptest.NewServer(NewTruth(st, benchCred, f))
	t.Cleanup(run.Close)
	t.Cleanup(bench.Close)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `ALTER SEQUENCE effect_ref_seq MINVALUE 1`); err != nil {
		t.Fatal(err)
	}
	h := horizonOf(t, run)
	var warm sync.WaitGroup // connections are opened before the apply: opening one can take seconds, and the apply has a request deadline
	for i := 0; i < 4; i++ {
		warm.Add(1)
		go func() {
			defer warm.Done()
			do(t, run, "GET", effectPath(key, ref), readCred, "")
		}()
	}
	warm.Wait()
	done := applying(t, run)
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%nextval%')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Since(start) > 3*time.Second {
			t.Fatal("the apply never reached its write")
		}
		if _, err := tx.Exec(ctx, `SELECT pg_stat_clear_snapshot()`); err != nil {
			t.Fatal(err)
		}
	}
	var before int64
	if err := tx.QueryRow(ctx, `SELECT ticks FROM synthetic_clock`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	moved := make(chan int, 1)
	go func() {
		c, _, _ := do(t, bench, "POST", "/control/v1/clock", benchCred, fmt.Sprintf(`{"advance_seconds":%d}`, h+1))
		moved <- c
	}()
	for start, ticks := time.Now(), before; ticks <= before+h; time.Sleep(10 * time.Millisecond) { // until the clock's row has moved
		if err := tx.QueryRow(ctx, `SELECT ticks FROM synthetic_clock`).Scan(&ticks); err != nil {
			t.Fatal(err)
		}
		if time.Since(start) > 4*time.Second {
			t.Fatal("the clock never moved")
		}
	}
	time.Sleep(300 * time.Millisecond) // the advance counts the time just after its row commits; the dispatch is still inside its transaction
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if c := <-moved; c != 200 {
		t.Fatalf("advance: %d", c)
	}
	nothingLanded(t, run, bench)
	if r := answered(t, done); r != "REFUSED" {
		t.Fatalf("%v", r)
	}
}

// A release, or the hold's own timer, racing the advance: either may win, but once the advance has answered the status is settled and never changes.
func TestAReleaseOrTimerRacingTheClockLeavesASettledAnswer(t *testing.T) {
	for name, durationMS := range map[string]int{"release": 4000, "timer": 15} {
		t.Run(name, func(t *testing.T) {
			run, bench := newServer(t)
			h := horizonOf(t, run)
			for i := 0; i < 25; i++ {
				subject := control(t, bench, "/control/v1/subjects", `{}`)["ref"].(string)
				k := fmt.Sprintf("idk_v1_%064x", i+1)
				control(t, bench, "/control/v1/hold", fmt.Sprintf(`{"ref":%q,"duration_ms":%d}`, subject, durationMS))
				done := make(chan any, 1)
				go func() {
					_, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyFor(subject, k))
					done <- out["result"]
				}()
				status := func() any {
					_, out, _ := do(t, run, "GET", effectPath(k, subject), readCred, "")
					return out["result"]
				}
				for start := time.Now(); status() == "ABSENT_AUTHORITATIVE"; time.Sleep(time.Millisecond) {
					if time.Since(start) > 3*time.Second {
						t.Fatal("never dispatched")
					}
				}
				released := make(chan struct{})
				go func() {
					defer close(released)
					if name == "release" {
						do(t, bench, "POST", "/control/v1/release", benchCred, `{}`)
					}
				}()
				advance(t, bench, h+1)
				first := status()
				result := answered(t, done)
				<-released
				last := status()
				want := map[any]any{"APPLIED": "FOUND", "REFUSED": "ABSENT_AUTHORITATIVE"}[result]
				if want == nil || first != want || last != want {
					t.Fatalf("round %d: apply %v, status after the advance %v, at the end %v", i, result, first, last)
				}
			}
		})
	}
}

func TestTheClockRouteIsTheBenchsAloneOnlyGoesForwardAndIsNotAFault(t *testing.T) {
	run, bench := newServer(t)
	good := `{"advance_seconds":1}`
	for _, cred := range []string{readCred, writeCred, benchCred} {
		if c, _, _ := do(t, run, "POST", "/control/v1/clock", cred, good); c != 404 {
			t.Errorf("the runtime listener has no clock route: %d", c)
		}
	}
	for _, cred := range []string{"", readCred, writeCred} {
		if c, _, _ := do(t, bench, "POST", "/control/v1/clock", cred, good); c != 401 {
			t.Errorf("credential %q: %d", cred, c)
		}
	}
	for name, body := range map[string]string{
		"backwards": `{"advance_seconds":-1}`, "nothing said": `{}`, "too far": `{"advance_seconds":31536001}`, "a part": `{"advance_seconds":1.5}`,
		"another member": `{"advance_seconds":1,"to":"2027-01-01T00:00:00Z"}`, "not a message": `{"advance_seconds":`, "two messages": `{"advance_seconds":1}{}`,
	} {
		if c, _, _ := do(t, bench, "POST", "/control/v1/clock", benchCred, body); c != 422 {
			t.Errorf("%s: %d", name, c)
		}
	}
	now := func(s int64) time.Time {
		out := control(t, bench, "/control/v1/clock", fmt.Sprintf(`{"advance_seconds":%d}`, s))
		at, err := time.Parse(time.RFC3339, fmt.Sprint(out["now"]))
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := now(0)
	if got := now(3601).Sub(before); got != 3601*time.Second {
		t.Fatalf("the clock moved %s", got)
	}
	_, read, _ := do(t, run, "GET", "/v1/records/"+ref, readCred, "")
	if at, err := time.Parse(time.RFC3339, fmt.Sprint(read["as_of"])); err != nil || at.Sub(before) < 3601*time.Second {
		t.Fatalf("a read does not follow the clock: %v %v", read["as_of"], err)
	}
	if got := listed(t, bench); len(got) != 0 {
		t.Fatalf("the clock is listed as a fault: %v", got)
	}
}

func applyFor(subject, k string) string {
	return strings.NewReplacer(`"BND-3001"`, fmt.Sprintf("%q", strings.TrimPrefix(subject, "tel.bundle:")), ref, subject, key, k).Replace(applyBody())
}
