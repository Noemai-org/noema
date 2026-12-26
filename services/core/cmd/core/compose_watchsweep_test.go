package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// SYNTHETIC. GW1 (REQ-VER-004, REQ-VER-007, REQ-TRU-014; INV-11, INV-12): one sweep per tenant closes the watches whose window is over and then lets Trust act on the closes and on grants that expired unspent.

type fakeDue struct {
	calls int
	limit int
	err   error
}

func (f *fakeDue) SweepDue(_ context.Context, _ string, limit int) (postremedy.SweepReport, error) {
	f.calls++
	f.limit = limit
	return postremedy.SweepReport{StillOpen: 2}, f.err
}

type fakeExposure struct {
	closed, expired int
	err             error
	now             time.Time
}

func (f *fakeExposure) ProcessWatchClosed(context.Context, string) (exposure.Report, error) {
	f.closed++
	return exposure.Report{}, f.err
}

func (f *fakeExposure) ProcessExpiredGrants(_ context.Context, _ string, now time.Time) (exposure.ExpiryReport, error) {
	f.expired++
	f.now = now
	return exposure.ExpiryReport{}, nil
}

func TestTheSweepRunsOutcomesThenTrustsSideForTheTenant(t *testing.T) {
	due, ex := &fakeDue{}, &fakeExposure{}
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	sweep := watchSweep(map[string]*fakeDue{"ten_a": due}, map[string]exposureRunner{"ten_a": ex}, handoffArrivals{}, clock.NewManual(at), 100)
	rep, err := sweep(context.Background(), "ten_a")
	if err != nil || rep.StillOpen != 2 || due.calls != 1 || due.limit != 100 || ex.closed != 1 || ex.expired != 1 || !ex.now.Equal(at) {
		t.Fatalf("rep %+v err %v due %+v ex %+v", rep, err, due, ex)
	}
}

func TestTrustsSideRunsEvenWhenOutcomesSideFailsAndTheErrorsAreJoined(t *testing.T) {
	boom := errors.New("synthetic failure")
	due, ex := &fakeDue{err: boom}, &fakeExposure{}
	sweep := watchSweep(map[string]*fakeDue{"ten_a": due}, map[string]exposureRunner{"ten_a": ex}, handoffArrivals{}, clock.NewManual(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)), 5)
	if _, err := sweep(context.Background(), "ten_a"); !errors.Is(err, boom) || ex.closed != 1 || ex.expired != 1 {
		t.Fatalf("err %v ex %+v", err, ex)
	}
}

func TestATenantWithNoExposureDriverIsSweptOnOutcomesSideAndAnUnknownTenantIsRefused(t *testing.T) {
	due := &fakeDue{}
	sweep := watchSweep(map[string]*fakeDue{"ten_a": due}, nil, handoffArrivals{}, clock.NewManual(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)), 5)
	if _, err := sweep(context.Background(), "ten_a"); err != nil || due.calls != 1 {
		t.Fatalf("err %v calls %d", err, due.calls)
	}
	if _, err := sweep(context.Background(), "ten_b"); err == nil {
		t.Fatal("another tenant was swept")
	}
}
