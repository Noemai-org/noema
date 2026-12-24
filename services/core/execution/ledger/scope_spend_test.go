package ledger_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): the spend rechecks the scoped brake inside its own transaction, in the fixed lock order (tenant, then capability, then
// principal). A covered spend writes nothing: the grant stays ISSUED and no spend, receipt or dispatch event exists. A scope of another capability or principal does not stop it.

import (
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// engageScope engages one scope as the administrator, the state the control plane leaves.
func engageScope(t *testing.T, w *world, kind, key string, on bool) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES ($1, $2, $3, $4, 'synthetic')
		ON CONFLICT (tenant_id, scope_kind, scope_key) DO UPDATE SET engaged = EXCLUDED.engaged`, tenant, kind, key, on); err != nil {
		t.Fatal(err)
	}
}

func TestAnEngagedScopeThatCoversTheSpendStopsItAndWritesNothing(t *testing.T) { // REQ-EXE-008, INV-03
	for name, sc := range map[string][2]string{"capability": {"CAPABILITY", capab}, "principal": {"PRINCIPAL", principal}} {
		w := newWorld(t)
		g := w.issue(t, 1)
		engageScope(t, w, sc[0], sc[1], true)
		res, err := w.led.Spend(ctx(t), cmdFor(g))
		if err != nil || !res.WritesDisabled || res.Spent {
			t.Fatalf("%s: result %+v, err %v; want WritesDisabled", name, res, err)
		}
		if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
			t.Fatalf("%s: %d spends written", name, n)
		}
		if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE status = 'ISSUED'`); n != 1 {
			t.Fatalf("%s: the grant left ISSUED", name)
		}
	}
}

func TestAScopeOfAnotherCapabilityOrPrincipalOrOneThatIsClearedDoesNotStopTheSpend(t *testing.T) { // A866: a scope never touches another
	for name, sc := range map[string][3]any{
		"another capability": {"CAPABILITY", "other.cap.beta", true},
		"another principal":  {"PRINCIPAL", "usr_someone_else", true},
		"a cleared scope":    {"PRINCIPAL", principal, false},
	} {
		w := newWorld(t)
		g := w.issue(t, 1)
		engageScope(t, w, sc[0].(string), sc[1].(string), sc[2].(bool))
		res, err := w.led.Spend(ctx(t), cmdFor(g))
		if err != nil || !res.Spent || res.WritesDisabled {
			t.Fatalf("%s: result %+v, err %v; want Spent", name, res, err)
		}
	}
}

func TestEverySpendAfterTheEngageIsStoppedWhateverTheirNumber(t *testing.T) { // A835: the race, engage first
	w := newWorld(t)
	gs := issueN(t, w, 8)
	engageScope(t, w, "PRINCIPAL", principal, true)
	for i, o := range spendAll(t, w, gs)() {
		if o.err != nil || !o.res.WritesDisabled || o.res.Spent {
			t.Fatalf("spend %d: %+v, err %v; want WritesDisabled", i, o.res, o.err)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
		t.Fatalf("%d spends written after the engage", n)
	}
}

func TestSpendsRacingAnEngageNeverLeaveAHalfSpendAndTheNextSpendIsStopped(t *testing.T) { // A835, INV-07: the race, together
	w := newWorld(t)
	gs := issueN(t, w, 8)
	last := w.issue(t, 99)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		engageScope(t, w, "CAPABILITY", capab, true)
	}()
	outs := spendAll(t, w, gs)()
	wg.Wait()
	spent := 0
	for i, o := range outs {
		if o.err != nil && !isDidNotCommit40001(o.err) {
			t.Fatalf("spend %d: unexpected error %v", i, o.err)
		}
		if o.res.Spent {
			spent++
		}
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != spent {
		t.Fatalf("%d spend rows for %d spent results: a half spend", n, spent)
	}
	res, err := w.led.Spend(ctx(t), cmdFor(last))
	if err != nil || !res.WritesDisabled {
		t.Fatalf("the spend after the engage: %+v, err %v; want WritesDisabled", res, err)
	}
}

// EXE-12, migration 0073: an engage voids the grants that were open when it happened, so a clear does not bring them back. A grant issued at or before the last engage of a scope that covers it is
// not spent, even after the scope is cleared; a grant issued after it is. The time is the database's own (decision_grant.created_at against kill_switch_scope.last_engaged_at).

// markScope sets a scope as the control plane leaves it after an engage and a clear: not engaged now, last engaged `offset` seconds after the grant of that id was issued.
func markScope(t *testing.T, w *world, kind, key, grantID string, offsetSeconds int, engaged bool) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by, last_engaged_at)
		SELECT $1, $2, $3, $4, 'synthetic', created_at + make_interval(secs => $6) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $5
		ON CONFLICT (tenant_id, scope_kind, scope_key) DO UPDATE SET engaged = EXCLUDED.engaged, last_engaged_at = EXCLUDED.last_engaged_at`,
		tenant, kind, key, engaged, grantID, offsetSeconds); err != nil {
		t.Fatal(err)
	}
}

func TestAGrantIssuedBeforeAnEngageIsStillStoppedAfterTheClear(t *testing.T) { // REQ-EXE-008: the engage voids open grants; a clear does not revive them
	for name, sc := range map[string][2]string{"capability": {"CAPABILITY", capab}, "principal": {"PRINCIPAL", principal}} {
		for label, offset := range map[string]int{"engaged a second after the grant": 1, "engaged at the grant's own instant": 0} {
			w := newWorld(t)
			g := w.issue(t, 1)
			markScope(t, w, sc[0], sc[1], g.GrantID, offset, false)
			res, err := w.led.Spend(ctx(t), cmdFor(g))
			if err != nil || !res.WritesDisabled || res.Spent {
				t.Fatalf("%s, %s: result %+v, err %v; want WritesDisabled", name, label, res, err)
			}
			if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
				t.Fatalf("%s, %s: %d spends written", name, label, n)
			}
		}
	}
}

func TestAGrantIssuedAfterTheLastEngageIsSpentOnceTheScopeIsCleared(t *testing.T) { // the clear works for new grants
	w := newWorld(t)
	g := w.issue(t, 1)
	markScope(t, w, "CAPABILITY", capab, g.GrantID, -1, false)
	res, err := w.led.Spend(ctx(t), cmdFor(g))
	if err != nil || res.WritesDisabled || !res.Spent {
		t.Fatalf("result %+v, err %v; want the spend to go through", res, err)
	}
}

func TestTheLastEngageOfAnotherCapabilityOrPrincipalStopsNothing(t *testing.T) { // A866
	w := newWorld(t)
	g := w.issue(t, 1)
	markScope(t, w, "CAPABILITY", "other.cap.beta", g.GrantID, 5, false)
	markScope(t, w, "PRINCIPAL", "usr_other", g.GrantID, 5, false)
	res, err := w.led.Spend(ctx(t), cmdFor(g))
	if err != nil || res.WritesDisabled || !res.Spent {
		t.Fatalf("result %+v, err %v; want the spend to go through", res, err)
	}
}

func TestAnEpochOfAnotherTenantStopsNothing(t *testing.T) { // INV-12
	w := newWorld(t)
	g := w.issue(t, 1)
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_zz', 'Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by, last_engaged_at) VALUES ('ten_zz', 'CAPABILITY', $1, false, 'synthetic', now() + interval '1 hour')`, capab); err != nil {
		t.Fatal(err)
	}
	res, err := w.led.Spend(ctx(t), cmdFor(g))
	if err != nil || res.WritesDisabled || !res.Spent {
		t.Fatalf("result %+v, err %v; want the spend to go through", res, err)
	}
}

// EXE-12, migration 0076 (A1959): the whole tenant's switch keeps its last engage as a scope does. A grant issued before a tenant-wide stop is not spent after an operator clears it, whoever stopped
// the tenant; a grant issued after the clear is; another tenant's stop is not this tenant's.

func TestAGrantIssuedBeforeATenantWideStopStaysDeadAfterTheOperatorClears(t *testing.T) { // REQ-EXE-008, REQ-OPS-002, INV-03, INV-17
	for name, group := range map[string]string{"stopped by the Record verifier": "verifier", "stopped by an operator": "admin"} {
		t.Run(name, func(t *testing.T) {
			w, dsn := newWorldDSN(t)
			operator := testpg.EmitterLogin(t, w.admin, dsn, tenant, "admin")
			old := w.issue(t, 1)
			var err error
			if group == "verifier" {
				_, err = testpg.VerifierLogin(t, w.admin, dsn).Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenant)
			} else {
				_, err = operator.Exec(ctx(t), `SELECT kill_switch_apply_t(true)`)
			}
			if err != nil {
				t.Fatal(err)
			}
			if res, err := w.led.Spend(ctx(t), cmdFor(old)); err != nil || !res.WritesDisabled {
				t.Fatalf("while the tenant is stopped: %+v, err %v; want WritesDisabled", res, err)
			}
			if _, err := operator.Exec(ctx(t), `SELECT kill_switch_apply_t(false)`); err != nil {
				t.Fatal(err)
			}
			res, err := w.led.Spend(ctx(t), cmdFor(old))
			if err != nil || !res.WritesDisabled || res.Spent {
				t.Fatalf("the old grant after the clear: %+v, err %v; want WritesDisabled", res, err)
			}
			if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
				t.Fatalf("%d spends written", n)
			}
			res, err = w.led.Spend(ctx(t), cmdFor(w.issue(t, 2)))
			if err != nil || !res.Spent {
				t.Fatalf("a grant issued after the clear: %+v, err %v; want Spent", res, err)
			}
		})
	}
}

func TestAnotherTenantsStopIsNotThisTenants(t *testing.T) { // INV-12
	w := newWorld(t)
	g := w.issue(t, 1)
	for _, q := range []string{`INSERT INTO tenant (tenant_id, name) VALUES ('ten_zz', 'Z')`, `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_zz'`, `UPDATE tenant SET kill_switch = false WHERE tenant_id = 'ten_zz'`} {
		if _, err := w.admin.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := w.led.Spend(ctx(t), cmdFor(g)); err != nil || !res.Spent {
		t.Fatalf("result %+v, err %v; want the spend to go through", res, err)
	}
}

// EXE-12 (INV-03, REQ-EXE-008): a decision that read "not stopped" just before a stop is committed can still issue its grant while the tenant, or the scope, is stopped, with an issue time after the
// engage. The clear must not bring it to life. A grant issued after the clear is spent.
func TestAGrantIssuedWhileAStopIsInForceStaysDeadAfterTheClear(t *testing.T) {
	for name, set := range map[string]string{
		"the whole tenant": `SELECT kill_switch_apply_t($1)`,
		"a capability":     `SELECT kill_switch_scope_apply_t('CAPABILITY', '` + capab + `', $1)`,
		"a principal":      `SELECT kill_switch_scope_apply_t('PRINCIPAL', '` + principal + `', $1)`,
	} {
		t.Run(name, func(t *testing.T) {
			w, dsn := newWorldDSN(t)
			operator := testpg.EmitterLogin(t, w.admin, dsn, tenant, "admin")
			if _, err := operator.Exec(ctx(t), set, true); err != nil {
				t.Fatal(err)
			}
			raced := w.issue(t, 1)
			if _, err := operator.Exec(ctx(t), set, false); err != nil {
				t.Fatal(err)
			}
			if res, err := w.led.Spend(ctx(t), cmdFor(raced)); err != nil || !res.WritesDisabled || res.Spent {
				t.Fatalf("the raced grant after the clear: %+v, err %v; want WritesDisabled", res, err)
			}
			if _, err := operator.Exec(ctx(t), set, false); err != nil { // a repeat of the clear changes nothing
				t.Fatal(err)
			}
			if res, err := w.led.Spend(ctx(t), cmdFor(w.issue(t, 2))); err != nil || !res.Spent {
				t.Fatalf("a grant issued after the clear: %+v, err %v; want Spent", res, err)
			}
		})
	}
}
