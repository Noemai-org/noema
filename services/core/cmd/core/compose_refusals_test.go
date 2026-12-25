package main

// TRU-14, A2156 (Interim; REQ-TRU-001, REQ-AUD-001, REQ-VER-004; EC-E16): the composed core records every refusal at T1 with no admitted intent, and its one maintenance round closes the periods they are counted in. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestA2156TheProcessCompositionRecordsARefusalWithNoIntent(t *testing.T) {
	d := twDeps(&loaded{})
	d.TrustAdapters = func(Env, reconstruct.TenantDBs, clock.Clock) (TrustAdapters, error) {
		return fullAdapters(), &UnbuiltAdaptersError{Names: []string{"Candidates"}}
	}
	_, parts, closer, err := twBuild(t, twProductionEnv(t), d, &twCalls{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if parts.Service == nil || parts.Service.Refusals == nil || parts.Refusals == nil {
		t.Fatal("the composed Trust has nowhere to record a refusal with no intent")
	}
	port, ok := parts.Trust.(trustport.Port)
	if !ok || port.Refusals == nil {
		t.Fatal("the Trust port records no refusal")
	}
	if port.Refusals != parts.Service.Refusals {
		t.Error("the port and the intake record in two places")
	}
}

func TestA2156AMissingPartStopsTheStart(t *testing.T) {
	if _, _, err := composeRefusals(refusalsIn{}, &intake.Service{}, orchestrator.Trust(nil)); err == nil {
		t.Error("no Trust port and no key: no error")
	}
}

type fakePeriods struct {
	tenants []string
	limit   int
	err     error
}

func (f *fakePeriods) SweepDue(_ context.Context, tenant string, limit int) error {
	f.tenants, f.limit = append(f.tenants, tenant), limit
	return f.err
}

func TestA2156TheMaintenanceRoundClosesThePeriodsAndNeitherSideStopsTheOther(t *testing.T) {
	boom, other := errors.New("synthetic failure"), errors.New("synthetic failure of the other side")
	sweep := func(context.Context, string) (postremedy.SweepReport, error) {
		return postremedy.SweepReport{StillOpen: 3}, boom
	}
	f := &fakePeriods{err: other}
	rep, err := withRefusals(sweep, f, 7)(t.Context(), "ten_a")
	if !errors.Is(err, boom) || !errors.Is(err, other) || rep.StillOpen != 3 || len(f.tenants) != 1 || f.tenants[0] != "ten_a" || f.limit != 7 {
		t.Errorf("%+v %v %+v", rep, err, f)
	}
	if _, err := withRefusals(sweep, nil, 7)(t.Context(), "ten_a"); !errors.Is(err, boom) {
		t.Errorf("with no periods the round must be the sweep's own: %v", err)
	}
}
