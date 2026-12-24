package main

// EXE-18 (REQ-TRU-010, REQ-SEC-001, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17; A1891, A2021): opening a handoff end to end behind the route: a real token verifier and the real store over a real PostgreSQL with
// every migration. All data is SYNTHETIC.

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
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
	w.opener = &handoffOpener{verifier: m.changer.verifier, logins: m.logins, app: w.app, clock: m.clk, timeout: 5 * time.Second}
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

func (w *openWorld) openToken(tenant, ref string, mutate func(map[string]any)) string {
	w.t.Helper()
	h, err := operator.OpenActionHash(tenant, ref)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.token(tenant, mReq(0, true, "ASSISTED"), func(c map[string]any) {
		c["action_hash"], c["permissions"] = h, []string{"handoff.open"}
		if mutate != nil {
			mutate(c)
		}
	})
}

func (w *openWorld) open(tenant, tok, ref string) (opslistener.HandoffOpening, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.opener.Open(ctx, tenant, tok, ref)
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
	first, err := w.open(mTenantA, w.openToken(mTenantA, ref, nil), ref)
	if err != nil || !first.First || first.HandoffRef != ref || first.OpenedBy != "operator:op_synthetic_1" || !first.OpenedAt.Equal(mEpoch) {
		t.Fatalf("%+v %v", first, err)
	}
	w.wantRows("after the first", 1, 1)
	w.clk.Advance(time.Minute)
	again, err := w.open(mTenantA, w.openToken(mTenantA, ref, func(c map[string]any) { c["sub"] = "op_synthetic_2" }), ref)
	first.First = false
	if err != nil || again != first {
		t.Fatalf("the second opening: %+v %v, want the first's facts %+v", again, err, first)
	}
	w.wantRows("after the second", 1, 2)
}

// A1891, REQ-TRU-017 (SR's finding on noema#1699): a handoff whose decision names no live mode is not opened, and the token stays usable.
func TestOnlyAHandoffOfALiveModeIsOpenedByAnOperator(t *testing.T) {
	w := newOpenWorld(t)
	for suffix, mode := range map[string]string{"01EMPTY": "", "01OFF": "OFF", "01READ": "READ", "01WORD": "LIVE"} {
		ref := w.handoff(mTenantA, suffix, mode)
		if _, err := w.open(mTenantA, w.openToken(mTenantA, ref, nil), ref); err == nil || errors.Is(err, opslistener.ErrHandoffShadow) || errors.Is(err, opslistener.ErrHandoffNotFound) {
			t.Errorf("mode %q: %v; want refused for its mode", mode, err)
		}
	}
	w.wantRows("after every refusal", 0, 0)
}

// Two operators at once, each with a token of their own: one HANDOFF_OPENED, and both read the same facts.
func TestTwoOperatorsAtOnceOpenAHandoffOnce(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01RACE", "GOVERNED")
	var wg sync.WaitGroup
	got, errs := make([]opslistener.HandoffOpening, 2), make([]error, 2)
	for i, sub := range []string{"op_synthetic_1", "op_synthetic_2"} {
		tok := w.openToken(mTenantA, ref, func(c map[string]any) { c["sub"] = sub })
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			got[i], errs[i] = w.opener.Open(ctx, mTenantA, tok, ref)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || got[0].First == got[1].First || got[0].OpenedBy != got[1].OpenedBy || !got[0].OpenedAt.Equal(got[1].OpenedAt) {
		t.Fatalf("%+v %v", got, errs)
	}
	w.wantRows("after the race", 1, 2)
}

func TestAReplayedOpenTokenIsRefused(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01REPLAY", "ASSISTED")
	tok := w.openToken(mTenantA, ref, nil)
	if _, err := w.open(mTenantA, tok, ref); err != nil {
		t.Fatal(err)
	}
	_, err := w.open(mTenantA, tok, ref)
	refusedWith(t, err, modes.CodeTokenReplayed)
	w.wantRows("after the replay", 1, 1)
}

// A refusal writes nothing, not even the use of the token, and a reference of another tenant is answered as one that does not exist.
func TestWhatIsNotOpenedWritesNothing(t *testing.T) {
	w := newOpenWorld(t)
	ref, shadow, foreign := w.handoff(mTenantA, "01MINE", "ASSISTED"), w.handoff(mTenantA, "01SHADOW", "SHADOW"), w.handoff(mTenantB, "01THEIRS", "ASSISTED")
	perms := func(p ...string) func(map[string]any) { return func(c map[string]any) { c["permissions"] = p } }
	modeTok := w.token(mTenantA, mReq(0, true, "ASSISTED"), perms("handoff.open"))
	for name, c := range map[string]struct {
		tenant, tok, ref string
		is               error
		code             modes.Code
	}{
		"no permission":           {mTenantA, w.openToken(mTenantA, ref, perms()), ref, nil, modes.CodeNotPermitted},
		"another permission":      {mTenantA, w.openToken(mTenantA, ref, perms("mode.change", "approve")), ref, nil, modes.CodeNotPermitted},
		"a look-alike":            {mTenantA, w.openToken(mTenantA, ref, perms("handoff.open ")), ref, nil, modes.CodeNotPermitted},
		"another tenant's token":  {mTenantA, w.openToken(mTenantB, ref, nil), ref, operator.ErrNotForThisRequest, ""},
		"a token to change modes": {mTenantA, modeTok, ref, operator.ErrNotForThisRequest, ""},
		"an approver's token":     {mTenantA, w.openToken(mTenantA, ref, func(c map[string]any) { c["aud"] = "approver" }), ref, operator.ErrInvalid, ""},
		"no such handoff":         {mTenantA, w.openToken(mTenantA, "hof_01NOBODY", nil), "hof_01NOBODY", opslistener.ErrHandoffNotFound, ""},
		"another tenant's":        {mTenantA, w.openToken(mTenantA, foreign, nil), foreign, opslistener.ErrHandoffNotFound, ""},
		"SHADOW":                  {mTenantA, w.openToken(mTenantA, shadow, nil), shadow, opslistener.ErrHandoffShadow, ""},
	} {
		_, err := w.open(c.tenant, c.tok, c.ref)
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
	if o, err := w.open(mTenantA, w.openToken(mTenantA, ref, nil), ref); err != nil || !o.First {
		t.Fatalf("%+v %v", o, err)
	}
}

// EC-E16: when the Record refuses the event there is no opening and the token is not used, so the same token opens the handoff once the Record is back.
func TestAnOpeningTheRecordRefusedLeavesTheTokenUsable(t *testing.T) {
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01CRASH", "ASSISTED")
	tok := w.openToken(mTenantA, ref, nil)
	w.ids.fail = true
	if _, err := w.open(mTenantA, tok, ref); err == nil {
		t.Fatal("opened with no event")
	}
	w.wantRows("after the failure", 0, 0)
	w.ids.fail = false
	if o, err := w.open(mTenantA, tok, ref); err != nil || !o.First {
		t.Fatalf("%+v %v", o, err)
	}
	w.wantRows("after the retry", 1, 1)
}

func (w *openWorld) verifierAt(at time.Time) *operator.Verifier {
	w.t.Helper()
	v, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{mKid: &w.key.PublicKey}, Issuer: mIssuer, MaxLifetime: 10 * time.Minute, Skew: 30 * time.Second, Policy: mPolicy, Clock: clock.NewManual(at)})
	if err != nil {
		w.t.Fatal(err)
	}
	return v
}

// A clock that jumps ahead ends the token; one that jumps back makes it not issued yet. Neither opens anything.
func TestAClockJumpNeverStretchesAnOpenToken(t *testing.T) { // INV-21
	w := newOpenWorld(t)
	ref := w.handoff(mTenantA, "01CLOCK", "ASSISTED")
	for name, at := range map[string]time.Time{"ahead": mEpoch.Add(time.Hour), "back": mEpoch.Add(-time.Hour)} {
		ver := w.verifierAt(at)
		o := *w.opener
		o.verifier = ver
		if _, err := o.Open(context.Background(), mTenantA, w.openToken(mTenantA, ref, nil), ref); !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	w.wantRows("after the jumps", 0, 0)
}

// REQ-TRU-010, AGENT-16: with the operator settings the process serves the route; without them there is none.
func TestBuildServesTheOpenRouteWithTheOperatorSettingsAndNoRouteWithout(t *testing.T) {
	for with, want := range map[bool]int{true: http.StatusUnauthorized, false: http.StatusNotFound} {
		env := realEnv(writeBuildEnv(t, with))
		s, err := loadSettings(env)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		l, closePools, err := build(ctx, env, clock.NewManual(mEpoch), s)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		l.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/ten_aa/handoffs/hof_01OPEN/open", strings.NewReader("")))
		closePools()
		if rec.Code != want {
			t.Errorf("operator settings %v: %d, want %d", with, rec.Code, want)
		}
	}
}

func TestAnOpenerThatIsNotConfiguredOpensNothing(t *testing.T) {
	var none *handoffOpener
	for _, o := range []*handoffOpener{none, {}} {
		if _, err := o.Open(context.Background(), mTenantA, "a.b.c", "hof_01OPEN"); err == nil {
			t.Error("opened")
		}
	}
}
