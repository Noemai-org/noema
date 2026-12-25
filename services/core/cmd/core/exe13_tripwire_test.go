package main

// EXE-13 composed (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001, REQ-SEC-004; INV-03, INV-11, INV-12, INV-17; A835, A1002, A1529, A1530, A1590, A1721, A1768, A1960), on the world of
// exe13_tripwire_world_test.go: PostgreSQL, the composed Execution side and the grant store's own stale-version void.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

func twHash(t *testing.T, rule string) string {
	t.Helper()
	id, _, _ := strings.Cut(wpRef(t), "@")
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(twDoc(id, rule))))
}

func (w *twWorld) wantVoid(t *testing.T, what, tenant, grant string) {
	t.Helper()
	if out := w.execute(t, tenant, grant); out.Receipt != nil || out.Void != controller.VoidWritesDisabled || w.reached(grant) {
		t.Fatalf("%s: %+v, reached the target %v; want voided WRITES_DISABLED", what, out, w.reached(grant))
	}
}

func (w *twWorld) wantWritten(t *testing.T, what, tenant, grant string) {
	t.Helper()
	if out := w.execute(t, tenant, grant); out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged || !w.reached(grant) {
		t.Fatalf("%s: %+v; want ACKNOWLEDGED", what, out)
	}
}

// Two tenants, two rule sets, one side. The rule of the first fires on its own voids from two principals: its scope is engaged, open grants are dead, new ones are refused, and TRIPWIRE_FIRED names
// its rule and its document. The second tenant's rule, scope and Record see nothing of it, and its own rule fires on its own voids only. Only the operator clears.
func TestAFiringEngagesTheTenantsOwnScopeAndIsRecordedByTheTenantsOwnRule(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first")), twB: twRules(t, twRule("syn.trip.second"))})
	open := w.issue(t, twA, "usr_open", twCap)

	w.staleVoid(t, twA, "usr_p1", twCap)
	w.staleVoid(t, twA, "usr_p1", twCap) // the count is met, by one principal
	w.staleVoid(t, twB, "usr_p2", twCap) // another tenant's principal is not this tenant's second one
	w.wantWritten(t, "below the rule", twA, w.issue(t, twA, "usr_p1", twCap))
	w.staleVoid(t, twA, "usr_p2", twCap)
	eventually(t, "the firing is recorded", func() bool { return len(w.events(t, twA, "TRIPWIRE_FIRED")) == 1 })

	want := []twEvent{{Type: "TRIPWIRE_FIRED", Writer: "core-execution", Version: "4.9", Payload: map[string]any{"rule_id": "syn.trip.first", "signal": "STALE_VERSION_REJECTIONS",
		"scope_kind": "CAPABILITY", "scope_ref": twCap, "rules_hash": twHash(t, "syn.trip.first")}}}
	if got := w.events(t, twA, "TRIPWIRE_FIRED"); !reflect.DeepEqual(got, want) {
		t.Fatalf("recorded %+v; want %+v", got, want)
	}
	if a, b := w.engaged(t, twA), w.engaged(t, twB); a != "CAPABILITY:"+twCap || b != "" {
		t.Fatalf("engaged %q and %q; want the first tenant's scope only", a, b)
	}
	w.wantVoid(t, "the grant open before the firing", twA, open)
	w.wantVoid(t, "a grant issued under the brake", twA, w.issue(t, twA, "usr_p3", twCap))
	w.wantWritten(t, "another capability of the tenant", twA, w.issue(t, twA, "usr_p3", twOther))
	w.wantWritten(t, "the other tenant", twB, w.issue(t, twB, "usr_p3", twCap))

	w.staleVoid(t, twB, "usr_p1", twCap)
	eventually(t, "the second tenant's own firing", func() bool { return len(w.events(t, twB, "TRIPWIRE_FIRED")) == 1 })
	if got := w.events(t, twB, "TRIPWIRE_FIRED")[0].Payload["rule_id"]; got != "syn.trip.second" {
		t.Fatalf("the second tenant recorded the rule %v", got)
	}
}

// Two rules of one tenant, one on each capability (SR2 on noema#1571; DEC-2026-12-22-rulings-a1717-a1723): the voids of the second capability's grants engage the second scope only, and a grant of
// the first capability is still spent. The capability is the grant's own, read from its row.
func TestTheVoidsOfOneCapabilityNeverEngageAnothers(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: twRules(t, func(id string) string {
		first := twDoc(id, "syn.trip.first")
		rule := first[strings.Index(first, `"rules":[`)+len(`"rules":[`) : strings.LastIndex(first, `]`)]
		second := strings.NewReplacer("syn.trip.first", "syn.trip.second", twCap, twOther).Replace(rule)
		return strings.Replace(first, rule, rule+","+second, 1)
	})})
	w.staleVoid(t, twA, "usr_p1", twOther)
	w.staleVoid(t, twA, "usr_p2", twOther)
	eventually(t, "the second rule's firing", func() bool { return len(w.events(t, twA, "TRIPWIRE_FIRED")) == 1 })
	if got := w.events(t, twA, "TRIPWIRE_FIRED")[0].Payload; got["rule_id"] != "syn.trip.second" || got["scope_ref"] != twOther || w.engaged(t, twA) != "CAPABILITY:"+twOther {
		t.Fatalf("recorded %v, engaged %q; want the second rule and its scope only", got, w.engaged(t, twA))
	}
	w.wantWritten(t, "the capability with no void", twA, w.issue(t, twA, "usr_p1", twCap))
	w.wantVoid(t, "the capability of the voids", twA, w.issue(t, twA, "usr_p1", twOther))
}

// REQ-SEC-004, INV-11 (SR2 on noema#1571, condition 4): a tripwire handed another tenant's void, login or recorder does nothing with it, and says so in the log.
func TestATripwireComposedOverAnotherTenantsPartsEngagesAndRecordsNothing(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, nil)
	w.seams.Tripwires = map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first")), twB: twRules(t, twRule("syn.trip.first"))}
	w.build(t)
	a, b := w.side.Tripwires[0], w.side.Tripwires[1]
	void := func(tenant, principal string) controller.StaleVersion {
		return controller.StaleVersion{TenantID: tenant, CapabilityID: twCap, Principal: principal, At: twClock{}.Now()}
	}
	a.ObserveStaleVersion(void(b.tenant, "usr_p1"))
	a.ObserveStaleVersion(void(b.tenant, "usr_p2"))
	if err := a.step(twCtx(t)); err != nil || a.observer.Held() != 0 || !strings.Contains(w.log.String(), "another tenant") {
		t.Fatalf("another tenant's voids: %v, %d held, log %s", err, a.observer.Held(), w.log)
	}
	a.ObserveStaleVersion(void(a.tenant, "usr_p1"))
	a.ObserveStaleVersion(void(a.tenant, "usr_p2"))
	own := a.engager
	a.engager = b.engager // the wrong login
	if err := a.step(twCtx(t)); !errors.Is(err, tripwire.ErrTenant) {
		t.Errorf("the other tenant's login: %v; want ErrTenant", err)
	}
	if x, y := w.engaged(t, twA), w.engaged(t, twB); x != "" || y != "" {
		t.Errorf("engaged %q and %q; want nothing", x, y)
	}
	ownRecorder := a.recorder
	a.engager, a.recorder = own, b.recorder // the wrong Record
	if err := a.step(twCtx(t)); !errors.Is(err, tripwire.ErrTenant) {
		t.Errorf("the other tenant's recorder: %v; want ErrTenant", err)
	}
	a.recorder = ownRecorder
	if err := a.step(twCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n, m := len(w.events(t, a.tenant, "TRIPWIRE_FIRED")), len(w.events(t, b.tenant, "TRIPWIRE_FIRED")); n != 1 || m != 0 {
		t.Fatalf("%d firings of the tenant and %d of the other; want one and none", n, m)
	}
}

// The execution login cannot clear what the tripwire engaged; the operator's login can. The grant of before the firing stays dead, a new one is spent, and the old voids do not fire the rule again.
func TestOnlyTheOperatorClearsWhatTheTripwireEngaged(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first"))})
	open := w.issue(t, twA, "usr_open", twCap)
	w.staleVoid(t, twA, "usr_p1", twCap)
	w.staleVoid(t, twA, "usr_p2", twCap)
	eventually(t, "the firing is recorded", func() bool { return len(w.events(t, twA, "TRIPWIRE_FIRED")) == 1 })

	const clear = `SELECT kill_switch_scope_apply_t('CAPABILITY', $1, false)`
	for _, login := range []string{"execution_rw", "trust_rw"} {
		var pg *pgconn.PgError
		if _, err := w.pools[login+"|"+twA].Exec(twCtx(t), clear, twCap); !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatalf("%s clears the scope: %v; want permission denied", login, err)
		}
	}
	if _, err := w.pools["admin|"+twA].Exec(twCtx(t), clear, twCap); err != nil {
		t.Fatalf("the operator's clear: %v", err)
	}
	w.wantVoid(t, "the grant open before the firing, after the clear", twA, open)
	w.wantWritten(t, "a grant issued after the clear", twA, w.issue(t, twA, "usr_p3", twCap))
	if got := w.engaged(t, twA); got != "" || len(w.events(t, twA, "TRIPWIRE_FIRED")) != 1 {
		t.Fatalf("engaged %q, %d firings; the old voids fired the rule again", got, len(w.events(t, twA, "TRIPWIRE_FIRED")))
	}
}

// only is the one tripwire of the side.
func (w *twWorld) only(t *testing.T) *tenantTripwire {
	t.Helper()
	if len(w.side.Tripwires) != 1 {
		t.Fatalf("%d tripwires; want one", len(w.side.Tripwires))
	}
	return w.side.Tripwires[0]
}

// failingRecorder fails its first call, then is the tenant's own recorder.
type failingRecorder struct {
	tripwire.Recorder
	failed bool
}

func (r *failingRecorder) Incident(ctx context.Context, f tripwire.Firing, already bool) error {
	if !r.failed {
		r.failed = true
		return errors.New("the Record cannot take the event")
	}
	return r.Recorder.Incident(ctx, f, already)
}

// A sweep whose record failed is tried again without another void: the scope is engaged at once and the firing is recorded once.
func TestAFiringTheRecordCouldNotTakeIsRecordedLaterAndOnce(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, nil)
	w.seams.Tripwires = map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first"))}
	w.build(t)
	w.only(t).recorder = &failingRecorder{Recorder: w.only(t).recorder}
	t.Cleanup(w.side.startTripwires(context.Background()))
	w.staleVoid(t, twA, "usr_p1", twCap)
	w.staleVoid(t, twA, "usr_p2", twCap)
	eventually(t, "the firing is recorded after a failure", func() bool { return len(w.events(t, twA, "TRIPWIRE_FIRED")) == 1 })
	if w.engaged(t, twA) == "" || !strings.Contains(w.log.String(), "an act is still owed") {
		t.Fatalf("engaged %q, log %s", w.engaged(t, twA), w.log)
	}
	w.staleVoid(t, twA, "usr_p1", twOther) // a void of another capability sweeps again: it is no event of this rule, and the firing that was recorded late is not recorded twice
	if err := w.only(t).step(twCtx(t)); err != nil {
		t.Fatal(err)
	}
	if n := len(w.events(t, twA, "TRIPWIRE_FIRED")); n != 1 {
		t.Fatalf("%d firings after a void of another capability; want one", n)
	}
}

// A void that commits as the core stops is not lost: the last step of the stop sweeps it.
func TestAStopSweepsWhatWasObserved(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, nil)
	w.seams.Tripwires = map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first"))}
	w.build(t)
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	w.staleVoid(t, twA, "usr_p1", twCap)
	w.staleVoid(t, twA, "usr_p2", twCap)
	w.side.startTripwires(ended)() // it starts on a context that has ended, and stops
	if n := len(w.events(t, twA, "TRIPWIRE_FIRED")); n != 1 || w.engaged(t, twA) == "" {
		t.Fatalf("%d firings recorded, engaged %q; want one and the scope", n, w.engaged(t, twA))
	}
}

// A1960: a refused rule set blocks that tenant's writes at the write, is on the Record once with the operator's alert and in the log, and touches no other tenant. The core started.
func TestARefusedRuleSetBlocksThatTenantsWritesOnly(t *testing.T) {
	t.Parallel()
	refused := twRules(t, func(id string) string {
		return strings.Replace(twDoc(id, "syn.trip.first"), `"threshold":2`, `"threshold":0`, 1)
	})
	if refused.refused == "" || refused.set != nil {
		t.Fatalf("the document was not refused: %+v", refused)
	}
	w := newTwWorld(t, map[string]tripwireRules{twA: refused, twB: twRules(t, twRule("syn.trip.second"))})
	w.wantVoid(t, "a write of the refused tenant", twA, w.issue(t, twA, "usr_p1", twCap))
	w.wantVoid(t, "a write of a capability no rule names", twA, w.issue(t, twA, "usr_p1", twOther))
	w.wantWritten(t, "the other tenant", twB, w.issue(t, twB, "usr_p1", twCap))
	eventually(t, "the refusal is recorded", func() bool { return len(w.events(t, twA, "SECURITY_EVENT")) == 1 })

	sec, alert := w.events(t, twA, "SECURITY_EVENT")[0], w.events(t, twA, "OPS_ALERT_RAISED")
	if sec.Kind != "TRIPWIRE_RULES_REFUSED" || sec.Writer != "core-execution" || sec.Payload["reason"] != refused.refused || len(alert) != 1 {
		t.Fatalf("recorded %+v and %+v; want TRIPWIRE_RULES_REFUSED with the fixed reason, and one alert", sec, alert)
	}
	if n := len(w.events(t, twB, "SECURITY_EVENT")); n != 0 {
		t.Fatalf("%d security events for the other tenant", n)
	}
	if l := w.log.String(); !strings.Contains(l, "tripwire rules refused: the tenant's writes are blocked") || !strings.Contains(l, twA) || strings.Contains(l, "syn.trip.first") {
		t.Fatalf("the log line names the tenant and never the document: %s", l)
	}
	if w.engaged(t, twA) != "" {
		t.Fatal("a refused rule set engaged a scope")
	}
}

// A refusal the Record cannot take does not open the writes, and is recorded when the Record can.
func TestARefusalTheRecordCannotTakeStillBlocksAndIsRecordedLater(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, nil)
	w.seams.Tripwires = map[string]tripwireRules{twA: {refused: "synthetic reason"}}
	w.build(t)
	rec := w.only(t).refusals.(*tripwire.PGRecorder)
	bound := rec.Timeout
	rec.Timeout = 0 // the recorder refuses
	w.wantVoid(t, "before the refusal is recorded", twA, w.issue(t, twA, "usr_p1", twCap))
	if err := w.only(t).step(twCtx(t)); err == nil || len(w.events(t, twA, "SECURITY_EVENT")) != 0 {
		t.Fatalf("the step answered %v", err)
	}
	rec.Timeout = bound
	for range 2 {
		if err := w.only(t).step(twCtx(t)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(w.events(t, twA, "SECURITY_EVENT")); n != 1 {
		t.Fatalf("%d security events; want one", n)
	}
	w.wantVoid(t, "after the refusal is recorded", twA, w.issue(t, twA, "usr_p1", twCap))
}

// No rules: nothing is built, a surge of stale versions engages nothing, and writes go on (A1721).
func TestATenantWithNoRulesHasNoTripwire(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: {}})
	for _, p := range []string{"usr_p1", "usr_p2", "usr_p3"} {
		w.staleVoid(t, twA, p, twCap)
	}
	if len(w.side.Tripwires) != 0 || w.engaged(t, twA) != "" {
		t.Fatalf("%d tripwires, engaged %q", len(w.side.Tripwires), w.engaged(t, twA))
	}
	w.wantWritten(t, "a write", twA, w.issue(t, twA, "usr_p1", twCap))
}

type twAlerts struct{ n int }

func (a *twAlerts) ChainBreak(context.Context, verify.Finding) error { a.n++; return nil }

type twMetrics struct{}

func (twMetrics) ChainBreak(string) {}

// The chain-verification trigger (REQ-AUD-005, A1529) needs no rule: a tampered Record makes the Record verifier stop that tenant's whole switch, its open grant is refused by the composed
// Execution side, and the other tenant writes on. Only the operator's login turns the switch off.
func TestATamperedChainStopsTheTenantsWritesWithNoRule(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, nil)
	w.wantWritten(t, "before the tampering", twA, w.issue(t, twA, "usr_p1", twCap))
	open := w.issue(t, twA, "usr_p1", twCap)
	conn, err := w.admin.Acquire(twCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SET session_replication_role = replica`, `UPDATE record_event SET hash = 'sha256:' || repeat('0', 64) WHERE tenant_id = '` + twA + `' AND seq = 1`, `SET session_replication_role = origin`} {
		if _, err := conn.Exec(twCtx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	conn.Release()
	alerts := &twAlerts{}
	v := &verify.Verifier{DB: w.verifier, Alerts: alerts, Metrics: twMetrics{}, Clock: twClock{}}
	if _, err := v.RunTenant(twCtx(t), twA); err != nil {
		t.Fatalf("the verifier: %v", err)
	}
	if _, err := v.RunTenant(twCtx(t), twB); err != nil {
		t.Fatalf("the verifier on the untouched tenant: %v", err)
	}
	if alerts.n != 1 {
		t.Fatalf("%d alerts; want one", alerts.n)
	}
	w.wantVoid(t, "the open grant after the break", twA, open)
	w.wantWritten(t, "the other tenant", twB, w.issue(t, twB, "usr_p1", twCap))
}

// A firing on one person's scope names that person as its principal, so that a sweep of the Record by principal finds it.
func TestAFiringOnAPrincipalsScopeNamesThePrincipal(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: twRules(t, twRule("syn.trip.first"))})
	f := tripwire.Firing{TenantID: twA, RuleID: "syn.trip.first", Signal: tripwire.SignalStaleVersionRejections, RulesHash: twHash(t, "syn.trip.first"), Scope: brake.Scope{Kind: brake.Principal, Key: "usr_p1"}}
	if err := w.only(t).recorder.Incident(twCtx(t), f, false); err != nil {
		t.Fatal(err)
	}
	got := w.events(t, twA, "TRIPWIRE_FIRED")
	if len(got) != 1 || got[0].Payload["principal_ref"] != "usr_p1" || got[0].Payload["scope_ref"] != "usr_p1" || got[0].Payload["scope_kind"] != "PRINCIPAL" {
		t.Fatalf("recorded %+v; want the principal named", got)
	}
}

// A1960, INV-03 (EL on noema#1771): a refusal that gives no reason is a refusal. The tenant gets a tripwire that blocks its writes, never none.
func TestARefusalWithNoReasonStillBlocksTheTenantsWrites(t *testing.T) {
	t.Parallel()
	w := newTwWorld(t, map[string]tripwireRules{twA: refusedRules("")})
	w.wantVoid(t, "a refused set with no reason", twA, w.issue(t, twA, "usr_p1", twCap))
}
