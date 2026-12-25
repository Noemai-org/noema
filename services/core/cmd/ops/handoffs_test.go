package main

// EXE-18 (REQ-TRU-010, REQ-SEC-001, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17; A1891, A2021): opening a handoff behind the route: the real store over a real PostgreSQL with every migration, for an operator
// the listener has already verified (UI-08 slice 3: the person's own standard sign-in token bound to the exact action; its verification is tested in the listener, in operator.Standard and end to end in
// console/app). Here the operator is given as the listener gives it, and the one-time ID is spent in the transaction that opens the handoff. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

type openWorld struct {
	*mWorld
	trust  map[string]*pgxpool.Pool
	app    *chain.Appender
	opener *handoffOpener
	ids    *failIDs
}

// failIDs refuses an ID while fail is set, so that an append fails after the token was spent.
type failIDs struct {
	chain.IDSource
	fail bool
}

func (f *failIDs) ID(prefix string) (string, error) {
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.IDSource.ID(prefix)
}

func newOpenWorld(t *testing.T) *openWorld {
	t.Helper()
	m := newModeWorld(t, mPolicy)
	w := &openWorld{mWorld: m, trust: map[string]*pgxpool.Pool{}, ids: &failIDs{IDSource: ids.New(m.clk, nil)}}
	dsn := m.admin.Config().ConnString()
	for _, id := range []string{mTenantA, mTenantB} {
		w.trust[id] = testpg.EmitterLogin(t, m.admin, dsn, id, "core-trust")
	}
	w.app = &chain.Appender{Clock: m.clk, IDs: w.ids, Signers: m.changer.store.Appender.Signers}
	w.opener = &handoffOpener{logins: m.logins, app: w.app, clock: m.clk, timeout: 5 * time.Second}
	return w
}

// handoff puts one ESCALATE of Trust on the tenant's Record and returns the reference of its handoff.
func (w *openWorld) handoff(tenant, suffix, mode string) string {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := w.trust[tenant].BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	if _, err := w.app.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: mCorr, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: "dec_" + suffix,
		Payload: map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "mode": mode}}); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		w.t.Fatal(err)
	}
	return "hof_" + suffix
}

var oneTimeSeq int

// operatorOf is the operator the listener hands the opener once it has verified a person's token for this handoff: the person, the tenant, the permissions and the one-time ID are the token's.
func operatorOf(tenant string, mutate func(*modes.Operator)) modes.Operator {
	oneTimeSeq++
	op := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{"handoff.open"}, Assurance: modes.AssuranceStepUp, TokenID: fmt.Sprintf("ota_SYNTHETICONETIMEID%04d", oneTimeSeq)}
	if mutate != nil {
		mutate(&op)
	}
	return op
}

func (w *openWorld) open(tenant string, op modes.Operator, ref string) (opslistener.HandoffOpening, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.opener.Open(ctx, tenant, op, ref)
}

// wantRows holds how many openings, HANDOFF_OPENED events and spent tokens there are.
func (w *openWorld) wantRows(why string, opened, spent int) {
	w.t.Helper()
	rows, events, tokens := w.count(`SELECT count(*) FROM handoff_opened`), w.count(`SELECT count(*) FROM record_event WHERE event_type = 'HANDOFF_OPENED'`), w.count(`SELECT count(*) FROM operator_token_spent`)
	if rows != opened || events != opened || tokens != spent {
		w.t.Errorf("%s: %d openings, %d events, %d spent tokens; want %d, %d, %d", why, rows, events, tokens, opened, opened, spent)
	}
}

func TestAHandoffIsOpenedOnceByTheOperatorOfTheToken(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01OPEN", "ASSISTED")
	first, err := w.open(mTenantA, operatorOf(mTenantA, nil), ref)
	if err != nil || !first.First || first.HandoffRef != ref || first.OpenedBy != "operator:op_synthetic_1" || !first.OpenedAt.Equal(mEpoch) {
		t.Fatalf("%+v %v", first, err)
	}
	w.wantRows("after the first", 1, 1)
	w.clk.Advance(time.Minute)
	again, err := w.open(mTenantA, operatorOf(mTenantA, func(o *modes.Operator) { o.PrincipalID = "operator:op_synthetic_2" }), ref)
	first.First = false
	if err != nil || again != first {
		t.Fatalf("the second opening: %+v %v, want the first's facts %+v", again, err, first)
	}
	w.wantRows("after the second", 1, 2)
}

// A1891, REQ-TRU-017 (SR's finding on noema#1699): a handoff whose decision names no live mode is not opened, and the one-time ID is not spent.
func TestOnlyAHandoffOfALiveModeIsOpenedByAnOperator(t *testing.T) {
	w := newOpenWorld(t)
	for suffix, mode := range map[string]string{"01EMPTY": "", "01OFF": "OFF", "01READ": "READ", "01WORD": "LIVE"} {
		ref := w.handoff(mTenantA, suffix, mode)
		if _, err := w.open(mTenantA, operatorOf(mTenantA, nil), ref); !errors.Is(err, opslistener.ErrHandoffMode) {
			t.Errorf("mode %q: %v; want ErrHandoffMode", mode, err)
		}
	}
	w.wantRows("after every refusal", 0, 0)
}

// Two operators at once, each with a one-time ID of their own: one HANDOFF_OPENED, and both read the same facts.
func TestTwoOperatorsAtOnceOpenAHandoffOnce(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01RACE", "GOVERNED")
	var wg sync.WaitGroup
	got, errs := make([]opslistener.HandoffOpening, 2), make([]error, 2)
	for i, sub := range []string{"operator:op_synthetic_1", "operator:op_synthetic_2"} {
		op := operatorOf(mTenantA, func(o *modes.Operator) { o.PrincipalID = sub })
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			got[i], errs[i] = w.opener.Open(ctx, mTenantA, op, ref)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || got[0].First == got[1].First || got[0].OpenedBy != got[1].OpenedBy || !got[0].OpenedAt.Equal(got[1].OpenedAt) {
		t.Fatalf("%+v %v", got, errs)
	}
	w.wantRows("after the race", 1, 2)
}

func TestAReplayedOneTimeIDIsRefused(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01REPLAY", "ASSISTED")
	op := operatorOf(mTenantA, nil)
	if _, err := w.open(mTenantA, op, ref); err != nil {
		t.Fatal(err)
	}
	_, err := w.open(mTenantA, op, ref)
	refusedWith(t, err, modes.CodeTokenReplayed)
	w.wantRows("after the replay", 1, 1)
}

// A refusal writes nothing, not even the use of the one-time ID, and a reference of another tenant is answered as one that does not exist.
func TestWhatIsNotOpenedWritesNothing(t *testing.T) {
	w := newOpenWorld(t)
	ref, shadow, foreign := w.handoff(mTenantA, "01MINE", "ASSISTED"), w.handoff(mTenantA, "01SHADOW", "SHADOW"), w.handoff(mTenantB, "01THEIRS", "ASSISTED")
	perms := func(p ...string) func(*modes.Operator) { return func(o *modes.Operator) { o.Permissions = p } }
	for name, c := range map[string]struct {
		op   modes.Operator
		ref  string
		is   error
		code modes.Code
	}{
		"no permission":          {operatorOf(mTenantA, perms()), ref, nil, modes.CodeNotPermitted},
		"another permission":     {operatorOf(mTenantA, perms("mode.change", "approve")), ref, nil, modes.CodeNotPermitted},
		"a look-alike":           {operatorOf(mTenantA, perms("handoff.open ")), ref, nil, modes.CodeNotPermitted},
		"another tenant's token": {operatorOf(mTenantB, nil), ref, nil, modes.CodeNotPermitted},
		"no one-time ID":         {operatorOf(mTenantA, func(o *modes.Operator) { o.TokenID = "" }), ref, nil, modes.CodeNotPermitted},
		"no such handoff":        {operatorOf(mTenantA, nil), "hof_01NOBODY", opslistener.ErrHandoffNotFound, ""},
		"another tenant's":       {operatorOf(mTenantA, nil), foreign, opslistener.ErrHandoffNotFound, ""},
		"SHADOW":                 {operatorOf(mTenantA, nil), shadow, opslistener.ErrHandoffShadow, ""},
	} {
		_, err := w.open(mTenantA, c.op, c.ref)
		if err == nil || c.is != nil && !errors.Is(err, c.is) || c.code != "" && modes.CodeOf(err) != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	w.wantRows("after the refusals", 0, 0)
}

// The kill switch stops writes to a target; a person can still take a matter over.
func TestTheKillSwitchDoesNotStopAnOpening(t *testing.T) { // REQ-EXE-008
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01KILL", "ASSISTED")
	w.killSwitch(mTenantA, true)
	if o, err := w.open(mTenantA, operatorOf(mTenantA, nil), ref); err != nil || !o.First {
		t.Fatalf("%+v %v", o, err)
	}
}

// EC-E16: when the Record refuses the event there is no opening and the one-time ID is not spent, so the same operator opens the handoff once the Record is back.
func TestAnOpeningTheRecordRefusedLeavesTheOneTimeIDUnspent(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01CRASH", "ASSISTED")
	op := operatorOf(mTenantA, nil)
	w.ids.fail = true
	if _, err := w.open(mTenantA, op, ref); err == nil {
		t.Fatal("opened with no event")
	}
	w.wantRows("after the failure", 0, 0)
	w.ids.fail = false
	if o, err := w.open(mTenantA, op, ref); err != nil || !o.First {
		t.Fatalf("%+v %v", o, err)
	}
	w.wantRows("after the retry", 1, 1)
}

func TestAnOpenerThatIsNotConfiguredOpensNothing(t *testing.T) {
	var none *handoffOpener
	for _, o := range []*handoffOpener{none, {}} {
		if _, err := o.Open(context.Background(), mTenantA, operatorOf(mTenantA, nil), "hof_01OPEN"); err == nil {
			t.Error("opened")
		}
	}
}

// A2138.2 for every action: an operator whose login is not a fresh three-part one (assurance SESSION) does not open a handoff, and the one-time ID is not spent.
func TestAnOperatorWhoseLoginIsNotFreshOpensNothingAndTheOneTimeIDIsNotSpent(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01FRSH", "ASSISTED")
	_, err := w.open(mTenantA, operatorOf(mTenantA, func(o *modes.Operator) { o.Assurance = modes.AssuranceSession }), ref)
	if modes.CodeOf(err) != modes.CodeStepUpRequired {
		t.Fatalf("%v, want %s", err, modes.CodeStepUpRequired)
	}
	w.wantRows("after a login that is not fresh", 0, 0)
}
