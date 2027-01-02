package web_test

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17, AGENT-08, AGENT-13, AGENT-16; the Steward's O9 of docs#485; A2305, A2381). The core's account of a
// hold and the ops process's answer to a decision are fakes here (their own packages test the real ones); what is tested is what the console does with them: it computes no permission of the page's, offers no
// override on an action whose result is unknown, takes the person only from the session, refuses a reason that is empty, too long or holds a digit run, binds the decision to the version the person was shown,
// sends the person to the identity provider for a sign-in bound to that exact decision, sends the decision once with the token that comes back, and says only what the core said. All values are SYNTHETIC.

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const heldMap = `{"groups":{"noema-ops":"ops","noema-holders":"ops","noema-deciders":"ops","noema-approvers":"approver","noema-audit":"audit"},` +
	`"permissions":{"noema-holders":["held.override","held.decide"],"noema-deciders":["held.decide"]}}`

// the version of a hold is `h` and 64 letters, made by the database (migration 0243); the sign-in is bound to it, so a version of another shape cannot be signed for
var heldVersion = "h" + strings.Repeat("a", 64)

const otherVersion = "hbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

type fakeHeld struct {
	mu    sync.Mutex
	facts map[string]web.HeldFacts
	err   error
	seen  []string
}

func (f *fakeHeld) Held(_ context.Context, ref string) (web.HeldFacts, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, ref)
	if f.err != nil {
		return web.HeldFacts{}, time.Time{}, false, f.err
	}
	h, ok := f.facts[ref]
	return h, t0, ok, nil
}

func overridable() web.HeldFacts {
	return web.HeldFacts{Ref: "inv_hold1", Version: heldVersion, State: "NOT_SENT", ActionText: "Move a bounded amount between two of the enterprise's own accounts", Target: "••••1234",
		HoldReason: "The balance read is older than the freshness limit.", Evidence: []web.HeldEvidence{{Label: "Latest balance read", Value: "••••1234"}},
		Controls: []web.HeldControl{{Kind: "OVERRIDE", Enabled: true}, {Kind: "REFUSE", Enabled: true}}}
}

func unknownHold() web.HeldFacts {
	h := overridable()
	h.Ref, h.State, h.HoldReason, h.Advice = "inv_hold2", "SENT_RESULT_UNKNOWN", "The write may have reached the target and the answer was not read.", "Do not send this action again until its result is known."
	h.Controls = []web.HeldControl{{Kind: "RECHECK", Enabled: true}, {Kind: "RECORD_OUTCOME", Enabled: true}}
	return h
}

func heldRig(t *testing.T, f *fakeHeld, max int, extra ...func(*web.Config)) (*rig, *fakeOps) {
	t.Helper()
	ac, ops := &fakeAC{}, newOps()
	ops.held = opsclient.HeldAnswer{Decided: true, Decision: "REFUSE", DecidedAt: t0}
	r := newRigWith(t, rigOpts{actions: true, ops: ops, reads: newReads(), mutate: func(c *web.Config) {
		heldRigConfig(t, c, f)
		c.HeldReasonMax = max
		for _, e := range extra {
			e(c)
		}
	}})
	for name, p := range map[string]idptest.Person{
		"holder":   {Subject: "usr_holdr1", Groups: []string{"noema-holders"}, Permissions: []string{"held.override", "held.decide"}},
		"decider":  {Subject: "usr_decid1", Groups: []string{"noema-deciders"}, Permissions: []string{"held.decide"}},
		"plain":    {Subject: "usr_plain1", Groups: []string{"noema-ops"}},
		"approver": {Subject: "usr_appr01", Groups: []string{"noema-approvers"}},
		"auditor":  {Subject: "usr_audit1", Groups: []string{"noema-audit"}},
	} {
		p.AuthAgo, p.AMR = 30*time.Second, []string{"pwd", "hwk"}
		r.idp.AddPerson(name, p)
	}
	return r, ops
}

func newHeld() *fakeHeld {
	return &fakeHeld{facts: map[string]web.HeldFacts{"inv_hold1": overridable(), "inv_hold2": unknownHold()}}
}

func holdOf(t *testing.T, b *browser, ref string) contracts.ConsoleHeldActionV1 {
	t.Helper()
	res := b.get("/console/v1/actions/" + ref + "/hold")
	if res.StatusCode != 200 {
		t.Fatalf("the hold answered %d %s", res.StatusCode, res.Body)
	}
	var v contracts.ConsoleHeldActionV1
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil {
		t.Fatalf("not console-held-action.v1: %v\n%s", err, res.Body)
	}
	return v
}

func startHeld(b *browser, ref, raw string) *resp {
	return b.post("/console/v1/actions/"+ref+"/hold/start", raw)
}

func heldBody(kind, reason string) string {
	b, _ := json.Marshal(map[string]any{"schema_version": "1.0", "hold_version": heldVersion, "decision": kind, "reason": nilIfEmpty(reason), "observed": nil})
	return string(b)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

// started is the answer to the start of a decision, read as console-held-start.v1.
func started(t *testing.T, res *resp) contracts.ConsoleHeldStartV1 {
	t.Helper()
	if res.StatusCode != 200 {
		t.Fatalf("the start answered %d %s", res.StatusCode, res.Body)
	}
	var v contracts.ConsoleHeldStartV1
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil {
		t.Fatalf("not console-held-start.v1: %v\n%s", err, res.Body)
	}
	return v
}

func refusedWith(t *testing.T, res *resp, code string) {
	t.Helper()
	v := started(t, res)
	if v.Result != contracts.ConsoleHeldStartV1ResultREFUSED || v.Refused == nil || string(v.Refused.Code) != code || v.RedirectTo != nil {
		t.Fatalf("want a refusal %s, got %s", code, res.Body)
	}
}

func heldResult(t *testing.T, res *resp) contracts.ConsoleHeldResultV2 {
	t.Helper()
	if res.StatusCode != 200 {
		t.Fatalf("the confirmation answered %d %s", res.StatusCode, res.Body)
	}
	var v contracts.ConsoleHeldResultV2
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil {
		t.Fatalf("not console-held-result.v2: %v\n%s", err, res.Body)
	}
	return v
}

// decideFully runs a whole decision as the person signed in at b: the start, the provider, the callback and the confirmation. It returns the confirmation.
func decideFully(t *testing.T, b *browser, person, ref, raw string) *resp {
	t.Helper()
	s := started(t, startHeld(b, ref, raw))
	if s.Result != contracts.ConsoleHeldStartV1ResultREDIRECT || s.RedirectTo == nil {
		t.Fatalf("the start refused: %+v", s)
	}
	cb := b.get(b.idp(*s.RedirectTo, person))
	ready(t, cb)
	return b.post("/console/v1/actions/confirm", "")
}

func TestTheHeldViewIsTheCoresAccountWithTheControlsItOffers(t *testing.T) { // O9: Override and Refuse on every held action
	r, _ := heldRig(t, newHeld(), 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.ExecutionState != contracts.ConsoleHeldActionV1ExecutionStateNOTSENT || v.HoldVersion != heldVersion || v.ActionText == "" || v.HoldReason == nil || len(v.Evidence) != 1 || v.TargetMasked == nil {
		t.Fatalf("the view: %+v", v)
	}
	if len(v.Controls) != 2 || v.Controls[0].Kind != contracts.ConsoleHeldActionV1ControlsItemKindOVERRIDE || !v.Controls[0].Enabled || v.Controls[1].Kind != contracts.ConsoleHeldActionV1ControlsItemKindREFUSE || !v.Controls[1].Enabled {
		t.Errorf("the controls: %+v", v.Controls)
	}
}

func TestAnOverrideThePersonMayNotMakeIsShownDisabledWithTheReasonTheBackendGives(t *testing.T) { // O9: disabled with the reason; A2022 permission
	r, _ := heldRig(t, newHeld(), 300)
	for person, want := range map[string]struct{ override, refuse bool }{"decider": {false, true}, "plain": {false, false}} {
		b := r.browser()
		b.signIn(person)
		v := holdOf(t, b, "inv_hold1")
		got := map[contracts.ConsoleHeldActionV1ControlsItemKind]contracts.ConsoleHeldActionV1ControlsItem{}
		for _, c := range v.Controls {
			got[c.Kind] = c
			if !c.Enabled && (c.DisabledReason == nil || *c.DisabledReason == "") {
				t.Errorf("%s: a disabled control with no reason: %+v", person, c)
			}
		}
		if got[contracts.ConsoleHeldActionV1ControlsItemKindOVERRIDE].Enabled != want.override || got[contracts.ConsoleHeldActionV1ControlsItemKindREFUSE].Enabled != want.refuse {
			t.Errorf("%s: %+v", person, v.Controls)
		}
	}
}

func TestACoreThatSaysOverrideIsNotAllowedIsShownDisabledWithItsReason(t *testing.T) {
	f := newHeld()
	h := overridable()
	h.Controls = []web.HeldControl{{Kind: "OVERRIDE", Enabled: false, DisabledReason: "This action is prohibited, so an override is not available."}, {Kind: "REFUSE", Enabled: true}}
	f.facts["inv_hold1"] = h
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.Controls[0].Enabled || v.Controls[0].DisabledReason == nil || *v.Controls[0].DisabledReason != "This action is prohibited, so an override is not available." {
		t.Errorf("%+v", v.Controls[0])
	}
	refusedWith(t, startHeld(b, "inv_hold1", heldBody("OVERRIDE", "Checked.")), "NOT_ALLOWED") // a disabled control cannot be started
	if len(ops.heldCalls()) != 0 {
		t.Error("the core was reached")
	}
}

func TestAnUnknownResultOffersARecheckAndARecordedOutcomeAndNeverAnOverrideEvenIfTheCoreSaysSo(t *testing.T) { // O9, INV-07: no execute path
	f := newHeld()
	h := unknownHold()
	h.Controls = []web.HeldControl{{Kind: "OVERRIDE", Enabled: true}, {Kind: "REFUSE", Enabled: true}, {Kind: "RECHECK", Enabled: true}, {Kind: "RECORD_OUTCOME", Enabled: true}}
	f.facts["inv_hold2"] = h
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold2")
	if len(v.Controls) != 2 || v.Controls[0].Kind != contracts.ConsoleHeldActionV1ControlsItemKindRECHECK || v.Controls[1].Kind != contracts.ConsoleHeldActionV1ControlsItemKindRECORDOUTCOME {
		t.Fatalf("%+v", v.Controls)
	}
	if v.Advice == nil || !strings.Contains(string(*v.Advice), "Do not send") {
		t.Errorf("advice: %v", v.Advice)
	}
	refusedWith(t, startHeld(b, "inv_hold2", heldBody("OVERRIDE", "Go ahead.")), "NOT_ALLOWED")
	refusedWith(t, startHeld(b, "inv_hold2", heldBody("REFUSE", "No.")), "NOT_ALLOWED")
	if len(ops.heldCalls()) != 0 {
		t.Errorf("an override or a refusal of an unknown result reached the core")
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Errorf("a sign-in was begun for it: %d", res.StatusCode)
	}
}

func TestAHoldIsSeenOnlyByAnOperatorOfTheTenantAndEveryOtherAnswerIsOne(t *testing.T) {
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	for _, person := range []string{"approver", "auditor"} {
		b := r.browser()
		b.signIn(person)
		if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 404 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
		if res := startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")); res.StatusCode != 404 || len(ops.heldCalls()) != 0 {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	b := r.browser()
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 401 {
		t.Errorf("no session: %d", res.StatusCode)
	}
	b.signIn("holder")
	for _, ref := range []string{"inv_nothing", "inv_a/../b", "x"} {
		if res := b.get("/console/v1/actions/" + ref + "/hold"); res.StatusCode != 404 {
			t.Errorf("%s: %d", ref, res.StatusCode)
		}
		if res := startHeld(b, ref, heldBody("REFUSE", "No.")); res.StatusCode != 404 && !strings.Contains(res.Body, "NOT_HELD") {
			t.Errorf("start %s: %d %s", ref, res.StatusCode, res.Body)
		}
	}
}

func TestWithoutTheHeldSourceTheRoutesAreTheOneNotFound(t *testing.T) { // AGENT-16: nothing is guessed
	r, _, _ := opsRig(t)
	b := r.browser()
	b.signIn("ops-person")
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
	if res := startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
}

func TestTheConfigurationRefusesAHeldSourceWithoutTheActionsAndABoundThatIsNotSet(t *testing.T) { // AGENT-16: no default
	f := newHeld()
	for name, mut := range map[string]func(*web.Config){
		"no actions":     func(c *web.Config) { c.Actions, c.Ops, c.Settings, c.HistoryPerCapability = nil, nil, nil, 0 },
		"bound unset":    func(c *web.Config) { c.HeldReasonMax = 0 },
		"bound negative": func(c *web.Config) { c.HeldReasonMax = -1 },
		"bound only":     func(c *web.Config) { c.Held = nil },
		"no list":        func(c *web.Config) { c.ActionItems = nil },
	} {
		ac, ops := &fakeAC{}, newOps()
		var got error
		newRigWith(t, rigOpts{actions: true, ops: ops, reads: newReads(), newErr: &got, mutate: func(c *web.Config) {
			c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = ac, ac, packetLabels, 100
			c.Held, c.HeldReasonMax = f, 300
			mut(c)
		}})
		if got == nil {
			t.Errorf("%s: the console started", name)
		}
	}
}

func TestADecisionIsStartedForTheProviderThenSentOnceWithTheTokenOfThatExactDecision(t *testing.T) { // A2305, INV-03, INV-12: step-up for the exact decision
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	words := "I read the balance by hand and it is current."
	ops.held = opsclient.HeldAnswer{Decided: true, Decision: "OVERRIDE", DecidedAt: t0}
	startRes := startHeld(b, "inv_hold1", heldBody("OVERRIDE", words))
	s := started(t, startRes)
	if s.Result != contracts.ConsoleHeldStartV1ResultREDIRECT || s.RedirectTo == nil || !s.FreshLogin || s.Refused != nil {
		t.Fatalf("%+v", s)
	}
	if !strings.HasPrefix(*s.RedirectTo, r.idp.AuthorizeURL()+"?") || strings.Contains(*s.RedirectTo, "words") || strings.Contains(*s.RedirectTo, "balance") {
		t.Errorf("the redirect is %s", *s.RedirectTo)
	}
	if len(ops.heldCalls()) != 0 {
		t.Fatal("the start already sent the decision")
	}
	cb := b.get(b.idp(*s.RedirectTo, "holder"))
	if cb.StatusCode != 303 || cb.Header.Get("Location") != "/actions?action=ready&kind=held.override" {
		t.Fatalf("the callback answered %d %q", cb.StatusCode, cb.Header.Get("Location"))
	}
	if len(ops.heldCalls()) != 0 {
		t.Fatal("the callback already sent the decision")
	}
	out := heldResult(t, b.post("/console/v1/actions/confirm", ""))
	if out.Result != contracts.ConsoleHeldResultV2ResultRECORDED || out.Code != nil || !strings.Contains(string(out.Text), "override is recorded") || !strings.Contains(string(out.Text), "sent nothing") {
		t.Fatalf("%+v", out)
	}
	c := ops.heldCalls()
	if len(c) != 1 || c[0].req != (opsclient.HeldRequest{Ref: "inv_hold1", Version: heldVersion, Decision: "OVERRIDE", Reason: words}) || strings.Count(c[0].token, ".") != 2 {
		t.Fatalf("the core was sent %+v", c)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.heldCalls()) != 1 {
		t.Errorf("a second confirmation: %d, sends %d", res.StatusCode, len(ops.heldCalls()))
	}
	for name, text := range map[string]string{"log": r.logs.String(), "session": b.sessionJSON().Body, "start": startRes.Body} {
		if strings.Contains(text, c[0].token) || strings.Contains(text, words) {
			t.Errorf("the %s holds the token or the operator's words", name)
		}
	}
}

func TestTheTokenTheProviderSignsIsForThatExactDecisionAndNoOther(t *testing.T) { // A2305, INV-03: the ops process's own verifier is the judge
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	words := "Checked against the branch's own record."
	if res := decideFully(t, b, "holder", "inv_hold1", heldBody("REFUSE", words)); heldResult(t, res).Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Fatalf("%s", res.Body)
	}
	tok := ops.heldCalls()[0].token
	ver, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{r.idp.OperatorKid: r.idp.OperatorPublic()}, Issuer: r.idp.Issuer(), MaxLifetime: 10 * time.Minute, Skew: 30 * time.Second, Clock: clock.NewManual(t0)})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(words))
	mine := operator.HeldAction{Ref: "inv_hold1", Version: heldVersion, Decision: "REFUSE", ReasonHash: "sha256:" + hex.EncodeToString(sum[:])}
	if _, err := ver.VerifyHeld(tok, tenant, mine); err != nil {
		t.Fatalf("the token is not for the decision that was made: %v", err)
	}
	other := func(f func(*operator.HeldAction)) operator.HeldAction { a := mine; f(&a); return a }
	for name, a := range map[string]operator.HeldAction{
		"another hold":     other(func(a *operator.HeldAction) { a.Ref = "inv_hold2" }),
		"another version":  other(func(a *operator.HeldAction) { a.Version = otherVersion }),
		"another decision": other(func(a *operator.HeldAction) { a.Decision = "OVERRIDE" }),
		"other words": other(func(a *operator.HeldAction) {
			s := sha256.Sum256([]byte("Other words."))
			a.ReasonHash = "sha256:" + hex.EncodeToString(s[:])
		}),
	} {
		if _, err := ver.VerifyHeld(tok, tenant, a); err == nil {
			t.Errorf("the token for one decision is a token for %s", name)
		}
	}
	if _, err := ver.VerifyHeld(tok, "ten_other1", mine); err == nil {
		t.Error("the token is a token for another tenant")
	}
}

func TestADecisionThatNamesATenantAPersonOrAnAllowedFlagIsRefusedBeforeAnySignIn(t *testing.T) { // INV-12: a claim in a request is nothing
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	for _, extra := range []string{`"allowed":true`, `"tenant_id":"ten_other1"`, `"operator":"usr_x"`, `"override_allowed":true`, `"redirect_to":"https://evil.example.invalid/"`} {
		raw := strings.TrimSuffix(heldBody("OVERRIDE", "Checked."), "}") + "," + extra + "}"
		if res := startHeld(b, "inv_hold1", raw); res.StatusCode == 200 {
			t.Errorf("%s was accepted: %s", extra, res.Body)
		}
	}
	for _, raw := range []string{"", "{}", "[]", `{"schema_version":"2.0","hold_version":"` + heldVersion + `","decision":"OVERRIDE","reason":"x","observed":null}`, `{"schema_version":"1.0","hold_version":"short","decision":"OVERRIDE","reason":"x","observed":null}`,
		strings.Replace(heldBody("OVERRIDE", "x"), "OVERRIDE", "RELEASE", 1)} {
		if res := startHeld(b, "inv_hold1", raw); res.StatusCode == 200 {
			t.Errorf("%q was accepted", raw)
		}
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.heldCalls()) != 0 {
		t.Errorf("a sign-in was begun (%d) or the core reached", res.StatusCode)
	}
}

func TestAReasonThatIsEmptyOrTooLongIsRefusedBeforeAnySignInAndADigitRunIsMasked(t *testing.T) { // O9 mandatory reason; AGENT-13; AGENT-16
	f := newHeld()
	r, ops := heldRig(t, f, 40)
	b := r.browser()
	b.signIn("holder")
	for _, reason := range map[string]string{"blank": "   \t ", "too long": strings.Repeat("a", 41), "control": "bad\x00text"} {
		raw := `{"schema_version":"1.0","hold_version":"` + heldVersion + `","decision":"REFUSE","reason":` + jsonString(reason) + `,"observed":null}`
		refusedWith(t, startHeld(b, "inv_hold1", raw), "REASON_REFUSED")
	}
	// O9 (31 Dec 2026): a run of digits in the operator's words is no longer refused by the page: the ops store masks it before the words reach the Record, and the token binds the words as typed
	if s := started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "Account 1234 5678 9 is current."))); s.Result != contracts.ConsoleHeldStartV1ResultREDIRECT {
		t.Errorf("a reason with digits: %+v", s)
	}
	if res := startHeld(b, "inv_hold1", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"REFUSE","reason":null,"observed":null}`); res.StatusCode == 200 {
		t.Errorf("a missing reason: %s", res.Body)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Errorf("a sign-in was begun for a refused reason: %d", res.StatusCode)
	}
	if s := started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", strings.Repeat("a", 40)))); s.Result != contracts.ConsoleHeldStartV1ResultREDIRECT {
		t.Errorf("a reason at the bound: %+v", s)
	}
	if len(ops.heldCalls()) != 0 {
		t.Errorf("the core was reached %d times", len(ops.heldCalls()))
	}
}

func TestADecisionForAVersionThatIsNotTheCurrentOneIsVoidBeforeAnySignIn(t *testing.T) { // O4, O9: void if the state changed
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	raw := strings.Replace(heldBody("OVERRIDE", "Checked."), heldVersion, otherVersion, 1)
	refusedWith(t, startHeld(b, "inv_hold1", raw), "STATE_CHANGED")
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.heldCalls()) != 0 {
		t.Errorf("a stale decision began a sign-in (%d)", res.StatusCode)
	}
}

func TestADecisionThePersonMayNotMakeOrThatIsNotHeldIsRefusedBeforeAnySignIn(t *testing.T) {
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	refusedWith(t, startHeld(b, "inv_hold1", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":null,"observed":null}`), "NOT_ALLOWED") // a re-check of a hold whose result is known
	b2 := r.browser()
	b2.signIn("plain")
	refusedWith(t, startHeld(b2, "inv_hold1", heldBody("REFUSE", "No.")), "NOT_PERMITTED")
	b3 := r.browser()
	b3.signIn("decider")
	refusedWith(t, startHeld(b3, "inv_hold1", heldBody("OVERRIDE", "Checked.")), "NOT_PERMITTED") // no override permission
	h := overridable()
	h.HoldReason = ""
	f.facts["inv_hold1"] = h
	refusedWith(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")), "NOT_HELD")
	if len(ops.heldCalls()) != 0 {
		t.Errorf("the core was reached: %+v", ops.heldCalls())
	}
}

func TestAnUnknownResultTakesARecheckWithNoReasonAndARecordedOutcomeWithWhatWasSeen(t *testing.T) { // O9, INV-04: an operator note is evidence, not a verdict
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	ops.held = opsclient.HeldAnswer{Decided: true, Decision: "RECHECK", DecidedAt: t0}
	res := started(t, startHeld(b, "inv_hold2", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":null,"observed":null}`))
	if res.Result != contracts.ConsoleHeldStartV1ResultREDIRECT || res.FreshLogin { // a re-check only reads: no fresh login
		t.Fatalf("%+v", res)
	}
	cb := b.get(b.idp(*res.RedirectTo, "holder"))
	ready(t, cb)
	if out := heldResult(t, b.post("/console/v1/actions/confirm", "")); out.Result != contracts.ConsoleHeldResultV2ResultRECORDED || !strings.Contains(string(out.Text), "re-check") {
		t.Fatalf("%+v", out)
	}
	if res := startHeld(b, "inv_hold2", `{"schema_version":"1.0","hold_version":"`+heldVersion+`","decision":"RECHECK","reason":"Look again.","observed":null}`); res.StatusCode == 200 {
		t.Errorf("a re-check with a reason: %s", res.Body)
	}
	if res := startHeld(b, "inv_hold2", heldBody("RECORD_OUTCOME", "The target's statement shows the change.")); res.StatusCode == 200 {
		t.Errorf("a recorded outcome that says nothing was seen: %s", res.Body)
	}
	ops.held = opsclient.HeldAnswer{Decided: true, Decision: "RECORD_OUTCOME", DecidedAt: t0}
	raw := `{"schema_version":"1.0","hold_version":"` + heldVersion + `","decision":"RECORD_OUTCOME","reason":"The target's statement shows the change.","observed":"HAPPENED"}`
	out := heldResult(t, decideFully(t, b, "holder", "inv_hold2", raw))
	if out.Result != contracts.ConsoleHeldResultV2ResultRECORDED || !strings.Contains(string(out.Text), "what you saw") || strings.Contains(strings.ToLower(string(out.Text)), "verified") {
		t.Fatalf("a recorded outcome is the operator's statement, never a verification: %+v", out)
	}
	c := ops.heldCalls()
	if len(c) != 2 || c[0].req.Decision != "RECHECK" || c[0].req.Reason != "" || c[1].req.Decision != "RECORD_OUTCOME" || c[1].req.Observed != "HAPPENED" {
		t.Errorf("%+v", c)
	}
}

func TestTheNewestDecisionOfASessionReplacesTheOneBeforeAndAnOldSignInSendsNothing(t *testing.T) { // double-click: once only (INV-17, AGENT-08)
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	first := started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "First words.")))
	second := started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "Second words.")))
	if first.RedirectTo == nil || second.RedirectTo == nil {
		t.Fatal("no redirect")
	}
	failed(t, b.get(b.idp(*first.RedirectTo, "holder"))) // the first sign-in belongs to a decision that was replaced
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Errorf("a replaced decision was ready: %d", res.StatusCode)
	}
	if len(ops.heldCalls()) != 0 {
		t.Fatalf("the core was reached by a replaced decision: %+v", ops.heldCalls())
	}
	if out := heldResult(t, decideFully(t, b, "holder", "inv_hold1", heldBody("REFUSE", "Third words."))); out.Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Fatalf("%+v", out)
	}
	if c := ops.heldCalls(); len(c) != 1 || c[0].req.Reason != "Third words." {
		t.Fatalf("the core was sent %+v", c)
	}
}

func TestAReplayedCallbackAnAnotherPersonsSignInAndATamperedStateSendNothing(t *testing.T) { // INV-12, A2021: identity only from the signed-in person
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	s := started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")))
	cb := b.idp(*s.RedirectTo, "decider") // another person signs in at the provider
	failed(t, b.get(cb))
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 {
		t.Errorf("a decision was ready after another person's sign-in: %d", res.StatusCode)
	}
	s = started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")))
	cb = b.idp(*s.RedirectTo, "holder")
	failed(t, b.get(strings.Replace(cb, "state=", "state=x", 1))) // a state that is not the one given
	s = started(t, startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")))
	cb = b.idp(*s.RedirectTo, "holder")
	ready(t, b.get(cb))
	failed(t, b.get(cb)) // the same return twice
	if res := heldResult(t, b.post("/console/v1/actions/confirm", "")); res.Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Errorf("%+v", res)
	}
	if n := len(ops.heldCalls()); n != 1 {
		t.Errorf("the core was sent %d decisions", n)
	}
}

func TestTheRedirectIsBuiltFromTheConfiguredProviderOnlyWhateverTheRequestSays(t *testing.T) { // the provider's address is never a request's
	f := newHeld()
	r, _ := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	csrf := b.csrf()
	hdr := map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin", "X-Forwarded-Host": "evil.example.invalid", "X-Forwarded-Proto": "http", "Referer": "https://evil.example.invalid/"}
	res := b.do("POST", "/console/v1/actions/inv_hold1/hold/start", hdr, heldBody("REFUSE", "https://evil.example.invalid/ no"))
	s := started(t, res)
	u, err := url.Parse(*s.RedirectTo)
	if err != nil || !strings.HasPrefix(*s.RedirectTo, r.idp.AuthorizeURL()+"?") || strings.Contains(*s.RedirectTo, "evil") {
		t.Fatalf("the redirect is %s", *s.RedirectTo)
	}
	q := u.Query()
	if q.Get("state") == "" || q.Get("nonce") == "" || q.Get("redirect_uri") != r.srv.URL+"/console/v1/actions/callback" {
		t.Errorf("state, nonce or the return address are not the console's own: %s", *s.RedirectTo)
	}
	if !strings.HasPrefix(q.Get("nonce"), "sha256:") && len(q.Get("nonce")) < 16 {
		t.Errorf("the nonce is not bound: %s", q.Get("nonce"))
	}
}

func TestACoreThatCannotBeReadIsNeverAskedAgainAndSaysItCouldNotConfirm(t *testing.T) { // INV-07, AGENT-07, AGENT-08
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	ops.err = opsclient.ErrUnavailable
	b := r.browser()
	b.signIn("holder")
	if res := decideFully(t, b, "holder", "inv_hold1", heldBody("OVERRIDE", "Checked.")); res.StatusCode != 503 || strings.Contains(res.Body, "RECORDED") || !strings.Contains(res.Body, "could not confirm") {
		t.Errorf("%d %s", res.StatusCode, res.Body)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.heldCalls()) != 1 {
		t.Errorf("a second confirmation: %d, sends %d", res.StatusCode, len(ops.heldCalls()))
	}
}

func TestTheCoresOwnRefusalIsShownInTheConsolesWordsForItsCodeAndNeverAsRecorded(t *testing.T) {
	for code, word := range map[string]string{
		"STATE_CHANGED": "changed after you opened it", "HOLD_EXPIRED": "ran out", "ALREADY_DECIDED": "already", "NOT_ALLOWED": "not open", "NOT_PERMITTED": "permission", "NOT_HELD": "not held",
		"REASON_REFUSED": "reason", "STEP_UP_REQUIRED": "sign in again", "TOKEN_REPLAYED": "already used", "TOKEN_NOT_FOR_REQUEST": "another decision",
	} {
		f := newHeld()
		r, ops := heldRig(t, f, 300)
		ops.held = opsclient.HeldAnswer{RefusedCode: code}
		b := r.browser()
		b.signIn("holder")
		out := heldResult(t, decideFully(t, b, "holder", "inv_hold1", heldBody("OVERRIDE", "Checked.")))
		if out.Result != contracts.ConsoleHeldResultV2ResultREFUSED || out.Code == nil || string(*out.Code) != code || !strings.Contains(strings.ToLower(string(out.Text)), strings.ToLower(word)) {
			t.Errorf("%s: %+v", code, out)
		}
	}
	f := newHeld() // a code no one defined is not passed on
	r, ops := heldRig(t, f, 300)
	ops.held = opsclient.HeldAnswer{RefusedCode: "SOMETHING_NEW"}
	b := r.browser()
	b.signIn("holder")
	if res := decideFully(t, b, "holder", "inv_hold1", heldBody("REFUSE", "No.")); !strings.Contains(res.Body, `"UNAVAILABLE"`) || strings.Contains(res.Body, "SOMETHING_NEW") {
		t.Errorf("%s", res.Body)
	}
}

func TestAWriteWithoutTheCSRFValueOrTheOriginNeverStartsAnything(t *testing.T) {
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := b.postNoCSRF("/console/v1/actions/inv_hold1/hold/start", heldBody("REFUSE", "No.")); res.StatusCode != 403 {
		t.Errorf("no CSRF: %d", res.StatusCode)
	}
	if res := b.do("POST", "/console/v1/actions/inv_hold1/hold/start", map[string]string{"X-Noema-CSRF": b.csrf(), "Origin": "https://evil.example.invalid", "Content-Type": "application/json"}, heldBody("REFUSE", "No.")); res.StatusCode != 403 {
		t.Errorf("a foreign origin: %d", res.StatusCode)
	}
	if res := b.get("/console/v1/actions/inv_hold1/hold/start"); res.StatusCode == 200 {
		t.Errorf("a GET started a decision: %d", res.StatusCode)
	}
	if res := b.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 || len(ops.heldCalls()) != 0 {
		t.Error("something was started")
	}
}

func TestWhatTheCoreSaysIsShownAsDataAndAWordWithADigitRunIsNeverShown(t *testing.T) { // AGENT-09, AGENT-13: XSS and a leak
	f := newHeld()
	h := overridable()
	h.HoldReason = `<img src=x onerror=alert(1)> and "quotes"`
	f.facts["inv_hold1"] = h
	d := overridable()
	d.Ref, d.HoldReason = "inv_hold3", "The account 1234567890123 is held."
	f.facts["inv_hold3"] = d
	r, _ := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	v := holdOf(t, b, "inv_hold1")
	if v.HoldReason == nil || string(*v.HoldReason) != h.HoldReason {
		t.Errorf("the reason is changed on its way: %v", v.HoldReason)
	}
	if res := b.get("/console/v1/actions/inv_hold3/hold"); res.StatusCode == 200 || strings.Contains(res.Body, "1234567890123") {
		t.Errorf("a digit run reached the page: %d %s", res.StatusCode, res.Body)
	}
}

func TestACoreThatFailsGivesTheOneUnavailable(t *testing.T) {
	f := newHeld()
	f.err = context.Canceled
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 503 {
		t.Errorf("%d", res.StatusCode)
	}
	if res := startHeld(b, "inv_hold1", heldBody("REFUSE", "No.")); res.StatusCode != 503 || len(ops.heldCalls()) != 0 {
		t.Errorf("%d", res.StatusCode)
	}
}

func TestAStaleOrEndedSessionNeverStartsOrConfirmsAndNothingIsSent(t *testing.T) { // INV-12: identity only from a live authenticated session
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	s := started(t, startHeld(b, "inv_hold1", heldBody("OVERRIDE", "Checked.")))
	ready(t, b.get(b.idp(*s.RedirectTo, "holder")))
	csrf := b.csrf()
	hdr := map[string]string{"X-Noema-CSRF": csrf, "Origin": r.srv.URL, "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}
	r.clk.Add(2 * time.Hour) // past the session's absolute end
	if res := b.do("POST", "/console/v1/actions/confirm", hdr, ""); res.StatusCode != 401 {
		t.Errorf("an expired session confirmed: %d", res.StatusCode)
	}
	if res := b.do("POST", "/console/v1/actions/inv_hold1/hold/start", hdr, heldBody("OVERRIDE", "Checked.")); res.StatusCode != 401 {
		t.Errorf("an expired session started: %d", res.StatusCode)
	}
	if res := b.get("/console/v1/actions/inv_hold1/hold"); res.StatusCode != 401 {
		t.Errorf("an expired session read: %d", res.StatusCode)
	}
	if len(ops.heldCalls()) != 0 {
		t.Errorf("the core was reached: %+v", ops.heldCalls())
	}
}

func TestADecisionAlreadyRecordedIsRefusedByTheCoreAndSaidSoWhenTriedAgain(t *testing.T) { // AGENT-08: once only per hold version; the core holds the rule
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("holder")
	if res := decideFully(t, b, "holder", "inv_hold1", heldBody("REFUSE", "No.")); heldResult(t, res).Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Fatalf("%s", res.Body)
	}
	ops.held = opsclient.HeldAnswer{RefusedCode: "ALREADY_DECIDED"}
	out := heldResult(t, decideFully(t, b, "holder", "inv_hold1", heldBody("REFUSE", "No.")))
	if out.Code == nil || string(*out.Code) != "ALREADY_DECIDED" || len(ops.heldCalls()) != 2 {
		t.Errorf("%+v, sends %d", out, len(ops.heldCalls()))
	}
}

func TestAHolderWithNoOtherActionStillConfirmsAndAnotherRoleDoesNot(t *testing.T) { // the confirmation is open to a person who holds a held permission, not to anyone
	f := newHeld()
	r, ops := heldRig(t, f, 300)
	b := r.browser()
	b.signIn("decider") // groups: only held.decide
	if res := decideFully(t, b, "decider", "inv_hold1", heldBody("REFUSE", "No.")); heldResult(t, res).Result != contracts.ConsoleHeldResultV2ResultRECORDED {
		t.Fatalf("%s", res.Body)
	}
	for _, person := range []string{"approver", "auditor"} {
		o := r.browser()
		o.signIn(person)
		if res := o.post("/console/v1/actions/confirm", ""); res.StatusCode != 404 && !strings.Contains(res.Body, "approval") {
			t.Errorf("%s: %d", person, res.StatusCode)
		}
	}
	if len(ops.heldCalls()) != 1 {
		t.Errorf("%d", len(ops.heldCalls()))
	}
}

// heldRigConfig is the part of a held-action console's configuration that does not depend on a bound: the group map, the approvals source and the hold source.
func heldRigConfig(t *testing.T, c *web.Config, f *fakeHeld) {
	t.Helper()
	am, err := access.Load(strings.NewReader(heldMap))
	if err != nil {
		t.Fatal(err)
	}
	ac := &fakeAC{}
	c.Access = am
	c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = ac, ac, packetLabels, 100
	c.Held = f
	c.HeldReasonMax = 300
}
