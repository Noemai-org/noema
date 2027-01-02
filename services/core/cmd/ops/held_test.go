package main

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-SEC-001, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-16; EC-E16): an operator's decision on a held action end to end behind the
// route: a real token verifier and the real store over a real PostgreSQL with every migration. The token is bound to the exact decision (the version shown, the words), is spent once and only with the decision,
// and a refused decision burns nothing. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/held/decidestore"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/held/heldstore"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const heldWords = "The identity source is back and I checked it myself."

type heldWorld struct {
	*openWorld
	trustRW map[string]*pgxpool.Pool
	decider *heldDecider
}

func newHeldWorld(t *testing.T) *heldWorld { return newHeldWorldWith(t, mPolicy) }

// newHeldWorldWith is the world of the open route (newOpenWorld) with the given step-up policy.
func newHeldWorldWith(t *testing.T, pol operator.Policy) *heldWorld {
	t.Helper()
	m := newModeWorld(t, pol)
	o := &openWorld{mWorld: m, trust: map[string]*pgxpool.Pool{}, ids: &failIDs{IDSource: ids.New(m.clk, nil)}}
	o.app = &chain.Appender{Clock: m.clk, IDs: o.ids, Signers: m.changer.store.Appender.Signers}
	w := &heldWorld{openWorld: o, trustRW: map[string]*pgxpool.Pool{}}
	dsn := o.admin.Config().ConnString()
	for _, id := range []string{mTenantA, mTenantB} {
		w.trustRW[id] = testpg.TenantLogin(t, o.admin, dsn, "trust_rw", id)
	}
	w.decider = &heldDecider{verifier: o.changer.verifier, logins: o.logins, store: &decidestore.Store{Appender: o.app, Clock: o.clk, ReasonMax: 200, Mask: redaction.New().MaskIdentifiers}, clock: o.clk, timeout: 5 * time.Second}
	return w
}

func (w *heldWorld) hold(tenant, suffix string, state held.State, mutate func(*held.Hold)) string {
	w.t.Helper()
	h := held.Hold{Ref: "hld_" + suffix, InvestigationID: "inv_" + suffix, CorrelationID: mCorr, DecisionID: "dec_" + suffix, IntentHash: "sha256:" + strings.Repeat("ab", 32), RequestedBy: "usr_requester",
		State: state, ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.", ActionText: "Change the delivery address",
		Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0", CreatedAt: w.clk.Now(), NotAfter: w.clk.Now().Add(24 * time.Hour)}
	if state == held.SentResultUnknown {
		h.Advice = held.AdviceDoNotResend
	}
	if mutate != nil {
		mutate(&h)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := w.trustRW[tenant].BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	v, err := (&heldstore.Store{}).Open(ctx, tx, tenant, h)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		w.t.Fatal(err)
	}
	return v
}

func heldHash(words string) string {
	s := sha256.Sum256([]byte(words))
	return "sha256:" + hex.EncodeToString(s[:])
}

func action(suffix, version, decision, words, observed string) operator.HeldAction {
	return operator.HeldAction{Ref: "inv_" + suffix, Version: version, Decision: decision, ReasonHash: heldHash(words), Observed: observed}
}

func (w *heldWorld) token(tenant string, a operator.HeldAction, mutate func(map[string]any)) string {
	w.t.Helper()
	h, err := operator.HeldActionHash(tenant, a)
	if err != nil {
		w.t.Fatal(err)
	}
	perm, _ := operator.HeldPermission(a.Decision)
	return w.mWorld.token(tenant, mReq(0, true, "ASSISTED"), func(c map[string]any) {
		c["action_hash"], c["permissions"] = h, []string{perm}
		if mutate != nil {
			mutate(c)
		}
	})
}

func (w *heldWorld) decide(tenant, tok string, a operator.HeldAction, words string) (opslistener.HeldDecided, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.decider.Decide(ctx, tenant, tok, opslistener.HeldDecision{Ref: a.Ref, Version: a.Version, Decision: a.Decision, Reason: words, Observed: a.Observed})
}

// wantHeldRows holds how many decisions, HOLD_DECISION_RECORDED events and spent tokens there are.
func (w *heldWorld) wantHeldRows(why string, decisions, spent int) {
	w.t.Helper()
	rows, events, tokens := w.count(`SELECT count(*) FROM held_decision`), w.count(`SELECT count(*) FROM record_event WHERE event_type = 'HOLD_DECISION_RECORDED'`), w.count(`SELECT count(*) FROM operator_token_spent`)
	if rows != decisions || events != decisions || tokens != spent {
		w.t.Errorf("%s: %d decisions, %d events, %d spent tokens; want %d, %d, %d", why, rows, events, tokens, decisions, decisions, spent)
	}
}

func TestAnOverrideIsTakenOnceByTheOperatorOfTheTokenAndNeverTwice(t *testing.T) {
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	a := action("one", v, "OVERRIDE", heldWords, "")
	tok := w.token(mTenantA, a, nil)
	got, err := w.decide(mTenantA, tok, a, heldWords)
	if err != nil || got.Decision != "OVERRIDE" || !got.FreshDecision || got.HoldRef != "hld_one" || !got.DecidedAt.Equal(mEpoch) {
		t.Fatalf("%+v %v", got, err)
	}
	w.wantHeldRows("after the first", 1, 1)
	var actor string
	if err := w.admin.QueryRow(context.Background(), `SELECT actor FROM record_event WHERE event_type = 'HOLD_DECISION_RECORDED'`).Scan(&actor); err != nil || actor != "operator:op_synthetic_1" {
		t.Errorf("the approver is %q (%v): the token's, never the body's", actor, err)
	}
	var terr *modes.Refusal
	if _, err := w.decide(mTenantA, tok, a, heldWords); !errors.As(err, &terr) || terr.Code != modes.CodeTokenReplayed { // a replayed token (AGENT-08: no retry without a new approval)
		t.Errorf("a replay: %v", err)
	}
	other := w.token(mTenantA, a, nil)
	if _, err := w.decide(mTenantA, other, a, heldWords); !errors.Is(err, held.ErrDecided) {
		t.Errorf("a second decision with a new token: %v", err)
	}
	w.wantHeldRows("after the replay and the second decision", 1, 1)
}

func TestATokenDecidesOnlyWhatItWasMintedFor(t *testing.T) { // INV-12; the exact-bound approval of O9
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	w.hold(mTenantB, "one", held.NotSent, nil)
	a := action("one", v, "OVERRIDE", heldWords, "")
	tok := w.token(mTenantA, a, nil)
	for name, f := range map[string]func() error{
		"another tenant's route": func() error { _, err := w.decide(mTenantB, tok, a, heldWords); return err },
		"other words":            func() error { _, err := w.decide(mTenantA, tok, a, "Other words entirely."); return err },
		"another decision": func() error {
			b := a
			b.Decision = "REFUSE"
			_, err := w.decide(mTenantA, tok, b, heldWords)
			return err
		},
		"another version": func() error {
			b := a
			b.Version = "h" + strings.Repeat("z", 64)
			_, err := w.decide(mTenantA, tok, b, heldWords)
			return err
		},
		"another action": func() error { b := a; b.Ref = "inv_other"; _, err := w.decide(mTenantA, tok, b, heldWords); return err },
	} {
		if err := f(); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("%s: %v, want ErrNotForThisRequest", name, err)
		}
	}
	w.wantHeldRows("after the mismatches", 0, 0)
}

func TestAnOverrideNeedsItsOwnPermissionAndAStepUpSignIn(t *testing.T) { // O9: only an operator holding the override permission; A2305: a fresh sign-in
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	a := action("one", v, "OVERRIDE", heldWords, "")
	var ref *modes.Refusal
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, func(c map[string]any) { c["permissions"] = []string{operator.PermissionHeldDecide} }), a, heldWords); !errors.As(err, &ref) || ref.Code != modes.CodeNotPermitted {
		t.Errorf("a refusal permission for an override: %v", err)
	}
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, func(c map[string]any) { c["permissions"] = []string{} }), a, heldWords); !errors.As(err, &ref) || ref.Code != modes.CodeNotPermitted {
		t.Errorf("no permission: %v", err)
	}
	old := func(c map[string]any) { c["auth_time"] = mEpoch.Add(-time.Hour).Unix() }
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, old), a, heldWords); !errors.As(err, &ref) || ref.Code != modes.CodeStepUpRequired {
		t.Errorf("a sign-in that is an hour old: %v", err)
	}
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, func(c map[string]any) { c["amr"] = []string{"pwd"} }), a, heldWords); !errors.As(err, &ref) || ref.Code != modes.CodeStepUpRequired {
		t.Errorf("a sign-in with no possession factor: %v", err)
	}
	w.wantHeldRows("after the refusals", 0, 0) // a refused decision does not burn its token
	card := "Card 4111 1111 1111 1111 checked"
	cv := w.hold(mTenantA, "card", held.NotSent, nil)
	ca := action("card", cv, "REFUSE", card, "")
	if _, err := w.decide(mTenantA, w.token(mTenantA, ca, nil), ca, card); err != nil { // O9: a run of digits is masked by the store, no longer refused; the token binds the words as typed
		t.Errorf("a run of digits: %v", err)
	}
	var stored string
	if err := w.admin.QueryRow(context.Background(), `SELECT reason FROM held_decision WHERE hold_ref = 'hld_card'`).Scan(&stored); err != nil || strings.Contains(stored, "4111 1111") || !strings.Contains(stored, "1111") {
		t.Errorf("the stored words are %q (%v): the typed digits must be masked to their last four", stored, err)
	}
}

func TestWithNoStepUpPolicyNoLoginIsStepUpSoNoWriteDecisionIsTaken(t *testing.T) { // A2305 values are the Founder's: unset refuses
	w := newHeldWorldWith(t, operator.Policy{})
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	a := action("one", v, "REFUSE", heldWords, "")
	var ref *modes.Refusal
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, nil), a, heldWords); !errors.As(err, &ref) || ref.Code != modes.CodeStepUpRequired {
		t.Errorf("a refusal with no policy: %v", err)
	}
	w.wantHeldRows("nothing taken", 0, 0)
}

func TestAnUnknownResultTakesARecheckAndARecordedOutcomeAndNeverAnOverride(t *testing.T) { // INV-07, INV-04
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.SentResultUnknown, nil)
	for _, d := range []string{"OVERRIDE", "REFUSE"} {
		a := action("one", v, d, heldWords, "")
		if _, err := w.decide(mTenantA, w.token(mTenantA, a, nil), a, heldWords); !errors.Is(err, held.ErrNotAllowed) {
			t.Errorf("%s of an unknown result: %v", d, err)
		}
	}
	w.wantHeldRows("after the refused", 0, 0)
	re := action("one", v, "RECHECK", "", "")
	if got, err := w.decide(mTenantA, w.token(mTenantA, re, func(c map[string]any) { c["auth_time"] = mEpoch.Add(-time.Hour).Unix() }), re, ""); err != nil || got.FreshDecision {
		t.Errorf("a re-check is read-only and needs no new sign-in: %+v %v", got, err)
	}
	out := action("one", v, "RECORD_OUTCOME", heldWords, "HAPPENED")
	if got, err := w.decide(mTenantA, w.token(mTenantA, out, nil), out, heldWords); err != nil || got.FreshDecision {
		t.Errorf("a recorded outcome: %+v %v", got, err)
	}
	if n := w.count(`SELECT count(*) FROM outcome_verdict`); n != 0 {
		t.Errorf("%d verdicts: a recorded outcome is the operator's word, never a verdict (INV-04)", n)
	}
}

func TestAStaleExpiredOwnOrProhibitedDecisionIsRefusedAndBurnsNoToken(t *testing.T) { // O4, O9
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	stale := action("one", "h"+strings.Repeat("a", 64), "REFUSE", heldWords, "")
	if _, err := w.decide(mTenantA, w.token(mTenantA, stale, nil), stale, heldWords); !errors.Is(err, held.ErrStale) {
		t.Errorf("stale: %v", err)
	}
	a := action("one", v, "REFUSE", heldWords, "")
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, func(c map[string]any) { c["sub"] = "usr_requester" }), a, heldWords); !errors.Is(err, held.ErrMakerChecker) {
		t.Errorf("the requester: %v", err)
	}
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, nil), a, "Card 4111 1111 1111 1111 checked"); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("words that are not the ones bound: %v", err)
	}
	p := w.hold(mTenantA, "two", held.NotSent, func(h *held.Hold) { h.OverrideDisabledReason = "This action is prohibited by policy." })
	po := action("two", p, "OVERRIDE", heldWords, "")
	if _, err := w.decide(mTenantA, w.token(mTenantA, po, nil), po, heldWords); !errors.Is(err, held.ErrOverrideNotOffered) {
		t.Errorf("a prohibition: %v", err)
	}
	w.clk.Advance(24*time.Hour + time.Second)
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, func(c map[string]any) {
		c["iat"], c["exp"], c["auth_time"] = w.clk.Now().Unix(), w.clk.Now().Add(5*time.Minute).Unix(), w.clk.Now().Add(-time.Minute).Unix()
	}), a, heldWords); !errors.Is(err, held.ErrExpired) {
		t.Errorf("expired: %v", err)
	}
	w.wantHeldRows("after the refusals", 0, 0)
}

func TestAnotherTenantsHoldIsNotFoundAndTheRecordComesFirst(t *testing.T) { // REQ-SEC-004; EC-E16
	w := newHeldWorld(t)
	v := w.hold(mTenantA, "one", held.NotSent, nil)
	a := action("one", v, "REFUSE", heldWords, "")
	if _, err := w.decide(mTenantB, w.token(mTenantB, a, nil), a, heldWords); !errors.Is(err, opslistener.ErrHeldNotFound) {
		t.Errorf("tenant B's operator on tenant A's action: %v", err)
	}
	w.ids.fail = true
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, nil), a, heldWords); err == nil {
		t.Fatal("a decision was taken with the Record refusing")
	}
	w.ids.fail = false
	w.wantHeldRows("the Record refused", 0, 0)
	if _, err := w.decide(mTenantA, w.token(mTenantA, a, nil), a, heldWords); err != nil {
		t.Errorf("the decision once the Record is back: %v", err)
	}
	w.wantHeldRows("once the Record is back", 1, 1)
}

func TestTheHeldRouteIsOnlyThereWithTheOperatorSettingsAndTheBound(t *testing.T) { // AGENT-16
	none := Env{Getenv: func(string) string { return "" }}
	if r, n, err := heldRouteOf(none, nil, settings{}, nil, nil); r != nil || n != 0 || err != nil {
		t.Errorf("no operator settings and no bound: %v %d %v", r, n, err)
	}
	withBound := Env{Getenv: func(k string) string {
		if k == EnvHeldReasonMax {
			return "200"
		}
		return ""
	}}
	if r, n, err := heldRouteOf(withBound, nil, settings{}, nil, nil); r != nil || n != 0 || err != nil {
		t.Errorf("a bound and no operator settings: %v %d %v", r, n, err)
	}
	for _, bad := range []string{"0", "-1", "abc", "07", "1000000", "2.5", " 5"} {
		env := Env{Getenv: func(k string) string {
			if k == EnvHeldReasonMax {
				return bad
			}
			return ""
		}}
		if _, _, err := heldRouteOf(env, nil, settings{}, nil, nil); err == nil {
			t.Errorf("the bound %q was accepted", bad)
		}
	}
}

// R27 (the Founder's configuration decision of 2 Jan 2027): a fresh sign-in is checked at the operation and is bound to that one action. One sign-in's token decides the one hold it was minted for, once; it cannot
// authorise a second hold, whether the second is another action of the tenant or the same decision asked for again.
func TestOneFreshSignInCannotAuthoriseTwoActions(t *testing.T) {
	w := newHeldWorld(t)
	v1 := w.hold(mTenantA, "one", held.NotSent, nil)
	v2 := w.hold(mTenantA, "two", held.NotSent, nil)
	a1, a2 := action("one", v1, "OVERRIDE", heldWords, ""), action("two", v2, "OVERRIDE", heldWords, "")
	tok := w.token(mTenantA, a1, nil) // one sign-in, minted for the first action
	if _, err := w.decide(mTenantA, tok, a2, heldWords); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("the second action with the first action's sign-in: %v, want ErrNotForThisRequest", err)
	}
	w.wantHeldRows("the second action was refused and the token is not burned", 0, 0)
	if _, err := w.decide(mTenantA, tok, a1, heldWords); err != nil {
		t.Fatalf("the first action: %v", err)
	}
	var replay *modes.Refusal
	if _, err := w.decide(mTenantA, tok, a1, heldWords); !errors.As(err, &replay) || replay.Code != modes.CodeTokenReplayed {
		t.Errorf("the same sign-in again: %v, want TOKEN_REPLAYED", err)
	}
	if _, err := w.decide(mTenantA, tok, a2, heldWords); err == nil {
		t.Error("the spent sign-in authorised the second action")
	}
	w.wantHeldRows("one decision only", 1, 1)
}
