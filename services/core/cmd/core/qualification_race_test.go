package main

// EXE-16 (REQ-EXE-010, REQ-EXE-001; INV-03, INV-17, INV-34; Codex's review of noema#1905): a connector whose qualification is lowered, withdrawn or replaced after the last tier check and before the
// grant is spent stops the write, through the parts the composition builds (the rig of rcv06_rig_test.go: a migrated PostgreSQL, the synthetic target's own binary). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// requalify stores a newer signed record of the rig's connector command, or of another connector, through the control plane's own function, as the tenant's admin login.
func (r *rcvRig) requalify(ctx context.Context, s *sign.Signer, connectorRef string, tier contracts.ConnectorQualificationRecordV1Tier, validFor time.Duration) {
	r.t.Helper()
	at, lag := r.clk.Now().UTC().Truncate(time.Second).Add(-time.Second), int64(120)
	raw, err := s.Seal(ctx, rcvTenant, contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: connectorRef, Command: r.command, Tier: tier,
		QualifiedAt: contracts.CommonV1Timestamp(at.Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp(at.Add(validFor).Format(time.RFC3339)),
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("d", 64))})
	if err != nil {
		r.t.Fatal(err)
	}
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
	_, err = conn.Exec(ctx, `SELECT connector_qualification_provision($1)`, raw)
	if _, reset := conn.Exec(ctx, `RESET SESSION AUTHORIZATION`); err != nil || reset != nil {
		r.t.Fatalf("provision a tier %s record: %v, %v", tier, err, reset)
	}
}

// foreignSigner signs with a key this deployment does not hold.
func foreignSigner(t *testing.T) *sign.Signer {
	t.Helper()
	ring := sigtest.NewRing(t, "foreign-deployment", "qualification.ed25519.1") // a SYNTHETIC key of another label: its public half is not in this deployment's directory
	s, err := sign.New(ring, ring.Public("qualification.ed25519.1"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAQualificationThatChangesBeforeTheSpendStopsTheWrite(t *testing.T) {
	type change func(*testing.T, *rcvRig, context.Context)
	lower := func(tier contracts.ConnectorQualificationRecordV1Tier) change {
		return func(t *testing.T, r *rcvRig, ctx context.Context) {
			s, _ := rcvQualKeys(t)
			r.requalify(ctx, s, r.connectorRef, tier, time.Hour)
		}
	}
	for _, tc := range []struct {
		name  string
		point controller.Point
		do    change
		want  connector.Reason
	}{
		{"tier C before the target is read", controller.PointAfterE6, lower("C"), connector.ReasonTierC},
		{"tier C after the last check", controller.PointAfterE7, lower("C"), connector.ReasonTierC},
		{"tier C just before the spend", controller.PointInSpendBeforeCommit, lower("C"), connector.ReasonTierC},
		{"below the minimum just before the spend", controller.PointInSpendBeforeCommit, lower("B"), connector.ReasonTierBelow},
		{"a newest record that does not verify", controller.PointInSpendBeforeCommit, func(t *testing.T, r *rcvRig, ctx context.Context) {
			r.requalify(ctx, foreignSigner(t), r.connectorRef, "A", time.Hour)
		}, connector.ReasonMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRCVRig(t)
			ctx := rcvCtx(t)
			grant, _, err := r.rcvIssue(ctx, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			before, changed := r.tg.effects(t), false
			r.ctl.Boundary = func(p controller.Point) error {
				if p == tc.point && !changed {
					changed = true
					tc.do(t, r, ctx)
				}
				return nil
			}
			out, err := r.ctl.Execute(ctx, rcvTenant, grant)
			if err != nil || !changed || out.Receipt != nil || out.Void != controller.VoidStateChanged || out.Connector.Reason != tc.want {
				t.Errorf("%+v, %v; want the grant void as STATE_CHANGED for %s and no receipt", out, err, tc.want)
			}
			if n := r.tg.effects(t) - before; n != 0 || r.has("GRANT_SPENT", grant) != 0 || r.has("DISPATCH_ATTEMPTED", grant) != 0 {
				t.Errorf("%d effects, Record %v; want nothing spent and nothing sent", n, r.events())
			}
			if n := r.has("GRANT_VOIDED", grant); n != 1 {
				t.Errorf("%d GRANT_VOIDED; want one", n)
			}
			// The Record says why, once, whichever check refused: a code of errors.v4, never free text.
			if n := r.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND 'CONNECTOR_TIER_INSUFFICIENT' IN (payload->>'refusal_reason', payload->>'reason')`, rcvTenant, grant); n != 1 {
				t.Errorf("%d events name CONNECTOR_TIER_INSUFFICIENT; want one", n)
			}
		})
	}
}

// The check is of the connector the plan names and of its newest record: another connector's fall, or a renewal at the same tier, stops nothing.
func TestAQualificationThatStillAllowsTheWriteStopsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		other bool
		tier  contracts.ConnectorQualificationRecordV1Tier
	}{"renewed at the same tier": {false, "A"}, "another connector falls to C": {true, "C"}} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t)
			ctx := rcvCtx(t)
			grant, _, err := r.rcvIssue(ctx, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			ref, s := r.connectorRef, func() *sign.Signer { s, _ := rcvQualKeys(t); return s }()
			if tc.other {
				ref = "synthetic-other"
			}
			before, changed := r.tg.effects(t), false
			r.ctl.Boundary = func(p controller.Point) error {
				if p == controller.PointInSpendBeforeCommit && !changed {
					changed = true
					r.requalify(ctx, s, ref, tc.tier, time.Hour)
				}
				return nil
			}
			out, err := r.ctl.Execute(ctx, rcvTenant, grant)
			if err != nil || !changed || out.Receipt == nil || out.Void != "" || r.tg.effects(t)-before != 1 {
				t.Errorf("%+v, %v; want one write", out, err)
			}
		})
	}
}
