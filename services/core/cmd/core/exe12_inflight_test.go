package main

// EXE-12 (REQ-EXE-008, REQ-EXE-006, REQ-VER-001, REQ-OPS-002; INV-03, INV-07, INV-17, AGENT-07, AGENT-08): what a scoped engage does to work that is queued and to work that is in flight, on the
// real stack of rcv06_rig_test.go (PostgreSQL, the target's own binary, the composed Execution side and Outcome verifier). The scope is engaged by the operator's control plane after the write
// was dispatched and before anyone knows what became of it. The write is reconciled by reading the target by key and is never dispatched again. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

type ifLogins struct{ pool *pgxpool.Pool }

func (l ifLogins) For(tenantID string) (controlplane.Beginner, error) {
	if tenantID != rcvTenant {
		return nil, errors.New("no admin login for this tenant")
	}
	return l.pool, nil
}

var ifOperator = controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_opinflight"}

// ifPerson is the operator with their own fresh sign-in, which a clear needs (A2268). Each test has its own database and clears once.
func ifPerson() controlplane.Caller {
	c := ifOperator
	c.Person = &controlplane.Person{TokenID: "tok_inflight1", MayClear: true, FreshSignIn: true}
	return c
}

func (r *rcvRig) brakes(t *testing.T) *controlplane.Switch {
	t.Helper()
	var login string // the operator's login of the tenant, which the rig made to provision the qualification
	if err := r.admin.QueryRow(rcvCtx(t), `SELECT login_role FROM tenant_login WHERE tenant_id = $1 AND emitter = 'admin'`, rcvTenant).Scan(&login); err != nil {
		t.Fatal(err)
	}
	cfg := r.admin.Config()
	cfg.ConnConfig.User = login
	pool, err := pgxpool.NewWithConfig(rcvCtx(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &controlplane.Switch{Logins: ifLogins{pool}, Timeout: 10 * time.Second, Clock: r.clk,
		Appender: &chain.Appender{Clock: r.clk, IDs: ids.New(r.clk, nil), Signers: recordsig.Local("rcv06", nil, "admin")}}
}

// ifEngageBeforeVerify engages the scope at the moment the write was dispatched and its outcome is not known.
func (r *rcvRig) ifEngageBeforeVerify(t *testing.T, sw *controlplane.Switch, sc brake.Scope, then func()) {
	r.beforeOnce = func() {
		if r.has("DISPATCH_ATTEMPTED", "") != 1 {
			t.Errorf("the engage is not in flight: Record %v", r.events())
		}
		if err := sw.Engage(rcvCtx(t), rcvTenant, "corr_ifengage", sc, ifOperator); err != nil {
			t.Errorf("engage: %v", err)
		}
		if then != nil {
			then()
		}
	}
}

// ifNeverAgain executes the grant once more, with the scope engaged and after the operator cleared it: nothing reaches the target.
func (r *rcvRig) ifNeverAgain(t *testing.T, sw *controlplane.Switch, sc brake.Scope, grant string, effects int) {
	t.Helper()
	for _, step := range []string{"engaged", "cleared"} {
		if step == "cleared" {
			if err := sw.Disengage(rcvCtx(t), rcvTenant, "corr_ifclear", sc, ifPerson()); err != nil {
				t.Fatalf("clear: %v", err)
			}
		}
		out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, grant)
		if n := r.tg.effects(t); n != effects || r.has("DISPATCH_ATTEMPTED", grant) != 1 {
			t.Errorf("%s: a repeat of the in-flight grant answered %+v, %v; the target holds %d effects, want %d, and Record %v", step, out, err, n, effects, r.events())
		}
	}
}

func ifScopes(r *rcvRig) map[string]brake.Scope {
	return map[string]brake.Scope{"capability": {Kind: brake.Capability, Key: r.cap}, "principal": {Kind: brake.Principal, Key: rcvUser}}
}

// The reply of the in-flight write is lost and the scope is engaged before it is verified. Its receipt says OUTCOME_UNKNOWN, the verifier reads the target by key under the engaged scope and finds
// the effect: the run completes on a verified outcome, with one dispatch.
func TestAWriteInFlightWhenItsScopeIsEngagedIsReconciledByReadingAndNeverDispatchedAgain(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"capability", "principal"} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t)
			sw, sc, before := r.brakes(t), ifScopes(r)[name], r.tg.effects(t)
			r.tg.arm(t, "fp-commit_then_drop-1", "commit_then_drop", r.subject, nil)
			r.ifEngageBeforeVerify(t, sw, sc, nil)
			res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
			if err != nil || res.Investigation.State != "COMPLETED" {
				t.Fatalf("final %+v, %v (states %v, Record %v); want COMPLETED on the read-back", res.Investigation, err, r.states(), r.events())
			}
			g := r.grants[0]
			if n := r.count(`SELECT count(*) FROM execution_receipt x JOIN outcome_verdict v ON v.receipt_id = x.receipt_id
				WHERE x.tenant_id = $1 AND x.grant_id = $2 AND x.execution_state = 'OUTCOME_UNKNOWN' AND v.verdict = 'ACHIEVED'`, rcvTenant, g); n < 1 {
				t.Errorf("no ACHIEVED verdict over an OUTCOME_UNKNOWN receipt of %s; the write was not reconciled by reading", g)
			}
			r.ifNeverAgain(t, sw, sc, g, before+1)
		})
	}
}

// The target cannot be read either: the outcome stays UNKNOWN and the run hands off. A grant issued although the scope is engaged (a defect of Trust the stand-in plays) is not dispatched.
func TestAnUnknownWriteUnderAnEngagedScopeHandsOffAndNoGrantOfTheScopeIsDispatched(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	sw, sc, before := r.brakes(t), ifScopes(r)["capability"], r.tg.effects(t)
	r.ifEngageBeforeVerify(t, sw, sc, func() {
		r.tg.arm(t, "fp-target_db_unavailable-1", "target_db_unavailable", r.subject, map[string]int64{"duration_ms": 6000})
	})
	res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	r.wantGovernedHandoff(t, res, err, 1, before+1, r.grants[0])
	time.Sleep(7 * time.Second) // the target answers again: only the brake is left to stop the next grant
	late, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, late)
	if err != nil || out.Receipt != nil || out.Void != controller.VoidWritesDisabled {
		t.Fatalf("a grant issued under the engaged scope: %+v, %v; want voided WRITES_DISABLED", out, err)
	}
	if r.has("DISPATCH_ATTEMPTED", late) != 0 {
		t.Fatalf("Record %v; want no dispatch of %s", r.events(), late)
	}
	r.ifNeverAgain(t, sw, sc, r.grants[0], before+1)
}

// A decided write that waits to be executed is queued work: its grant is open. The engage cancels it, and the clear does not bring it back.
func TestAWriteQueuedWhenItsScopeIsEngagedIsCancelledAndStaysCancelledAfterTheClear(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	sw, sc, before := r.brakes(t), ifScopes(r)["principal"], r.tg.effects(t)
	d, err := r.Decide(rcvCtx(t), rcvSession, rcvIntent, orchestrator.EvidenceRef{SnapshotID: "evs_rcvsix"})
	if err != nil || d.Outcome != contracts.EnumsV1DecisionOutcomeALLOW {
		t.Fatalf("decide %+v, %v", d, err)
	}
	if err := sw.Engage(rcvCtx(t), rcvTenant, "corr_ifengage", sc, ifOperator); err != nil {
		t.Fatal(err)
	}
	if err := sw.Disengage(rcvCtx(t), rcvTenant, "corr_ifclear", sc, ifPerson()); err != nil {
		t.Fatal(err)
	}
	out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, d.GrantIDs[0])
	if err != nil || out.Receipt != nil || out.Void != controller.VoidWritesDisabled {
		t.Fatalf("the queued write after the engage and the clear: %+v, %v; want voided WRITES_DISABLED", out, err)
	}
	if n := r.tg.effects(t); n != before || r.has("DISPATCH_ATTEMPTED", "") != 0 {
		t.Fatalf("the target holds %d effects, want %d; Record %v", n, before, r.events())
	}
}
