package main

// TRU-21 (REQ-TRU-017, REQ-EXE-001; INV-03, INV-17): a mode change that commits after the mode was first checked and before the grant is spent stops the write, through the parts the composition builds
// (the rig of rcv06_rig_test.go: buildExecutionSide, a migrated PostgreSQL, the synthetic target's own binary). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// rcvSetMode writes the next version of the capability's setting through the control plane's own function, as the tenant's admin login.
func (r *rcvRig) rcvSetMode(ctx context.Context, prior int64, read bool, mode string) {
	r.t.Helper()
	conn, err := r.admin.Acquire(ctx)
	if err != nil {
		r.t.Fatal(err)
	}
	defer conn.Release()
	var login string
	if err := conn.QueryRow(ctx, `SELECT login_role FROM tenant_login WHERE tenant_id = $1 AND emitter = 'admin'`, rcvTenant).Scan(&login); err != nil {
		r.t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SET SESSION AUTHORIZATION `+pgx.Identifier{login}.Sanitize()); err != nil {
		r.t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `SELECT capability_mode_apply_t($1, '', $2, $3, $4, NULL, NULL, 'operator:op_synthetic', $5)`, r.cap, prior, read, mode, time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC))
	if _, reset := conn.Exec(ctx, `RESET SESSION AUTHORIZATION`); err != nil || reset != nil {
		r.t.Fatalf("set the mode to %s: %v, %v", mode, err, reset)
	}
}

func TestAModeChangedWhileTheTargetIsReadStopsTheWrite(t *testing.T) {
	for _, at := range []struct {
		name  string
		point controller.Point
	}{{"before the target is read", controller.PointAfterE6}, {"after the target is read", controller.PointAfterE7}, {"just before the spend", controller.PointInSpendBeforeCommit}} {
		t.Run(at.name, func(t *testing.T) {
			r := newRCVRig(t)
			ctx := rcvCtx(t)
			grant, _, err := r.rcvIssue(ctx, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			before, changed := r.tg.effects(t), false
			r.ctl.Boundary = func(p controller.Point) error {
				if p == at.point && !changed {
					changed = true
					r.rcvSetMode(ctx, 1, false, "OFF")
				}
				return nil
			}
			out, err := r.ctl.Execute(ctx, rcvTenant, grant)
			if err != nil || !changed || out.Receipt != nil || out.Void != controller.VoidBindingMismatch {
				t.Errorf("%+v, %v; want the grant void as BINDING_MISMATCH and no receipt", out, err)
			}
			if n := r.tg.effects(t) - before; n != 0 || r.has("GRANT_SPENT", grant) != 0 || r.has("DISPATCH_ATTEMPTED", grant) != 0 {
				t.Errorf("%d effects, Record %v; want nothing spent and nothing sent", n, r.events())
			}
		})
	}
}
