package outage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signoutage"
)

// SEC-24, the adversarial pass on the unwired tracker (A2133; REQ-AUD-001, REQ-SEC-001; INV-07): the tracker is not composed in cmd/core yet, so a writer runs with no Port. These tests pin that
// the missing or failing tracker can only make the outage invisible (no summary event); it can never make a refusal look like success. SYNTHETIC data only.

var errReport = errors.New("the tracker could not count")

// brokenPort is a Port whose every call fails: the worst a tracker can do to a writer.
type brokenPort struct{}

func (brokenPort) Refused(context.Context, string, signoutage.Class) error   { return errReport }
func (brokenPort) Recovered(context.Context, string, signoutage.Class) error { return errReport }
func (brokenPort) Settle(context.Context, string) (int, error)               { return 0, errReport }

func TestAWriterWithNoTrackerStillRefusesAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	app := tn.appender(nil)
	w.signer.down.Store(true)
	before := tn.rows(t)
	for i := 0; i < 3; i++ {
		tx, err := tn.exec.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		_, err = app.Append(ctx(t), tx, appendEvent())
		_ = tx.Rollback(ctx(t))
		if !errors.Is(err, errKeyService) {
			t.Fatalf("the refusal did not come back as the signing failure: %v", err)
		}
	}
	if tn.rows(t) != before {
		t.Error("a refused append left a row")
	}
	if n := len(tn.events(t)); n != 0 {
		t.Errorf("an unwired tracker wrote %d summary events", n)
	}
}

func TestAFailingTrackerNeverHidesTheRefusalNorTurnsItIntoSuccess(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	app := tn.appender(brokenPort{})
	w.signer.down.Store(true)
	tx, err := tn.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.Append(ctx(t), tx, appendEvent())
	_ = tx.Rollback(ctx(t))
	if !errors.Is(err, errKeyService) || !errors.Is(err, errReport) {
		t.Fatalf("both failures must be visible: %v", err)
	}
	w.signer.down.Store(false)
	tx, err = tn.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Append(ctx(t), tx, appendEvent()); err != nil {
		t.Fatalf("a failing Recovered must not fail the append that signed: %v", err)
	}
	_ = tx.Rollback(ctx(t))
}
