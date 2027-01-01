package ledger_test

// EXE-12 (REQ-EXE-008, REQ-EXE-001; INV-03, INV-07; A835, A866; SYNTHETIC): the spend rechecks the scoped brake inside its own transaction, in the fixed lock order (tenant, then capability, then
// principal). A covered spend writes nothing: the grant stays ISSUED and no spend, receipt or dispatch event exists. A scope of another capability or principal does not stop it.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/jackc/pgx/v5/pgxpool"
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

func (a *agentKeys) DelegationStatus(_ context.Context, tenant, delegationRef, _, capability string, _ time.Time) (bool, bool) {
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

// BEN-39 P4, composed (A1674, SR B1 and B2 at 65383b107; OD-P-228 points 4, 5 and 8; A1509 as amended (A1513, S4); A1556; INV-03; SYNTHETIC): the real Reloader, its
// real Record recorder (core-edge's own login) and the spend, on Postgres. No stand-in for the key list.

// keyBounds are SYNTHETIC test bounds (the Founder's values live in the deployment's configuration, A1518).
var keyBounds = agentkeys.Bounds{FileSizeCap: 16384, MaxKeys: 3, MaxDelegations: 4}

// agentKeyPEM is a SYNTHETIC ES256 public key (AGENT-25).
func agentKeyPEM(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// agentList is a SYNTHETIC key list of this world's tenant: one key, and, when delegated, one delegation of the world's principal for its capability.
func agentList(t *testing.T, pemKey string, generation int, delegated bool) []byte {
	t.Helper()
	d := map[string]any{"schema_version": "1.0", "tenant_id": tenant, "generation": generation,
		"keys": []any{map[string]any{"kid": "agk_SYNTH01", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": pemKey}}, "delegations": []any{}}
	if delegated {
		d["delegations"] = []any{map[string]any{"delegation_id": "dlg_SYNTH01", "principal_id": principal, "kid": "agk_SYNTH01", "capabilities": []any{capab},
			"expires_at": "2026-12-31T00:00:00Z"}}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// putList is the operator's update path: a temporary file in the same directory, renamed over the live name.
func putList(t *testing.T, dir string, raw []byte) {
	t.Helper()
	tmp := filepath.Join(dir, ".list-tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, tenant+".json")); err != nil {
		t.Fatal(err)
	}
}

// newKeyReloader builds a brand-new Reloader on dir whose transitions go to the Record as core-edge, through that emitter's own login of this tenant.
// edgeLogin is the tenant's core-edge login (testpg.EmitterLogin). A role is created once per tenant and database, so a test that builds two Reloaders (a process and
// its restart) creates the login once and hands it to both.
func edgeLogin(t *testing.T, w *world) *pgxpool.Pool {
	t.Helper()
	return testpg.EmitterLogin(t, w.admin, w.dsn, tenant, "core-edge")
}

func newKeyReloader(t *testing.T, w *world, dir string, edge *pgxpool.Pool) *agentkeys.Reloader {
	t.Helper()
	rec := &agentkeys.RecordChanges{Pools: map[string]*pgxpool.Pool{tenant: edge}, Appender: w.led.Rec,
		Timeout: 5 * time.Second, Correlation: func() (string, error) { return w.ids.ID("corr") }}
	r, err := agentkeys.NewReloader(dir, []string{tenant}, keyBounds, rec)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// keyListEvents are the generations of the tenant's AGENT_KEY_LIST_STATE_CHANGED events, in chain order (0 for an INVALID one).
func keyListEvents(t *testing.T, w *world) []int64 {
	t.Helper()
	rows, err := w.admin.Query(ctx(t), `SELECT COALESCE((payload ->> 'generation')::bigint, 0) FROM record_event WHERE tenant_id = $1 AND event_type = 'AGENT_KEY_LIST_STATE_CHANGED' ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var g int64
		if err := rows.Scan(&g); err != nil {
			t.Fatal(err)
		}
		out = append(out, g)
	}
	return out
}

// A1674, SR B2: a brand-new process seeded from the Record (read through the tenant's record_read login, as the composition reads it) serves the list the Record
// last holds VALID, unchanged, at its generation; other bytes at that generation stay refused (A1556).
func TestANewProcessSeededFromTheRecordServesTheRecordedList(t *testing.T) {
	w := newWorld(t)
	dir, pemKey := t.TempDir(), agentKeyPEM(t)
	edge := edgeLogin(t, w)
	before := newKeyReloader(t, w, dir, edge)
	putList(t, dir, agentList(t, pemKey, 3, true))
	if _, err := before.Current(ctx(t), tenant); err != nil {
		t.Fatal(err)
	}
	putList(t, dir, agentList(t, pemKey, 4, true))
	if _, err := before.Current(ctx(t), tenant); err != nil {
		t.Fatal(err)
	}
	after := newKeyReloader(t, w, dir, edge) // a brand-new Reloader: no state of before's; only the database login is shared
	seedFromTheRecord(t, w, after)
	if l, err := after.Current(ctx(t), tenant); err != nil || l.Generation() != 4 {
		t.Fatalf("the recorded list after a restart: %v %v", l, err)
	}
	putList(t, dir, agentList(t, pemKey, 4, false))
	if _, err := after.Current(ctx(t), tenant); err == nil {
		t.Fatal("other bytes at the recorded generation were accepted after a restart")
	}
}

// A1674, SR B1 (A1513, S4): a delegation revoked between admission and the spend voids the grant with SECURITY_EVENT CREDENTIAL_REVOKED. The spend's check appends
// nothing inside the spend transaction (which holds the Record's chain head), so it neither waits on the head nor answers INVALID; the transition is recorded
// after the transaction, outside it.
func TestARevokeBetweenAdmissionAndSpendVoidsTheGrantWithoutWaitingOnTheRecord(t *testing.T) {
	w := newWorld(t)
	dir, pemKey := t.TempDir(), agentKeyPEM(t)
	keys := newKeyReloader(t, w, dir, edgeLogin(t, w))
	putList(t, dir, agentList(t, pemKey, 3, true))
	if _, err := keys.Current(ctx(t), tenant); err != nil { // admission
		t.Fatal(err)
	}
	w.led.AgentKeys = keys
	g := w.issueSigned(t, 1, crypto.GrantV2SigningMessage, func(g *controller.Grant) { g.SchemaVersion = "2.0"; agentGrant(g) })
	putList(t, dir, agentList(t, pemKey, 4, false)) // the revocation
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil || out.Void != controller.VoidStateChanged || out.AgentKeysInvalid {
		t.Fatalf("outcome %+v, err %v: want the grant voided as revoked (STATE_CHANGED, never the kill switch's WRITES_DISABLED)", out, err)
	}
	// EL finding 1 on noema#1588 (A2283): GRANT_VOIDED itself names the cause, in its own append: the reason STATE_CHANGED and the refusal UNAUTHENTICATED for the capability.
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND object_ref = $1 AND body->>'reason' = 'STATE_CHANGED'
		AND payload->>'refusal_reason' = 'UNAUTHENTICATED' AND payload->>'capability_id' = $2`, g.GrantID, g.CapabilityID); n != 1 {
		t.Fatalf("%d GRANT_VOIDED events naming the revocation, want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'VOID'`, g.GrantID); n != 1 {
		t.Fatalf("%d void grants", n)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body ->> 'kind' = 'CREDENTIAL_REVOKED'`, tenant); n != 1 {
		t.Fatalf("%d CREDENTIAL_REVOKED events", n)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend`); n != 0 || w.target.count() != 0 {
		t.Fatalf("%d spends, %d dispatches", n, w.target.count())
	}
	if got := keyListEvents(t, w); len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("key list events %v: want the first load and the revocation, recorded outside the spend", got)
	}
}

// seedFromTheRecord seeds r from the tenant's chain, through its record_read login, as the composition does at start.
func seedFromTheRecord(t *testing.T, w *world, r *agentkeys.Reloader) {
	t.Helper()
	if err := r.SeedFromRecord(ctx(t), tenant, testpg.TenantLogin(t, w.admin, w.dsn, "record_read", tenant)); err != nil {
		t.Fatal(err)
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

// EXE-12, migration 0221 (A1959): the whole tenant's switch keeps its last engage as a scope does. A grant issued before a tenant-wide stop is not spent after an operator clears it, whoever stopped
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

// SEC-24 step 5 (A2018; REQ-EXE-001, REQ-EXE-006, REQ-AUD-001; INV-03, INV-07, AGENT-07, AGENT-08; PERD §27.1, §32.4; SYNTHETIC keys): a managed key service that cannot sign, at E8 (before dispatch: a
// refusal, the grant unspent) and at E11 (after dispatch: the attempt stays open, nothing is re-sent, the sweeper closes it as OUTCOME_UNKNOWN, one alert). The service is the in-process double behind the
// managed signer, so the fault is a real failed HTTPS call.

const execRef = "<provider-key-reference-execution-2>"

type fixedCreds struct{ c managed.Credentials }

func (f fixedCreds) Credentials(context.Context) (managed.Credentials, error) { return f.c, nil }

type alertSink struct {
	mu   sync.Mutex
	list []string
}

func (a *alertSink) AttemptRecovered(tenantID, grantID string) {
	a.mu.Lock()
	a.list = append(a.list, tenantID+"/"+grantID)
	a.mu.Unlock()
}
func (a *alertSink) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.list...)
}

// serviceWorld puts Execution's Record events and receipts behind the managed signer and the double, under key version 2 of core-execution (registered for the database check).
func serviceWorld(t *testing.T) (*world, *keyservicetest.Service, *alertSink) {
	t.Helper()
	w := newWorld(t)
	svc := keyservicetest.New(t, "e8-e11", execRef)
	if _, err := w.admin.Exec(ctx(t), `SELECT key_register($1, 2, $2)`, "core-execution", []byte(svc.Public(execRef))); err != nil {
		t.Fatal(err)
	}
	ms, err := managed.NewForTest(managed.Config{KeyID: "core-execution.ed25519.2", ProviderKey: execRef, Public: svc.Public(execRef), Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 400 * time.Millisecond, Attempts: 2, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
		Creds:    fixedCreds{c: managed.Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}, Clock: clock.NewManual(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)), HTTP: svc.Client(),
		Sleep: func(context.Context, time.Duration) error { return nil }}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	sv := signing.ServiceSigner{S: ms}
	w.led.Rec.Signers["core-execution"] = sv
	w.ctl.Receipts = sv
	al := &alertSink{}
	w.ctl.Alerts = al
	return w, svc, al
}

// afterDispatch runs f when the dispatcher has answered: the point between E9 and E11.
type afterDispatch struct {
	inner controller.Dispatcher
	f     func()
}

func (a afterDispatch) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	r := a.inner.Dispatch(ctx, req)
	a.f()
	return r
}

func spentCount(t *testing.T, w *world, grantID string) int {
	return w.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grantID)
}

func openAttempts(t *testing.T, w *world) int {
	return w.count(t, `SELECT count(*) FROM idempotency_record WHERE status = 'DISPATCHING'`)
}

// INV-03, AGENT-08: a signing failure before dispatch is a refusal. The grant is not spent, nothing is sent, no Record event of the spend exists, and the same grant works when the service is back.
func TestASigningFailureAtE8IsARefusalAndTheGrantStaysUnspent(t *testing.T) {
	for _, fault := range []keyservicetest.Fault{keyservicetest.FaultDropConnection, keyservicetest.FaultSlow, keyservicetest.FaultThrottled, keyservicetest.FaultDenied, keyservicetest.FaultDisabled,
		keyservicetest.FaultWrongKey, keyservicetest.FaultShortSignature} {
		w, svc, _ := serviceWorld(t)
		g := w.issue(t, 1)
		svc.SetFault(fault)
		_, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if err == nil || !errors.Is(err, signer.ErrUnavailable) {
			t.Fatalf("fault %d: Execute returned %v; want an error wrapping signer.ErrUnavailable", fault, err)
		}
		if n := w.target.count(); n != 0 {
			t.Fatalf("fault %d: %d dispatches although the spend could not be signed", fault, n)
		}
		if n := spentCount(t, w, g.GrantID); n != 0 {
			t.Fatalf("fault %d: the grant was spent without a signed Record event", fault)
		}
		for _, e := range w.events(t) {
			if e == "GRANT_SPENT" || e == "DISPATCH_ATTEMPTED" || e == "RECEIPT" {
				t.Fatalf("fault %d: the Record holds %s for a refused spend", fault, e)
			}
		}
		if n := openAttempts(t, w); n != 0 {
			t.Fatalf("fault %d: %d attempts are open", fault, n)
		}
		svc.SetFault(keyservicetest.FaultNone)
		out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if err != nil || out.Receipt == nil {
			t.Fatalf("fault %d: the same grant, once the service is back: out=%+v err=%v", fault, out, err)
		}
		if n := w.target.count(); n != 1 {
			t.Fatalf("fault %d: %d dispatches after recovery, want 1", fault, n)
		}
	}
}

// INV-07, AGENT-07, AGENT-08, PERD §32.4: a receipt that cannot be signed after dispatch leaves the attempt open. The grant is spent, so it is not sent again (a replay is refused as one); the sweeper cannot
// close the attempt while the service is down; when it is back the sweeper writes OUTCOME_UNKNOWN (never an invented outcome), nothing is re-sent, and exactly one alert is raised.
func TestASigningFailureAtE11LeavesTheAttemptOpenAndIsClosedAsUnknown(t *testing.T) {
	w, svc, alerts := serviceWorld(t)
	g := w.issue(t, 1)
	w.ctl.Out = afterDispatch{inner: w.target, f: func() { svc.SetFault(keyservicetest.FaultDropConnection) }}

	_, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err == nil || !errors.Is(err, signer.ErrUnavailable) {
		t.Fatalf("Execute returned %v; want an error wrapping signer.ErrUnavailable", err)
	}
	if w.target.count() != 1 || spentCount(t, w, g.GrantID) != 1 || openAttempts(t, w) != 1 {
		t.Fatalf("dispatches=%d spent=%d open=%d; want 1, 1, 1", w.target.count(), spentCount(t, w, g.GrantID), openAttempts(t, w))
	}
	if n := w.count(t, `SELECT count(*) FROM execution_receipt`); n != 0 {
		t.Fatalf("%d receipts were stored for an unsigned receipt", n)
	}

	// Presented again while the service is down, the grant is refused (its Record events cannot be signed) and nothing is sent.
	if _, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err == nil || w.target.count() != 1 {
		t.Fatalf("a spent grant presented while the service is down: err=%v dispatches=%d; want an error and 1 dispatch", err, w.target.count())
	}

	// The sweeper cannot close it while the service is down: no receipt, no alert.
	n, err := w.ctl.Recover(ctx(t), tenant)
	if err == nil || n != 0 || len(alerts.all()) != 0 || openAttempts(t, w) != 1 {
		t.Fatalf("Recover while down: n=%d err=%v alerts=%v open=%d; want it to fail with nothing written", n, err, alerts.all(), openAttempts(t, w))
	}

	// The service is back. The spent grant presented again is a replay and nothing is sent.
	svc.SetFault(keyservicetest.FaultNone)
	if out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID); err != nil || !out.Replayed || w.target.count() != 1 {
		t.Fatalf("a spent grant presented again: out=%+v err=%v dispatches=%d; want a replay and 1 dispatch", out, err, w.target.count())
	}
	// OUTCOME_UNKNOWN, no new dispatch, one alert.
	n, err = w.ctl.Recover(ctx(t), tenant)
	if err != nil || n != 1 {
		t.Fatalf("Recover after recovery: n=%d err=%v", n, err)
	}
	if got := w.count(t, `SELECT count(*) FROM execution_receipt WHERE execution_state = 'OUTCOME_UNKNOWN'`); got != 1 {
		t.Fatalf("%d OUTCOME_UNKNOWN receipts, want 1", got)
	}
	if w.target.count() != 1 || openAttempts(t, w) != 0 {
		t.Fatalf("after recovery: dispatches=%d open=%d; want 1 and 0", w.target.count(), openAttempts(t, w))
	}
	if again, err := w.ctl.Recover(ctx(t), tenant); err != nil || again != 0 {
		t.Fatalf("a second sweep wrote %d receipts (err=%v)", again, err)
	}
	if got := alerts.all(); len(got) != 1 || got[0] != tenant+"/"+g.GrantID {
		t.Fatalf("alerts after recovery: %v; want exactly one for the grant", got)
	}
}

// A crash or a signing fault at every step: the service goes down at each step boundary of PERD §27.1, comes back, and the system recovers. At no point is anything sent twice, no attempt is left open
// after the sweep, and a Record event exists only if it was signed (the database refuses the rest).
func TestAServiceThatFailsAtEveryStepNeverCausesASecondDispatch(t *testing.T) {
	for _, p := range controller.Points() {
		w, svc, _ := serviceWorld(t)
		g := w.issue(t, 1)
		w.ctl.Boundary = func(at controller.Point) error {
			if at == p {
				svc.SetFault(keyservicetest.FaultDropConnection)
			}
			return nil
		}
		_, _ = w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if w.target.count() > 1 {
			t.Fatalf("point %d: %d dispatches during the failure", p, w.target.count())
		}
		svc.SetFault(keyservicetest.FaultNone)
		w.ctl.Boundary = nil
		if _, err := w.ctl.Recover(ctx(t), tenant); err != nil {
			t.Fatalf("point %d: Recover after recovery: %v", p, err)
		}
		_, _ = w.ctl.Execute(ctx(t), tenant, g.GrantID)
		if n := w.target.count(); n > 1 {
			t.Fatalf("point %d: %d dispatches after recovery: a grant was used twice", p, n)
		}
		if n := openAttempts(t, w); n != 0 {
			t.Fatalf("point %d: %d attempts are still open after recovery", p, n)
		}
		if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_SPENT'`); n > 1 {
			t.Fatalf("point %d: %d GRANT_SPENT events", p, n)
		}
	}
}
