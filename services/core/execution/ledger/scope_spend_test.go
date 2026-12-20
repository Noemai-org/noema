package ledger_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): the spend rechecks the scoped brake inside its own transaction, in the fixed lock order (tenant, then capability, then
// principal). A covered spend writes nothing: the grant stays ISSUED and no spend, receipt or dispatch event exists. A scope of another capability or principal does not stop it.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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

// BEN-39 P4 (OD-P-228 points 1, 2 and 4; A1509 as amended; S4; INV-03, INV-07; SYNTHETIC): the agent key list is read at the E8 spend, immediately before the commit, for a grant whose
// actor_kind is AGENT, after the brake and the policy reads. An INVALID list rolls the spend back (the grant stays ISSUED, nothing is written); a revoked key or delegation rolls it back for
// the Controller to void; a human grant never reads the list. Acceptance test (b), at the core's controller test point between E7 and E8.

type agentKeys struct {
	mu                    sync.Mutex
	listValid, authorized bool
	calls                 []string
}

func (a *agentKeys) DelegationStatus(_ context.Context, tenant, delegationRef, capability string, _ time.Time) (bool, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, tenant+"|"+delegationRef+"|"+capability)
	return a.listValid, a.authorized
}

func agentGrant(g *controller.Grant) {
	k, d := contracts.EnumsV2ActorKindAGENT, contracts.CommonV2DelegationId("dlg_SYNTH01")
	g.ActorKind, g.DelegationRef = &k, &d
}

func TestTheKeyListIsReadAtTheSpendForAnAgentGrantOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		keys      *agentKeys
		agent     bool
		spent     bool
		invalid   bool
		revoked   bool
		wantCalls int
	}{
		"a VALID list that authorises":   {&agentKeys{listValid: true, authorized: true}, true, true, false, false, 1},
		"an INVALID list":                {&agentKeys{}, true, false, true, false, 1},
		"a revoked key or delegation":    {&agentKeys{listValid: true}, true, false, false, true, 1},
		"a human grant never reads it":   {&agentKeys{}, false, true, false, false, 0},
		"no key list wired, agent grant": {nil, true, false, true, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tc.keys != nil {
				w.led.AgentKeys = tc.keys
			}
			var g controller.Grant
			if tc.agent {
				g = w.issue(t, 1, agentGrant)
			} else {
				g = w.issue(t, 1)
			}
			res, err := w.led.Spend(ctx(t), cmdFor(g))
			if err != nil || res.Spent != tc.spent || res.AgentKeysInvalid != tc.invalid || res.AgentCredentialRevoked != tc.revoked {
				t.Fatalf("result %+v, err %v", res, err)
			}
			if tc.keys != nil && len(tc.keys.calls) != tc.wantCalls {
				t.Fatalf("calls %v", tc.keys.calls)
			}
			if tc.keys != nil && tc.wantCalls == 1 && tc.keys.calls[0] != tenant+"|dlg_SYNTH01|"+capab {
				t.Fatalf("the check read %q", tc.keys.calls[0])
			}
			wantSpends, wantIssued := 0, 1
			if tc.spent {
				wantSpends, wantIssued = 1, 0
			}
			if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != wantSpends {
				t.Fatalf("%d spends", n)
			}
			if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE status = 'ISSUED'`); n != wantIssued {
				t.Fatalf("%d grants ISSUED, want %d", n, wantIssued)
			}
			if !tc.spent {
				for _, e := range w.events(t) {
					if e == "GRANT_SPENT" || e == "DISPATCH_ATTEMPTED" {
						t.Fatalf("a refused spend wrote %s", e)
					}
				}
			}
		})
	}
}

// The list is the last read: an engaged brake answers first, and the list is not read at all.
func TestTheBrakeAnswersBeforeTheKeyList(t *testing.T) {
	w := newWorld(t)
	keys := &agentKeys{}
	w.led.AgentKeys = keys
	g := w.issue(t, 1, agentGrant)
	engageScope(t, w, "PRINCIPAL", principal, true)
	res, err := w.led.Spend(ctx(t), cmdFor(g))
	if err != nil || !res.WritesDisabled || res.AgentKeysInvalid || len(keys.calls) != 0 {
		t.Fatalf("result %+v, err %v, calls %v", res, err, keys.calls)
	}
}

// An agent grant with no delegation is a revocation (fail closed): there is nothing to authorise it.
func TestAnAgentGrantWithNoDelegationIsRefused(t *testing.T) {
	w := newWorld(t)
	keys := &agentKeys{listValid: true, authorized: true}
	w.led.AgentKeys = keys
	g := w.issue(t, 1, func(g *controller.Grant) { k := contracts.EnumsV2ActorKindAGENT; g.ActorKind = &k })
	res, err := w.led.Spend(ctx(t), cmdFor(g))
	if err != nil || !res.AgentCredentialRevoked || res.Spent || len(keys.calls) != 0 {
		t.Fatalf("result %+v, err %v, calls %v", res, err, keys.calls)
	}
}

// The Controller's SECURITY_EVENT CREDENTIAL_REVOKED is a record-event.v6 kind: it is written at major 6 (v4 does not list it).
func TestCredentialRevokedIsWrittenAtMajorSix(t *testing.T) {
	w := newWorld(t)
	g := w.issue(t, 1, agentGrant)
	if err := w.led.Append(ctx(t), tenant, controller.Event{Type: "SECURITY_EVENT", Kind: "CREDENTIAL_REVOKED", GrantID: g.GrantID,
		Payload: map[string]any{"grant_id": g.GrantID, "capability_id": g.CapabilityID, "delegation_ref": "dlg_SYNTH01"}}); err != nil {
		t.Fatal(err)
	}
	var version string
	if err := w.admin.QueryRow(ctx(t), `SELECT schema_version FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT'`, tenant).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "6.0" {
		t.Fatalf("schema_version %q", version)
	}
}
