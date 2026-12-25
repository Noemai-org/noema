package ledger_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): the spend rechecks the scoped brake inside its own transaction, in the fixed lock order (tenant, then capability, then
// principal). A covered spend writes nothing: the grant stays ISSUED and no spend, receipt or dispatch event exists. A scope of another capability or principal does not stop it.

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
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

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12, INV-17; A866, A1002, A1826; SYNTHETIC): the whole life of a grant around a tripwire's engage, on a real database with the logins the
// product uses. The engage goes through tripwire.Act and kill_switch_scope_engage_t as the tenant's execution login, the clear through kill_switch_scope_apply_t as the tenant's admin login, and
// the spend is Execution's own. A grant issued before the engage is dead for good, also after the clear; a grant issued after the clear is spent. Nothing here sets a row by hand.

// execEngager is the tripwire's engage over the execution login: the one statement that login may run on the scoped brake.
type execEngager struct{ pool *pgxpool.Pool }

func (e execEngager) Engage(ctx context.Context, _ string, s brake.Scope) (bool, error) {
	var previous bool
	err := e.pool.QueryRow(ctx, `SELECT kill_switch_scope_engage_t($1, $2)`, string(s.Kind), s.Key).Scan(&previous)
	return previous, err
}

// noted keeps what the tripwire would record; the Record event itself is the composition's.
type noted struct{ rules []string }

func (n *noted) Incident(_ context.Context, f tripwire.Firing, _ bool) error {
	n.rules = append(n.rules, f.RuleID)
	return nil
}

func TestAGrantIssuedBeforeATripwireFiredStaysDeadAfterAnOperatorClearsAndANewOneIsSpent(t *testing.T) { // REQ-EXE-008, INV-03, INV-17
	for name, scope := range map[string]brake.Scope{"capability": {Kind: brake.Capability, Key: capab}, "principal": {Kind: brake.Principal, Key: principal}} {
		t.Run(name, func(t *testing.T) {
			w, dsn := newWorldDSN(t)
			operator := testpg.EmitterLogin(t, w.admin, dsn, tenant, "admin")
			before := w.issue(t, 1)
			spend := func(what string, n int, wantSpent bool) {
				t.Helper()
				g := before
				if n > 1 {
					g = w.issue(t, n)
				}
				res, err := w.led.Spend(ctx(t), cmdFor(g))
				if err != nil || res.Spent != wantSpent || res.WritesDisabled == wantSpent {
					t.Fatalf("%s: result %+v, err %v; want spent %v", what, res, err, wantSpent)
				}
			}

			set, err := tripwire.New([]tripwire.Rule{{ID: "syn.rule.probe", Signal: "SYNTHETIC_SIGNAL", Threshold: 1, Scope: scope}})
			if err != nil {
				t.Fatal(err)
			}
			firings, err := set.Evaluate([]tripwire.Observation{{Signal: "SYNTHETIC_SIGNAL", Count: 1}})
			if err != nil {
				t.Fatal(err)
			}
			rec := &noted{}
			if err := tripwire.Act(ctx(t), execEngager{w.exec}, rec, firings); err != nil {
				t.Fatalf("the firing did not engage: %v", err)
			}
			if len(rec.rules) != 1 || rec.rules[0] != "syn.rule.probe" {
				t.Fatalf("firings noted: %v; want the one rule", rec.rules)
			}
			spend("the open grant while the scope is engaged", 1, false)
			spend("a grant issued while the scope is engaged", 2, false)

			var previous bool
			if err := w.exec.QueryRow(ctx(t), `SELECT kill_switch_scope_apply_t($1, $2, false)`, string(scope.Kind), scope.Key).Scan(&previous); err == nil {
				t.Fatal("the execution login cleared the scope")
			}
			if err := operator.QueryRow(ctx(t), `SELECT kill_switch_scope_apply_t($1, $2, false)`, string(scope.Kind), scope.Key).Scan(&previous); err != nil || !previous {
				t.Fatalf("the operator's clear: previous %v, %v", previous, err)
			}
			spend("the grant issued before the engage, after the clear", 1, false)
			if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
				t.Fatalf("%d spends written before a new grant", n)
			}
			spend("a grant issued after the clear", 3, true)
		})
	}
}
