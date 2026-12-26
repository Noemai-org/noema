package investigations_test

// OUT-04 (REQ-RES-005; EC-E16): the time of a wait is kept in the transaction that begins it, and read back for that wait alone. Real PostgreSQL, real tenant logins. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

func TestTheTimeOfAWaitIsKeptForThatWaitAlone(t *testing.T) {
	w := newStoreWorld(t)
	if _, _, err := w.storeA.Start(ctx(t), withRef(sessA, authnA), start("inv_AA11", "recev_AA11")); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC)
	version := int64(0)
	step := func(from, to orchestrator.State, until time.Time) error {
		err := w.storeA.AppendChange(ctx(t), sessA, orchestrator.Change{ID: "inv_AA11", From: from, To: to, FromVersion: version, ToVersion: version + 1, WaitUntil: until})
		if err == nil {
			version++
		}
		return err
	}
	until := func() time.Time {
		t.Helper()
		a, err := w.storeA.AboutOf(ctx(t), tenantA, "inv_AA11")
		if err != nil {
			t.Fatal(err)
		}
		return a.WaitUntil
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(step("RECEIVED", "INTERPRETING", time.Time{}))
	if err := step("INTERPRETING", "EVALUATING", at); !errors.Is(err, investigations.ErrRequest) {
		t.Errorf("a time on another move: %v", err)
	}
	must(step("INTERPRETING", "EVALUATING", time.Time{}))
	must(step("EVALUATING", "WAITING", at))
	if got := until(); !got.Equal(at) {
		t.Errorf("until %v; want %v", got, at)
	}
	must(step("WAITING", "EVALUATING", time.Time{}))
	if got := until(); !got.IsZero() {
		t.Errorf("it does not wait: until %v", got)
	}
	must(step("EVALUATING", "WAITING", at.Add(time.Hour)))
	if got := until(); !got.Equal(at.Add(time.Hour)) {
		t.Errorf("the second wait: until %v", got)
	}
	must(step("WAITING", "EVALUATING", time.Time{}))
	must(step("EVALUATING", "WAITING", time.Time{}))
	if got := until(); !got.IsZero() {
		t.Errorf("a wait whose time nothing named: until %v; want none, never an earlier one", got)
	}
}
