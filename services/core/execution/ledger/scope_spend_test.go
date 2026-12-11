package ledger_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): the spend rechecks the scoped brake inside its own transaction, in the fixed lock order (tenant, then capability, then
// principal). A covered spend writes nothing: the grant stays ISSUED and no spend, receipt or dispatch event exists. A scope of another capability or principal does not stop it.

import (
	"sync"
	"testing"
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
