package actions_test

// UI-08 slice 2 (REQ-TRU-017, REQ-SEC-001, REQ-EXE-008; INV-12, INV-16; A2021, A2022, A2023, A1905): one action at a time per session. It is started (checked by the same core check that will decide it), the
// person signs in at the enterprise's identity provider for THAT exact action (the nonce is the action's hash), the callback keeps the person's token for one confirmation, and the confirmation sends it to
// the ops process once. A replay, another session, another person, an expired or stale sign-in and a crash at each step end with nothing sent twice. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

const tenant = "ten_bench1"

var t0 = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

type fakeSignIn struct {
	mu      sync.Mutex
	begun   []begun
	next    int
	done    oidc.Completed
	err     error
	spent   map[string]bool
	beginEr error
}

type begun struct {
	id, hash string
	fresh    bool
	binding  *oidc.ApprovalBinding // set for an approver's answer
}

func (f *fakeSignIn) BeginApproval(hash string, b oidc.ApprovalBinding) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.beginEr != nil {
		return "", "", f.beginEr
	}
	f.next++
	id := "act_" + strings.Repeat(string(rune('a'+f.next)), 20)
	f.begun = append(f.begun, begun{id, hash, true, &b})
	return id, "https://idp.example.invalid/authorize?nonce=" + hash, nil
}

func (f *fakeSignIn) BeginAction(hash string, fresh bool) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.beginEr != nil {
		return "", "", f.beginEr
	}
	f.next++
	id := "act_" + strings.Repeat(string(rune('a'+f.next)), 20)
	f.begun = append(f.begun, begun{id, hash, fresh, nil})
	return id, "https://idp.example.invalid/authorize?nonce=" + hash, nil
}

func (f *fakeSignIn) CompleteAction(_ context.Context, id, state, code string) (oidc.Completed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.spent == nil {
		f.spent = map[string]bool{}
	}
	if f.spent[id] || state != "state" || code != "code" {
		f.spent[id] = true
		return oidc.Completed{}, oidc.ErrRefused
	}
	f.spent[id] = true
	return f.done, f.err
}

type fakeOps struct {
	mu       sync.Mutex
	preview  opsview.ModePreview
	pErr     error
	modeCall []modeCall
	brakeCal []brakeCall
	mode     opsclient.ModeAnswer
	brake    opsclient.BrakeAnswer
	handoff  opsclient.HandoffAnswer
	openCall []openCall
	heldCall []heldCall
	held     opsclient.HeldAnswer
	err      error
	slow     chan struct{}
}

type modeCall struct {
	token string
	req   contracts.ModeChangeRequestV1
}
type openCall struct{ token, ref string }
type heldCall struct {
	token string
	req   opsclient.HeldRequest
}

type brakeCall struct {
	token, kind, scope, key string
}

func (f *fakeOps) Preview(_ context.Context, r contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.preview, f.pErr
}
func (f *fakeOps) Facts(context.Context) (opsview.FactsAnswer, error) {
	return opsview.FactsAnswer{}, nil
}
func (f *fakeOps) ModeChange(_ context.Context, tok string, r contracts.ModeChangeRequestV1) (opsclient.ModeAnswer, error) {
	if f.slow != nil {
		<-f.slow
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.modeCall = append(f.modeCall, modeCall{tok, r})
	return f.mode, f.err
}
func (f *fakeOps) Brake(_ context.Context, tok string, k operatoraction.Kind, sk, key string) (opsclient.BrakeAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.brakeCal = append(f.brakeCal, brakeCall{tok, string(k), sk, key})
	return f.brake, f.err
}

func (f *fakeOps) OpenHandoff(_ context.Context, tok, ref string) (opsclient.HandoffAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openCall = append(f.openCall, openCall{tok, ref})
	return f.handoff, f.err
}

func (f *fakeOps) HeldDecide(_ context.Context, tok string, r opsclient.HeldRequest) (opsclient.HeldAnswer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heldCall = append(f.heldCall, heldCall{tok, r})
	return f.held, f.err
}

type world struct {
	clk *clock.Manual
	si  *fakeSignIn
	ops *fakeOps
	m   *actions.Manager
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clk := clock.NewManual(t0)
	w := &world{clk: clk, si: &fakeSignIn{}, ops: &fakeOps{}}
	w.si.done = oidc.Completed{Token: "iii.ddd.ttt", OperatorToken: "aaa.bbb.ccc", Approval: "app.rov.al", Session: "ses.sio.nok", Identity: oidc.Identity{Subject: "usr_opsone", AuthTime: t0.Add(-10 * time.Second), AMR: []string{"pwd", "hwk"}}}
	w.ops.preview = opsview.ModePreview{Seen: 3, Before: "SHADOW", BeforeEffective: "SHADOW", Change: "RAISE", After: "ASSISTED", AfterEffective: "ASSISTED", CappedBy: []string{}, FreshLoginRequired: true}
	w.ops.mode = opsclient.ModeAnswer{Applied: true, Version: 4, Change: "RAISE", EffectiveMode: "ASSISTED", CappedBy: []string{}}
	w.ops.brake = opsclient.BrakeAnswer{Applied: true}
	m, err := actions.New(actions.Config{Clock: clk, SignIn: w.si, Ops: w.ops, TenantID: tenant, Pending: 5 * time.Minute, FreshAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}, MaxPending: 3})
	if err != nil {
		t.Fatal(err)
	}
	w.m = m
	return w
}

func raise() actions.Start {
	return actions.Start{Kind: operatoraction.ModeChange, CapabilityID: "tst.cap.example_write", Mode: "ASSISTED"}
}

func TestAnActionIsBoundToItsHashAndTheSignInAsksForAFreshLoginOnlyWhereTheActionNeedsOne(t *testing.T) { // A2021, A1905
	for name, c := range map[string]struct {
		in    actions.Start
		fresh bool
		prep  func(*fakeOps)
	}{
		"raise":   {raise(), true, nil},
		"lower":   {actions.Start{Kind: operatoraction.ModeChange, CapabilityID: "tst.cap.example_write", Mode: "OFF"}, false, func(o *fakeOps) { o.preview.Change, o.preview.FreshLoginRequired = "LOWER", false }},
		"stop":    {actions.Start{Kind: operatoraction.BrakeEngage, ScopeKind: "tenant"}, false, nil},
		"release": {actions.Start{Kind: operatoraction.BrakeClear, ScopeKind: "tenant"}, true, nil},
	} {
		w := newWorld(t)
		if c.prep != nil {
			c.prep(w.ops)
		}
		s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", c.in)
		if err != nil || s.RefusedCode != "" || s.CookieValue == "" || s.RedirectTo == "" || s.Fresh != c.fresh {
			t.Fatalf("%s: %+v %v", name, s, err)
		}
		if len(w.si.begun) != 1 || w.si.begun[0].fresh != c.fresh || !strings.HasPrefix(w.si.begun[0].hash, "sha256:") || w.si.begun[0].id != s.CookieValue {
			t.Fatalf("%s: the sign-in began %+v", name, w.si.begun)
		}
	}
}

func TestTheHashTheSignInCarriesIsTheHashOfTheActionThatIsSent(t *testing.T) { // A2021: nothing but this exact action can ride this token
	w := newWorld(t)
	s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	out, err := w.m.Confirm(t.Context(), "sess1")
	if err != nil || out.Kind != operatoraction.ModeChange || out.Mode == nil || !out.Mode.Applied {
		t.Fatalf("%+v %v", out, err)
	}
	got := w.ops.modeCall
	if len(got) != 1 || got[0].token != "aaa.bbb.ccc" || got[0].req.ExpectedVersion != 3 || got[0].req.WriteMode != "ASSISTED" || !got[0].req.ReadEnabled || string(got[0].req.CapabilityId) != "tst.cap.example_write" {
		t.Fatalf("sent %+v", got)
	}
	a, err := operatoraction.New(operatoraction.ModeChange, tenant, "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "ASSISTED", "", ""))
	if err != nil || a.Hash() != w.si.begun[0].hash {
		t.Fatalf("the nonce the provider was given (%s) is not the hash of what was sent (%v %v)", w.si.begun[0].hash, a.Hash(), err)
	}
}

func TestAnActionTheCoreWouldRefuseIsRefusedBeforeAnySignInIsAsked(t *testing.T) { // A2025
	w := newWorld(t)
	w.ops.preview = opsview.ModePreview{Seen: 3, Change: "RAISE", FreshLoginRequired: true, CappedBy: []string{}, Refusal: &opsview.Refusal{Code: "KILL_SWITCH_ON"}}
	s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if err != nil || s.RefusedCode != "KILL_SWITCH_ON" || s.RedirectTo != "" || len(w.si.begun) != 0 {
		t.Fatalf("%+v %v begun %d", s, err, len(w.si.begun))
	}
	w.ops.pErr = opsclient.ErrUnavailable
	if s, err = w.m.Start(t.Context(), "usr_opsone", "sess1", raise()); err != nil || s.RefusedCode != "UNAVAILABLE" || len(w.si.begun) != 0 {
		t.Fatalf("ops unreachable: %+v %v", s, err)
	}
	for name, in := range map[string]actions.Start{
		"unknown mode":   {Kind: operatoraction.ModeChange, CapabilityID: "tst.cap.example_write", Mode: "TURBO"},
		"bad capability": {Kind: operatoraction.ModeChange, CapabilityID: "NOT A CAP", Mode: "OFF"},
		"unknown kind":   {Kind: "handoff.open"},
		"bad scope":      {Kind: operatoraction.BrakeEngage, ScopeKind: "galaxy"},
	} {
		if _, err := w.m.Start(t.Context(), "usr_opsone", "sess1", in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAReplayedCallbackAndAnotherSessionGetNothing(t *testing.T) { // A2021 replay, INV-12
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err == nil {
		t.Fatal("a replayed callback was accepted")
	}
	if _, err := w.m.Confirm(t.Context(), "sess2"); !errors.Is(err, actions.ErrNoAction) {
		t.Fatalf("another session confirmed: %v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); err != nil {
		t.Fatalf("the owner's own action was lost to another session's try: %v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) {
		t.Fatalf("a second confirmation: %v", err)
	}
	if len(w.ops.modeCall) != 1 {
		t.Fatalf("%d sends for one action", len(w.ops.modeCall))
	}
}

func TestACallbackForAnotherPersonOrWithAWrongStateEndsTheActionAndSendsNothing(t *testing.T) { // INV-12: the token must be the session's own person's
	for name, c := range map[string]struct{ state, code, subject string }{
		"another person": {"state", "code", "usr_other1"},
		"wrong state":    {"nope", "code", "usr_opsone"},
		"wrong code":     {"state", "nope", "usr_opsone"},
	} {
		w := newWorld(t)
		w.si.done.Identity.Subject = c.subject
		s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
		if _, err := w.m.Callback(t.Context(), s.CookieValue, c.state, c.code); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.modeCall) != 0 {
			t.Errorf("%s: confirm %v, sends %d", name, err, len(w.ops.modeCall))
		}
	}
}

func TestAFreshActionWithAStaleSignedLoginIsStoppedHereAndNothingIsSent(t *testing.T) { // A2021: only the signed login time counts
	for name, c := range map[string]struct {
		auth time.Duration
		ok   bool
	}{"just now": {-time.Second, true}, "exactly the age": {-5 * time.Minute, true}, "a second over": {-5*time.Minute - time.Second, false}, "an hour": {-time.Hour, false}, "in the future": {time.Minute, false}} {
		w := newWorld(t)
		w.si.done.Identity.AuthTime = t0.Add(c.auth)
		s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
		_, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code")
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, actions.ErrNotFresh)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	w := newWorld(t) // a stop needs no fresh login: an old login is fine
	w.si.done.Identity.AuthTime = t0.Add(-time.Hour)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", actions.Start{Kind: operatoraction.BrakeEngage, ScopeKind: "tenant"})
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatalf("a stop with an old login: %v", err)
	}
}

func TestAnActionExpiresAndAClockThatJumpsBackKillsIt(t *testing.T) { // INV-21
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	w.clk.Advance(5*time.Minute + time.Second)
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err == nil {
		t.Fatal("an expired sign-in was accepted")
	}
	w = newWorld(t)
	s, _ = w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(5*time.Minute + time.Second) // ready, then left to wait
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.modeCall) != 0 {
		t.Fatalf("a confirmation that waited too long: %v, sends %d", err, len(w.ops.modeCall))
	}
}

func TestNothingIsSentTwiceWhateverHappensToTheFirstTry(t *testing.T) { // A2021, crash at the send
	w := newWorld(t)
	w.ops.err = opsclient.ErrUnavailable
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNotConfirmed) {
		t.Fatalf("an unreachable ops: %v", err)
	}
	w.ops.err = nil
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.modeCall) != 1 {
		t.Fatalf("the second try: %v, sends %d: the first try may have made the change, so the same sign-in is never sent again", err, len(w.ops.modeCall))
	}
}

func TestTwoConfirmationsAtOnceSendOnce(t *testing.T) { // concurrency
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ok := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := w.m.Confirm(t.Context(), "sess1")
			ok <- err == nil
		}()
	}
	wg.Wait()
	close(ok)
	n := 0
	for o := range ok {
		if o {
			n++
		}
	}
	if n != 1 || len(w.ops.modeCall) != 1 {
		t.Fatalf("%d confirmations succeeded and %d were sent", n, len(w.ops.modeCall))
	}
}

func TestAStopAndAReleaseGoToTheBrakeRouteWithTheirScope(t *testing.T) { // A2023
	for name, in := range map[string]actions.Start{
		"stop":       {Kind: operatoraction.BrakeEngage, ScopeKind: "tenant"},
		"release":    {Kind: operatoraction.BrakeClear, ScopeKind: "tenant"},
		"stop scope": {Kind: operatoraction.BrakeEngage, ScopeKind: "capability", ScopeKey: "tst.cap.example_write"},
	} {
		w := newWorld(t)
		s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out, err := w.m.Confirm(t.Context(), "sess1")
		if err != nil || out.Brake == nil || !out.Brake.Applied || out.Kind != in.Kind {
			t.Fatalf("%s: %+v %v", name, out, err)
		}
		if got := w.ops.brakeCal; len(got) != 1 || got[0].kind != string(in.Kind) || got[0].scope != in.ScopeKind || got[0].key != in.ScopeKey || got[0].token != wantToken(in.Kind) {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}

func TestOneActionPerSessionAndTheNewestWinsAndThePendingAreBounded(t *testing.T) { // bounded memory
	w := newWorld(t)
	first, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	second, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", actions.Start{Kind: operatoraction.BrakeEngage, ScopeKind: "tenant"})
	if _, err := w.m.Callback(t.Context(), first.CookieValue, "state", "code"); err == nil {
		t.Fatal("the older action of a session was accepted after a newer was started")
	}
	if _, err := w.m.Callback(t.Context(), second.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		_, _ = w.m.Start(t.Context(), "usr_opsone", "sess"+string(rune('A'+i)), raise())
	}
	if n := w.m.Len(); n > 3 {
		t.Fatalf("%d pending actions, the bound is 3", n)
	}
}

func TestNoErrorNamesATokenAnIDOrAPerson(t *testing.T) { // AGENT-13
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
	w.si.done.Identity.Subject = "usr_other1"
	_, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code")
	for _, leak := range []string{"aaa.bbb.ccc", "ota_", "usr_other1", "usr_opsone", "sha256:"} {
		if err != nil && strings.Contains(err.Error(), leak) {
			t.Errorf("the error names %q: %v", leak, err)
		}
	}
}

// UI-08 slice 3 (EXE-18; A1891, A2021, A2024): opening one handoff is one more kind of the same mechanism: a standard sign-in token whose nonce is the hash of the exact action, which names the
// handoff and carries a one-time ID, sent once to the ops process, which spends the ID in the transaction that opens the handoff.
func openIt() actions.Start {
	return actions.Start{Kind: operatoraction.HandoffOpen, HandoffRef: "hof_01A"}
}

func TestOpeningAHandoffIsBoundToItsHashAndAsksForAFreshThreePartLogin(t *testing.T) {
	w := newWorld(t)
	s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", openIt())
	if err != nil || s.RefusedCode != "" || !s.Fresh || s.CookieValue == "" || len(w.si.begun) != 1 || !w.si.begun[0].fresh {
		t.Fatalf("%+v %v %+v", s, err, w.si.begun)
	}
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	w.ops.handoff = opsclient.HandoffAnswer{Opened: true, Ref: "hof_01A", By: "operator:usr_opsone", At: t0, First: true}
	out, err := w.m.Confirm(t.Context(), "sess1")
	if err != nil || out.Kind != operatoraction.HandoffOpen || out.Handoff == nil || !out.Handoff.Opened || out.Mode != nil || out.Brake != nil {
		t.Fatalf("%+v %v", out, err)
	}
	if len(w.ops.openCall) != 1 || w.ops.openCall[0].token != "aaa.bbb.ccc" || w.ops.openCall[0].ref != "hof_01A" {
		t.Fatalf("sent %+v", w.ops.openCall)
	}
	a, err := operatoraction.New(operatoraction.HandoffOpen, tenant, "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.HandoffOpenParams("hof_01A"))
	if err != nil || a.Hash() != w.si.begun[0].hash {
		t.Fatalf("the nonce the provider was given (%s) is not the hash of what was sent (%v %v)", w.si.begun[0].hash, a.Hash(), err)
	}
	// the hash names the tenant and the handoff (trust/operator.OpenActionHash): another handoff or another tenant is another hash; the console's own handle on the action is in no hash
	for name, other := range map[string]func() (operatoraction.Action, error){
		"another handoff": func() (operatoraction.Action, error) {
			return operatoraction.New(operatoraction.HandoffOpen, tenant, "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.HandoffOpenParams("hof_01B"))
		},
		"another tenant": func() (operatoraction.Action, error) {
			return operatoraction.New(operatoraction.HandoffOpen, "ten_other", "ota_AAAAAAAAAAAAAAAAAAAAAA", operatoraction.HandoffOpenParams("hof_01A"))
		},
	} {
		if b, err := other(); err != nil || b.Hash() == a.Hash() {
			t.Errorf("%s has the same hash", name)
		}
	}
	if same, err := operatoraction.New(operatoraction.HandoffOpen, tenant, "ota_BBBBBBBBBBBBBBBBBBBBBB", operatoraction.HandoffOpenParams("hof_01A")); err != nil || same.Hash() != a.Hash() {
		t.Errorf("the console's handle on the action changed the hash the token is bound to")
	}
}

func TestAHandoffOpeningIsSentOnceAndAReplayedConfirmationSendsNothing(t *testing.T) {
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", openIt())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	w.ops.handoff = opsclient.HandoffAnswer{Opened: true, Ref: "hof_01A", By: "operator:usr_opsone", At: t0, First: true}
	if _, err := w.m.Confirm(t.Context(), "sess1"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) {
		t.Errorf("a second confirmation: %v", err)
	}
	if len(w.ops.openCall) != 1 {
		t.Errorf("the ops process was asked %d times", len(w.ops.openCall))
	}
}

func TestAHandoffOpeningThatCannotBeConfirmedIsNeverResent(t *testing.T) {
	w := newWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", openIt())
	_, _ = w.m.Callback(t.Context(), s.CookieValue, "state", "code")
	w.ops.err = opsclient.ErrUnavailable
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNotConfirmed) {
		t.Fatalf("%v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.openCall) != 1 {
		t.Errorf("resent: %v, %d calls", err, len(w.ops.openCall))
	}
}

func TestAnotherPersonsSignInCannotOpenAHandoff(t *testing.T) {
	w := newWorld(t)
	w.si.done.Identity.Subject = "usr_other"
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", openIt())
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) {
		t.Fatalf("%v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.openCall) != 0 {
		t.Errorf("%v, %d calls", err, len(w.ops.openCall))
	}
}

func TestAFreshActionNeedsTheFactorsThePolicyNamesAndAStopDoesNot(t *testing.T) { // A2138.2: no amr, a wrong one, or no possession factor is not a fresh sign-in
	for name, c := range map[string]struct {
		amr []string
		ok  bool
	}{"both": {[]string{"pwd", "hwk"}, true}, "possession alone": {[]string{"hwk"}, true}, "no amr": {nil, false}, "password only": {[]string{"pwd"}, false}, "a factor not allowed": {[]string{"hwk", "sms"}, false}, "empty": {[]string{}, false}} {
		w := newWorld(t)
		w.si.done.Identity.AMR = c.amr
		s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", raise())
		_, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code")
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, actions.ErrNotFresh)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	w := newWorld(t)
	w.si.done.Identity.AMR = nil
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", actions.Start{Kind: operatoraction.BrakeEngage, ScopeKind: "tenant"})
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatalf("a stop needs no fresh login: %v", err)
	}
}

func TestTheManagerRefusesToBeBuiltWithoutTheFactorPolicy(t *testing.T) {
	w := newWorld(t)
	for name, c := range map[string]actions.Config{
		"none":          {Clock: w.clk, SignIn: w.si, Ops: w.ops, TenantID: tenant, Pending: time.Minute, FreshAge: time.Minute, MaxPending: 1},
		"no possession": {Clock: w.clk, SignIn: w.si, Ops: w.ops, TenantID: tenant, Pending: time.Minute, FreshAge: time.Minute, MaxPending: 1, AllowedAMR: []string{"pwd"}},
		"outside":       {Clock: w.clk, SignIn: w.si, Ops: w.ops, TenantID: tenant, Pending: time.Minute, FreshAge: time.Minute, MaxPending: 1, AllowedAMR: []string{"pwd"}, PossessionAMR: []string{"hwk"}},
	} {
		if _, err := actions.New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAnOpeningWithAStaleLoginNoAmrOrAWrongFactorIsStoppedHereAndNothingIsSent(t *testing.T) { // A2138.2 for every action
	for name, c := range map[string]struct {
		auth time.Duration
		amr  []string
		ok   bool
	}{"fresh, both": {-time.Second, []string{"pwd", "hwk"}, true}, "stale": {-time.Hour, []string{"pwd", "hwk"}, false}, "no amr": {-time.Second, nil, false}, "a wrong factor": {-time.Second, []string{"hwk", "sms"}, false}, "no possession factor": {-time.Second, []string{"pwd"}, false}} {
		w := newWorld(t)
		w.si.done.Identity.AuthTime, w.si.done.Identity.AMR = t0.Add(c.auth), c.amr
		s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", openIt())
		_, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code")
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, actions.ErrNotFresh)) {
			t.Errorf("%s: %v", name, err)
		}
		if !c.ok && len(w.ops.openCall) != 0 {
			t.Errorf("%s: sent to the control plane", name)
		}
	}
}

// UI-08 slice 4 (REQ-TRU-009, REQ-SEC-001; INV-12, INV-25; A1905, A2022): an approver's answer rides the same mechanism as every other action: a fresh three-part sign-in whose nonce is the hash of THIS
// request, THIS answer and THIS packet, the person's own token, one confirmation, never sent twice. What receives it is the core's confirmation route (the Core), not the ops process.
type fakeCore struct {
	mu    sync.Mutex
	calls []coreCall
	ans   coreclient.Answer
	err   error
}

type coreCall struct{ session, token, request, response string }

func (f *fakeCore) Answer(_ context.Context, sess, tok, req, resp string) (coreclient.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, coreCall{sess, tok, req, resp})
	return f.ans, f.err
}

const (
	packetHash  = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bindingHash = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func answerIt(resp string) actions.Start {
	return actions.Start{Kind: operatoraction.ApprovalAnswer, RequestID: "cfr_01A", Response: resp, PacketHash: packetHash, BindingHash: bindingHash, DecisionID: "dec_01A"}
}

func withCore(t *testing.T, w *world, core *fakeCore) *actions.Manager {
	t.Helper()
	m, err := actions.New(actions.Config{Clock: w.clk, SignIn: w.si, Ops: w.ops, Core: core, TenantID: tenant, Pending: 5 * time.Minute, FreshAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}, MaxPending: 3})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAnAnswerIsBoundToItsHashAndAsksForAFreshLoginAndGoesToTheCoreOnce(t *testing.T) {
	w := newWorld(t)
	core := &fakeCore{ans: coreclient.Answer{Recorded: true}}
	m := withCore(t, w, core)
	s, err := m.Start(t.Context(), "usr_opsone", "sess1", answerIt("ACCEPT"))
	if err != nil || s.RefusedCode != "" || !s.Fresh || len(w.si.begun) != 1 || !w.si.begun[0].fresh {
		t.Fatalf("%+v %v %+v", s, err, w.si.begun)
	}
	if _, err := m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	out, err := m.Confirm(t.Context(), "sess1")
	if err != nil || out.Kind != operatoraction.ApprovalAnswer || out.Approval == nil || !out.Approval.Recorded || out.Mode != nil || out.Handoff != nil || out.Brake != nil {
		t.Fatalf("%+v %v", out, err)
	}
	if len(core.calls) != 1 || core.calls[0] != (coreCall{"ses.sio.nok", "app.rov.al", "cfr_01A", "ACCEPT"}) || len(w.ops.openCall)+len(w.ops.modeCall) != 0 {
		t.Fatalf("sent %+v (ops: %d)", core.calls, len(w.ops.openCall)+len(w.ops.modeCall))
	}
	// the nonce the provider was given is the hash of exactly this answer: another answer, request or packet is another hash
	hashOf := func(req, resp, packet string, id string) string {
		a, err := operatoraction.New(operatoraction.ApprovalAnswer, tenant, id, operatoraction.ApprovalAnswerParams(req, resp, packet))
		if err != nil {
			t.Fatal(err)
		}
		return a.Hash()
	}
	if _, err := m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(core.calls) != 1 {
		t.Errorf("a second confirmation: %v, %d calls", err, len(core.calls))
	}
	if b := w.si.begun[0].binding; b == nil || *b != (oidc.ApprovalBinding{PacketHash: packetHash, BindingHash: bindingHash, DecisionID: "dec_01A"}) { // A2305: the provider is told what the approver saw
		t.Errorf("the provider was told %+v", b)
	}
	if got := w.si.begun[0].hash; got == "" || !strings.HasPrefix(got, "sha256:") || got == hashOf("cfr_01A", "DECLINE", packetHash, "ota_AAAAAAAAAAAAAAAAAAAAAA") {
		t.Errorf("the nonce is %q", got)
	}
}

func TestAnAnswerWithNoCoreSetUpIsRefusedBeforeAnySignInIsAsked(t *testing.T) {
	w := newWorld(t) // no Core
	s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", answerIt("DECLINE"))
	if err != nil || s.RefusedCode != "NOT_SET_UP" || s.CookieValue != "" || len(w.si.begun) != 0 || w.m.Len() != 0 {
		t.Errorf("%+v %v begun %d", s, err, len(w.si.begun))
	}
	for name, in := range map[string]actions.Start{
		"a request that is not one": {Kind: operatoraction.ApprovalAnswer, RequestID: "x", Response: "ACCEPT", PacketHash: packetHash},
		"an answer that is not one": {Kind: operatoraction.ApprovalAnswer, RequestID: "cfr_01A", Response: "MAYBE", PacketHash: packetHash},
		"no packet":                 {Kind: operatoraction.ApprovalAnswer, RequestID: "cfr_01A", Response: "ACCEPT", BindingHash: bindingHash, DecisionID: "dec_01A"},
		"no binding hash":           {Kind: operatoraction.ApprovalAnswer, RequestID: "cfr_01A", Response: "ACCEPT", PacketHash: packetHash, DecisionID: "dec_01A"},
		"no decision":               {Kind: operatoraction.ApprovalAnswer, RequestID: "cfr_01A", Response: "ACCEPT", PacketHash: packetHash, BindingHash: bindingHash},
	} {
		m := withCore(t, newWorld(t), &fakeCore{})
		if _, err := m.Start(t.Context(), "usr_opsone", "sess1", in); err == nil {
			t.Errorf("%s: started", name)
		}
	}
}

func TestAnAnswerTheCoreDidNotClearlyAcceptIsNeverSentAgain(t *testing.T) {
	w := newWorld(t)
	core := &fakeCore{err: errors.New("timeout")}
	m := withCore(t, w, core)
	s, _ := m.Start(t.Context(), "usr_opsone", "sess1", answerIt("ACCEPT"))
	if _, err := m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNotConfirmed) {
		t.Fatalf("%v", err)
	}
	if _, err := m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(core.calls) != 1 {
		t.Errorf("a second confirmation: %v, %d calls", err, len(core.calls))
	}
	// another person's sign-in cannot answer for this session's approver
	w2 := newWorld(t)
	core2 := &fakeCore{ans: coreclient.Answer{Recorded: true}}
	m2 := withCore(t, w2, core2)
	s2, _ := m2.Start(t.Context(), "usr_other01", "sess2", answerIt("ACCEPT"))
	if _, err := m2.Callback(t.Context(), s2.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) || len(core2.calls) != 0 {
		t.Errorf("another person: %v, %d calls", err, len(core2.calls))
	}
}

// A2305: if the sign-in client ever gave back no approver token for an answer, the manager ends the action and sends nothing; the ID token is never sent in its place.
func TestAnAnswerWhoseSignInGaveNoApproverTokenEndsAndSendsNothing(t *testing.T) {
	w := newWorld(t)
	w.si.done.Approval = ""
	core := &fakeCore{ans: coreclient.Answer{Recorded: true}}
	m := withCore(t, w, core)
	s, _ := m.Start(t.Context(), "usr_opsone", "sess1", answerIt("ACCEPT"))
	if _, err := m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) {
		t.Fatalf("%v", err)
	}
	if _, err := m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(core.calls) != 0 {
		t.Errorf("%v, %d calls", err, len(core.calls))
	}
}

// A2305, INV-12: the same for the session token: with none, the core's edge would refuse the answer as unauthenticated, so the manager ends the action and sends nothing (never the ID token in its place).
func TestAnAnswerWhoseSignInGaveNoSessionTokenEndsAndSendsNothing(t *testing.T) {
	w := newWorld(t)
	w.si.done.Session = ""
	core := &fakeCore{ans: coreclient.Answer{Recorded: true}}
	m := withCore(t, w, core)
	s, _ := m.Start(t.Context(), "usr_opsone", "sess1", answerIt("ACCEPT"))
	if _, err := m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) {
		t.Fatalf("%v", err)
	}
	if _, err := m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(core.calls) != 0 {
		t.Errorf("%v, %d calls", err, len(core.calls))
	}
}

// wantToken is the token the ops process is sent: the operator token of the action, and none for a stop, which is the certificate's (A2165).
func wantToken(k operatoraction.Kind) string {
	if k == operatoraction.BrakeEngage {
		return ""
	}
	return "aaa.bbb.ccc"
}
