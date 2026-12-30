package actions_test

// UI-08, the console's step-up for ONE exact decision on a held action (REQ-TRU-017, REQ-SEC-001; INV-03, INV-12, INV-17; AGENT-08; A2021, A2305, A2381; O9 of docs#485). The decision is started (the person
// is sent to the identity provider for a sign-in whose nonce is the hash of THAT decision: the hold, the version shown, the decision and a hash of their words), the callback keeps the token for one
// confirmation, and the confirmation sends the decision to the ops process once. A replay, another session, another person, a stale or expired sign-in and a crash at each step end with nothing sent twice.
// SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/actions"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

var heldVersion = "h" + strings.Repeat("a", 64)

func heldStart(decision, reason, observed string) actions.Start {
	k := operatoraction.HeldDecide
	if decision == "OVERRIDE" {
		k = operatoraction.HeldOverride
	}
	return actions.Start{Kind: k, Held: &actions.HeldDecision{Ref: "inv_01A", Version: heldVersion, Decision: decision, Reason: reason, Observed: observed}}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func heldWorld(t *testing.T) *world {
	w := newWorld(t)
	w.ops.held = opsclient.HeldAnswer{Decided: true, Decision: "REFUSE", DecidedAt: t0}
	return w
}

func TestTheSignInIsBoundToTheHashOfThisExactDecisionAndAsksForAFreshLoginForEveryDecisionButARecheck(t *testing.T) { // A2305: step-up for the exact decision
	for name, c := range map[string]struct {
		in    actions.Start
		fresh bool
	}{
		"override": {heldStart("OVERRIDE", "the customer is verified", ""), true},
		"refuse":   {heldStart("REFUSE", "not for us to send", ""), true},
		"record":   {heldStart("RECORD_OUTCOME", "the statement shows it", "HAPPENED"), true},
		"recheck":  {heldStart("RECHECK", "", ""), false},
	} {
		w := heldWorld(t)
		s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", c.in)
		if err != nil || s.RefusedCode != "" || s.CookieValue == "" || s.RedirectTo == "" || s.Fresh != c.fresh {
			t.Fatalf("%s: %+v %v", name, s, err)
		}
		d := c.in.Held
		want, err := operator.HeldActionHash(tenant, operator.HeldAction{Ref: d.Ref, Version: d.Version, Decision: d.Decision, ReasonHash: sha(d.Reason), Observed: d.Observed})
		if err != nil {
			t.Fatal(err)
		}
		if len(w.si.begun) != 1 || w.si.begun[0].hash != want || w.si.begun[0].fresh != c.fresh || w.si.begun[0].binding != nil {
			t.Fatalf("%s: the sign-in began %+v, trust recomputes %s", name, w.si.begun, want)
		}
		if strings.Contains(w.si.begun[0].hash+s.RedirectTo+s.CookieValue, d.Reason) && d.Reason != "" {
			t.Errorf("%s: the operator's words are in what leaves for the provider", name)
		}
	}
}

func TestTheConfirmationSendsTheStoredDecisionWithTheTokenOnceAndNothingElse(t *testing.T) { // INV-03, INV-12
	w := heldWorld(t)
	in := heldStart("REFUSE", "not for us to send", "")
	s, err := w.m.Start(t.Context(), "usr_opsone", "sess1", in)
	if err != nil {
		t.Fatal(err)
	}
	if k, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil || k != operatoraction.HeldDecide {
		t.Fatalf("%v %v", k, err)
	}
	out, err := w.m.Confirm(t.Context(), "sess1")
	if err != nil || out.Kind != operatoraction.HeldDecide || out.Held == nil || !out.Held.Decided {
		t.Fatalf("%+v %v", out, err)
	}
	if len(w.ops.heldCall) != 1 || w.ops.heldCall[0].token != "aaa.bbb.ccc" || w.ops.heldCall[0].req != (opsclient.HeldRequest{Ref: "inv_01A", Version: heldVersion, Decision: "REFUSE", Reason: "not for us to send"}) {
		t.Fatalf("sent %+v", w.ops.heldCall)
	}
	if len(w.ops.modeCall)+len(w.ops.brakeCal)+len(w.ops.openCall) != 0 {
		t.Error("another kind of write was made")
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 1 {
		t.Fatalf("a second confirmation: %v, sends %d", err, len(w.ops.heldCall))
	}
}

func TestADecisionThatIsNotOneIsNotStartedAndNoSignInIsAsked(t *testing.T) {
	w := heldWorld(t)
	over := heldStart("OVERRIDE", "w", "")
	for name, in := range map[string]actions.Start{
		"no decision":                  {Kind: operatoraction.HeldDecide},
		"an override on the decide":    {Kind: operatoraction.HeldDecide, Held: over.Held},
		"a refusal on the override":    {Kind: operatoraction.HeldOverride, Held: heldStart("REFUSE", "w", "").Held},
		"a decision on another kind":   {Kind: operatoraction.BrakeEngage, ScopeKind: "tenant", Held: over.Held},
		"an unknown decision":          {Kind: operatoraction.HeldDecide, Held: heldStart("APPROVE", "w", "").Held},
		"a version that is no hold's":  {Kind: operatoraction.HeldDecide, Held: &actions.HeldDecision{Ref: "inv_01A", Version: "v1", Decision: "REFUSE", Reason: "w"}},
		"words on a recheck":           heldStart("RECHECK", "w", ""),
		"no words on a refusal":        heldStart("REFUSE", "", ""),
		"a recorded outcome, none saw": heldStart("RECORD_OUTCOME", "w", ""),
	} {
		if _, err := w.m.Start(t.Context(), "usr_opsone", "sess1", in); err == nil {
			t.Errorf("%s: started", name)
		}
	}
	if len(w.si.begun) != 0 || w.m.Len() != 0 {
		t.Fatalf("a sign-in was begun (%d) or kept (%d) for what is not a decision", len(w.si.begun), w.m.Len())
	}
}

func TestAReplayedCallbackAnotherSessionAndAnotherPersonGetNothingAndNothingIsSent(t *testing.T) { // INV-12, A2021 replay
	w := heldWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("OVERRIDE", "the customer is verified", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err == nil {
		t.Fatal("a replayed callback was accepted")
	}
	if _, err := w.m.Confirm(t.Context(), "sess2"); !errors.Is(err, actions.ErrNoAction) {
		t.Fatalf("another session confirmed: %v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); err != nil || len(w.ops.heldCall) != 1 {
		t.Fatalf("the owner's own decision: %v, sends %d", err, len(w.ops.heldCall))
	}
	w = heldWorld(t)
	w.si.done.Identity.Subject = "usr_other1"
	s, _ = w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("OVERRIDE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) {
		t.Fatalf("a token of another person: %v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 0 {
		t.Fatalf("%v, sends %d", err, len(w.ops.heldCall))
	}
}

func TestADecisionThatIsNotARecheckNeedsAFreshSignedLoginAndARecheckDoesNot(t *testing.T) { // A2021, A2305
	for name, c := range map[string]struct {
		in   actions.Start
		auth time.Duration
		ok   bool
	}{
		"override just now":    {heldStart("OVERRIDE", "w", ""), -time.Second, true},
		"override an hour old": {heldStart("OVERRIDE", "w", ""), -time.Hour, false},
		"refuse an hour old":   {heldStart("REFUSE", "w", ""), -time.Hour, false},
		"record in the future": {heldStart("RECORD_OUTCOME", "w", "HAPPENED"), time.Minute, false},
		"recheck an hour old":  {heldStart("RECHECK", "", ""), -time.Hour, true},
	} {
		w := heldWorld(t)
		w.si.done.Identity.AuthTime = t0.Add(c.auth)
		s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", c.in)
		_, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code")
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, actions.ErrNotFresh)) {
			t.Errorf("%s: %v", name, err)
		}
		if !c.ok {
			if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 0 {
				t.Errorf("%s: a stale sign-in was sent (%v, %d)", name, err, len(w.ops.heldCall))
			}
		}
	}
	w := heldWorld(t) // a factor that is not allowed is not a fresh login either
	w.si.done.Identity.AMR = []string{"pwd"}
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrNotFresh) {
		t.Fatalf("a password alone: %v", err)
	}
}

func TestADecisionExpiresAndAProviderThatGivesNoOperatorTokenSendsNothing(t *testing.T) { // INV-21
	w := heldWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(5*time.Minute + time.Second)
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 0 {
		t.Fatalf("a decision that waited too long: %v, sends %d", err, len(w.ops.heldCall))
	}
	w = heldWorld(t)
	w.si.done.OperatorToken = ""
	s, _ = w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); !errors.Is(err, actions.ErrSignIn) {
		t.Fatalf("no operator token: %v", err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 0 {
		t.Fatal("a decision with no token was sent")
	}
}

func TestADecisionWhoseAnswerIsLostIsNeverSentAgain(t *testing.T) { // AGENT-08: the first send may have been made
	w := heldWorld(t)
	w.ops.err = opsclient.ErrUnavailable
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("OVERRIDE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNotConfirmed) {
		t.Fatalf("an unreachable ops: %v", err)
	}
	w.ops.err = nil
	if _, err := w.m.Confirm(t.Context(), "sess1"); !errors.Is(err, actions.ErrNoAction) || len(w.ops.heldCall) != 1 {
		t.Fatalf("the second try: %v, sends %d", err, len(w.ops.heldCall))
	}
}

func TestARefusalOfTheCoreIsPassedOnAsItWasSaid(t *testing.T) {
	w := heldWorld(t)
	w.ops.held = opsclient.HeldAnswer{RefusedCode: "STATE_CHANGED"}
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "w", ""))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	out, err := w.m.Confirm(t.Context(), "sess1")
	if err != nil || out.Held == nil || out.Held.Decided || out.Held.RefusedCode != "STATE_CHANGED" {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestTheNewestDecisionOfASessionReplacesTheOneBeforeAndOnlyTheNewestIsSent(t *testing.T) { // one action per session
	w := heldWorld(t)
	first, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "first words", ""))
	second, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("REFUSE", "second words", ""))
	if _, err := w.m.Callback(t.Context(), first.CookieValue, "state", "code"); err == nil {
		t.Fatal("the replaced decision's sign-in was accepted")
	}
	if _, err := w.m.Callback(t.Context(), second.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); err != nil || len(w.ops.heldCall) != 1 || w.ops.heldCall[0].req.Reason != "second words" {
		t.Fatalf("%v %+v", err, w.ops.heldCall)
	}
}

func TestARecordedOutcomeSendsWhatTheOperatorSawAndNothingElseDoes(t *testing.T) { // INV-04: the operator's statement, sent as the operator's own
	w := heldWorld(t)
	s, _ := w.m.Start(t.Context(), "usr_opsone", "sess1", heldStart("RECORD_OUTCOME", "the statement shows it", "DID_NOT_HAPPEN"))
	if _, err := w.m.Callback(t.Context(), s.CookieValue, "state", "code"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Confirm(t.Context(), "sess1"); err != nil || len(w.ops.heldCall) != 1 || w.ops.heldCall[0].req.Observed != "DID_NOT_HAPPEN" || w.ops.heldCall[0].req.Decision != "RECORD_OUTCOME" {
		t.Fatalf("%v %+v", err, w.ops.heldCall)
	}
}
