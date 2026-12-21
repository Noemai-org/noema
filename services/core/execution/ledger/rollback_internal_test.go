package ledger

// REQ-EXE-004, INV-07, EC-E16 (a transaction left open holds a connection and the Record-first rule). A24 (ruling of 6 Nov 2026): a rollback after a cancelled context is bounded, context.WithTimeout(context.WithoutCancel(ctx), N), with N from
// configuration. It must still be tried when the caller's context is already done (otherwise a connection is returned to the pool inside a
// transaction), and it must not wait forever when the server does not answer. Everything is SYNTHETIC.

import (
	"context"
	"errors"
	"net"
	"net/url"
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
	settles               int
}

// Settle counts the check after the spend transaction (A1674, SR B1).
func (k *keysAnswer) Settle(_ context.Context, tenant string) {
	k.settles++
}

func (k *keysAnswer) DelegationStatus(_ context.Context, tenant, dlg, capability string, _ time.Time) (bool, bool) {
	k.calls++
	k.got = tenant + "|" + dlg + "|" + capability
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
