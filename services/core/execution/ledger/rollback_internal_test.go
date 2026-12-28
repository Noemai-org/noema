package ledger

// REQ-EXE-004, INV-07, EC-E16 (a transaction left open holds a connection and the Record-first rule). A24 (ruling of 6 Nov 2026): a rollback after a cancelled context is bounded, context.WithTimeout(context.WithoutCancel(ctx), N), with N from
// configuration. It must still be tried when the caller's context is already done (otherwise a connection is returned to the pool inside a
// transaction), and it must not wait forever when the server does not answer. Everything is SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// stallRelay is a TCP relay in front of the test database. After stall() it reads and discards both directions: the server never answers, and the
// client's connection stays open, which is how a partitioned database looks to a driver. The fault is on the real connection, not in a stand-in.
type stallRelay struct {
	ln      net.Listener
	stalled atomic.Bool
}

func newStallRelay(t *testing.T, target string) *stallRelay {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &stallRelay{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			up, err := net.Dial("tcp", target)
			if err != nil {
				_ = c.Close()
				continue
			}
			t.Cleanup(func() { _ = c.Close(); _ = up.Close() })
			go r.pipe(c, up)
			go r.pipe(up, c)
		}
	}()
	return r
}

func (r *stallRelay) pipe(dst, src net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 && !r.stalled.Load() {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *stallRelay) stall() { r.stalled.Store(true) }

// REQ-EXE-004, INV-07, EC-E16, A24: against a real PostgreSQL connection whose server stops answering, a failed step's rollback is abandoned after
// the configured bound, even though the caller's own context is far from its deadline. The step cancels its context after the stall, as a
// shutdown or a request timeout would, so the rollback also runs on a cancelled parent.
func TestAHungRollbackOnARealConnectionTimesOutAfterTheConfiguredBound(t *testing.T) {
	_, dsn := testpg.NewDatabase(t)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	relay := newStallRelay(t, u.Host)
	u.Host = relay.ln.Addr().String()
	parent, cancelParent := context.WithTimeout(context.Background(), time.Minute)
	defer cancelParent()
	pool, err := pgxpool.New(parent, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { go pool.Close() }() // Close waits for the stalled connection; the test has what it needs by then
	l := &Ledger{Pool: pool, RollbackTimeout: 300 * time.Millisecond}
	stepCtx, cancelStep := context.WithCancel(parent)
	result := make(chan error, 1)
	go func() {
		result <- l.inTx(stepCtx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			if _, err := tx.Exec(stepCtx, `SELECT 1`); err != nil {
				return err
			}
			relay.stall()
			cancelStep()
			return errors.New("the step failed")
		})
	}()
	select {
	case err := <-result:
		if err == nil || err.Error() != "the step failed" {
			t.Fatalf("inTx = %v, want the step's own error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a rollback on a stalled real connection was never abandoned")
	}
}

type quickTx struct{ err error }

func (q quickTx) Rollback(context.Context) error { return q.err }

// REQ-EXE-004, INV-07, EC-E16, A24.
func TestARollbackThatAnswersReturnsAtOnce(t *testing.T) {
	done := make(chan struct{})
	go func() {
		rollbackBounded(context.Background(), quickTx{}, time.Minute)
		rollbackBounded(context.Background(), quickTx{err: errors.New("already closed")}, time.Minute)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("an answered rollback waited for its bound")
	}
}

// REQ-EXE-004, INV-07, EC-E16, A24.
func TestALedgerWithoutARollbackBoundRefusesToStartATransaction(t *testing.T) {
	l := &Ledger{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := l.inTx(ctx, pgx.ReadCommitted, nil)
	if err == nil || !errors.Is(err, errNoRollbackBound) {
		t.Fatalf("inTx with no rollback bound: %v, want errNoRollbackBound", err)
	}
}

// BEN-39 P4 (OD-P-228 point 4; S4; INV-03; SYNTHETIC): the agent key-list answer at the spend, without a database. The database path is
// agent_spend_test.go; this pins the rule itself so that it is checked where no Postgres with pgsodium is at hand.

type keysAnswer struct {
	listValid, authorized bool
	calls                 int
	got                   string
	principal             string // the principal the spend passed (A1831)
	settles               int
}

// Settle counts the check after the spend transaction (A1674, SR B1).
func (k *keysAnswer) Settle(_ context.Context, tenant string) {
	k.settles++
}

func (k *keysAnswer) DelegationStatus(_ context.Context, tenant, dlg, principal, capability string, _ time.Time) (bool, bool) {
	k.calls++
	k.got, k.principal = tenant+"|"+dlg+"|"+capability, principal
	return k.listValid, k.authorized
}

func TestAgentRefusal(t *testing.T) {
	agent, human, service := contracts.EnumsV2ActorKindAGENT, contracts.EnumsV2ActorKindHUMAN, contracts.EnumsV2ActorKindSERVICE
	dlg := contracts.CommonV2DelegationId("dlg_SYNTH01")
	base := controller.Grant{TenantID: "ten_SYNTH01", CapabilityID: "work.item.update"}
	for name, tc := range map[string]struct {
		kind  *contracts.EnumsV2ActorKind
		dlg   *contracts.CommonV2DelegationId
		keys  *keysAnswer
		want  controller.SpendResult
		calls int
	}{
		"an authorised agent grant commits":  {&agent, &dlg, &keysAnswer{listValid: true, authorized: true}, controller.SpendResult{}, 1},
		"an INVALID list refuses":            {&agent, &dlg, &keysAnswer{}, controller.SpendResult{AgentKeysInvalid: true}, 1},
		"a revoked delegation is revoked":    {&agent, &dlg, &keysAnswer{listValid: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"no delegation is revoked, unread":   {&agent, nil, &keysAnswer{listValid: true, authorized: true}, controller.SpendResult{AgentCredentialRevoked: true}, 0},
		"no list wired refuses":              {&agent, &dlg, nil, controller.SpendResult{AgentKeysInvalid: true}, 0},
		"a service grant never reads it":     {&service, nil, &keysAnswer{}, controller.SpendResult{}, 0},
		"a v1 grant (no actor) never reads":  {nil, nil, &keysAnswer{}, controller.SpendResult{}, 0},
		"a human grant never reads the list": {&human, nil, &keysAnswer{}, controller.SpendResult{}, 0},
		// A1677 (SR on P5): a grant tied to an agent by its delegation is checked as an agent's whatever its actor kind says; a missing kind is refused, never
		// read as human.
		// A1677 ("Missing means refuse, not human"): the revocation is read, and a delegated grant whose signed kind is missing or not AGENT is refused even when the
		// delegation is authorised: nothing but an AGENT grant may spend on a delegation.
		"no actor kind, a delegation, authorised, refused":  {nil, &dlg, &keysAnswer{listValid: true, authorized: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"a human kind, a delegation, authorised, refused":   {&human, &dlg, &keysAnswer{listValid: true, authorized: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"a service kind, a delegation, authorised, refused": {&service, &dlg, &keysAnswer{listValid: true, authorized: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"no actor kind, a delegation, revoked":              {nil, &dlg, &keysAnswer{listValid: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"no actor kind, a delegation, an INVALID list":      {nil, &dlg, &keysAnswer{}, controller.SpendResult{AgentKeysInvalid: true}, 1},
		"no actor kind, a delegation, no list wired":        {nil, &dlg, nil, controller.SpendResult{AgentKeysInvalid: true}, 0},
		"a human kind with a delegation is read, revoked":   {&human, &dlg, &keysAnswer{listValid: true}, controller.SpendResult{AgentCredentialRevoked: true}, 1},
		"a service kind with a delegation is read":          {&service, &dlg, &keysAnswer{}, controller.SpendResult{AgentKeysInvalid: true}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			g := base
			g.ActorKind, g.DelegationRef = tc.kind, tc.dlg
			var keys controller.AgentKeys
			if tc.keys != nil {
				keys = tc.keys
			}
			if got := agentRefusal(context.Background(), keys, g, time.Unix(0, 0)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if tc.keys != nil && tc.keys.calls != tc.calls {
				t.Fatalf("%d calls, want %d", tc.keys.calls, tc.calls)
			}
			if tc.calls == 1 && tc.keys.got != "ten_SYNTH01|dlg_SYNTH01|work.item.update" {
				t.Fatalf("the check read %q", tc.keys.got)
			}
			// A1674, SR B1: the transition is recorded after the transaction, for exactly the grants whose spend reads the list.
			settleKeyList(context.Background(), keys, g)
			wantSettles := 0
			if tc.dlg != nil || (tc.kind != nil && *tc.kind == agent) {
				wantSettles = 1
			}
			if tc.keys != nil && tc.keys.settles != wantSettles {
				t.Fatalf("%d settles, want %d", tc.keys.settles, wantSettles)
			}
		})
	}
}

func TestOnlyAV6KindIsWrittenAtMajorSix(t *testing.T) {
	for kind, want := range map[string]bool{"CREDENTIAL_REVOKED": true, "DELEGATION_INVALID": true, "PROPOSAL_REPLAYED": true, "SIGNATURE_INVALID": false, "IDEMPOTENCY_COLLISION": false, "": false} {
		if got := v6OnlyKind(kind); got != want {
			t.Errorf("v6OnlyKind(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestAV6KindIsWrittenAtMajorSix(t *testing.T) {
	want, _ := contracts.EventMinor("SECURITY_EVENT")
	if v := atKindVersion(want, "CREDENTIAL_REVOKED"); v != "6.0" {
		t.Fatalf("CREDENTIAL_REVOKED at %q", v)
	}
	if v := atKindVersion(want, "SIGNATURE_INVALID"); v != want {
		t.Fatalf("SIGNATURE_INVALID at %q, want %q", v, want)
	}
}

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-07, INV-12, INV-21; A1530, A1590): the writer tells the tripwire observer of a stale-version void after its receipt committed, with the grant's
// verified principal and the writer's clock; the observer's failure, panic or slowness never changes the result; a failure is logged without a value and counted. SYNTHETIC values (AGENT-25).

type noteObserver struct {
	got   []controller.StaleVersion
	panic any
}

func (o *noteObserver) ObserveStaleVersion(v controller.StaleVersion) {
	if o.panic != nil {
		panic(o.panic)
	}
	o.got = append(o.got, v)
}

var noteAt = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC) // SYNTHETIC clock

type noteRun struct {
	obs      *noteObserver
	failures int
	logs     bytes.Buffer
}

func (n *noteRun) note(ctx context.Context, timeout time.Duration, grant func(context.Context) (string, string, error)) {
	noteStaleVersion(ctx, staleNote{observer: n.obs, timeout: timeout, now: func() time.Time { return noteAt }, log: slog.New(slog.NewJSONHandler(&n.logs, nil)),
		failed: func() { n.failures++ }, tenant: "ten_aa", grant: grant})
}

func principalIs(p string) func(context.Context) (string, string, error) {
	return func(context.Context) (string, string, error) { return p, "syn.cap.alpha", nil }
}

func TestNoteAStaleVersionVoidTellsTheObserverTheGrantsPrincipalAndTheClock(t *testing.T) { // A1530: the principal of the grant, never the writer
	n := &noteRun{obs: &noteObserver{}}
	n.note(context.Background(), time.Second, principalIs("usr_100"))
	want := controller.StaleVersion{TenantID: "ten_aa", CapabilityID: "syn.cap.alpha", Principal: "usr_100", At: noteAt} // the tenant of the receipt, the capability and the principal of the grant
	if len(n.obs.got) != 1 || n.obs.got[0] != want || n.failures != 0 {
		t.Fatalf("observed %+v, failures %d", n.obs.got, n.failures)
	}
}

func TestNoteWithNoObserverDoesNothingAndCountsNothing(t *testing.T) {
	n := &noteRun{}
	noteStaleVersion(context.Background(), staleNote{timeout: time.Second, now: func() time.Time { return noteAt }, failed: func() { n.failures++ }, grant: principalIs("usr_100")})
	if n.failures != 0 {
		t.Fatalf("%d failures", n.failures)
	}
}

func TestNoteAPanickingObserverNeverEscapesAndIsLoggedWithoutAValueAndCounted(t *testing.T) { // A1590
	n := &noteRun{obs: &noteObserver{panic: "SYNTHETIC-PANIC-VALUE usr_100 grt_0001"}}
	n.note(context.Background(), time.Second, principalIs("usr_100"))
	if n.failures != 1 {
		t.Fatalf("%d failures counted, want 1", n.failures)
	}
	if n.logs.Len() == 0 {
		t.Fatal("the failure was not logged")
	}
	for _, leak := range []string{"SYNTHETIC-PANIC-VALUE", "usr_100", "grt_0001", "ten_aa"} {
		if strings.Contains(n.logs.String(), leak) {
			t.Errorf("the log carries %q: %s", leak, n.logs.String())
		}
	}
}

func TestNoteAFailedLookupStillTellsTheObserverWithNoPrincipalAndCountsTheFailure(t *testing.T) { // a rule that needs a principal then does not fire (A1530)
	n := &noteRun{obs: &noteObserver{}}
	n.note(context.Background(), time.Second, func(context.Context) (string, string, error) { return "", "", errors.New("synthetic lookup failure") })
	if len(n.obs.got) != 1 || n.obs.got[0] != (controller.StaleVersion{TenantID: "ten_aa", At: noteAt}) || n.failures != 1 {
		t.Fatalf("observed %+v, failures %d", n.obs.got, n.failures)
	}
	if strings.Contains(n.logs.String(), "synthetic lookup failure") {
		t.Errorf("the log carries the error text: %s", n.logs.String())
	}
}

func TestNoteTheLookupIsBoundedAndSurvivesTheCallersCancelledContext(t *testing.T) { // the receipt is already committed: the caller's context says nothing about this
	n := &noteRun{obs: &noteObserver{}}
	var hadDeadline, cancelled bool
	caller, cancel := context.WithCancel(context.Background())
	cancel()
	n.note(caller, 50*time.Millisecond, func(c context.Context) (string, string, error) {
		_, hadDeadline = c.Deadline()
		cancelled = c.Err() != nil
		return "usr_100", "syn.cap.alpha", nil
	})
	if !hadDeadline {
		t.Fatal("the lookup had no deadline")
	}
	if cancelled || len(n.obs.got) != 1 {
		t.Fatalf("the lookup ran on a cancelled context (%v) or the observer saw %+v", cancelled, n.obs.got)
	}
}

func TestNoteALookupThatNeverReturnsIsCutAtTheTimeout(t *testing.T) {
	n := &noteRun{obs: &noteObserver{}}
	done := make(chan struct{})
	go func() {
		n.note(context.Background(), 30*time.Millisecond, func(c context.Context) (string, string, error) { <-c.Done(); return "", "", c.Err() })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the lookup was not cut at the timeout")
	}
	if n.failures != 1 || len(n.obs.got) != 1 {
		t.Fatalf("failures %d, observed %+v", n.failures, n.obs.got)
	}
}

func TestNoteWithNoTimeoutThereIsNoLookupAndTheFailureIsCounted(t *testing.T) { // no default (AGENT-16): a missing value never reads as unbounded
	n := &noteRun{obs: &noteObserver{}}
	called := false
	n.note(context.Background(), 0, func(context.Context) (string, string, error) { called = true; return "usr_100", "syn.cap.alpha", nil })
	if called || n.failures != 1 || len(n.obs.got) != 1 || n.obs.got[0] != (controller.StaleVersion{TenantID: "ten_aa", At: noteAt}) {
		t.Fatalf("lookup called %v, failures %d, observed %+v", called, n.failures, n.obs.got)
	}
}

// UND-GW1, A1662, A921: EFFECT_SLOT_DISPATCHED says a write rests on a recorded absence exactly when its slot epoch is after the first, because only a release on a recorded finding of
// absence opens a later epoch.
func TestASlotAtALaterEpochRestsOnAbsenceAndTheFirstDoesNot(t *testing.T) {
	for _, tc := range []struct {
		epoch int64
		rests bool
	}{{1, false}, {2, true}, {7, true}} {
		if got := restsOnAbsence(tc.epoch); got != tc.rests {
			t.Fatalf("epoch %d: rests_on_absence %v, want %v", tc.epoch, got, tc.rests)
		}
	}
}

// A1831: the spend asks the key list with the grant's own principal (from the authenticated session, INV-12), never another.
func TestA1831TheSpendPassesTheGrantsPrincipal(t *testing.T) {
	agent := contracts.EnumsV2ActorKindAGENT
	dlg := contracts.CommonV2DelegationId("dlg_SYNTH01")
	k := &keysAnswer{listValid: true, authorized: true}
	g := controller.Grant{TenantID: "ten_SYNTH01", PrincipalID: "usr_SYNTH01", CapabilityID: "work.item.update", ActorKind: &agent, DelegationRef: &dlg}
	agentRefusal(context.Background(), k, g, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if k.calls != 1 || k.principal != "usr_SYNTH01" {
		t.Fatalf("%d calls with principal %q; want one, with the grant's usr_SYNTH01", k.calls, k.principal)
	}
}

// The commitment's window is half-open, as E2's (A2079; INV-03; decision-grant.v1): at exactly not_before a grant is inside it, at exactly expires_at it is outside,
// and a bound that does not parse is no window. SR condition 3 on noema#1857.
func TestTheCommitmentWindowIsHalfOpen(t *testing.T) {
	nb, ex := "2026-10-27T09:00:00Z", "2026-10-27T10:00:00Z"
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	for name, c := range map[string]struct {
		now     time.Time
		nb, ex  string
		outside bool
	}{
		"just before not_before": {at(nb).Add(-time.Nanosecond), nb, ex, true},
		"exactly not_before":     {at(nb), nb, ex, false},
		"inside":                 {at(nb).Add(time.Minute), nb, ex, false},
		"just before expires_at": {at(ex).Add(-time.Nanosecond), nb, ex, false},
		"exactly expires_at":     {at(ex), nb, ex, true},
		"after expires_at":       {at(ex).Add(time.Second), nb, ex, true},
		"not_before unparsable":  {at(nb).Add(time.Minute), "SYNTHETIC-not-a-time", ex, true},
		"expires_at unparsable":  {at(nb).Add(time.Minute), nb, "SYNTHETIC-not-a-time", true},
	} {
		if got := outsideWindow(c.now, c.nb, c.ex); got != c.outside {
			t.Errorf("%s: outside %v, want %v", name, got, c.outside)
		}
	}
}
