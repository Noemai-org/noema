package main

// RES-04 (REQ-RES-004; INV-03, INV-16, INV-19): the write path puts the compensation read in front of the revalidator it was given. SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// passRevalidator is an inner revalidator that passes every write and counts its calls.
type passRevalidator struct{ calls *int }

func (p passRevalidator) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	*p.calls++
	return controller.Revalidation{Passed: true}, nil
}

// With no Evidence composed the target cannot be read, so every write that is not allowed after a compensation is an error at E7 (the grant is then void), never a pass.
func TestTheComposedWritePathReadsTheCompensationBeforeTheRevalidator(t *testing.T) {
	calls := 0
	in, st := wpEnv(wpIn(t, "ten_aa", "ten_bb")), sideStub{}
	in.Seams = writePathSeams{Dispatcher: st, Revalidator: passRevalidator{&calls}, Intents: st, Plans: st, Verifier: st}
	w, err := buildWritePath(context.Background(), in)
	if err != nil || len(w.side.Controllers) != 2 {
		t.Fatalf("write path %v, err %v", w, err)
	}
	pack, err := in.Pack(in.Env)
	if err != nil {
		t.Fatal(err)
	}
	for tenant, ctl := range w.side.Controllers {
		g := controller.Grant{TenantID: tenant, PrincipalID: r4Principal, CorrelationID: g2pCorr, TargetRef: g2pSubject(), PackVersion: pack.Ref()}
		rev, err := ctl.Reval.Revalidate(g2pCtx(t), g, controller.PlanStep{CapabilityID: firstPackID("cap.log_complaint_reference")})
		if err == nil || rev.Passed || calls != 0 {
			t.Errorf("%s: revalidation %+v, err %v, %d inner calls; want an error before the inner revalidator is asked", tenant, rev, err, calls)
		}
	}
}
